package config

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const (
	defaultAppEnv            = "development"
	defaultPort              = "8080"
	defaultCORSAllowedOrigin = "http://localhost:5173"
	defaultVersion           = "0.1.0"
	defaultReadinessTimeout  = 3

	defaultMongoURI            = "mongodb://127.0.0.1:27017"
	defaultMongoDBName         = "polvex"
	defaultMongoConnectTimeout = 10
	defaultMongoPingTimeout    = 3
	defaultMongoMaxPoolSize    = 50
	defaultMongoMinPoolSize    = 5

	defaultRedisAddr         = "127.0.0.1:6379"
	defaultRedisDB           = 0
	defaultRedisDialTimeout  = 5
	defaultRedisReadTimeout  = 3
	defaultRedisWriteTimeout = 3
	defaultRedisPoolSize     = 20
	defaultRedisMinIdleConns = 5

	defaultJWTIssuer           = "polvex-api"
	defaultJWTAccessTTLMinutes = 15
	defaultAuthCookieName      = "polvex_access_token"
	defaultCSRFCookieName      = "polvex_csrf_token"
	defaultVoterCookieName     = "polvex_voter_id"
	defaultVoterCookieTTLDays  = 365
	defaultVoteRateLimitPerMin = 30
	defaultBcryptCost          = 12
	minJWTSecretLength         = 32
)

// MongoSettings holds MongoDB connection and pool settings loaded from environment variables.
type MongoSettings struct {
	URI            string
	DatabaseName   string
	ConnectTimeout time.Duration
	PingTimeout    time.Duration
	MaxPoolSize    uint64
	MinPoolSize    uint64
}

// RedisSettings holds Redis connection and pool settings loaded from environment variables.
type RedisSettings struct {
	URL          string
	Addr         string
	Username     string
	Password     string
	DB           int
	TLSEnabled   bool
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	PoolSize     int
	MinIdleConns int
}

// AuthSettings holds JWT, password hashing, and cookie security settings.
type AuthSettings struct {
	JWTSecret        string
	JWTIssuer        string
	AccessTokenTTL   time.Duration
	CookieName       string
	CSRFCookieName   string
	CookieSecure     bool
	CookieSameSite   http.SameSite
	CookieDomain     string
	CSRFCookieDomain string
	BcryptCost       int
	GoogleClientID   string
}

// VoteSettings holds anonymous voter cookie and rate-limiting settings.
type VoteSettings struct {
	VoterCookieName string
	VoterCookieTTL  time.Duration
	VoterHashSecret string
	RateLimitPerMin int
}

// Config holds validated application configuration loaded from environment variables.
type Config struct {
	AppEnv             string
	Port               string
	CORSAllowedOrigins []string
	TrustedProxies     []string
	Version            string
	ReadTimeout        time.Duration
	WriteTimeout       time.Duration
	IdleTimeout        time.Duration
	ShutdownTimeout    time.Duration
	ReadinessTimeout   time.Duration
	Mongo              MongoSettings
	Redis              RedisSettings
	Auth               AuthSettings
	Vote               VoteSettings
}

// Load reads optional .env files and resolves configuration from environment variables.
func Load() (*Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return nil, err
	}

	appEnv := strings.TrimSpace(getEnv("APP_ENV", defaultAppEnv))
	if appEnv == "" {
		return nil, errors.New("APP_ENV cannot be empty")
	}

	port := strings.TrimSpace(getEnv("PORT", defaultPort))
	if err := validatePort(port); err != nil {
		return nil, err
	}

	rawOrigins := getEnv("CORS_ALLOWED_ORIGINS", defaultCORSAllowedOrigin)
	origins := parseCSV(rawOrigins)
	if len(origins) == 0 {
		origins = []string{defaultCORSAllowedOrigin}
	}

	trustedProxies, err := parseTrustedProxies(getEnv("TRUSTED_PROXIES", ""))
	if err != nil {
		return nil, err
	}

	version := strings.TrimSpace(getEnv("APP_VERSION", defaultVersion))
	if version == "" {
		version = defaultVersion
	}

	readinessSec, err := parsePositiveInt("READINESS_TIMEOUT_SECONDS", defaultReadinessTimeout)
	if err != nil {
		return nil, err
	}

	mongoCfg, err := loadMongoSettings()
	if err != nil {
		return nil, err
	}

	redisCfg, err := loadRedisSettings()
	if err != nil {
		return nil, err
	}

	authCfg, err := loadAuthSettings(appEnv)
	if err != nil {
		return nil, err
	}

	voteCfg, err := loadVoteSettings(authCfg.JWTSecret)
	if err != nil {
		return nil, err
	}

	return &Config{
		AppEnv:             appEnv,
		Port:               port,
		CORSAllowedOrigins: origins,
		TrustedProxies:     trustedProxies,
		Version:            version,
		ReadTimeout:        10 * time.Second,
		WriteTimeout:       15 * time.Second,
		IdleTimeout:        60 * time.Second,
		ShutdownTimeout:    10 * time.Second,
		ReadinessTimeout:   time.Duration(readinessSec) * time.Second,
		Mongo:              mongoCfg,
		Redis:              redisCfg,
		Auth:               authCfg,
		Vote:               voteCfg,
	}, nil
}

func loadAuthSettings(appEnv string) (AuthSettings, error) {
	isProduction := strings.EqualFold(appEnv, "production")

	jwtSecret := strings.TrimSpace(getEnv("JWT_SECRET", ""))
	if jwtSecret == "" {
		if isProduction {
			return AuthSettings{}, errors.New("JWT_SECRET environment variable is required in production")
		}
		ephemeral, err := generateEphemeralSecret()
		if err != nil {
			return AuthSettings{}, fmt.Errorf("failed to generate ephemeral development JWT secret: %w", err)
		}
		jwtSecret = ephemeral
		log.Println("warning: JWT_SECRET not set; using ephemeral random secret for this non-production process")
	} else if len(jwtSecret) < minJWTSecretLength {
		return AuthSettings{}, fmt.Errorf("JWT_SECRET must be at least %d characters long", minJWTSecretLength)
	}

	issuer := strings.TrimSpace(getEnv("JWT_ISSUER", defaultJWTIssuer))
	if issuer == "" {
		return AuthSettings{}, errors.New("JWT_ISSUER cannot be empty")
	}

	ttlMinutes, err := parsePositiveInt("JWT_ACCESS_TTL_MINUTES", defaultJWTAccessTTLMinutes)
	if err != nil {
		return AuthSettings{}, err
	}

	cookieName := strings.TrimSpace(getEnv("AUTH_COOKIE_NAME", defaultAuthCookieName))
	if cookieName == "" {
		return AuthSettings{}, errors.New("AUTH_COOKIE_NAME cannot be empty")
	}

	csrfCookieName := strings.TrimSpace(getEnv("CSRF_COOKIE_NAME", defaultCSRFCookieName))
	if csrfCookieName == "" {
		return AuthSettings{}, errors.New("CSRF_COOKIE_NAME cannot be empty")
	}

	cookieSecure, err := parseBool("AUTH_COOKIE_SECURE", isProduction)
	if err != nil {
		return AuthSettings{}, err
	}

	sameSite, err := parseSameSite(getEnv("AUTH_COOKIE_SAMESITE", "lax"))
	if err != nil {
		return AuthSettings{}, err
	}

	if sameSite == http.SameSiteNoneMode && !cookieSecure {
		return AuthSettings{}, errors.New("AUTH_COOKIE_SECURE must be true when AUTH_COOKIE_SAMESITE=none")
	}

	bcryptCost, err := parsePositiveInt("BCRYPT_COST", defaultBcryptCost)
	if err != nil {
		return AuthSettings{}, err
	}
	if bcryptCost < 10 || bcryptCost > 16 {
		return AuthSettings{}, fmt.Errorf("BCRYPT_COST (%d) must be between 10 and 16", bcryptCost)
	}

	cookieDomain := strings.TrimSpace(getEnv("AUTH_COOKIE_DOMAIN", ""))
	csrfCookieDomain := strings.TrimSpace(getEnv("CSRF_COOKIE_DOMAIN", cookieDomain))

	return AuthSettings{
		JWTSecret:        jwtSecret,
		JWTIssuer:        issuer,
		AccessTokenTTL:   time.Duration(ttlMinutes) * time.Minute,
		CookieName:       cookieName,
		CSRFCookieName:   csrfCookieName,
		CookieSecure:     cookieSecure,
		CookieSameSite:   sameSite,
		CookieDomain:     cookieDomain,
		CSRFCookieDomain: csrfCookieDomain,
		BcryptCost:       bcryptCost,
		GoogleClientID:   strings.TrimSpace(getEnv("GOOGLE_CLIENT_ID", "")),
	}, nil
}

func loadVoteSettings(jwtSecret string) (VoteSettings, error) {
	voterCookieName := strings.TrimSpace(getEnv("VOTER_COOKIE_NAME", defaultVoterCookieName))
	if voterCookieName == "" {
		return VoteSettings{}, errors.New("VOTER_COOKIE_NAME cannot be empty")
	}

	ttlDays, err := parsePositiveInt("VOTER_COOKIE_TTL_DAYS", defaultVoterCookieTTLDays)
	if err != nil {
		return VoteSettings{}, err
	}

	rateLimit, err := parsePositiveInt("VOTE_RATE_LIMIT_PER_MIN", defaultVoteRateLimitPerMin)
	if err != nil {
		return VoteSettings{}, err
	}

	hashSecret := strings.TrimSpace(getEnv("VOTER_HASH_SECRET", ""))
	if hashSecret == "" {
		hashSecret = jwtSecret
	}

	return VoteSettings{
		VoterCookieName: voterCookieName,
		VoterCookieTTL:  time.Duration(ttlDays) * 24 * time.Hour,
		VoterHashSecret: hashSecret,
		RateLimitPerMin: rateLimit,
	}, nil
}

func generateEphemeralSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func parseBool(key string, fallback bool) (bool, error) {
	raw, exists := os.LookupEnv(key)
	if !exists || strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	val, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return false, fmt.Errorf("invalid %s value %q: must be a boolean", key, raw)
	}
	return val, nil
}

func parseSameSite(raw string) (http.SameSite, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "lax":
		return http.SameSiteLaxMode, nil
	case "strict":
		return http.SameSiteStrictMode, nil
	case "none":
		return http.SameSiteNoneMode, nil
	default:
		return 0, fmt.Errorf("invalid AUTH_COOKIE_SAMESITE value %q: must be lax, strict, or none", raw)
	}
}

func loadMongoSettings() (MongoSettings, error) {
	uri := strings.TrimSpace(getEnv("MONGO_URI", defaultMongoURI))
	if uri == "" {
		return MongoSettings{}, errors.New("MONGO_URI cannot be empty")
	}

	dbName := strings.TrimSpace(getEnv("MONGO_DB_NAME", defaultMongoDBName))
	if dbName == "" {
		return MongoSettings{}, errors.New("MONGO_DB_NAME cannot be empty")
	}

	connectSec, err := parsePositiveInt("MONGO_CONNECT_TIMEOUT_SECONDS", defaultMongoConnectTimeout)
	if err != nil {
		return MongoSettings{}, err
	}

	pingSec, err := parsePositiveInt("MONGO_PING_TIMEOUT_SECONDS", defaultMongoPingTimeout)
	if err != nil {
		return MongoSettings{}, err
	}

	maxPool, err := parsePositiveInt("MONGO_MAX_POOL_SIZE", defaultMongoMaxPoolSize)
	if err != nil {
		return MongoSettings{}, err
	}

	minPool, err := parseNonNegativeInt("MONGO_MIN_POOL_SIZE", defaultMongoMinPoolSize)
	if err != nil {
		return MongoSettings{}, err
	}

	if minPool > maxPool {
		return MongoSettings{}, fmt.Errorf("MONGO_MIN_POOL_SIZE (%d) cannot exceed MONGO_MAX_POOL_SIZE (%d)", minPool, maxPool)
	}

	return MongoSettings{
		URI:            uri,
		DatabaseName:   dbName,
		ConnectTimeout: time.Duration(connectSec) * time.Second,
		PingTimeout:    time.Duration(pingSec) * time.Second,
		MaxPoolSize:    uint64(maxPool),
		MinPoolSize:    uint64(minPool),
	}, nil
}

func loadRedisSettings() (RedisSettings, error) {
	rawURL := strings.TrimSpace(getEnv("REDIS_URL", ""))
	username := strings.TrimSpace(getEnv("REDIS_USERNAME", ""))
	password := getEnv("REDIS_PASSWORD", "")
	tlsEnabled, err := parseBool("REDIS_TLS_ENABLED", false)
	if err != nil {
		return RedisSettings{}, err
	}

	var addr string
	var dbIndex int

	if rawURL != "" {
		parsedOpts, parseErr := goredis.ParseURL(rawURL)
		if parseErr != nil {
			return RedisSettings{}, errors.New("invalid REDIS_URL configuration")
		}
		addr = parsedOpts.Addr
		if parsedOpts.Username != "" {
			username = parsedOpts.Username
		}
		if parsedOpts.Password != "" {
			password = parsedOpts.Password
		}
		dbIndex = parsedOpts.DB
		if parsedOpts.TLSConfig != nil {
			tlsEnabled = true
		}
	} else {
		addr = strings.TrimSpace(getEnv("REDIS_ADDR", defaultRedisAddr))
		if addr == "" {
			return RedisSettings{}, errors.New("REDIS_ADDR cannot be empty")
		}

		dbIndex, err = parseNonNegativeInt("REDIS_DB", defaultRedisDB)
		if err != nil {
			return RedisSettings{}, err
		}
	}

	dialSec, err := parsePositiveInt("REDIS_DIAL_TIMEOUT_SECONDS", defaultRedisDialTimeout)
	if err != nil {
		return RedisSettings{}, err
	}

	readSec, err := parsePositiveInt("REDIS_READ_TIMEOUT_SECONDS", defaultRedisReadTimeout)
	if err != nil {
		return RedisSettings{}, err
	}

	writeSec, err := parsePositiveInt("REDIS_WRITE_TIMEOUT_SECONDS", defaultRedisWriteTimeout)
	if err != nil {
		return RedisSettings{}, err
	}

	poolSize, err := parsePositiveInt("REDIS_POOL_SIZE", defaultRedisPoolSize)
	if err != nil {
		return RedisSettings{}, err
	}

	minIdle, err := parseNonNegativeInt("REDIS_MIN_IDLE_CONNS", defaultRedisMinIdleConns)
	if err != nil {
		return RedisSettings{}, err
	}

	if minIdle > poolSize {
		return RedisSettings{}, fmt.Errorf("REDIS_MIN_IDLE_CONNS (%d) cannot exceed REDIS_POOL_SIZE (%d)", minIdle, poolSize)
	}

	return RedisSettings{
		URL:          rawURL,
		Addr:         addr,
		Username:     username,
		Password:     password,
		DB:           dbIndex,
		TLSEnabled:   tlsEnabled,
		DialTimeout:  time.Duration(dialSec) * time.Second,
		ReadTimeout:  time.Duration(readSec) * time.Second,
		WriteTimeout: time.Duration(writeSec) * time.Second,
		PoolSize:     poolSize,
		MinIdleConns: minIdle,
	}, nil
}

func parseTrustedProxies(raw string) ([]string, error) {
	items := parseCSV(raw)
	if len(items) == 0 {
		return nil, nil
	}
	for _, entry := range items {
		if net.ParseIP(entry) != nil {
			continue
		}
		if _, _, err := net.ParseCIDR(entry); err != nil {
			return nil, fmt.Errorf("invalid TRUSTED_PROXIES entry %q: must be an IP address or CIDR block", entry)
		}
	}
	return items, nil
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func parsePositiveInt(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(getEnv(key, strconv.Itoa(fallback)))
	num, err := strconv.Atoi(raw)
	if err != nil || num <= 0 {
		return 0, fmt.Errorf("invalid %s value %q: must be a positive integer", key, raw)
	}
	return num, nil
}

func parseNonNegativeInt(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(getEnv(key, strconv.Itoa(fallback)))
	num, err := strconv.Atoi(raw)
	if err != nil || num < 0 {
		return 0, fmt.Errorf("invalid %s value %q: must be a non-negative integer", key, raw)
	}
	return num, nil
}

func validatePort(port string) error {
	num, err := strconv.Atoi(port)
	if err != nil || num < 1 || num > 65535 {
		return fmt.Errorf("invalid PORT value %q: must be an integer between 1 and 65535", port)
	}
	return nil
}

func parseCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// loadDotEnv loads KEY=VALUE pairs from a local .env file when present without
// overriding variables already set in the process environment.
func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("failed to open %s: %w", path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}

		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if key == "" {
			continue
		}

		if _, exists := os.LookupEnv(key); !exists {
			if setErr := os.Setenv(key, value); setErr != nil {
				return fmt.Errorf("failed to set env %s: %w", key, setErr)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("failed to parse %s: %w", path, err)
	}
	return nil
}
