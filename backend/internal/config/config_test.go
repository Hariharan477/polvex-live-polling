package config

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("PORT", "8080")
	t.Setenv("CORS_ALLOWED_ORIGINS", "http://localhost:5173")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if cfg.AppEnv != "test" {
		t.Errorf("expected AppEnv 'test', got %q", cfg.AppEnv)
	}
	if cfg.Port != "8080" {
		t.Errorf("expected Port '8080', got %q", cfg.Port)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:5173" {
		t.Errorf("unexpected CORS origins: %v", cfg.CORSAllowedOrigins)
	}
	if cfg.Mongo.URI != defaultMongoURI || cfg.Mongo.DatabaseName != defaultMongoDBName {
		t.Errorf("unexpected default Mongo config: %+v", cfg.Mongo)
	}
	if cfg.Redis.Addr != defaultRedisAddr || cfg.Redis.DB != 0 {
		t.Errorf("unexpected default Redis config: %+v", cfg.Redis)
	}
	if cfg.ReadinessTimeout != 3*time.Second {
		t.Errorf("expected ReadinessTimeout 3s, got %s", cfg.ReadinessTimeout)
	}
	if len(cfg.Auth.JWTSecret) < minJWTSecretLength {
		t.Errorf("expected JWT secret length >= %d, got %d", minJWTSecretLength, len(cfg.Auth.JWTSecret))
	}
	if cfg.Auth.CookieSameSite != http.SameSiteLaxMode || cfg.Auth.CookieSecure {
		t.Errorf("unexpected default auth cookie config: %+v", cfg.Auth)
	}
}

func TestLoadInvalidPort(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("PORT", "not-a-port")

	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid PORT, got nil")
	}
}

func TestLoadAuthValidation(t *testing.T) {
	t.Run("production requires explicit JWT_SECRET", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("JWT_SECRET", "")
		if _, err := Load(); err == nil {
			t.Fatal("expected error in production when JWT_SECRET is empty")
		}
	})

	t.Run("short JWT_SECRET rejected", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("JWT_SECRET", "too-short")
		if _, err := Load(); err == nil {
			t.Fatal("expected error when JWT_SECRET is shorter than 32 chars")
		}
	})

	t.Run("production defaults CookieSecure true", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if !cfg.Auth.CookieSecure {
			t.Fatal("expected CookieSecure to default to true in production")
		}
	})

	t.Run("SameSite=none requires Secure=true", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("AUTH_COOKIE_SAMESITE", "none")
		t.Setenv("AUTH_COOKIE_SECURE", "false")
		if _, err := Load(); err == nil {
			t.Fatal("expected error when SameSite=none without Secure=true")
		}
	})
}

func TestLoadInvalidDatabaseAndRedisConfig(t *testing.T) {
	t.Run("empty MONGO_URI", func(t *testing.T) {
		t.Setenv("MONGO_URI", "  ")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for empty MONGO_URI, got nil")
		}
	})

	t.Run("min pool exceeds max pool", func(t *testing.T) {
		t.Setenv("MONGO_MIN_POOL_SIZE", "100")
		t.Setenv("MONGO_MAX_POOL_SIZE", "10")
		if _, err := Load(); err == nil {
			t.Fatal("expected error when MONGO_MIN_POOL_SIZE > MONGO_MAX_POOL_SIZE")
		}
	})

	t.Run("negative REDIS_DB", func(t *testing.T) {
		t.Setenv("REDIS_DB", "-1")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for negative REDIS_DB")
		}
	})
}

func TestLoadDotEnvWithoutOverridingProcessEnv(t *testing.T) {
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env")
	content := "PORT=9090\nAPP_ENV=staging\nMONGO_DB_NAME=polvex_stage\nREDIS_DB=2\n"
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write temp .env: %v", err)
	}

	origDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("failed to change working directory: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(origDir)
	})
	t.Setenv("PORT", "7070")

	for _, key := range []string{"APP_ENV", "MONGO_DB_NAME", "REDIS_DB"} {
		prev, had := os.LookupEnv(key)
		_ = os.Unsetenv(key)
		k := key
		p := prev
		h := had
		t.Cleanup(func() {
			if h {
				_ = os.Setenv(k, p)
			} else {
				_ = os.Unsetenv(k)
			}
		})
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if cfg.Port != "7070" {
		t.Errorf("expected process env PORT '7070' to win, got %q", cfg.Port)
	}
	if cfg.AppEnv != "staging" {
		t.Errorf("expected .env APP_ENV 'staging', got %q", cfg.AppEnv)
	}
	if cfg.Mongo.DatabaseName != "polvex_stage" {
		t.Errorf("expected .env MONGO_DB_NAME 'polvex_stage', got %q", cfg.Mongo.DatabaseName)
	}
	if cfg.Redis.DB != 2 {
		t.Errorf("expected .env REDIS_DB 2, got %d", cfg.Redis.DB)
	}
}

func TestLoadRedisURLTLSAndCookieDomainsAndTrustedProxies(t *testing.T) {
	t.Run("parses rediss URL with ACL username and TLS", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("JWT_SECRET", "0123456789abcdef0123456789abcdef")
		t.Setenv("REDIS_URL", "rediss://polvex_acl:super-secret-pass@redis-123.example.net:16379/0")
		t.Setenv("AUTH_COOKIE_DOMAIN", ".example.com")
		t.Setenv("TRUSTED_PROXIES", "10.0.0.0/8, 127.0.0.1")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if !cfg.Redis.TLSEnabled || cfg.Redis.Username != "polvex_acl" || cfg.Redis.Password != "super-secret-pass" || cfg.Redis.Addr != "redis-123.example.net:16379" {
			t.Fatalf("unexpected Redis URL parsed config: %+v", cfg.Redis)
		}
		if cfg.Auth.CSRFCookieDomain != ".example.com" {
			t.Fatalf("expected CSRF_COOKIE_DOMAIN to default to AUTH_COOKIE_DOMAIN, got %q", cfg.Auth.CSRFCookieDomain)
		}
		if len(cfg.TrustedProxies) != 2 {
			t.Fatalf("expected 2 trusted proxies, got %v", cfg.TrustedProxies)
		}
	})

	t.Run("invalid REDIS_URL never leaks credentials", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("REDIS_URL", "http://user:do-not-leak@bad-host:6379")
		_, err := Load()
		if err == nil {
			t.Fatal("expected invalid REDIS_URL error")
		}
		if err.Error() != "invalid REDIS_URL configuration" {
			t.Fatalf("unexpected error string that may expose URL details: %v", err)
		}
	})

	t.Run("invalid TRUSTED_PROXIES rejected", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("TRUSTED_PROXIES", "not-an-ip")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for invalid TRUSTED_PROXIES")
		}
	})
}
