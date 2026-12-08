package handlers

import (
	"net/http"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// HealthHandler handles health check HTTP endpoints.
type HealthHandler struct {
	healthService services.HealthService
}

// NewHealthHandler constructs a HealthHandler.
func NewHealthHandler(healthService services.HealthService) *HealthHandler {
	return &HealthHandler{
		healthService: healthService,
	}
}

// GetHealth responds to GET /api/v1/health with service readiness information.
func (h *HealthHandler) GetHealth(c *gin.Context) {
	status := h.healthService.Check(c.Request.Context())
	c.JSON(http.StatusOK, status)
}
