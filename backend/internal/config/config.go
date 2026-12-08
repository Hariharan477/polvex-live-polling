package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAppEnv            = "development"
	defaultPort              = "8080"
	defaultCORSAllowedOrigin = "http://localhost:5173"
	defaultVersion           = "0.1.0"
)

// Config holds validated application configuration loaded from environment variables.
type Config struct {
	AppEnv             string
	Port               string
	CORSAllowedOrigins []string
	Version            string
	ReadTimeout        time.Duration
	WriteTimeout       time.Duration
	IdleTimeout        time.Duration
	ShutdownTimeout    time.Duration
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

	version := strings.TrimSpace(getEnv("APP_VERSION", defaultVersion))
	if version == "" {
		version = defaultVersion
	}

	return &Config{
		AppEnv:             appEnv,
		Port:               port,
		CORSAllowedOrigins: origins,
		Version:            version,
		ReadTimeout:        10 * time.Second,
		WriteTimeout:       15 * time.Second,
		IdleTimeout:        60 * time.Second,
		ShutdownTimeout:    10 * time.Second,
	}, nil
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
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
