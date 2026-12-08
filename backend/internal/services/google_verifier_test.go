package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func generateTestRSAKeyPair(t *testing.T) (*rsa.PrivateKey, googleJWK) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate RSA key: %v", err)
	}

	eBytes := big.NewInt(int64(priv.PublicKey.E)).Bytes()
	jwk := googleJWK{
		Kty: "RSA",
		Alg: "RS256",
		Use: "sig",
		Kid: "test-key-1",
		N:   base64.RawURLEncoding.EncodeToString(priv.PublicKey.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(eBytes),
	}
	return priv, jwk
}

func signGoogleTestToken(
	t *testing.T,
	priv *rsa.PrivateKey,
	kid string,
	issuer string,
	audience string,
	email string,
	emailVerified bool,
	sub string,
	expiresAt time.Time,
) string {
	t.Helper()
	claims := googleIDTokenClaims{
		Email:         email,
		EmailVerified: emailVerified,
		Name:          "Ada Lovelace",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   sub,
			Issuer:    issuer,
			Audience:  jwt.ClaimStrings{audience},
			IssuedAt:  jwt.NewNumericDate(expiresAt.Add(-30 * time.Minute)),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	signed, err := token.SignedString(priv)
	if err != nil {
		t.Fatalf("failed to sign test Google ID token: %v", err)
	}
	return signed
}

func TestJWKSGoogleTokenVerifier(t *testing.T) {
	priv, jwk := generateTestRSAKeyPair(t)
	otherPriv, _ := generateTestRSAKeyPair(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_ = json.NewEncoder(w).Encode(googleJWKSResponse{Keys: []googleJWK{jwk}})
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	verifier := &JWKSGoogleTokenVerifier{
		jwksURL:    srv.URL,
		httpClient: srv.Client(),
		now:        func() time.Time { return now },
		keys:       make(map[string]*rsa.PublicKey),
	}

	const clientID = "test-google-client-id.apps.googleusercontent.com"

	t.Run("valid Google ID token succeeds", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, priv, "test-key-1", "https://accounts.google.com", clientID,
			"Ada@Example.COM", true, "google-sub-123", now.Add(30*time.Minute),
		)
		claims, err := verifier.Verify(context.Background(), tok, clientID)
		if err != nil {
			t.Fatalf("expected valid token, got %v", err)
		}
		if claims.Sub != "google-sub-123" || claims.Email != "ada@example.com" || !claims.EmailVerified {
			t.Errorf("unexpected claims: %+v", claims)
		}
	})

	t.Run("expired token rejected", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, priv, "test-key-1", "https://accounts.google.com", clientID,
			"ada@example.com", true, "google-sub-123", now.Add(-1*time.Minute),
		)
		if _, err := verifier.Verify(context.Background(), tok, clientID); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("expected ErrInvalidToken for expired token, got %v", err)
		}
	})

	t.Run("wrong audience rejected", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, priv, "test-key-1", "https://accounts.google.com", "wrong-client-id",
			"ada@example.com", true, "google-sub-123", now.Add(30*time.Minute),
		)
		if _, err := verifier.Verify(context.Background(), tok, clientID); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("expected ErrInvalidToken for wrong audience, got %v", err)
		}
	})

	t.Run("wrong issuer rejected", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, priv, "test-key-1", "https://evil.example.com", clientID,
			"ada@example.com", true, "google-sub-123", now.Add(30*time.Minute),
		)
		if _, err := verifier.Verify(context.Background(), tok, clientID); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("expected ErrInvalidToken for wrong issuer, got %v", err)
		}
	})

	t.Run("invalid signature rejected", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, otherPriv, "test-key-1", "https://accounts.google.com", clientID,
			"ada@example.com", true, "google-sub-123", now.Add(30*time.Minute),
		)
		if _, err := verifier.Verify(context.Background(), tok, clientID); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("expected ErrInvalidToken for invalid signature, got %v", err)
		}
	})

	t.Run("unverified email rejected", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, priv, "test-key-1", "https://accounts.google.com", clientID,
			"ada@example.com", false, "google-sub-123", now.Add(30*time.Minute),
		)
		if _, err := verifier.Verify(context.Background(), tok, clientID); !errors.Is(err, ErrGoogleEmailNotVerified) {
			t.Fatalf("expected ErrGoogleEmailNotVerified, got %v", err)
		}
	})
}
