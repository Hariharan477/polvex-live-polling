package router

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/handlers"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/repository"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

type stubDependency struct {
	err error
}

func (s stubDependency) Ping(_ context.Context) error {
	return s.err
}

type stubRepo struct {
	users map[string]*models.User
}

func (s *stubRepo) EnsureIndexes(_ context.Context) error { return nil }
func (s *stubRepo) Create(_ context.Context, user *models.User) error {
	norm := models.NormalizeEmail(user.Email)
	for _, existing := range s.users {
		if existing.Email == norm {
			return repository.ErrDuplicateEmail
		}
	}
	if user.ID.IsZero() {
		user.ID = bson.NewObjectID()
	}
	now := time.Now().UTC()
	user.Email = norm
	user.CreatedAt = now
	user.UpdatedAt = now
	copyUser := *user
	s.users[user.ID.Hex()] = &copyUser
	return nil
}
func (s *stubRepo) FindByEmail(_ context.Context, email string) (*models.User, error) {
	norm := models.NormalizeEmail(email)
	for _, u := range s.users {
		if u.Email == norm {
			copyUser := *u
			return &copyUser, nil
		}
	}
	return nil, repository.ErrUserNotFound
}
func (s *stubRepo) FindByGoogleSub(_ context.Context, googleSub string) (*models.User, error) {
	for _, u := range s.users {
		if u.GoogleSub != "" && u.GoogleSub == googleSub {
			copyUser := *u
			return &copyUser, nil
		}
	}
	return nil, repository.ErrUserNotFound
}
func (s *stubRepo) FindByID(_ context.Context, id string) (*models.User, error) {
	u, ok := s.users[id]
	if !ok {
		return nil, repository.ErrUserNotFound
	}
	copyUser := *u
	return &copyUser, nil
}

func setupTestRouter(mongoErr, redisErr error) http.Handler {
	cfg := &config.Config{
		AppEnv:             "test",
		Port:               "8080",
		CORSAllowedOrigins: []string{"http://localhost:5173"},
		Version:            "0.1.0",
		ReadinessTimeout:   2 * time.Second,
		Auth: config.AuthSettings{
			JWTSecret:      "0123456789abcdef0123456789abcdef",
			JWTIssuer:      "polvex-api-test",
			AccessTokenTTL: time.Hour,
			CookieName:     "polvex_access_token",
			CSRFCookieName: "polvex_csrf_token",
			CookieSameSite: http.SameSiteLaxMode,
			BcryptCost:     bcrypt.MinCost,
		},
		Vote: config.VoteSettings{
			VoterCookieName: "polvex_voter_id",
			VoterCookieTTL:  365 * 24 * time.Hour,
			VoterHashSecret: "test-voter-secret",
			RateLimitPerMin: 30,
		},
	}
	healthSvc := services.NewHealthServiceWithDependencies(
		cfg.AppEnv,
		cfg.Version,
		cfg.ReadinessTimeout,
		stubDependency{err: mongoErr},
		stubDependency{err: redisErr},
	)
	healthHandler := handlers.NewHealthHandler(healthSvc)

	repo := &stubRepo{users: make(map[string]*models.User)}
	authSvc := services.NewAuthService(repo, cfg.Auth)
	authHandler := handlers.NewAuthHandler(authSvc, cfg.Auth)

	return NewRouter(cfg, healthHandler, authHandler, authSvc, nil, nil, nil, nil)
}

func TestRouterHealthEndpointAndCORS(t *testing.T) {
	r := setupTestRouter(nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("expected CORS header 'http://localhost:5173', got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("expected CORS credentials header 'true', got %q", got)
	}
	if got := rec.Header().Get("Access-Control-Expose-Headers"); got != "X-CSRF-Token" {
		t.Errorf("expected CORS expose headers 'X-CSRF-Token', got %q", got)
	}
}

func TestRouterReadyEndpoint(t *testing.T) {
	t.Run("returns 200 when dependencies are healthy", func(t *testing.T) {
		r := setupTestRouter(nil, nil)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rec.Code)
		}
	})

	t.Run("returns 503 when a dependency fails", func(t *testing.T) {
		r := setupTestRouter(nil, errors.New("redis down"))

		req := httptest.NewRequest(http.MethodGet, "/api/v1/ready", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected status 503, got %d", rec.Code)
		}
	})
}

func TestRouterAuthProtectionAndOriginCheck(t *testing.T) {
	r := setupTestRouter(nil, nil)

	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	unauthRec := httptest.NewRecorder()
	r.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on protected /auth/me, got %d", unauthRec.Code)
	}

	crossOriginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader([]byte(`{}`)))
	crossOriginReq.Header.Set("Origin", "https://evil.example")
	crossOriginRec := httptest.NewRecorder()
	r.ServeHTTP(crossOriginRec, crossOriginReq)
	if crossOriginRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for disallowed Origin, got %d", crossOriginRec.Code)
	}
}

func TestRouterNotFoundReturnsStructuredJSON(t *testing.T) {
	r := setupTestRouter(nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/nonexistent", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", rec.Code)
	}

	var errResp models.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("failed to decode JSON error response: %v", err)
	}

	if errResp.Error != "not_found" || errResp.StatusCode != http.StatusNotFound {
		t.Errorf("unexpected error payload: %+v", errResp)
	}
}
