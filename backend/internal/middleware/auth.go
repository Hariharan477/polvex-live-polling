package middleware

import (
	"net/http"
	"strings"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
)

const (
	contextAuthUserIDKey    = "auth_user_id"
	contextAuthUserEmailKey = "auth_user_email"
)

// RequireAuth validates JWT access tokens and session revocation state from HttpOnly cookies or Bearer headers.
func RequireAuth(authService services.AuthService, cookieName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := ExtractToken(c, cookieName)
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, models.ErrorResponse{
				Error:      "unauthorized",
				Message:    "Authentication is required",
				StatusCode: http.StatusUnauthorized,
			})
			return
		}

		claims, err := authService.VerifySession(c.Request.Context(), token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, models.ErrorResponse{
				Error:      "unauthorized",
				Message:    "Invalid or expired authentication session",
				StatusCode: http.StatusUnauthorized,
			})
			return
		}

		c.Set(contextAuthUserIDKey, claims.Subject)
		c.Set(contextAuthUserEmailKey, claims.Email)
		c.Next()
	}
}

// GetAuthUserID retrieves the authenticated user ID stored by RequireAuth.
func GetAuthUserID(c *gin.Context) (string, bool) {
	val, exists := c.Get(contextAuthUserIDKey)
	if !exists {
		return "", false
	}
	userID, ok := val.(string)
	return userID, ok && userID != ""
}

// ExtractToken reads the JWT from the configured HttpOnly cookie or Authorization Bearer header.
func ExtractToken(c *gin.Context, cookieName string) string {
	if cookieName != "" {
		if cookieVal, err := c.Cookie(cookieName); err == nil && strings.TrimSpace(cookieVal) != "" {
			return strings.TrimSpace(cookieVal)
		}
	}

	authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
	if authHeader == "" {
		return ""
	}
	prefix, token, found := strings.Cut(authHeader, " ")
	if !found || !strings.EqualFold(prefix, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}
