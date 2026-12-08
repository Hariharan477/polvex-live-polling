package config

import (
	"os"
	"path/filepath"
	"testing"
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
}

func TestLoadInvalidPort(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("PORT", "not-a-port")

	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid PORT, got nil")
	}
}

func TestLoadDotEnvWithoutOverridingProcessEnv(t *testing.T) {
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env")
	if err := os.WriteFile(envPath, []byte("PORT=9090\nAPP_ENV=staging\n"), 0o600); err != nil {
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

	// Clear APP_ENV for this test if set externally.
	prevAppEnv, hadAppEnv := os.LookupEnv("APP_ENV")
	_ = os.Unsetenv("APP_ENV")
	t.Cleanup(func() {
		if hadAppEnv {
			_ = os.Setenv("APP_ENV", prevAppEnv)
		} else {
			_ = os.Unsetenv("APP_ENV")
		}
	})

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
}
