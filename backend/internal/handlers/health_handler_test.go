package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
)

func TestGetHealth(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc := services.NewHealthService("test", "0.1.0")
	handler := NewHealthHandler(svc)

	engine := gin.New()
	engine.GET("/api/v1/health", handler.GetHealth)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var body models.HealthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode JSON response: %v", err)
	}

	if body.Status != "ok" || body.Service != "polvex-api" {
		t.Errorf("unexpected health payload: %+v", body)
	}
}
