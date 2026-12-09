package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/middleware"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
)

const minCSRFCookieTTL = 24 * time.Hour

// AuthHandler handles user registration, login, logout, and session endpoints.
type AuthHandler struct {
	authService services.AuthService
	authCfg     config.AuthSettings
}

// NewAuthHandler constructs an AuthHandler.
func NewAuthHandler(authService services.AuthService, authCfg config.AuthSettings) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		authCfg:     authCfg,
	}
}

// CSRFToken handles GET /api/v1/auth/csrf to issue or confirm a double-submit CSRF cookie
// for unauthenticated and returning browser visitors before submitting auth forms.
func (h *AuthHandler) CSRFToken(c *gin.Context) {
	if existingCSRF, err := c.Cookie(h.authCfg.CSRFCookieName); err == nil && isValidCSRFTokenFormat(existingCSRF) {
		c.Header(middleware.CSRFHeaderName, existingCSRF)
		c.JSON(http.StatusOK, gin.H{"csrfToken": existingCSRF})
		return
	}

	csrfToken, err := generateCSRFToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:      "internal_server_error",
			Message:    "Unable to initialize CSRF protection",
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	h.writeCookie(c, h.authCfg.CSRFCookieName, h.csrfCookieDomain(), csrfToken, h.csrfCookieMaxAge(), false)
	c.Header(middleware.CSRFHeaderName, csrfToken)
	c.JSON(http.StatusOK, gin.H{"csrfToken": csrfToken})
}

// Register handles POST /api/v1/auth/register.
func (h *AuthHandler) Register(c *gin.Context) {
	var req models.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:      "invalid_request",
			Message:    "Invalid JSON request payload",
			StatusCode: http.StatusBadRequest,
		})
		return
	}

	user, token, err := h.authService.Register(c.Request.Context(), req)
	if err != nil {
		h.writeAuthError(c, err)
		return
	}

	if err := h.setSessionCookies(c, token); err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:      "internal_server_error",
			Message:    "Unable to initialize authentication session",
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	c.JSON(http.StatusCreated, models.AuthResponse{
		User: user.ToResponse(),
	})
}

// Login handles POST /api/v1/auth/login.
func (h *AuthHandler) Login(c *gin.Context) {
	var req models.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:      "invalid_request",
			Message:    "Invalid JSON request payload",
			StatusCode: http.StatusBadRequest,
		})
		return
	}

	user, token, err := h.authService.Login(c.Request.Context(), req)
	if err != nil {
		h.writeAuthError(c, err)
		return
	}

	if err := h.setSessionCookies(c, token); err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:      "internal_server_error",
			Message:    "Unable to initialize authentication session",
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	c.JSON(http.StatusOK, models.AuthResponse{
		User: user.ToResponse(),
	})
}

// GoogleLogin handles POST /api/v1/auth/google.
func (h *AuthHandler) GoogleLogin(c *gin.Context) {
	var req models.GoogleLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:      "invalid_request",
			Message:    "Invalid JSON request payload",
			StatusCode: http.StatusBadRequest,
		})
		return
	}

	user, token, err := h.authService.LoginWithGoogle(c.Request.Context(), req.IDToken)
	if err != nil {
		h.writeAuthError(c, err)
		return
	}

	if err := h.setSessionCookies(c, token); err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:      "internal_server_error",
			Message:    "Unable to initialize authentication session",
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	c.JSON(http.StatusOK, models.AuthResponse{
		User: user.ToResponse(),
	})
}

// Logout handles POST /api/v1/auth/logout.
func (h *AuthHandler) Logout(c *gin.Context) {
	token := middleware.ExtractToken(c, h.authCfg.CookieName)
	if err := h.authService.Logout(c.Request.Context(), token); err != nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:      "logout_failed",
			Message:    "Unable to invalidate authentication session",
			StatusCode: http.StatusServiceUnavailable,
		})
		return
	}

	h.clearCookie(c, h.authCfg.CookieName, h.authCfg.CookieDomain, true)
	// Clear the CSRF cookie on logout, or rotate it when an anonymous voter session cookie
	// remains so subsequent logins/votes still have a valid synchronized CSRF token.
	hasOtherSession := false
	for _, ck := range c.Request.Cookies() {
		if ck.Name != "" && ck.Name != h.authCfg.CookieName && ck.Name != h.authCfg.CSRFCookieName && ck.Value != "" {
			hasOtherSession = true
			break
		}
	}
	if hasOtherSession {
		if csrfToken, genErr := generateCSRFToken(); genErr == nil {
			h.writeCookie(c, h.authCfg.CSRFCookieName, h.csrfCookieDomain(), csrfToken, h.csrfCookieMaxAge(), false)
			c.Header(middleware.CSRFHeaderName, csrfToken)
		}
	} else {
		h.clearCookie(c, h.authCfg.CSRFCookieName, h.authCfg.CSRFCookieDomain, false)
	}

	c.JSON(http.StatusOK, models.MessageResponse{
		Message: "Logged out successfully",
	})
}

// Me handles GET /api/v1/auth/me for authenticated sessions.
func (h *AuthHandler) Me(c *gin.Context) {
	userID, ok := middleware.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{
			Error:      "unauthorized",
			Message:    "Authentication is required",
			StatusCode: http.StatusUnauthorized,
		})
		return
	}

	user, err := h.authService.GetUserByID(c.Request.Context(), userID)
	if err != nil {
		if errors.Is(err, services.ErrUserNotFound) {
			c.JSON(http.StatusUnauthorized, models.ErrorResponse{
				Error:      "unauthorized",
				Message:    "Invalid or expired authentication session",
				StatusCode: http.StatusUnauthorized,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:      "internal_server_error",
			Message:    "Unable to retrieve user session",
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	if existingCSRF, err := c.Cookie(h.authCfg.CSRFCookieName); err != nil || !isValidCSRFTokenFormat(existingCSRF) {
		if csrfToken, genErr := generateCSRFToken(); genErr == nil {
			csrfDomain := h.csrfCookieDomain()
			h.writeCookie(c, h.authCfg.CSRFCookieName, csrfDomain, csrfToken, h.csrfCookieMaxAge(), false)
			c.Header(middleware.CSRFHeaderName, csrfToken)
		}
	} else {
		c.Header(middleware.CSRFHeaderName, existingCSRF)
	}

	c.JSON(http.StatusOK, models.AuthResponse{
		User: user.ToResponse(),
	})
}

func (h *AuthHandler) writeAuthError(c *gin.Context, err error) {
	var valErr *services.ValidationError
	if errors.As(err, &valErr) {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:      "validation_error",
			Message:    valErr.Message,
			StatusCode: http.StatusBadRequest,
		})
		return
	}

	if errors.Is(err, services.ErrEmailAlreadyExists) {
		c.JSON(http.StatusConflict, models.ErrorResponse{
			Error:      "email_already_exists",
			Message:    "An account with this email already exists",
			StatusCode: http.StatusConflict,
		})
		return
	}

	if errors.Is(err, services.ErrAccountConflict) {
		c.JSON(http.StatusConflict, models.ErrorResponse{
			Error:      "account_conflict",
			Message:    "An account with this email already exists. Please sign in with your email and password.",
			StatusCode: http.StatusConflict,
		})
		return
	}

	if errors.Is(err, services.ErrInvalidCredentials) {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{
			Error:      "invalid_credentials",
			Message:    "Invalid email or password",
			StatusCode: http.StatusUnauthorized,
		})
		return
	}

	if errors.Is(err, services.ErrGoogleEmailNotVerified) {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{
			Error:      "email_not_verified",
			Message:    "Your Google account email must be verified before signing in",
			StatusCode: http.StatusUnauthorized,
		})
		return
	}

	if errors.Is(err, services.ErrInvalidToken) {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{
			Error:      "invalid_token",
			Message:    "Invalid or expired Google credential",
			StatusCode: http.StatusUnauthorized,
		})
		return
	}

	if errors.Is(err, services.ErrGoogleAuthNotConfigured) {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:      "google_auth_unavailable",
			Message:    "Google Sign-In is not configured on the server",
			StatusCode: http.StatusServiceUnavailable,
		})
		return
	}

	c.JSON(http.StatusInternalServerError, models.ErrorResponse{
		Error:      "internal_server_error",
		Message:    "Authentication request could not be completed",
		StatusCode: http.StatusInternalServerError,
	})
}

func (h *AuthHandler) setSessionCookies(c *gin.Context, jwtToken string) error {
	csrfToken, err := generateCSRFToken()
	if err != nil {
		return err
	}

	maxAge := int(h.authCfg.AccessTokenTTL.Seconds())
	h.writeCookie(c, h.authCfg.CookieName, h.authCfg.CookieDomain, jwtToken, maxAge, true)
	h.writeCookie(c, h.authCfg.CSRFCookieName, h.csrfCookieDomain(), csrfToken, h.csrfCookieMaxAge(), false)
	c.Header(middleware.CSRFHeaderName, csrfToken)
	return nil
}

func (h *AuthHandler) csrfCookieMaxAge() int {
	ttl := h.authCfg.AccessTokenTTL
	if ttl < minCSRFCookieTTL {
		ttl = minCSRFCookieTTL
	}
	return int(ttl.Seconds())
}

func (h *AuthHandler) csrfCookieDomain() string {
	if h.authCfg.CSRFCookieDomain != "" {
		return h.authCfg.CSRFCookieDomain
	}
	return h.authCfg.CookieDomain
}

func (h *AuthHandler) writeCookie(c *gin.Context, name, domain, value string, maxAge int, httpOnly bool) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Domain:   domain,
		MaxAge:   maxAge,
		Secure:   h.authCfg.CookieSecure,
		HttpOnly: httpOnly,
		SameSite: h.authCfg.CookieSameSite,
	})
}

func (h *AuthHandler) clearCookie(c *gin.Context, name, domain string, httpOnly bool) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		Domain:   domain,
		MaxAge:   -1,
		Secure:   h.authCfg.CookieSecure,
		HttpOnly: httpOnly,
		SameSite: h.authCfg.CookieSameSite,
	})
}

func generateCSRFToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func isValidCSRFTokenFormat(token string) bool {
	if len(token) != 64 {
		return false
	}
	_, err := hex.DecodeString(token)
	return err == nil
}
