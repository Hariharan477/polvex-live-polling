package services

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/redis"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type publishedMsg struct {
	channel string
	payload []byte
}

type recordingPubSub struct {
	mu       sync.Mutex
	messages []publishedMsg
	pubErr   error
}

func (r *recordingPubSub) Publish(_ context.Context, channel string, payload []byte) error {
	if r.pubErr != nil {
		return r.pubErr
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	copied := make([]byte, len(payload))
	copy(copied, payload)
	r.messages = append(r.messages, publishedMsg{channel: channel, payload: copied})
	return nil
}

func (r *recordingPubSub) Subscribe(_ context.Context, _ ...string) (redis.Subscription, error) {
	return nil, errors.New("unused in unit test")
}

func (r *recordingPubSub) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.messages)
}

func (r *recordingPubSub) lastEvent(t *testing.T) (string, models.PollRealtimeEvent) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.messages) == 0 {
		t.Fatal("expected at least one published message")
	}
	last := r.messages[len(r.messages)-1]
	var ev models.PollRealtimeEvent
	if err := json.Unmarshal(last.payload, &ev); err != nil {
		t.Fatalf("failed to unmarshal published event: %v", err)
	}
	return last.channel, ev
}

func TestVoteServicePublishesOnlyAcceptedUniqueVotesAndReconcilesColdRedis(t *testing.T) {
	pollRepo := newMemoryPollRepo()
	voteRepo := newMemoryVoteRepo()
	counters := newTrackingVoteCounterStore()
	pubSub := &recordingPubSub{}

	optA := bson.NewObjectID()
	optB := bson.NewObjectID()
	poll := &models.Poll{
		ID:       bson.NewObjectID(),
		ShareID:  "pubsub_test_share_1",
		Question: "Best language?",
		Options: []models.PollOption{
			{ID: optA, Text: "Go"},
			{ID: optB, Text: "TypeScript"},
		},
		CreatorID: bson.NewObjectID(),
		Status:    models.PollStatusOpen,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	_ = pollRepo.Create(context.Background(), poll)

	svc := NewVoteServiceWithPubSub(pollRepo, voteRepo, counters, pubSub, "pepper")

	// 1. Cold Redis: accepted vote reconciles counters from MongoDB before publishing.
	if _, err := svc.SubmitVote(context.Background(), poll.ShareID, optA.Hex(), "voter-1"); err != nil {
		t.Fatalf("SubmitVote failed: %v", err)
	}

	if pubSub.count() != 1 {
		t.Fatalf("expected 1 published event, got %d", pubSub.count())
	}
	ch, ev := pubSub.lastEvent(t)
	if ch != redis.PollUpdatesChannel(poll.ID.Hex()) {
		t.Fatalf("expected channel %s, got %s", redis.PollUpdatesChannel(poll.ID.Hex()), ch)
	}
	if ev.Type != models.RealtimeEventVoteUpdate || ev.PollID != poll.ID.Hex() || ev.TotalVotes != 1 || ev.Timestamp.IsZero() {
		t.Fatalf("unexpected event payload: %+v", ev)
	}
	if !counters.initialized[poll.ID.Hex()] || counters.counts[poll.ID.Hex()][optA.Hex()] != 1 {
		t.Fatalf("expected reconciled Redis counter=1 after cold vote")
	}

	// 2. Duplicate vote and invalid option must NEVER publish events.
	if _, err := svc.SubmitVote(context.Background(), poll.ShareID, optB.Hex(), "voter-1"); !errors.Is(err, ErrDuplicateVote) {
		t.Fatalf("expected ErrDuplicateVote, got %v", err)
	}
	if _, err := svc.SubmitVote(context.Background(), poll.ShareID, bson.NewObjectID().Hex(), "voter-2"); !errors.Is(err, ErrInvalidVoteOption) {
		t.Fatalf("expected ErrInvalidVoteOption, got %v", err)
	}
	if pubSub.count() != 1 {
		t.Fatalf("expected rejected votes not to publish, got count=%d", pubSub.count())
	}

	// 3. Redis Publish failure must not lose the committed MongoDB vote.
	pubSub.pubErr = errors.New("redis publish timeout")
	if _, err := svc.SubmitVote(context.Background(), poll.ShareID, optB.Hex(), "voter-3"); err != nil {
		t.Fatalf("expected vote to succeed even if Redis Publish fails: %v", err)
	}
	pubSub.pubErr = nil

	// ReconcileAndGetPublicSnapshot restores exact MongoDB totals cleanly.
	snap, err := svc.ReconcileAndGetPublicSnapshot(context.Background(), poll.ShareID)
	if err != nil {
		t.Fatalf("ReconcileAndGetPublicSnapshot failed: %v", err)
	}
	if snap.TotalVotes != 2 || snap.Type != models.RealtimeEventSnapshot {
		t.Fatalf("expected TotalVotes=2 snapshot, got %+v", snap)
	}
}
