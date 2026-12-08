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
	"net/url"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/api/option"
)

type googleJWK struct {
	Kty string `json:"kty"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

type googleJWKSResponse struct {
	Keys []googleJWK `json:"keys"`
}

type googleIDTokenClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Audience      string `json:"aud"`
	jwt.RegisteredClaims
}

type certsRewriteTransport struct {
	targetBaseURL string
	inner         http.RoundTripper
}

func (t *certsRewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	parsedTarget, err := url.Parse(t.targetBaseURL)
	if err != nil {
		return nil, err
	}
	cloned := req.Clone(req.Context())
	cloned.URL.Scheme = parsedTarget.Scheme
	cloned.URL.Host = parsedTarget.Host
	return t.inner.RoundTrip(cloned)
}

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
		Audience:      audience,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   sub,
			Issuer:    issuer,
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

func TestOfficialGoogleTokenVerifier(t *testing.T) {
	priv, jwk := generateTestRSAKeyPair(t)
	otherPriv, _ := generateTestRSAKeyPair(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_ = json.NewEncoder(w).Encode(googleJWKSResponse{Keys: []googleJWK{jwk}})
	}))
	defer srv.Close()

	transport := srv.Client().Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	httpClient := &http.Client{
		Transport: &certsRewriteTransport{
			targetBaseURL: srv.URL,
			inner:         transport,
		},
	}

	verifier, err := NewOfficialGoogleTokenVerifier(
		context.Background(),
		option.WithHTTPClient(httpClient),
	)
	if err != nil {
		t.Fatalf("failed to create OfficialGoogleTokenVerifier: %v", err)
	}

	const clientID = "419421910557-7t5s8pkfhavs0ma9dl1u000e2m5hro0m.apps.googleusercontent.com"
	now := time.Now().UTC()

	t.Run("valid Google ID token succeeds", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, priv, "test-key-1", "https://accounts.google.com", clientID,
			"Ada@Example.COM", true, "google-sub-123", now.Add(30*time.Minute),
		)
		claims, verifyErr := verifier.Verify(context.Background(), tok, clientID)
		if verifyErr != nil {
			t.Fatalf("expected valid token, got %v", verifyErr)
		}
		if claims.Sub != "google-sub-123" || claims.Email != "ada@example.com" || !claims.EmailVerified {
			t.Errorf("unexpected claims: %+v", claims)
		}
	})

	t.Run("expired token rejected", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, priv, "test-key-1", "https://accounts.google.com", clientID,
			"ada@example.com", true, "google-sub-123", now.Add(-5*time.Minute),
		)
		if _, verifyErr := verifier.Verify(context.Background(), tok, clientID); !errors.Is(verifyErr, ErrInvalidToken) {
			t.Fatalf("expected ErrInvalidToken for expired token, got %v", verifyErr)
		}
	})

	t.Run("wrong audience rejected", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, priv, "test-key-1", "https://accounts.google.com", "wrong-client-id",
			"ada@example.com", true, "google-sub-123", now.Add(30*time.Minute),
		)
		if _, verifyErr := verifier.Verify(context.Background(), tok, clientID); !errors.Is(verifyErr, ErrInvalidToken) {
			t.Fatalf("expected ErrInvalidToken for wrong audience, got %v", verifyErr)
		}
	})

	t.Run("wrong issuer rejected", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, priv, "test-key-1", "https://evil.example.com", clientID,
			"ada@example.com", true, "google-sub-123", now.Add(30*time.Minute),
		)
		if _, verifyErr := verifier.Verify(context.Background(), tok, clientID); !errors.Is(verifyErr, ErrInvalidToken) {
			t.Fatalf("expected ErrInvalidToken for wrong issuer, got %v", verifyErr)
		}
	})

	t.Run("invalid signature rejected", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, otherPriv, "test-key-1", "https://accounts.google.com", clientID,
			"ada@example.com", true, "google-sub-123", now.Add(30*time.Minute),
		)
		if _, verifyErr := verifier.Verify(context.Background(), tok, clientID); !errors.Is(verifyErr, ErrInvalidToken) {
			t.Fatalf("expected ErrInvalidToken for invalid signature, got %v", verifyErr)
		}
	})

	t.Run("unverified email rejected", func(t *testing.T) {
		tok := signGoogleTestToken(
			t, priv, "test-key-1", "https://accounts.google.com", clientID,
			"ada@example.com", false, "google-sub-123", now.Add(30*time.Minute),
		)
		if _, verifyErr := verifier.Verify(context.Background(), tok, clientID); !errors.Is(verifyErr, ErrGoogleEmailNotVerified) {
			t.Fatalf("expected ErrGoogleEmailNotVerified, got %v", verifyErr)
		}
	})
}
