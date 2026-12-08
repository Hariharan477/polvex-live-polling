package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/api/idtoken"
	"google.golang.org/api/option"
)

var (
	// ErrGoogleEmailNotVerified indicates that Google's email_verified claim is false.
	ErrGoogleEmailNotVerified = errors.New("google account email is not verified")
)

// GoogleClaims holds the verified identity fields extracted from a Google ID token.
type GoogleClaims struct {
	Sub           string
	Email         string
	EmailVerified bool
	Name          string
}

// GoogleTokenVerifier verifies Google Identity Services ID tokens.
type GoogleTokenVerifier interface {
	Verify(ctx context.Context, rawIDToken, expectedAudience string) (*GoogleClaims, error)
}

// OfficialGoogleTokenVerifier verifies Google ID tokens using Google's official idtoken library.
type OfficialGoogleTokenVerifier struct {
	validator *idtoken.Validator
}

// NewOfficialGoogleTokenVerifier creates a verifier backed by google.golang.org/api/idtoken.
func NewOfficialGoogleTokenVerifier(ctx context.Context, opts ...option.ClientOption) (*OfficialGoogleTokenVerifier, error) {
	validator, err := idtoken.NewValidator(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize Google ID token validator: %w", err)
	}
	return &OfficialGoogleTokenVerifier{validator: validator}, nil
}

func (v *OfficialGoogleTokenVerifier) Verify(
	ctx context.Context,
	rawIDToken string,
	expectedAudience string,
) (*GoogleClaims, error) {
	if v == nil || v.validator == nil {
		return nil, ErrInvalidToken
	}

	trimmedToken := strings.TrimSpace(rawIDToken)
	trimmedAud := strings.TrimSpace(expectedAudience)
	if trimmedToken == "" || trimmedAud == "" {
		return nil, ErrInvalidToken
	}

	payload, err := v.validator.Validate(ctx, trimmedToken, trimmedAud)
	if err != nil {
		return nil, ErrInvalidToken
	}

	if payload.Issuer != "https://accounts.google.com" && payload.Issuer != "accounts.google.com" {
		return nil, ErrInvalidToken
	}

	sub := strings.TrimSpace(payload.Subject)
	rawEmail, _ := payload.Claims["email"].(string)
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if sub == "" || email == "" {
		return nil, ErrInvalidToken
	}

	emailVerified, _ := payload.Claims["email_verified"].(bool)
	if !emailVerified {
		return nil, ErrGoogleEmailNotVerified
	}

	rawName, _ := payload.Claims["name"].(string)

	return &GoogleClaims{
		Sub:           sub,
		Email:         email,
		EmailVerified: emailVerified,
		Name:          strings.TrimSpace(rawName),
	}, nil
}
