package services

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/repository"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/redis"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type memoryVoteRepo struct {
	mu    sync.Mutex
	votes []models.Vote
}

func newMemoryVoteRepo() *memoryVoteRepo {
	return &memoryVoteRepo{}
}

func (m *memoryVoteRepo) EnsureIndexes(_ context.Context) error { return nil }

func (m *memoryVoteRepo) Create(_ context.Context, vote *models.Vote) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.votes {
		if existing.PollID == vote.PollID && existing.VoterIdentifierHash == vote.VoterIdentifierHash {
			return repository.ErrDuplicateVote
		}
	}
	if vote.ID.IsZero() {
		vote.ID = bson.NewObjectID()
	}
	m.votes = append(m.votes, *vote)
	return nil
}

func (m *memoryVoteRepo) FindByPollAndVoter(_ context.Context, pollID bson.ObjectID, voterHash string) (*models.Vote, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range m.votes {
		if v.PollID == pollID && v.VoterIdentifierHash == voterHash {
			copyV := v
			return &copyV, nil
		}
	}
	return nil, repository.ErrVoteNotFound
}

func (m *memoryVoteRepo) AggregateCountsByPoll(_ context.Context, pollID bson.ObjectID) (map[string]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	counts := make(map[string]int64)
	for _, v := range m.votes {
		if v.PollID == pollID {
			counts[v.OptionID.Hex()]++
		}
	}
	return counts, nil
}

func (m *memoryVoteRepo) AggregateTotalsByPolls(_ context.Context, pollIDs []bson.ObjectID) (map[string]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	wanted := make(map[bson.ObjectID]struct{}, len(pollIDs))
	for _, id := range pollIDs {
		wanted[id] = struct{}{}
	}
	totals := make(map[string]int64, len(pollIDs))
	for _, v := range m.votes {
		if _, ok := wanted[v.PollID]; ok {
			totals[v.PollID.Hex()]++
		}
	}
	return totals, nil
}

type failingVoteCounterStore struct {
	err error
}

func (f failingVoteCounterStore) RecordVote(_ context.Context, _, _, _ string) (redis.RecordVoteResult, error) {
	return redis.RecordVoteResult{}, f.err
}
func (f failingVoteCounterStore) GetOptionCounts(_ context.Context, _ string, _ []string) (map[string]int64, bool, error) {
	return nil, false, f.err
}
func (f failingVoteCounterStore) ReconcilePollCounts(_ context.Context, _ string, _ []string, _ map[string]int64, _ string) error {
	return f.err
}
func (f failingVoteCounterStore) DeletePollCounters(_ context.Context, _ string, _ []string) error {
	return f.err
}

type trackingVoteCounterStore struct {
	mu          sync.Mutex
	initialized map[string]bool
	counts      map[string]map[string]int64
	counted     map[string]bool
}

func newTrackingVoteCounterStore() *trackingVoteCounterStore {
	return &trackingVoteCounterStore{
		initialized: make(map[string]bool),
		counts:      make(map[string]map[string]int64),
		counted:     make(map[string]bool),
	}
}

func (s *trackingVoteCounterStore) RecordVote(_ context.Context, pollID, optionID, voteID string) (redis.RecordVoteResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.counted[voteID] {
		return redis.RecordVoteResult{Incremented: false, Initialized: s.initialized[pollID]}, nil
	}
	if !s.initialized[pollID] {
		return redis.RecordVoteResult{Incremented: false, Initialized: false}, nil
	}
	if s.counts[pollID] == nil {
		s.counts[pollID] = make(map[string]int64)
	}
	s.counts[pollID][optionID]++
	s.counted[voteID] = true
	return redis.RecordVoteResult{Incremented: true, Initialized: true}, nil
}

func (s *trackingVoteCounterStore) GetOptionCounts(_ context.Context, pollID string, optionIDs []string) (map[string]int64, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.initialized[pollID] {
		return nil, false, nil
	}
	out := make(map[string]int64, len(optionIDs))
	for _, id := range optionIDs {
		out[id] = s.counts[pollID][id]
	}
	return out, true, nil
}

func (s *trackingVoteCounterStore) ReconcilePollCounts(_ context.Context, pollID string, optionIDs []string, authoritativeCounts map[string]int64, countedVoteID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[pollID] = make(map[string]int64, len(optionIDs))
	for _, id := range optionIDs {
		s.counts[pollID][id] = authoritativeCounts[id]
	}
	s.initialized[pollID] = true
	if countedVoteID != "" {
		s.counted[countedVoteID] = true
	}
	return nil
}

func (s *trackingVoteCounterStore) DeletePollCounters(_ context.Context, pollID string, _ []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.counts, pollID)
	delete(s.initialized, pollID)
	return nil
}

func TestVoteServiceLifecycleAndValidation(t *testing.T) {
	pollRepo := newMemoryPollRepo()
	voteRepo := newMemoryVoteRepo()
	counters := newTrackingVoteCounterStore()

	currentTime := time.Date(2026, 12, 8, 16, 0, 0, 0, time.UTC)
	svc := &voteService{
		pollRepo:        pollRepo,
		voteRepo:        voteRepo,
		voteCounters:    counters,
		voterHashSecret: "test-pepper-secret",
		now:             func() time.Time { return currentTime },
	}

	optA := bson.NewObjectID()
	optB := bson.NewObjectID()
	poll := &models.Poll{
		ID:       bson.NewObjectID(),
		ShareID:  "share_vote_test_123",
		Question: "Preferred language?",
		Options: []models.PollOption{
			{ID: optA, Text: "Go"},
			{ID: optB, Text: "TypeScript"},
		},
		CreatorID: bson.NewObjectID(),
		Status:    models.PollStatusOpen,
		CreatedAt: currentTime,
		UpdatedAt: currentTime,
	}
	_ = pollRepo.Create(context.Background(), poll)

	// 1. Successful vote
	res, err := svc.SubmitVote(context.Background(), poll.ShareID, optA.Hex(), "voter-cookie-1")
	if err != nil {
		t.Fatalf("expected valid vote to succeed, got %v", err)
	}
	if res.Results.TotalVotes != 1 || !res.Results.HasVoted || res.Results.VotedOptionID != optA.Hex() {
		t.Fatalf("unexpected vote response: %+v", res)
	}

	// 2. Duplicate vote rejected with ErrDuplicateVote
	if _, dupErr := svc.SubmitVote(context.Background(), poll.ShareID, optB.Hex(), "voter-cookie-1"); !errors.Is(dupErr, ErrDuplicateVote) {
		t.Fatalf("expected ErrDuplicateVote, got %v", dupErr)
	}

	// 3. Invalid option rejected with ErrInvalidVoteOption
	if _, optErr := svc.SubmitVote(context.Background(), poll.ShareID, bson.NewObjectID().Hex(), "voter-cookie-2"); !errors.Is(optErr, ErrInvalidVoteOption) {
		t.Fatalf("expected ErrInvalidVoteOption, got %v", optErr)
	}

	// 4. Closed poll rejected
	_, _ = pollRepo.Close(context.Background(), poll.ID.Hex(), poll.CreatorID.Hex(), currentTime)
	if _, clsErr := svc.SubmitVote(context.Background(), poll.ShareID, optB.Hex(), "voter-cookie-2"); !errors.Is(clsErr, ErrVoteOnClosedPoll) {
		t.Fatalf("expected ErrVoteOnClosedPoll on closed poll, got %v", clsErr)
	}

	// 5. Expired poll rejected
	expTime := currentTime.Add(-1 * time.Minute)
	expiredPoll := &models.Poll{
		ID:        bson.NewObjectID(),
		ShareID:   "share_expired_test_1",
		Question:  "Expired poll?",
		Options:   []models.PollOption{{ID: optA, Text: "A"}, {ID: optB, Text: "B"}},
		CreatorID: bson.NewObjectID(),
		Status:    models.PollStatusOpen,
		CreatedAt: currentTime.Add(-1 * time.Hour),
		UpdatedAt: currentTime.Add(-1 * time.Hour),
		ExpiresAt: &expTime,
	}
	_ = pollRepo.Create(context.Background(), expiredPoll)
	if _, expErr := svc.SubmitVote(context.Background(), expiredPoll.ShareID, optA.Hex(), "voter-cookie-3"); !errors.Is(expErr, ErrVoteOnClosedPoll) {
		t.Fatalf("expected ErrVoteOnClosedPoll on expired poll, got %v", expErr)
	}
}

func TestVoteServiceRedisUnavailabilityFallback(t *testing.T) {
	pollRepo := newMemoryPollRepo()
	voteRepo := newMemoryVoteRepo()
	svc := NewVoteService(pollRepo, voteRepo, failingVoteCounterStore{err: errors.New("redis connection refused")}, "pepper")

	optA := bson.NewObjectID()
	optB := bson.NewObjectID()
	poll := &models.Poll{
		ID:        bson.NewObjectID(),
		ShareID:   "share_redis_down_1",
		Question:  "Redis fallback test?",
		Options:   []models.PollOption{{ID: optA, Text: "Yes"}, {ID: optB, Text: "No"}},
		CreatorID: bson.NewObjectID(),
		Status:    models.PollStatusOpen,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	_ = pollRepo.Create(context.Background(), poll)

	res, err := svc.SubmitVote(context.Background(), poll.ShareID, optA.Hex(), "voter-fallback-1")
	if err != nil {
		t.Fatalf("expected vote to succeed via MongoDB even when Redis is down, got %v", err)
	}
	if res.Results.TotalVotes != 1 || res.Results.Options[0].Votes != 1 {
		t.Fatalf("expected MongoDB fallback count=1, got %+v", res.Results)
	}
}
