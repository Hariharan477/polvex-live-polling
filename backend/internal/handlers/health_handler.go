package handlers

import (
	"net/http"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// HealthHandler handles liveness and readiness HTTP endpoints.
type HealthHandler struct {
	healthService services.HealthService
}

// NewHealthHandler constructs a HealthHandler.
func NewHealthHandler(healthService services.HealthService) *HealthHandler {
	return &HealthHandler{
		healthService: healthService,
	}
}

// GetHealth responds to GET /api/v1/health with service liveness information.
func (h *HealthHandler) GetHealth(c *gin.Context) {
	status := h.healthService.Check(c.Request.Context())
	c.JSON(http.StatusOK, status)
}

// GetReady responds to GET /api/v1/ready with MongoDB and Redis dependency readiness.
func (h *HealthHandler) GetReady(c *gin.Context) {
	readiness, isReady := h.healthService.Ready(c.Request.Context())
	statusCode := http.StatusOK
	if !isReady {
		statusCode = http.StatusServiceUnavailable
	}
	c.JSON(statusCode, readiness)
}
