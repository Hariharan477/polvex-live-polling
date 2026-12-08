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
