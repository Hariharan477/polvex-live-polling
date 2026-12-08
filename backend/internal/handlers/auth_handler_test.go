package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/middleware"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/repository"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

type stubUserRepo struct {
	users map[string]*models.User
}

func newStubUserRepo() *stubUserRepo {
	return &stubUserRepo{users: make(map[string]*models.User)}
}

func (s *stubUserRepo) EnsureIndexes(_ context.Context) error { return nil }

func (s *stubUserRepo) Create(_ context.Context, user *models.User) error {
	norm := models.NormalizeEmail(user.Email)
	for _, existing := range s.users {
		if existing.Email == norm {
			return repository.ErrDuplicateEmail
		}
		if user.GoogleSub != "" && existing.GoogleSub == user.GoogleSub {
			return repository.ErrDuplicateGoogleSub
		}
	}
	if user.ID.IsZero() {
		user.ID = bson.NewObjectID()
	}
	if user.AuthProvider == "" {
		user.AuthProvider = models.AuthProviderLocal
	}
	now := time.Now().UTC()
	user.Email = norm
	user.CreatedAt = now
	user.UpdatedAt = now
	copyUser := *user
	s.users[user.ID.Hex()] = &copyUser
	return nil
}

func (s *stubUserRepo) FindByEmail(_ context.Context, email string) (*models.User, error) {
	norm := models.NormalizeEmail(email)
	for _, u := range s.users {
		if u.Email == norm {
			copyUser := *u
			return &copyUser, nil
		}
	}
	return nil, repository.ErrUserNotFound
}

func (s *stubUserRepo) FindByGoogleSub(_ context.Context, googleSub string) (*models.User, error) {
	for _, u := range s.users {
		if u.GoogleSub != "" && u.GoogleSub == googleSub {
			copyUser := *u
			return &copyUser, nil
		}
	}
	return nil, repository.ErrUserNotFound
}

func (s *stubUserRepo) FindByID(_ context.Context, id string) (*models.User, error) {
	u, ok := s.users[id]
	if !ok {
		return nil, repository.ErrUserNotFound
	}
	copyUser := *u
	return &copyUser, nil
}

type stubGoogleVerifier struct {
	verifyFn func(ctx context.Context, rawIDToken, expectedAudience string) (*services.GoogleClaims, error)
}

func (s stubGoogleVerifier) Verify(ctx context.Context, rawIDToken, expectedAudience string) (*services.GoogleClaims, error) {
	return s.verifyFn(ctx, rawIDToken, expectedAudience)
}

type stubRevocationStore struct {
	revoked map[string]bool
}

func (s *stubRevocationStore) Revoke(_ context.Context, tokenID string, _ time.Duration) error {
	s.revoked[tokenID] = true
	return nil
}

func (s *stubRevocationStore) IsRevoked(_ context.Context, tokenID string) (bool, error) {
	return s.revoked[tokenID], nil
}

func testAuthSettings() config.AuthSettings {
	return config.AuthSettings{
		JWTSecret:      "0123456789abcdef0123456789abcdef",
		JWTIssuer:      "polvex-api-test",
		AccessTokenTTL: time.Hour,
		CookieName:     "polvex_access_token",
		CSRFCookieName: "polvex_csrf_token",
		CookieSecure:   false,
		CookieSameSite: http.SameSiteLaxMode,
		BcryptCost:     bcrypt.MinCost,
		GoogleClientID: "test-google-client-id.apps.googleusercontent.com",
	}
}

func TestAuthHandlersFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repo := newStubUserRepo()
	revStore := &stubRevocationStore{revoked: make(map[string]bool)}
	authCfg := testAuthSettings()
	authSvc := services.NewAuthServiceWithDependencies(repo, authCfg, nil, revStore)
	handler := NewAuthHandler(authSvc, authCfg)

	engine := gin.New()
	engine.Use(middleware.CSRFProtection([]string{"http://localhost:5173"}, []string{authCfg.CookieName}, authCfg.CSRFCookieName))
	engine.POST("/api/v1/auth/register", handler.Register)
	engine.POST("/api/v1/auth/login", handler.Login)
	engine.POST("/api/v1/auth/logout", handler.Logout)
	engine.GET("/api/v1/auth/me", middleware.RequireAuth(authSvc, authCfg.CookieName), handler.Me)

	// 1. Register user
	regPayload := []byte(`{"fullName":"Ada Lovelace","email":"Ada@Example.COM","password":"Password123"}`)
	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(regPayload))
	regReq.Header.Set("Content-Type", "application/json")
	regReq.Header.Set("Origin", "http://localhost:5173")
	regRec := httptest.NewRecorder()
	engine.ServeHTTP(regRec, regReq)

	if regRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d (%s)", regRec.Code, regRec.Body.String())
	}
	if strings.Contains(regRec.Body.String(), "passwordHash") {
		t.Fatalf("response must never contain passwordHash: %s", regRec.Body.String())
	}

	var authCookie, csrfCookie *http.Cookie
	for _, ck := range regRec.Result().Cookies() {
		if ck.Name == authCfg.CookieName {
			authCookie = ck
		}
		if ck.Name == authCfg.CSRFCookieName {
			csrfCookie = ck
		}
	}
	if authCookie == nil || !authCookie.HttpOnly || authCookie.Value == "" {
		t.Fatalf("expected HttpOnly auth cookie, got %+v", authCookie)
	}
	if csrfCookie == nil || csrfCookie.HttpOnly || csrfCookie.Value == "" {
		t.Fatalf("expected non-HttpOnly CSRF cookie, got %+v", csrfCookie)
	}

	// 2. Duplicate registration returns 409 Conflict
	dupReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(regPayload))
	dupReq.Header.Set("Content-Type", "application/json")
	dupReq.Header.Set("Origin", "http://localhost:5173")
	dupRec := httptest.NewRecorder()
	engine.ServeHTTP(dupRec, dupReq)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for duplicate email, got %d", dupRec.Code)
	}

	// 3. Invalid login returns generic 401
	badLoginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader([]byte(`{"email":"ada@example.com","password":"Wrong1234"}`)))
	badLoginReq.Header.Set("Content-Type", "application/json")
	badLoginReq.Header.Set("Origin", "http://localhost:5173")
	badLoginRec := httptest.NewRecorder()
	engine.ServeHTTP(badLoginRec, badLoginReq)
	if badLoginRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", badLoginRec.Code)
	}

	// 4. Protected /me without cookie fails with 401
	unauthMeReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	unauthMeRec := httptest.NewRecorder()
	engine.ServeHTTP(unauthMeRec, unauthMeReq)
	if unauthMeRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /me without auth, got %d", unauthMeRec.Code)
	}

	// 5. Protected /me with HttpOnly cookie returns 200 and user profile
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.AddCookie(authCookie)
	meRec := httptest.NewRecorder()
	engine.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /me, got %d (%s)", meRec.Code, meRec.Body.String())
	}
	var meBody models.AuthResponse
	if err := json.Unmarshal(meRec.Body.Bytes(), &meBody); err != nil {
		t.Fatalf("failed to decode /me body: %v", err)
	}
	if meBody.User.Email != "ada@example.com" || meBody.User.FullName != "Ada Lovelace" {
		t.Errorf("unexpected /me user: %+v", meBody.User)
	}

	// 6. Logout without CSRF header fails with 403
	badLogoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	badLogoutReq.Header.Set("Origin", "http://localhost:5173")
	badLogoutReq.AddCookie(authCookie)
	badLogoutReq.AddCookie(csrfCookie)
	badLogoutRec := httptest.NewRecorder()
	engine.ServeHTTP(badLogoutRec, badLogoutReq)
	if badLogoutRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when CSRF header is missing on logout, got %d", badLogoutRec.Code)
	}

	// 7. Logout with CSRF header clears cookies and returns 200
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logoutReq.Header.Set("Origin", "http://localhost:5173")
	logoutReq.Header.Set(middleware.CSRFHeaderName, csrfCookie.Value)
	logoutReq.AddCookie(authCookie)
	logoutReq.AddCookie(csrfCookie)
	logoutRec := httptest.NewRecorder()
	engine.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d (%s)", logoutRec.Code, logoutRec.Body.String())
	}
	for _, ck := range logoutRec.Result().Cookies() {
		if ck.Name == authCfg.CookieName && ck.MaxAge >= 0 {
			t.Errorf("expected auth cookie to be cleared (MaxAge < 0), got %+v", ck)
		}
	}

	// 8. Replaying previously valid auth cookie after logout must fail with 401
	replayReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	replayReq.AddCookie(authCookie)
	replayRec := httptest.NewRecorder()
	engine.ServeHTTP(replayRec, replayReq)
	if replayRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when replaying invalidated token after logout, got %d", replayRec.Code)
	}
}

func TestGoogleAuthHandlerFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repo := newStubUserRepo()
	authCfg := testAuthSettings()
	verifier := stubGoogleVerifier{
		verifyFn: func(_ context.Context, rawIDToken, _ string) (*services.GoogleClaims, error) {
			switch rawIDToken {
			case "valid-new-user":
				return &services.GoogleClaims{
					Sub:           "sub-12345",
					Email:         "google.user@example.com",
					EmailVerified: true,
					Name:          "Google User",
				}, nil
			case "conflict-local-email":
				return &services.GoogleClaims{
					Sub:           "sub-conflict",
					Email:         "existing.local@example.com",
					EmailVerified: true,
					Name:          "Existing Local",
				}, nil
			case "unverified-email":
				return nil, services.ErrGoogleEmailNotVerified
			default:
				return nil, services.ErrInvalidToken
			}
		},
	}

	authSvc := services.NewAuthServiceWithGoogle(repo, authCfg, verifier)
	handler := NewAuthHandler(authSvc, authCfg)

	engine := gin.New()
	engine.Use(middleware.CSRFProtection([]string{"http://localhost:5173"}, []string{authCfg.CookieName}, authCfg.CSRFCookieName))
	engine.POST("/api/v1/auth/register", handler.Register)
	engine.POST("/api/v1/auth/google", handler.GoogleLogin)
	engine.GET("/api/v1/auth/me", middleware.RequireAuth(authSvc, authCfg.CookieName), handler.Me)

	// 1. New Google user registration sets HttpOnly JWT cookie and CSRF cookie
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/google", bytes.NewReader([]byte(`{"idToken":"valid-new-user"}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d (%s)", rec.Code, rec.Body.String())
	}

	var resp models.AuthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if resp.User.AuthProvider != models.AuthProviderGoogle || resp.User.Email != "google.user@example.com" {
		t.Errorf("unexpected Google AuthResponse: %+v", resp.User)
	}

	var authCookie *http.Cookie
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == authCfg.CookieName {
			authCookie = ck
		}
	}
	if authCookie == nil || !authCookie.HttpOnly || authCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected secure HttpOnly Lax cookie, got %+v", authCookie)
	}

	// Session cookie works on /api/v1/auth/me
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.AddCookie(authCookie)
	meRec := httptest.NewRecorder()
	engine.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /me with Google session cookie, got %d", meRec.Code)
	}

	// 2. Invalid ID token returns 401
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/google", bytes.NewReader([]byte(`{"idToken":"tampered-token"}`)))
	badReq.Header.Set("Content-Type", "application/json")
	badReq.Header.Set("Origin", "http://localhost:5173")
	badRec := httptest.NewRecorder()
	engine.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for invalid token, got %d", badRec.Code)
	}

	// 3. Unverified Google email returns 401
	unvReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/google", bytes.NewReader([]byte(`{"idToken":"unverified-email"}`)))
	unvReq.Header.Set("Content-Type", "application/json")
	unvReq.Header.Set("Origin", "http://localhost:5173")
	unvRec := httptest.NewRecorder()
	engine.ServeHTTP(unvRec, unvReq)
	if unvRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unverified email, got %d", unvRec.Code)
	}

	// 4. Existing local account conflict returns 409 (no silent linking)
	localReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader([]byte(`{"fullName":"Existing Local","email":"existing.local@example.com","password":"Password123"}`)))
	localReq.Header.Set("Content-Type", "application/json")
	localReq.Header.Set("Origin", "http://localhost:5173")
	localRec := httptest.NewRecorder()
	engine.ServeHTTP(localRec, localReq)
	if localRec.Code != http.StatusCreated {
		t.Fatalf("local register failed: %d", localRec.Code)
	}

	conflictReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/google", bytes.NewReader([]byte(`{"idToken":"conflict-local-email"}`)))
	conflictReq.Header.Set("Content-Type", "application/json")
	conflictReq.Header.Set("Origin", "http://localhost:5173")
	conflictRec := httptest.NewRecorder()
	engine.ServeHTTP(conflictRec, conflictReq)
	if conflictRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for existing local account, got %d (%s)", conflictRec.Code, conflictRec.Body.String())
	}
}
