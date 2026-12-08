package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/handlers"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
)

type stubDependency struct {
	err error
}

func (s stubDependency) Ping(_ context.Context) error {
	return s.err
}

func setupTestRouter(mongoErr, redisErr error) http.Handler {
	cfg := &config.Config{
		AppEnv:             "test",
		Port:               "8080",
		CORSAllowedOrigins: []string{"http://localhost:5173"},
		Version:            "0.1.0",
		ReadinessTimeout:   2 * time.Second,
	}
	svc := services.NewHealthServiceWithDependencies(
		cfg.AppEnv,
		cfg.Version,
		cfg.ReadinessTimeout,
		stubDependency{err: mongoErr},
		stubDependency{err: redisErr},
	)
	handler := handlers.NewHealthHandler(svc)
	return NewRouter(cfg, handler)
}

func TestRouterHealthEndpointAndCORS(t *testing.T) {
	r := setupTestRouter(nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("expected CORS header 'http://localhost:5173', got %q", got)
	}
}

func TestRouterReadyEndpoint(t *testing.T) {
	t.Run("returns 200 when dependencies are healthy", func(t *testing.T) {
		r := setupTestRouter(nil, nil)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}
	})

	t.Run("returns 503 when a dependency fails", func(t *testing.T) {
		r := setupTestRouter(nil, errors.New("redis down"))

		req := httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected status 503, got %d", rec.Code)
		}
	})
}

func TestRouterNotFoundReturnsStructuredJSON(t *testing.T) {
	r := setupTestRouter(nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/nonexistent", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", rec.Code)
	}

	var errResp models.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode JSON error response: %v", err)
	}

	if errResp.Error != "not_found" || errResp.StatusCode != http.StatusNotFound {
		t.Errorf("unexpected error payload: %+v", errResp)
	}
}
