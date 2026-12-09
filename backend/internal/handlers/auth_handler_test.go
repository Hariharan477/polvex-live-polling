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

func TestAuthCSRFLifecycleAndBootstrap(t *testing.T) {
	gin.SetMode(gin.TestMode)

	repo := newStubUserRepo()
	revStore := &stubRevocationStore{revoked: make(map[string]bool)}
	authCfg := testAuthSettings()
	verifier := stubGoogleVerifier{
		verifyFn: func(_ context.Context, rawIDToken, _ string) (*services.GoogleClaims, error) {
			if rawIDToken == "valid-google-token" {
				return &services.GoogleClaims{
					Sub:           "google-sub-csrf-1",
					Email:         "google.csrf@example.com",
					EmailVerified: true,
					Name:          "Google CSRF",
				}, nil
			}
			return nil, services.ErrInvalidToken
		},
	}
	authSvc := services.NewAuthServiceWithDependencies(repo, authCfg, verifier, revStore)
	handler := NewAuthHandler(authSvc, authCfg)

	engine := gin.New()
	engine.Use(middleware.CSRFProtection(
		[]string{"http://localhost:5173"},
		[]string{authCfg.CookieName, "polvex_voter_id"},
		authCfg.CSRFCookieName,
	))
	engine.GET("/api/v1/auth/csrf", handler.CSRFToken)
	engine.POST("/api/v1/auth/register", handler.Register)
	engine.POST("/api/v1/auth/login", handler.Login)
	engine.POST("/api/v1/auth/google", handler.GoogleLogin)
	engine.POST("/api/v1/auth/logout", handler.Logout)
	engine.GET("/api/v1/auth/me", middleware.RequireAuth(authSvc, authCfg.CookieName), handler.Me)

	// 1-2. Fresh browser (no cookies): /auth/me fails 401, /auth/csrf bootstraps CSRF cookie + header + body
	meUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meUnauthRec := httptest.NewRecorder()
	engine.ServeHTTP(meUnauthRec, meUnauth)
	if meUnauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on initial /me, got %d", meUnauthRec.Code)
	}

	csrfReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/csrf", nil)
	csrfReq.Header.Set("Origin", "http://localhost:5173")
	csrfRec := httptest.NewRecorder()
	engine.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /auth/csrf, got %d", csrfRec.Code)
	}

	var csrfBody struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.Unmarshal(csrfRec.Body.Bytes(), &csrfBody); err != nil {
		t.Fatalf("failed to decode csrf body: %v", err)
	}
	if len(csrfBody.CSRFToken) != 64 || csrfRec.Header().Get(middleware.CSRFHeaderName) != csrfBody.CSRFToken {
		t.Fatalf("expected matching 64-char hex CSRF token in header and body, got %+v", csrfBody)
	}

	var csrfCookie *http.Cookie
	for _, ck := range csrfRec.Result().Cookies() {
		if ck.Name == authCfg.CSRFCookieName {
			csrfCookie = ck
		}
	}
	if csrfCookie == nil || csrfCookie.Value != csrfBody.CSRFToken || csrfCookie.HttpOnly {
		t.Fatalf("expected non-HttpOnly matching CSRF cookie, got %+v", csrfCookie)
	}

	// 8, 9, 10. Missing, invalid, and mismatched CSRF tokens rejected with 403
	regBody := []byte(`{"fullName":"CSRF Tester","email":"csrf@example.com","password":"Password123"}`)
	for _, tc := range []struct {
		name   string
		header string
	}{
		{"missing", ""},
		{"invalid", "not-valid-csrf"},
		{"mismatched", strings.Repeat("a", 64)},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(regBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:5173")
		req.AddCookie(csrfCookie)
		if tc.header != "" {
			req.Header.Set(middleware.CSRFHeaderName, tc.header)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s CSRF token case expected 403, got %d (%s)", tc.name, rec.Code, rec.Body.String())
		}
	}

	// 4 & 11. Valid CSRF token succeeds on email signup and rotates session cookies
	validRegReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(regBody))
	validRegReq.Header.Set("Content-Type", "application/json")
	validRegReq.Header.Set("Origin", "http://localhost:5173")
	validRegReq.Header.Set(middleware.CSRFHeaderName, csrfCookie.Value)
	validRegReq.AddCookie(csrfCookie)
	validRegRec := httptest.NewRecorder()
	engine.ServeHTTP(validRegRec, validRegReq)
	if validRegRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created on valid CSRF signup, got %d (%s)", validRegRec.Code, validRegRec.Body.String())
	}

	var sessionAuth, sessionCSRF *http.Cookie
	for _, ck := range validRegRec.Result().Cookies() {
		if ck.Name == authCfg.CookieName {
			sessionAuth = ck
		}
		if ck.Name == authCfg.CSRFCookieName {
			sessionCSRF = ck
		}
	}
	if sessionAuth == nil || sessionCSRF == nil {
		t.Fatal("expected rotated auth and CSRF cookies after registration")
	}

	// 7. Logout while an anonymous polvex_voter_id cookie is ALSO present must keep/rotate CSRF cookie cleanly
	voterCookie := &http.Cookie{Name: "polvex_voter_id", Value: strings.Repeat("b", 64), HttpOnly: true}
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logoutReq.Header.Set("Origin", "http://localhost:5173")
	logoutReq.Header.Set(middleware.CSRFHeaderName, sessionCSRF.Value)
	logoutReq.AddCookie(sessionAuth)
	logoutReq.AddCookie(sessionCSRF)
	logoutReq.AddCookie(voterCookie)
	logoutRec := httptest.NewRecorder()
	engine.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on logout, got %d", logoutRec.Code)
	}

	var postLogoutCSRF *http.Cookie
	for _, ck := range logoutRec.Result().Cookies() {
		if ck.Name == authCfg.CSRFCookieName {
			postLogoutCSRF = ck
		}
	}
	if postLogoutCSRF == nil || postLogoutCSRF.MaxAge < 0 || postLogoutCSRF.Value == "" {
		t.Fatalf("expected rotated valid CSRF cookie when polvex_voter_id remains after logout, got %+v", postLogoutCSRF)
	}

	// 3 & 6. Next email login (with polvex_voter_id + rotated CSRF) checks invalid credentials cleanly (401) and valid login succeeds (200)
	badLoginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader([]byte(`{"email":"csrf@example.com","password":"WrongPassword1"}`)))
	badLoginReq.Header.Set("Content-Type", "application/json")
	badLoginReq.Header.Set("Origin", "http://localhost:5173")
	badLoginReq.Header.Set(middleware.CSRFHeaderName, postLogoutCSRF.Value)
	badLoginReq.AddCookie(postLogoutCSRF)
	badLoginReq.AddCookie(voterCookie)
	badLoginRec := httptest.NewRecorder()
	engine.ServeHTTP(badLoginRec, badLoginReq)
	if badLoginRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong password (not CSRF 403), got %d (%s)", badLoginRec.Code, badLoginRec.Body.String())
	}

	goodLoginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader([]byte(`{"email":"csrf@example.com","password":"Password123"}`)))
	goodLoginReq.Header.Set("Content-Type", "application/json")
	goodLoginReq.Header.Set("Origin", "http://localhost:5173")
	goodLoginReq.Header.Set(middleware.CSRFHeaderName, postLogoutCSRF.Value)
	goodLoginReq.AddCookie(postLogoutCSRF)
	goodLoginReq.AddCookie(voterCookie)
	goodLoginRec := httptest.NewRecorder()
	engine.ServeHTTP(goodLoginRec, goodLoginReq)
	if goodLoginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on login with voter+CSRF cookies, got %d (%s)", goodLoginRec.Code, goodLoginRec.Body.String())
	}

	// 5 & 12. Expired session on /me returns 401 -> fresh /auth/csrf -> Google login succeeds with 200
	expiredCfg := authCfg
	expiredCfg.AccessTokenTTL = -time.Minute
	expiredAuthSvc := services.NewAuthServiceWithDependencies(repo, expiredCfg, verifier, revStore)
	_, expiredTok, _ := expiredAuthSvc.Login(context.Background(), models.LoginRequest{Email: "csrf@example.com", Password: "Password123"})

	expiredMeReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	expiredMeReq.AddCookie(&http.Cookie{Name: authCfg.CookieName, Value: expiredTok})
	expiredMeRec := httptest.NewRecorder()
	engine.ServeHTTP(expiredMeRec, expiredMeReq)
	if expiredMeRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on expired session /me, got %d", expiredMeRec.Code)
	}

	csrfReq2 := httptest.NewRequest(http.MethodGet, "/api/v1/auth/csrf", nil)
	csrfReq2.Header.Set("Origin", "http://localhost:5173")
	csrfRec2 := httptest.NewRecorder()
	engine.ServeHTTP(csrfRec2, csrfReq2)
	var googleCSRF *http.Cookie
	for _, ck := range csrfRec2.Result().Cookies() {
		if ck.Name == authCfg.CSRFCookieName {
			googleCSRF = ck
		}
	}

	googleReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/google", bytes.NewReader([]byte(`{"idToken":"valid-google-token"}`)))
	googleReq.Header.Set("Content-Type", "application/json")
	googleReq.Header.Set("Origin", "http://localhost:5173")
	googleReq.Header.Set(middleware.CSRFHeaderName, googleCSRF.Value)
	googleReq.AddCookie(googleCSRF)
	googleReq.AddCookie(voterCookie)
	googleRec := httptest.NewRecorder()
	engine.ServeHTTP(googleRec, googleReq)
	if googleRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on Google login with bootstrapped CSRF, got %d (%s)", googleRec.Code, googleRec.Body.String())
	}
}
