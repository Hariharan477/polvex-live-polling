package services

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const defaultGoogleJWKSURL = "https://www.googleapis.com/oauth2/v3/certs"

var (
	// ErrGoogleEmailNotVerified indicates that Google's email_verified claim is false.
	ErrGoogleEmailNotVerified = errors.New("google account email is not verified")
)

// GoogleClaims holds the verified identity fields extracted from a Google ID token.
type GoogleClaims struct {
	Sub           string
	Email         string
	EmailVerified bool
	Name          string
}

// GoogleTokenVerifier verifies Google Identity Services ID tokens.
type GoogleTokenVerifier interface {
	Verify(ctx context.Context, rawIDToken, expectedAudience string) (*GoogleClaims, error)
}

type googleJWKSResponse struct {
	Keys []googleJWK `json:"keys"`
}

type googleJWK struct {
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type googleIDTokenClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	jwt.RegisteredClaims
}

// JWKSGoogleTokenVerifier verifies Google ID tokens against Google's OIDC JWKS endpoint.
type JWKSGoogleTokenVerifier struct {
	jwksURL    string
	httpClient *http.Client
	now        func() time.Time

	mu          sync.RWMutex
	keys        map[string]*rsa.PublicKey
	expiresAt   time.Time
	lastRefresh time.Time
}

// NewJWKSGoogleTokenVerifier creates a verifier backed by Google's public OIDC certificates.
func NewJWKSGoogleTokenVerifier() *JWKSGoogleTokenVerifier {
	return &JWKSGoogleTokenVerifier{
		jwksURL: defaultGoogleJWKSURL,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		now:  func() time.Time { return time.Now().UTC() },
		keys: make(map[string]*rsa.PublicKey),
	}
}

func (v *JWKSGoogleTokenVerifier) Verify(
	ctx context.Context,
	rawIDToken string,
	expectedAudience string,
) (*GoogleClaims, error) {
	trimmedToken := strings.TrimSpace(rawIDToken)
	trimmedAud := strings.TrimSpace(expectedAudience)
	if trimmedToken == "" || trimmedAud == "" {
		return nil, ErrInvalidToken
	}

	claims := &googleIDTokenClaims{}
	parsed, err := jwt.ParseWithClaims(
		trimmedToken,
		claims,
		func(token *jwt.Token) (any, error) {
			kid, _ := token.Header["kid"].(string)
			if strings.TrimSpace(kid) == "" {
				return nil, ErrInvalidToken
			}
			return v.getPublicKey(ctx, kid)
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithAudience(trimmedAud),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(v.now),
	)
	if err != nil || !parsed.Valid {
		return nil, ErrInvalidToken
	}

	if claims.Issuer != "https://accounts.google.com" && claims.Issuer != "accounts.google.com" {
		return nil, ErrInvalidToken
	}

	sub := strings.TrimSpace(claims.Subject)
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if sub == "" || email == "" {
		return nil, ErrInvalidToken
	}

	if !claims.EmailVerified {
		return nil, ErrGoogleEmailNotVerified
	}

	return &GoogleClaims{
		Sub:           sub,
		Email:         email,
		EmailVerified: claims.EmailVerified,
		Name:          strings.TrimSpace(claims.Name),
	}, nil
}

func (v *JWKSGoogleTokenVerifier) getPublicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	now := v.now()

	v.mu.RLock()
	cachedKey, hasKey := v.keys[kid]
	cacheValid := now.Before(v.expiresAt)
	v.mu.RUnlock()

	if hasKey && cacheValid {
		return cachedKey, nil
	}

	if err := v.refreshKeys(ctx, now); err != nil {
		if hasKey {
			return cachedKey, nil
		}
		return nil, err
	}

	v.mu.RLock()
	key, ok := v.keys[kid]
	v.mu.RUnlock()
	if !ok {
		return nil, ErrInvalidToken
	}
	return key, nil
}

func (v *JWKSGoogleTokenVerifier) refreshKeys(ctx context.Context, now time.Time) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	// Avoid repeated refreshes within 10 seconds for unknown key IDs.
	if now.Sub(v.lastRefresh) < 10*time.Second && len(v.keys) > 0 && now.Before(v.expiresAt) {
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return fmt.Errorf("failed to build JWKS request: %w", err)
	}

	resp, err := v.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to fetch Google JWKS: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected Google JWKS status %d", resp.StatusCode)
	}

	var jwks googleJWKSResponse
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		return fmt.Errorf("failed to decode Google JWKS: %w", err)
	}

	nextKeys := make(map[string]*rsa.PublicKey, len(jwks.Keys))
	for _, key := range jwks.Keys {
		if key.Kty != "RSA" || key.Kid == "" {
			continue
		}
		pubKey, parseErr := parseRSAPublicKey(key.N, key.E)
		if parseErr == nil {
			nextKeys[key.Kid] = pubKey
		}
	}

	if len(nextKeys) == 0 {
		return errors.New("no valid RSA keys returned by Google JWKS")
	}

	ttl := parseCacheControlMaxAge(resp.Header.Get("Cache-Control"))
	v.keys = nextKeys
	v.lastRefresh = now
	v.expiresAt = now.Add(ttl)
	return nil
}

func parseRSAPublicKey(nStr, eStr string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(nStr)
	if err != nil {
		return nil, err
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(eStr)
	if err != nil {
		return nil, err
	}

	n := new(big.Int).SetBytes(nBytes)
	eInt := 0
	for _, b := range eBytes {
		eInt = (eInt << 8) + int(b)
	}
	if eInt <= 0 {
		return nil, errors.New("invalid RSA exponent")
	}

	return &rsa.PublicKey{N: n, E: eInt}, nil
}

func parseCacheControlMaxAge(header string) time.Duration {
	const fallback = 5 * time.Minute
	for _, directive := range strings.Split(header, ",") {
		part := strings.TrimSpace(directive)
		if strings.HasPrefix(part, "max-age=") {
			secStr := strings.TrimPrefix(part, "max-age=")
			if secs, err := strconv.Atoi(secStr); err == nil && secs > 0 {
				return time.Duration(secs) * time.Second
			}
		}
	}
	return fallback
}
