package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/handlers"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
)

func setupTestRouter() http.Handler {
	cfg := &config.Config{
		AppEnv:             "test",
		Port:               "8080",
		CORSAllowedOrigins: []string{"http://localhost:5173"},
		Version:            "0.1.0",
	}
	svc := services.NewHealthService(cfg.AppEnv, cfg.Version)
	handler := handlers.NewHealthHandler(svc)
	return NewRouter(cfg, handler)
}

func TestRouterHealthEndpointAndCORS(t *testing.T) {
	r := setupTestRouter()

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

func TestRouterNotFoundReturnsStructuredJSON(t *testing.T) {
	r := setupTestRouter()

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
