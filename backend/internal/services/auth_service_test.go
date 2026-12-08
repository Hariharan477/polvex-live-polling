package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/repository"
	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

type memoryUserRepo struct {
	users map[string]*models.User
}

func newMemoryUserRepo() *memoryUserRepo {
	return &memoryUserRepo{users: make(map[string]*models.User)}
}

func (m *memoryUserRepo) EnsureIndexes(_ context.Context) error {
	return nil
}

func (m *memoryUserRepo) Create(_ context.Context, user *models.User) error {
	norm := models.NormalizeEmail(user.Email)
	for _, existing := range m.users {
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
	m.users[user.ID.Hex()] = &copyUser
	return nil
}

func (m *memoryUserRepo) FindByEmail(_ context.Context, email string) (*models.User, error) {
	norm := models.NormalizeEmail(email)
	for _, u := range m.users {
		if u.Email == norm {
			copyUser := *u
			return &copyUser, nil
		}
	}
	return nil, repository.ErrUserNotFound
}

func (m *memoryUserRepo) FindByGoogleSub(_ context.Context, googleSub string) (*models.User, error) {
	for _, u := range m.users {
		if u.GoogleSub != "" && u.GoogleSub == googleSub {
			copyUser := *u
			return &copyUser, nil
		}
	}
	return nil, repository.ErrUserNotFound
}

func (m *memoryUserRepo) FindByID(_ context.Context, id string) (*models.User, error) {
	u, ok := m.users[id]
	if !ok {
		return nil, repository.ErrUserNotFound
	}
	copyUser := *u
	return &copyUser, nil
}

type stubGoogleVerifier struct {
	claims *GoogleClaims
	err    error
}

func (s stubGoogleVerifier) Verify(_ context.Context, _, expectedAudience string) (*GoogleClaims, error) {
	if expectedAudience == "" {
		return nil, ErrInvalidToken
	}
	if s.err != nil {
		return nil, s.err
	}
	return s.claims, nil
}

type memoryRevocationStore struct {
	revoked map[string]bool
}

func newMemoryRevocationStore() *memoryRevocationStore {
	return &memoryRevocationStore{revoked: make(map[string]bool)}
}

func (m *memoryRevocationStore) Revoke(_ context.Context, tokenID string, _ time.Duration) error {
	m.revoked[tokenID] = true
	return nil
}

func (m *memoryRevocationStore) IsRevoked(_ context.Context, tokenID string) (bool, error) {
	return m.revoked[tokenID], nil
}

func testAuthConfig() config.AuthSettings {
	return config.AuthSettings{
		JWTSecret:      "0123456789abcdef0123456789abcdef",
		JWTIssuer:      "polvex-api-test",
		AccessTokenTTL: 15 * time.Minute,
		BcryptCost:     bcrypt.MinCost,
		GoogleClientID: "test-google-client-id.apps.googleusercontent.com",
	}
}

func TestAuthServiceRegisterAndDuplicateHandling(t *testing.T) {
	repo := newMemoryUserRepo()
	svc := NewAuthService(repo, testAuthConfig())

	user, token, err := svc.Register(context.Background(), models.RegisterRequest{
		FullName: "Ada Lovelace",
		Email:    "  ADA@Example.com ",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("expected registration to succeed, got %v", err)
	}
	if user.Email != "ada@example.com" {
		t.Errorf("expected normalized email, got %q", user.Email)
	}
	if user.PasswordHash == "" || user.PasswordHash == "Password123" {
		t.Fatal("expected bcrypt password hash, not plaintext")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("Password123")); err != nil {
		t.Fatalf("password hash did not verify with bcrypt: %v", err)
	}
	if token == "" {
		t.Fatal("expected non-empty JWT token")
	}

	_, _, dupErr := svc.Register(context.Background(), models.RegisterRequest{
		FullName: "Ada Again",
		Email:    "ada@example.com",
		Password: "Password123",
	})
	if !errors.Is(dupErr, ErrEmailAlreadyExists) {
		t.Fatalf("expected ErrEmailAlreadyExists, got %v", dupErr)
	}
}

func TestAuthServiceLoginSuccessAndGenericFailures(t *testing.T) {
	repo := newMemoryUserRepo()
	svc := NewAuthService(repo, testAuthConfig())

	_, _, err := svc.Register(context.Background(), models.RegisterRequest{
		FullName: "Alan Turing",
		Email:    "alan@example.com",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}

	user, token, err := svc.Login(context.Background(), models.LoginRequest{
		Email:    "ALAN@example.com",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("expected login to succeed, got %v", err)
	}
	if user.Email != "alan@example.com" || token == "" {
		t.Fatalf("unexpected login result: user=%+v tokenLen=%d", user, len(token))
	}

	_, _, badPassErr := svc.Login(context.Background(), models.LoginRequest{
		Email:    "alan@example.com",
		Password: "WrongPassword1",
	})
	_, _, unknownEmailErr := svc.Login(context.Background(), models.LoginRequest{
		Email:    "missing@example.com",
		Password: "Password123",
	})

	if !errors.Is(badPassErr, ErrInvalidCredentials) || !errors.Is(unknownEmailErr, ErrInvalidCredentials) {
		t.Fatalf("expected generic ErrInvalidCredentials for both failures, got %v and %v", badPassErr, unknownEmailErr)
	}
	if badPassErr.Error() != unknownEmailErr.Error() {
		t.Fatalf("login failure messages must be identical to prevent user enumeration")
	}
}

func TestAuthServiceJWTVerificationAndExpiry(t *testing.T) {
	repo := newMemoryUserRepo()
	currentTime := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	svc := &authService{
		repo: repo,
		cfg:  testAuthConfig(),
		now:  func() time.Time { return currentTime },
	}

	user, token, err := svc.Register(context.Background(), models.RegisterRequest{
		FullName: "Linus Torvalds",
		Email:    "linus@example.com",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}

	claims, err := svc.VerifyAccessToken(token)
	if err != nil {
		t.Fatalf("expected valid token, got %v", err)
	}
	if claims.Subject != user.ID.Hex() || claims.Email != "linus@example.com" {
		t.Errorf("unexpected claims: %+v", claims)
	}

	// Reject token signed with a different secret.
	otherSvc := NewAuthService(repo, config.AuthSettings{
		JWTSecret:      "ffffffffffffffffffffffffffffffff",
		JWTIssuer:      "polvex-api-test",
		AccessTokenTTL: 15 * time.Minute,
	})
	if _, err := otherSvc.VerifyAccessToken(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for wrong signing secret, got %v", err)
	}

	// Reject alg=none or unexpected signing method.
	noneToken := jwt.NewWithClaims(jwt.SigningMethodNone, claims)
	unsignedStr, err := noneToken.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("failed to create none token: %v", err)
	}
	if _, err := svc.VerifyAccessToken(unsignedStr); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for alg=none token, got %v", err)
	}

	// Reject expired token.
	currentTime = currentTime.Add(16 * time.Minute)
	if _, err := svc.VerifyAccessToken(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for expired token, got %v", err)
	}
}

func TestAuthServiceGoogleSignInLifecycleAndConflictProtection(t *testing.T) {
	t.Run("new Google user creation and repeat login by sub", func(t *testing.T) {
		repo := newMemoryUserRepo()
		verifier := stubGoogleVerifier{
			claims: &GoogleClaims{
				Sub:           "google-sub-001",
				Email:         "Ada.Google@Example.com",
				EmailVerified: true,
				Name:          "Ada Google",
			},
		}
		svc := NewAuthServiceWithGoogle(repo, testAuthConfig(), verifier)

		createdUser, token, err := svc.LoginWithGoogle(context.Background(), "valid-id-token")
		if err != nil {
			t.Fatalf("expected Google registration to succeed, got %v", err)
		}
		if createdUser.AuthProvider != models.AuthProviderGoogle || createdUser.GoogleSub != "google-sub-001" {
			t.Errorf("unexpected Google user: %+v", createdUser)
		}
		if createdUser.PasswordHash != "" {
			t.Fatal("Google user must not have a password hash")
		}
		if token == "" {
			t.Fatal("expected POLVEX JWT token")
		}

		// Repeat sign-in finds the same user by Google sub.
		repeatUser, _, err := svc.LoginWithGoogle(context.Background(), "valid-id-token")
		if err != nil {
			t.Fatalf("expected repeat Google sign-in to succeed, got %v", err)
		}
		if repeatUser.ID != createdUser.ID {
			t.Errorf("expected same user ID %s, got %s", createdUser.ID.Hex(), repeatUser.ID.Hex())
		}
	})

	t.Run("does not silently link existing email/password account", func(t *testing.T) {
		repo := newMemoryUserRepo()
		verifier := stubGoogleVerifier{
			claims: &GoogleClaims{
				Sub:           "google-sub-conflict",
				Email:         "grace@example.com",
				EmailVerified: true,
				Name:          "Grace Hopper",
			},
		}
		svc := NewAuthServiceWithGoogle(repo, testAuthConfig(), verifier)

		_, _, err := svc.Register(context.Background(), models.RegisterRequest{
			FullName: "Grace Hopper",
			Email:    "grace@example.com",
			Password: "Password123",
		})
		if err != nil {
			t.Fatalf("local register failed: %v", err)
		}

		_, _, googleErr := svc.LoginWithGoogle(context.Background(), "valid-id-token")
		if !errors.Is(googleErr, ErrAccountConflict) {
			t.Fatalf("expected ErrAccountConflict when email matches existing local account, got %v", googleErr)
		}
	})

	t.Run("Google-only user cannot authenticate via local password login", func(t *testing.T) {
		repo := newMemoryUserRepo()
		verifier := stubGoogleVerifier{
			claims: &GoogleClaims{
				Sub:           "google-sub-only",
				Email:         "googleonly@example.com",
				EmailVerified: true,
				Name:          "Google Only",
			},
		}
		svc := NewAuthServiceWithGoogle(repo, testAuthConfig(), verifier)

		if _, _, err := svc.LoginWithGoogle(context.Background(), "valid-id-token"); err != nil {
			t.Fatalf("Google sign-in failed: %v", err)
		}

		if _, _, loginErr := svc.Login(context.Background(), models.LoginRequest{
			Email:    "googleonly@example.com",
			Password: "AnyPassword123",
		}); !errors.Is(loginErr, ErrInvalidCredentials) {
			t.Fatalf("expected ErrInvalidCredentials for password login on Google-only account, got %v", loginErr)
		}
	})
}

func TestAuthServiceLogoutInvalidatesSession(t *testing.T) {
	repo := newMemoryUserRepo()
	revStore := newMemoryRevocationStore()
	svc := NewAuthServiceWithDependencies(repo, testAuthConfig(), nil, revStore)

	_, token, err := svc.Register(context.Background(), models.RegisterRequest{
		FullName: "Session User",
		Email:    "session@example.com",
		Password: "Password123",
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}

	if _, verifyErr := svc.VerifySession(context.Background(), token); verifyErr != nil {
		t.Fatalf("expected active session before logout, got %v", verifyErr)
	}

	if logoutErr := svc.Logout(context.Background(), token); logoutErr != nil {
		t.Fatalf("logout failed: %v", logoutErr)
	}

	if _, afterErr := svc.VerifySession(context.Background(), token); !errors.Is(afterErr, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken after logout session invalidation, got %v", afterErr)
	}
}
