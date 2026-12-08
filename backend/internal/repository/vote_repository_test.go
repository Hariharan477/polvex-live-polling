package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/database"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestVoteModelDoesNotSerializeVoterHash(t *testing.T) {
	v := &models.Vote{
		ID:                  bson.NewObjectID(),
		PollID:              bson.NewObjectID(),
		OptionID:            bson.NewObjectID(),
		VoterIdentifierHash: "super-sensitive-voter-hash",
		CreatedAt:           time.Now().UTC(),
	}

	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal Vote failed: %v", err)
	}
	if strings.Contains(string(raw), "super-sensitive-voter-hash") {
		t.Fatalf("Vote JSON must never expose voterIdentifierHash: %s", string(raw))
	}
}

func TestMongoVoteRepositoryIntegration(t *testing.T) {
	if os.Getenv("POLVEX_RUN_INTEGRATION_TESTS") != "true" {
		t.Skip("skipping live MongoDB vote repository test; set POLVEX_RUN_INTEGRATION_TESTS=true to run")
	}

	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		uri = "mongodb://127.0.0.1:27017"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbName := "polvex_vote_repo_test_" + bson.NewObjectID().Hex()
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

	repo := NewMongoVoteRepository(dbClient.Database())
	if err := repo.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes failed: %v", err)
	}

	pollID := bson.NewObjectID()
	optA := bson.NewObjectID()
	optB := bson.NewObjectID()

	// Concurrent duplicate vote attempts for the same voterHash must allow exactly 1 insert.
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		successes int
		dups      int
	)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v := &models.Vote{
				PollID:              pollID,
				OptionID:            optA,
				VoterIdentifierHash: "voter-hash-concurrent-1",
			}
			createErr := repo.Create(ctx, v)
			mu.Lock()
			defer mu.Unlock()
			if createErr == nil {
				successes++
			} else if errors.Is(createErr, ErrDuplicateVote) {
				dups++
			} else {
				t.Errorf("unexpected error during concurrent vote: %v", createErr)
			}
		}()
	}
	wg.Wait()

	if successes != 1 || dups != 7 {
		t.Fatalf("expected 1 success and 7 duplicates under concurrency, got successes=%d dups=%d", successes, dups)
	}

	// Second distinct voter votes for optB
	if err := repo.Create(ctx, &models.Vote{
		PollID:              pollID,
		OptionID:            optB,
		VoterIdentifierHash: "voter-hash-2",
	}); err != nil {
		t.Fatalf("second voter Create failed: %v", err)
	}

	found, err := repo.FindByPollAndVoter(ctx, pollID, "voter-hash-concurrent-1")
	if err != nil {
		t.Fatalf("FindByPollAndVoter failed: %v", err)
	}
	if found.OptionID != optA {
		t.Errorf("expected option %s, got %s", optA.Hex(), found.OptionID.Hex())
	}

	counts, err := repo.AggregateCountsByPoll(ctx, pollID)
	if err != nil {
		t.Fatalf("AggregateCountsByPoll failed: %v", err)
	}
	if counts[optA.Hex()] != 1 || counts[optB.Hex()] != 1 {
		t.Errorf("unexpected aggregated counts: %+v", counts)
	}
}
