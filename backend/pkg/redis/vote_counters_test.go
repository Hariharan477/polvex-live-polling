package redis

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
)

func TestRedisVoteCountersLiveIntegration(t *testing.T) {
	if os.Getenv("POLVEX_RUN_INTEGRATION_TESTS") != "true" {
		t.Skip("skipping live Redis vote counters test; set POLVEX_RUN_INTEGRATION_TESTS=true to run")
	}

	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := Connect(ctx, config.RedisSettings{
		Addr:         addr,
		Password:     os.Getenv("REDIS_PASSWORD"),
		DB:           0,
		DialTimeout:  3 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
		PoolSize:     10,
		MinIdleConns: 2,
	})
	if err != nil {
		t.Fatalf("failed to connect to live Redis: %v", err)
	}
	defer func() {
		_ = client.Close()
	}()

	pollID := "poll-test-counter-1"
	optA := "opt-a"
	optB := "opt-b"
	optionIDs := []string{optA, optB}
	voteID1 := "vote-idemp-1"
	voteID2 := "vote-idemp-2"

	cleanupKeys := []string{
		pollInitKey(pollID),
		pollOptionCounterKey(pollID, optA),
		pollOptionCounterKey(pollID, optB),
		voteCountedKey(voteID1),
		voteCountedKey(voteID2),
	}
	_ = client.Raw().Del(ctx, cleanupKeys...).Err()
	t.Cleanup(func() {
		_ = client.Raw().Del(context.Background(), cleanupKeys...).Err()
	})

	store := client.VoteCounters()

	// 1. Before initialization, GetOptionCounts reports initialized=false
	_, initialized, err := store.GetOptionCounts(ctx, pollID, optionIDs)
	if err != nil {
		t.Fatalf("GetOptionCounts failed: %v", err)
	}
	if initialized {
		t.Fatal("expected initialized=false before reconciliation")
	}

	// 2. Reconcile from authoritative map (simulating MongoDB aggregation)
	if err := store.ReconcilePollCounts(ctx, pollID, optionIDs, map[string]int64{optA: 2, optB: 1}, voteID1); err != nil {
		t.Fatalf("ReconcilePollCounts failed: %v", err)
	}

	counts, initialized, err := store.GetOptionCounts(ctx, pollID, optionIDs)
	if err != nil || !initialized {
		t.Fatalf("expected initialized counts, got err=%v initialized=%v", err, initialized)
	}
	if counts[optA] != 2 || counts[optB] != 1 {
		t.Fatalf("expected counts A=2, B=1, got %+v", counts)
	}

	// 3. Replaying voteID1 must NOT increment again (idempotent retry guard)
	resRetry, err := store.RecordVote(ctx, pollID, optA, voteID1)
	if err != nil {
		t.Fatalf("RecordVote retry failed: %v", err)
	}
	if resRetry.Incremented {
		t.Fatal("expected Incremented=false on retried voteID1")
	}

	// 4. New voteID2 increments optB atomically
	resNew, err := store.RecordVote(ctx, pollID, optB, voteID2)
	if err != nil {
		t.Fatalf("RecordVote new vote failed: %v", err)
	}
	if !resNew.Incremented || !resNew.Initialized {
		t.Fatalf("expected Incremented=true and Initialized=true, got %+v", resNew)
	}

	countsAfter, _, err := store.GetOptionCounts(ctx, pollID, optionIDs)
	if err != nil {
		t.Fatalf("GetOptionCounts after increment failed: %v", err)
	}
	if countsAfter[optA] != 2 || countsAfter[optB] != 2 {
		t.Fatalf("expected counts A=2, B=2, got %+v", countsAfter)
	}

	// 5. Simulate Redis key loss / drift -> ReconcilePollCounts restores authoritative counts
	_ = client.Raw().Del(ctx, pollInitKey(pollID), pollOptionCounterKey(pollID, optA)).Err()
	_, initAfterLoss, err := store.GetOptionCounts(ctx, pollID, optionIDs)
	if err != nil || initAfterLoss {
		t.Fatalf("expected initialized=false after key deletion, got err=%v init=%v", err, initAfterLoss)
	}

	if err := store.ReconcilePollCounts(ctx, pollID, optionIDs, map[string]int64{optA: 5, optB: 3}, ""); err != nil {
		t.Fatalf("reconciliation after Redis loss failed: %v", err)
	}
	reconciled, initRestored, err := store.GetOptionCounts(ctx, pollID, optionIDs)
	if err != nil || !initRestored {
		t.Fatalf("expected restored counts, got err=%v init=%v", err, initRestored)
	}
	if reconciled[optA] != 5 || reconciled[optB] != 3 {
		t.Fatalf("expected reconciled A=5, B=3, got %+v", reconciled)
	}

	// 6. DeletePollCounters removes poll init and option counter keys cleanly
	if err := store.DeletePollCounters(ctx, pollID, optionIDs); err != nil {
		t.Fatalf("DeletePollCounters failed: %v", err)
	}
	_, initAfterDelete, err := store.GetOptionCounts(ctx, pollID, optionIDs)
	if err != nil {
		t.Fatalf("GetOptionCounts after DeletePollCounters failed: %v", err)
	}
	if initAfterDelete {
		t.Fatal("expected initialized=false after DeletePollCounters")
	}
}
