package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
)

type fakePinger struct {
	err error
}

func (f fakePinger) Ping(_ context.Context) error {
	return f.err
}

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

func TestGetReadyHealthy(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc := services.NewHealthServiceWithDependencies(
		"test",
		"0.1.0",
		2*time.Second,
		fakePinger{},
		fakePinger{},
	)
	handler := NewHealthHandler(svc)

	engine := gin.New()
	engine.GET("/api/v1/ready", handler.GetReady)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var body models.ReadinessResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode JSON response: %v", err)
	}

	if body.Status != "ready" || body.Checks.MongoDB.Status != "up" || body.Checks.Redis.Status != "up" {
		t.Errorf("unexpected readiness payload: %+v", body)
	}
}

func TestGetReadyUnavailableReturns503(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc := services.NewHealthServiceWithDependencies(
		"test",
		"0.1.0",
		2*time.Second,
		fakePinger{err: errors.New("mongodb timeout")},
		fakePinger{},
	)
	handler := NewHealthHandler(svc)

	engine := gin.New()
	engine.GET("/api/v1/ready", handler.GetReady)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status 503, got %d", rec.Code)
	}

	var body models.ReadinessResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode JSON response: %v", err)
	}

	if body.Status != "not_ready" || body.Checks.MongoDB.Status != "down" || body.Checks.Redis.Status != "up" {
		t.Errorf("unexpected readiness payload: %+v", body)
	}
}
