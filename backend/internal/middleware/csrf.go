package middleware

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/gin-gonic/gin"
)

const CSRFHeaderName = "X-CSRF-Token"

// CSRFProtection verifies exact-origin headers on state-changing requests and enforces
// double-submit CSRF tokens whenever cookie-based auth or voter session cookies are present.
func CSRFProtection(allowedOrigins []string, sessionCookieNames []string, csrfCookieName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}

		if !isAllowedRequestOrigin(c.Request, allowedOrigins) {
			c.AbortWithStatusJSON(http.StatusForbidden, models.ErrorResponse{
				Error:      "forbidden",
				Message:    "Cross-origin request denied",
				StatusCode: http.StatusForbidden,
			})
			return
		}

		if hasSessionCookie(c, sessionCookieNames) || hasCookieValue(c, csrfCookieName) {
			csrfCookie, csrfErr := c.Cookie(csrfCookieName)
			csrfHeader := strings.TrimSpace(c.GetHeader(CSRFHeaderName))
			if csrfErr != nil || csrfCookie == "" || csrfHeader == "" ||
				subtle.ConstantTimeCompare([]byte(csrfCookie), []byte(csrfHeader)) != 1 {
				c.AbortWithStatusJSON(http.StatusForbidden, models.ErrorResponse{
					Error:      "csrf_invalid",
					Message:    "Invalid or missing CSRF token",
					StatusCode: http.StatusForbidden,
				})
				return
			}
		}

		c.Next()
	}
}

func hasCookieValue(c *gin.Context, name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	val, err := c.Cookie(name)
	return err == nil && strings.TrimSpace(val) != ""
}

func hasSessionCookie(c *gin.Context, cookieNames []string) bool {
	for _, name := range cookieNames {
		if hasCookieValue(c, name) {
			return true
		}
	}
	return false
}

func isAllowedRequestOrigin(req *http.Request, allowedOrigins []string) bool {
	if origin := strings.TrimSpace(req.Header.Get("Origin")); origin != "" {
		return slices.Contains(allowedOrigins, origin)
	}

	if referer := strings.TrimSpace(req.Header.Get("Referer")); referer != "" {
		parsed, err := url.Parse(referer)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return false
		}
		refererOrigin := parsed.Scheme + "://" + parsed.Host
		return slices.Contains(allowedOrigins, refererOrigin)
	}

	// Non-browser clients without Origin/Referer headers are permitted unless they
	// carry session cookies, which still require matching double-submit CSRF tokens.
	return true
}
