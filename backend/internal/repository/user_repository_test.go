package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/database"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestUserModelDoesNotSerializeSensitiveFields(t *testing.T) {
	u := &models.User{
		ID:           bson.NewObjectID(),
		FullName:     "Ada Lovelace",
		Email:        "ada@example.com",
		PasswordHash: "$2a$12$secretbcryptvalue",
		AuthProvider: models.AuthProviderGoogle,
		GoogleSub:    "google-sub-secret-id",
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}

	raw, err := json.Marshal(u)
	if err != nil {
		t.Fatalf("marshal User failed: %v", err)
	}
	if strings.Contains(string(raw), "secretbcryptvalue") || strings.Contains(string(raw), "google-sub-secret-id") {
		t.Fatalf("User JSON must never contain sensitive fields: %s", string(raw))
	}

	resp := u.ToResponse()
	respRaw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal UserResponse failed: %v", err)
	}
	if strings.Contains(string(respRaw), "secretbcryptvalue") || strings.Contains(string(respRaw), "googleSub") {
		t.Fatalf("UserResponse JSON must never contain passwordHash or googleSub: %s", string(respRaw))
	}
	if resp.Email != "ada@example.com" || resp.AuthProvider != models.AuthProviderGoogle || resp.ID == "" {
		t.Errorf("unexpected UserResponse: %+v", resp)
	}
}

func TestMongoUserRepositoryIntegration(t *testing.T) {
	if os.Getenv("POLVEX_RUN_INTEGRATION_TESTS") != "true" {
		t.Skip("skipping live MongoDB repository test; set POLVEX_RUN_INTEGRATION_TESTS=true to run")
	}

	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		uri = "mongodb://127.0.0.1:27017"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbName := "polvex_repo_test_" + bson.NewObjectID().Hex()
	dbClient, err := database.Connect(ctx, config.MongoSettings{
		URI:            uri,
		DatabaseName:   dbName,
		ConnectTimeout: 5 * time.Second,
		PingTimeout:    3 * time.Second,
		MaxPoolSize:    10,
		MinPoolSize:    1,
	})
	if err != nil {
		t.Fatalf("failed to connect to MongoDB: %v", err)
	}
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer dropCancel()
		_ = dbClient.Database().Drop(dropCtx)
		_ = dbClient.Close(dropCtx)
	})

	repo := NewMongoUserRepository(dbClient.Database())
	if err := repo.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes failed: %v", err)
	}

	// Multiple local users without googleSub must be permitted by partial unique index.
	u := &models.User{
		FullName:     "Grace Hopper",
		Email:        "  GRACE.Hopper@Example.COM ",
		PasswordHash: "$2a$10$hashedpasswordplaceholder",
		AuthProvider: models.AuthProviderLocal,
	}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if u.Email != "grace.hopper@example.com" {
		t.Errorf("expected normalized email, got %q", u.Email)
	}

	localTwo := &models.User{
		FullName:     "Local Two",
		Email:        "local2@example.com",
		PasswordHash: "$2a$10$hashedpasswordplaceholder",
		AuthProvider: models.AuthProviderLocal,
	}
	if err := repo.Create(ctx, localTwo); err != nil {
		t.Fatalf("Create second local user failed (partial googleSub index check): %v", err)
	}

	dup := &models.User{
		FullName:     "Duplicate Grace",
		Email:        "grace.hopper@example.com",
		PasswordHash: "$2a$10$otherhash",
	}
	if err := repo.Create(ctx, dup); !errors.Is(err, ErrDuplicateEmail) {
		t.Fatalf("expected ErrDuplicateEmail, got %v", err)
	}

	googleUser := &models.User{
		FullName:     "Google User",
		Email:        "googleuser@example.com",
		AuthProvider: models.AuthProviderGoogle,
		GoogleSub:    "112233445566778899",
	}
	if err := repo.Create(ctx, googleUser); err != nil {
		t.Fatalf("Create google user failed: %v", err)
	}

	foundBySub, err := repo.FindByGoogleSub(ctx, "112233445566778899")
	if err != nil {
		t.Fatalf("FindByGoogleSub failed: %v", err)
	}
	if foundBySub.ID != googleUser.ID {
		t.Errorf("expected ID %s, got %s", googleUser.ID.Hex(), foundBySub.ID.Hex())
	}

	dupSub := &models.User{
		FullName:     "Dup Sub",
		Email:        "otheremail@example.com",
		AuthProvider: models.AuthProviderGoogle,
		GoogleSub:    "112233445566778899",
	}
	if err := repo.Create(ctx, dupSub); !errors.Is(err, ErrDuplicateGoogleSub) {
		t.Fatalf("expected ErrDuplicateGoogleSub, got %v", err)
	}

	foundByEmail, err := repo.FindByEmail(ctx, "GRACE.HOPPER@example.com")
	if err != nil {
		t.Fatalf("FindByEmail failed: %v", err)
	}
	if foundByEmail.ID != u.ID {
		t.Errorf("expected ID %s, got %s", u.ID.Hex(), foundByEmail.ID.Hex())
	}

	foundByID, err := repo.FindByID(ctx, u.ID.Hex())
	if err != nil {
		t.Fatalf("FindByID failed: %v", err)
	}
	if foundByID.Email != "grace.hopper@example.com" {
		t.Errorf("expected email 'grace.hopper@example.com', got %q", foundByID.Email)
	}
}
