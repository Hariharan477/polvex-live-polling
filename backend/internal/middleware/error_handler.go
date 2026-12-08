package middleware

import (
	"net/http"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/gin-gonic/gin"
)

// JSONRecovery recovers from unexpected panics and returns a structured 500 JSON payload.
func JSONRecovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, _ any) {
		c.AbortWithStatusJSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:      "internal_server_error",
			Message:    "An unexpected server error occurred",
			StatusCode: http.StatusInternalServerError,
		})
	})
}

// NotFoundHandler returns a structured JSON response for unknown routes.
func NotFoundHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusNotFound, models.ErrorResponse{
			Error:      "not_found",
			Message:    "The requested resource was not found",
			StatusCode: http.StatusNotFound,
		})
	}
}

// MethodNotAllowedHandler returns a structured JSON response for unsupported HTTP methods.
func MethodNotAllowedHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, models.ErrorResponse{
			Error:      "method_not_allowed",
			Message:    "HTTP method is not allowed for this endpoint",
			StatusCode: http.StatusMethodNotAllowed,
		})
	}
}
