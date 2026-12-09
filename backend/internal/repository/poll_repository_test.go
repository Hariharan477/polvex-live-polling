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

func TestPublicPollResponseDoesNotExposeInternalIDs(t *testing.T) {
	now := time.Now().UTC()
	poll := &models.Poll{
		ID:        bson.NewObjectID(),
		ShareID:   "share_test_token_123456",
		Question:  "Favorite backend language?",
		CreatorID: bson.NewObjectID(),
		Status:    models.PollStatusOpen,
		Options: []models.PollOption{
			{ID: bson.NewObjectID(), Text: "Go"},
			{ID: bson.NewObjectID(), Text: "TypeScript"},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}

	pub := poll.ToPublicResponse(now)
	raw, err := json.Marshal(pub)
	if err != nil {
		t.Fatalf("marshal PublicPollResponse failed: %v", err)
	}
	if strings.Contains(string(raw), poll.CreatorID.Hex()) || strings.Contains(string(raw), "creatorId") {
		t.Fatalf("PublicPollResponse must not expose creatorId: %s", string(raw))
	}
	if strings.Contains(string(raw), poll.ID.Hex()) {
		t.Fatalf("PublicPollResponse must not expose internal poll ObjectID: %s", string(raw))
	}
}

func TestMongoPollRepositoryIntegration(t *testing.T) {
	if os.Getenv("POLVEX_RUN_INTEGRATION_TESTS") != "true" {
		t.Skip("skipping live MongoDB poll repository test; set POLVEX_RUN_INTEGRATION_TESTS=true to run")
	}

	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		uri = "mongodb://127.0.0.1:27017"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbName := "polvex_poll_repo_test_" + bson.NewObjectID().Hex()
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

	repo := NewMongoPollRepository(dbClient.Database())
	if err := repo.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes failed: %v", err)
	}

	creatorA := bson.NewObjectID()
	creatorB := bson.NewObjectID()
	now := time.Now().UTC()

	p1 := &models.Poll{
		ShareID:     "unguessable-share-id-1",
		Question:    "Which database fits best?",
		Description: "Pick one primary store.",
		Options: []models.PollOption{
			{ID: bson.NewObjectID(), Text: "MongoDB"},
			{ID: bson.NewObjectID(), Text: "PostgreSQL"},
		},
		CreatorID: creatorA,
		Status:    models.PollStatusOpen,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := repo.Create(ctx, p1); err != nil {
		t.Fatalf("Create p1 failed: %v", err)
	}

	// Duplicate shareId must fail due to unique index.
	dupShare := &models.Poll{
		ShareID:   "unguessable-share-id-1",
		Question:  "Duplicate share ID?",
		Options:   []models.PollOption{{ID: bson.NewObjectID(), Text: "A"}, {ID: bson.NewObjectID(), Text: "B"}},
		CreatorID: creatorB,
		Status:    models.PollStatusOpen,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := repo.Create(ctx, dupShare); !errors.Is(err, ErrDuplicateShareID) {
		t.Fatalf("expected ErrDuplicateShareID, got %v", err)
	}

	// Find by shareId
	byShare, err := repo.FindByShareID(ctx, p1.ShareID)
	if err != nil {
		t.Fatalf("FindByShareID failed: %v", err)
	}
	if byShare.ID != p1.ID {
		t.Errorf("expected ID %s, got %s", p1.ID.Hex(), byShare.ID.Hex())
	}

	// ListByCreator only returns creatorA polls
	p2 := &models.Poll{
		ShareID:   "unguessable-share-id-2",
		Question:  "Creator B poll?",
		Options:   []models.PollOption{{ID: bson.NewObjectID(), Text: "Yes"}, {ID: bson.NewObjectID(), Text: "No"}},
		CreatorID: creatorB,
		Status:    models.PollStatusOpen,
		CreatedAt: now.Add(time.Second),
		UpdatedAt: now.Add(time.Second),
	}
	if err := repo.Create(ctx, p2); err != nil {
		t.Fatalf("Create p2 failed: %v", err)
	}

	listA, totalA, err := repo.ListByCreator(ctx, creatorA.Hex(), 1, 10)
	if err != nil {
		t.Fatalf("ListByCreator failed: %v", err)
	}
	if totalA != 1 || len(listA) != 1 || listA[0].ID != p1.ID {
		t.Fatalf("expected only creatorA poll, got total=%d len=%d", totalA, len(listA))
	}

	// Unauthorized close by creatorB returns ErrPollNotFound
	if _, err := repo.Close(ctx, p1.ID.Hex(), creatorB.Hex(), time.Now().UTC()); !errors.Is(err, ErrPollNotFound) {
		t.Fatalf("expected ErrPollNotFound when non-owner tries to close, got %v", err)
	}

	// Owner close succeeds
	closed, err := repo.Close(ctx, p1.ID.Hex(), creatorA.Hex(), time.Now().UTC())
	if err != nil {
		t.Fatalf("owner Close failed: %v", err)
	}
	if closed.Status != models.PollStatusClosed {
		t.Errorf("expected status 'closed', got %q", closed.Status)
	}

	// Non-owner soft delete returns ErrPollNotFound
	if _, err := repo.SoftDelete(ctx, p1.ID.Hex(), creatorB.Hex(), time.Now().UTC()); !errors.Is(err, ErrPollNotFound) {
		t.Fatalf("expected ErrPollNotFound when non-owner tries to soft delete, got %v", err)
	}

	// Owner soft delete succeeds and hides poll from reads/listings while retaining soft-deleted doc
	deleted, err := repo.SoftDelete(ctx, p1.ID.Hex(), creatorA.Hex(), time.Now().UTC())
	if err != nil {
		t.Fatalf("owner SoftDelete failed: %v", err)
	}
	if deleted.DeletedAt == nil {
		t.Fatal("expected DeletedAt to be set on soft-deleted poll")
	}
	if _, err := repo.FindByID(ctx, p1.ID.Hex()); !errors.Is(err, ErrPollNotFound) {
		t.Fatalf("expected ErrPollNotFound for FindByID after soft delete, got %v", err)
	}
	if _, err := repo.FindByShareID(ctx, p1.ShareID); !errors.Is(err, ErrPollNotFound) {
		t.Fatalf("expected ErrPollNotFound for FindByShareID after soft delete, got %v", err)
	}
	afterDelList, afterDelTotal, err := repo.ListByCreator(ctx, creatorA.Hex(), 1, 10)
	if err != nil {
		t.Fatalf("ListByCreator after soft delete failed: %v", err)
	}
	if afterDelTotal != 0 || len(afterDelList) != 0 {
		t.Fatalf("expected 0 polls for creatorA after soft delete, got total=%d len=%d", afterDelTotal, len(afterDelList))
	}
	afterDelAll, err := repo.ListAllByCreator(ctx, creatorA.Hex())
	if err != nil {
		t.Fatalf("ListAllByCreator after soft delete failed: %v", err)
	}
	if len(afterDelAll) != 0 {
		t.Fatalf("expected 0 polls from ListAllByCreator after soft delete, got %d", len(afterDelAll))
	}
	rawCount, err := dbClient.Database().Collection("polls").CountDocuments(ctx, bson.M{"_id": p1.ID})
	if err != nil {
		t.Fatalf("CountDocuments failed: %v", err)
	}
	if rawCount != 1 {
		t.Fatalf("expected soft-deleted MongoDB document to still exist (count=1), got %d", rawCount)
	}
}
