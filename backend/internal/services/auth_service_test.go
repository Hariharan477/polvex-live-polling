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
	}
	if user.ID.IsZero() {
		user.ID = bson.NewObjectID()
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

func (m *memoryUserRepo) FindByID(_ context.Context, id string) (*models.User, error) {
	u, ok := m.users[id]
	if !ok {
		return nil, repository.ErrUserNotFound
	}
	copyUser := *u
	return &copyUser, nil
}

func testAuthConfig() config.AuthSettings {
	return config.AuthSettings{
		JWTSecret:      "0123456789abcdef0123456789abcdef",
		JWTIssuer:      "polvex-api-test",
		AccessTokenTTL: 15 * time.Minute,
		BcryptCost:     bcrypt.MinCost,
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
