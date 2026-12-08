package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/repository"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/redis"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	// ErrValidation indicates invalid client input.
	ErrValidation = errors.New("validation error")
	// ErrEmailAlreadyExists indicates duplicate email registration.
	ErrEmailAlreadyExists = errors.New("an account with this email already exists")
	// ErrAccountConflict indicates an existing account uses a different authentication provider.
	ErrAccountConflict = errors.New("an account with this email already exists; please sign in with your email and password")
	// ErrInvalidCredentials indicates failed login with a generic message.
	ErrInvalidCredentials = errors.New("invalid email or password")
	// ErrInvalidToken indicates a missing, malformed, revoked, or expired JWT.
	ErrInvalidToken = errors.New("invalid or expired authentication token")
	// ErrUserNotFound indicates the authenticated user record no longer exists.
	ErrUserNotFound = errors.New("user not found")
	// ErrGoogleAuthNotConfigured indicates GOOGLE_CLIENT_ID is not configured on the backend.
	ErrGoogleAuthNotConfigured = errors.New("google sign-in is not configured")
)

// ValidationError wraps a user-facing validation message.
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func (e *ValidationError) Unwrap() error {
	return ErrValidation
}

// TokenClaims defines the signed JWT payload for authenticated sessions.
type TokenClaims struct {
	Email string `json:"email"`
	jwt.RegisteredClaims
}

// AuthService manages user registration, login, Google Sign-In, session revocation, and JWT verification.
type AuthService interface {
	Register(ctx context.Context, req models.RegisterRequest) (*models.User, string, error)
	Login(ctx context.Context, req models.LoginRequest) (*models.User, string, error)
	LoginWithGoogle(ctx context.Context, idToken string) (*models.User, string, error)
	Logout(ctx context.Context, tokenString string) error
	GetUserByID(ctx context.Context, userID string) (*models.User, error)
	VerifyAccessToken(tokenString string) (*TokenClaims, error)
	VerifySession(ctx context.Context, tokenString string) (*TokenClaims, error)
}

type authService struct {
	repo            repository.UserRepository
	cfg             config.AuthSettings
	googleVerifier  GoogleTokenVerifier
	revocationStore redis.SessionRevocationStore
	now             func() time.Time
}

// NewAuthService constructs an AuthService backed by UserRepository and AuthSettings.
func NewAuthService(repo repository.UserRepository, cfg config.AuthSettings) AuthService {
	return &authService{
		repo: repo,
		cfg:  cfg,
		now:  func() time.Time { return time.Now().UTC() },
	}
}

// NewAuthServiceWithGoogle constructs an AuthService with Google ID token verification support.
func NewAuthServiceWithGoogle(
	repo repository.UserRepository,
	cfg config.AuthSettings,
	googleVerifier GoogleTokenVerifier,
) AuthService {
	return &authService{
		repo:           repo,
		cfg:            cfg,
		googleVerifier: googleVerifier,
		now:            func() time.Time { return time.Now().UTC() },
	}
}

// NewAuthServiceWithDependencies constructs an AuthService with Google verification and Redis session revocation.
func NewAuthServiceWithDependencies(
	repo repository.UserRepository,
	cfg config.AuthSettings,
	googleVerifier GoogleTokenVerifier,
	revocationStore redis.SessionRevocationStore,
) AuthService {
	return &authService{
		repo:            repo,
		cfg:             cfg,
		googleVerifier:  googleVerifier,
		revocationStore: revocationStore,
		now:             func() time.Time { return time.Now().UTC() },
	}
}

func (s *authService) Register(ctx context.Context, req models.RegisterRequest) (*models.User, string, error) {
	fullName := strings.TrimSpace(req.FullName)
	if len(fullName) < 2 || len(fullName) > 80 {
		return nil, "", &ValidationError{Message: "Full name must be between 2 and 80 characters"}
	}

	email := models.NormalizeEmail(req.Email)
	if !isValidEmail(email) {
		return nil, "", &ValidationError{Message: "Please provide a valid email address"}
	}

	if err := validatePassword(req.Password); err != nil {
		return nil, "", err
	}

	hashBytes, err := bcrypt.GenerateFromPassword([]byte(req.Password), s.cfg.BcryptCost)
	if err != nil {
		return nil, "", fmt.Errorf("failed to hash password: %w", err)
	}

	user := &models.User{
		FullName:     fullName,
		Email:        email,
		PasswordHash: string(hashBytes),
		AuthProvider: models.AuthProviderLocal,
	}

	if err := s.repo.Create(ctx, user); err != nil {
		if errors.Is(err, repository.ErrDuplicateEmail) {
			return nil, "", ErrEmailAlreadyExists
		}
		return nil, "", fmt.Errorf("failed to create user: %w", err)
	}

	token, err := s.issueAccessToken(user)
	if err != nil {
		return nil, "", fmt.Errorf("failed to issue access token: %w", err)
	}

	return user, token, nil
}

func (s *authService) Login(ctx context.Context, req models.LoginRequest) (*models.User, string, error) {
	email := models.NormalizeEmail(req.Email)
	if !isValidEmail(email) || strings.TrimSpace(req.Password) == "" {
		return nil, "", &ValidationError{Message: "Email and password are required"}
	}

	user, err := s.repo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, "", ErrInvalidCredentials
		}
		return nil, "", fmt.Errorf("failed to query user: %w", err)
	}

	if user.PasswordHash == "" {
		return nil, "", ErrInvalidCredentials
	}

	if cmpErr := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); cmpErr != nil {
		return nil, "", ErrInvalidCredentials
	}

	token, err := s.issueAccessToken(user)
	if err != nil {
		return nil, "", fmt.Errorf("failed to issue access token: %w", err)
	}

	return user, token, nil
}

func (s *authService) LoginWithGoogle(ctx context.Context, idToken string) (*models.User, string, error) {
	if strings.TrimSpace(s.cfg.GoogleClientID) == "" || s.googleVerifier == nil {
		return nil, "", ErrGoogleAuthNotConfigured
	}

	if strings.TrimSpace(idToken) == "" {
		return nil, "", &ValidationError{Message: "Google ID token is required"}
	}

	claims, err := s.googleVerifier.Verify(ctx, idToken, s.cfg.GoogleClientID)
	if err != nil {
		if errors.Is(err, ErrGoogleEmailNotVerified) {
			return nil, "", ErrGoogleEmailNotVerified
		}
		return nil, "", ErrInvalidToken
	}

	email := models.NormalizeEmail(claims.Email)
	if !isValidEmail(email) {
		return nil, "", ErrInvalidToken
	}

	// Look up primarily by Google's immutable `sub` identifier.
	user, err := s.repo.FindByGoogleSub(ctx, claims.Sub)
	if err == nil {
		token, tokenErr := s.issueAccessToken(user)
		if tokenErr != nil {
			return nil, "", fmt.Errorf("failed to issue access token: %w", tokenErr)
		}
		return user, token, nil
	}
	if !errors.Is(err, repository.ErrUserNotFound) {
		return nil, "", fmt.Errorf("failed to query user by google sub: %w", err)
	}

	// Do not silently link accounts by email alone.
	existingByEmail, emailErr := s.repo.FindByEmail(ctx, email)
	if emailErr == nil && existingByEmail != nil {
		return nil, "", ErrAccountConflict
	}
	if emailErr != nil && !errors.Is(emailErr, repository.ErrUserNotFound) {
		return nil, "", fmt.Errorf("failed to query user by email: %w", emailErr)
	}

	fullName := strings.TrimSpace(claims.Name)
	if len(fullName) < 2 {
		localPart, _, _ := strings.Cut(email, "@")
		fullName = localPart
		if len(fullName) < 2 {
			fullName = "POLVEX User"
		}
	}
	if len(fullName) > 80 {
		fullName = fullName[:80]
	}

	newUser := &models.User{
		FullName:     fullName,
		Email:        email,
		AuthProvider: models.AuthProviderGoogle,
		GoogleSub:    claims.Sub,
	}

	if createErr := s.repo.Create(ctx, newUser); createErr != nil {
		if errors.Is(createErr, repository.ErrDuplicateGoogleSub) {
			retryUser, retryErr := s.repo.FindByGoogleSub(ctx, claims.Sub)
			if retryErr == nil {
				token, tokenErr := s.issueAccessToken(retryUser)
				if tokenErr != nil {
					return nil, "", fmt.Errorf("failed to issue access token: %w", tokenErr)
				}
				return retryUser, token, nil
			}
		}
		if errors.Is(createErr, repository.ErrDuplicateEmail) {
			return nil, "", ErrAccountConflict
		}
		return nil, "", fmt.Errorf("failed to create google user: %w", createErr)
	}

	token, err := s.issueAccessToken(newUser)
	if err != nil {
		return nil, "", fmt.Errorf("failed to issue access token: %w", err)
	}

	return newUser, token, nil
}

func (s *authService) Logout(ctx context.Context, tokenString string) error {
	if s.revocationStore == nil || strings.TrimSpace(tokenString) == "" {
		return nil
	}

	claims, err := s.VerifyAccessToken(tokenString)
	if err != nil {
		return nil
	}

	if claims.ID == "" || claims.ExpiresAt == nil {
		return nil
	}

	remainingTTL := claims.ExpiresAt.Time.Sub(s.now())
	if remainingTTL <= 0 {
		return nil
	}

	return s.revocationStore.Revoke(ctx, claims.ID, remainingTTL)
}

func (s *authService) GetUserByID(ctx context.Context, userID string) (*models.User, error) {
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("failed to query user by id: %w", err)
	}
	return user, nil
}

func (s *authService) VerifyAccessToken(tokenString string) (*TokenClaims, error) {
	trimmed := strings.TrimSpace(tokenString)
	if trimmed == "" {
		return nil, ErrInvalidToken
	}

	claims := &TokenClaims{}
	parsed, err := jwt.ParseWithClaims(
		trimmed,
		claims,
		func(_ *jwt.Token) (any, error) {
			return []byte(s.cfg.JWTSecret), nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(s.cfg.JWTIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(s.now),
	)
	if err != nil || !parsed.Valid || strings.TrimSpace(claims.Subject) == "" {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

func (s *authService) VerifySession(ctx context.Context, tokenString string) (*TokenClaims, error) {
	claims, err := s.VerifyAccessToken(tokenString)
	if err != nil {
		return nil, err
	}

	if s.revocationStore != nil {
		revoked, revErr := s.revocationStore.IsRevoked(ctx, claims.ID)
		if revErr != nil || revoked {
			return nil, ErrInvalidToken
		}
	}

	return claims, nil
}

func (s *authService) issueAccessToken(user *models.User) (string, error) {
	now := s.now()
	jti, err := generateTokenID()
	if err != nil {
		return "", err
	}

	claims := TokenClaims{
		Email: user.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        jti,
			Subject:   user.ID.Hex(),
			Issuer:    s.cfg.JWTIssuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.cfg.AccessTokenTTL)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.cfg.JWTSecret))
}

func generateTokenID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func isValidEmail(email string) bool {
	if email == "" || len(email) > 254 || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return false
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || !strings.Contains(parts[1], ".") {
		return false
	}
	return !strings.HasPrefix(parts[1], ".") && !strings.HasSuffix(parts[1], ".")
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return &ValidationError{Message: "Password must be at least 8 characters long"}
	}
	if len([]byte(password)) > 72 {
		return &ValidationError{Message: "Password must not exceed 72 bytes"}
	}

	var hasLetter, hasDigit bool
	for _, r := range password {
		if unicode.IsLetter(r) {
			hasLetter = true
		} else if unicode.IsDigit(r) {
			hasDigit = true
		}
	}

	if !hasLetter || !hasDigit {
		return &ValidationError{Message: "Password must contain at least one letter and one number"}
	}
	return nil
}
