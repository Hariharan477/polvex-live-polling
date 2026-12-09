package services

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/repository"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type memoryPollRepo struct {
	polls map[string]models.Poll
}

func newMemoryPollRepo() *memoryPollRepo {
	return &memoryPollRepo{polls: make(map[string]models.Poll)}
}

func (m *memoryPollRepo) EnsureIndexes(_ context.Context) error { return nil }

func (m *memoryPollRepo) Create(_ context.Context, poll *models.Poll) error {
	for _, existing := range m.polls {
		if existing.ShareID == poll.ShareID {
			return repository.ErrDuplicateShareID
		}
	}
	if poll.ID.IsZero() {
		poll.ID = bson.NewObjectID()
	}
	m.polls[poll.ID.Hex()] = *poll
	return nil
}

func (m *memoryPollRepo) FindByID(_ context.Context, id string) (*models.Poll, error) {
	p, ok := m.polls[id]
	if !ok || p.DeletedAt != nil {
		return nil, repository.ErrPollNotFound
	}
	copyPoll := p
	return &copyPoll, nil
}

func (m *memoryPollRepo) FindByShareID(_ context.Context, shareID string) (*models.Poll, error) {
	for _, p := range m.polls {
		if p.ShareID == shareID && p.DeletedAt == nil {
			copyPoll := p
			return &copyPoll, nil
		}
	}
	return nil, repository.ErrPollNotFound
}

func (m *memoryPollRepo) ListByCreator(_ context.Context, creatorID string, page, limit int) ([]models.Poll, int64, error) {
	var matching []models.Poll
	for _, p := range m.polls {
		if p.CreatorID.Hex() == creatorID && p.DeletedAt == nil {
			matching = append(matching, p)
		}
	}
	sort.Slice(matching, func(i, j int) bool {
		return matching[i].CreatedAt.After(matching[j].CreatedAt)
	})
	total := int64(len(matching))
	start := (page - 1) * limit
	if start >= len(matching) {
		return []models.Poll{}, total, nil
	}
	end := start + limit
	if end > len(matching) {
		end = len(matching)
	}
	return matching[start:end], total, nil
}

func (m *memoryPollRepo) ListAllByCreator(_ context.Context, creatorID string) ([]models.Poll, error) {
	var matching []models.Poll
	for _, p := range m.polls {
		if p.CreatorID.Hex() == creatorID && p.DeletedAt == nil {
			matching = append(matching, p)
		}
	}
	sort.Slice(matching, func(i, j int) bool {
		return matching[i].CreatedAt.After(matching[j].CreatedAt)
	})
	return matching, nil
}

func (m *memoryPollRepo) Update(_ context.Context, poll *models.Poll) error {
	existing, ok := m.polls[poll.ID.Hex()]
	if !ok || existing.DeletedAt != nil || existing.CreatorID != poll.CreatorID {
		return repository.ErrPollNotFound
	}
	m.polls[poll.ID.Hex()] = *poll
	return nil
}

func (m *memoryPollRepo) Close(_ context.Context, pollID, creatorID string, updatedAt time.Time) (*models.Poll, error) {
	existing, ok := m.polls[pollID]
	if !ok || existing.DeletedAt != nil || existing.CreatorID.Hex() != creatorID {
		return nil, repository.ErrPollNotFound
	}
	existing.Status = models.PollStatusClosed
	existing.UpdatedAt = updatedAt
	m.polls[pollID] = existing
	copyPoll := existing
	return &copyPoll, nil
}

func (m *memoryPollRepo) SoftDelete(_ context.Context, pollID, creatorID string, deletedAt time.Time) (*models.Poll, error) {
	existing, ok := m.polls[pollID]
	if !ok || existing.DeletedAt != nil || existing.CreatorID.Hex() != creatorID {
		return nil, repository.ErrPollNotFound
	}
	ts := deletedAt
	existing.DeletedAt = &ts
	existing.UpdatedAt = deletedAt
	m.polls[pollID] = existing
	copyPoll := existing
	return &copyPoll, nil
}

func TestPollServiceCreateAndValidation(t *testing.T) {
	repo := newMemoryPollRepo()
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	svc := &pollService{repo: repo, now: func() time.Time { return now }}
	creatorID := bson.NewObjectID().Hex()

	t.Run("creates valid poll with unguessable shareId and option IDs", func(t *testing.T) {
		exp := now.Add(2 * time.Hour).Format(time.RFC3339)
		resp, err := svc.Create(context.Background(), creatorID, models.CreatePollRequest{
			Question:    "Which cloud provider do you prefer?",
			Description: "Choose your primary deployment target.",
			Options:     []string{"AWS", "Google Cloud", "Azure"},
			ExpiresAt:   &exp,
		})
		if err != nil {
			t.Fatalf("expected Create to succeed, got %v", err)
		}
		if resp.ID == "" || len(resp.ShareID) < 16 || resp.CreatorID != creatorID {
			t.Errorf("unexpected poll metadata: %+v", resp)
		}
		if len(resp.Options) != 3 || resp.Options[0].ID == "" || resp.Status != models.PollStatusOpen {
			t.Errorf("unexpected options or status: %+v", resp)
		}
	})

	t.Run("rejects short question", func(t *testing.T) {
		_, err := svc.Create(context.Background(), creatorID, models.CreatePollRequest{
			Question: "Hi?",
			Options:  []string{"Yes", "No"},
		})
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("expected ErrValidation, got %v", err)
		}
	})

	t.Run("rejects fewer than two options", func(t *testing.T) {
		_, err := svc.Create(context.Background(), creatorID, models.CreatePollRequest{
			Question: "Only one option?",
			Options:  []string{"Solo"},
		})
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("expected ErrValidation, got %v", err)
		}
	})

	t.Run("rejects empty option", func(t *testing.T) {
		_, err := svc.Create(context.Background(), creatorID, models.CreatePollRequest{
			Question: "Empty option check?",
			Options:  []string{"Valid", "   "},
		})
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("expected ErrValidation, got %v", err)
		}
	})

	t.Run("rejects duplicate options case-insensitively", func(t *testing.T) {
		_, err := svc.Create(context.Background(), creatorID, models.CreatePollRequest{
			Question: "Duplicate options check?",
			Options:  []string{"Go", "go"},
		})
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("expected ErrValidation for duplicate options, got %v", err)
		}
	})

	t.Run("rejects past expiration date", func(t *testing.T) {
		past := now.Add(-10 * time.Minute).Format(time.RFC3339)
		_, err := svc.Create(context.Background(), creatorID, models.CreatePollRequest{
			Question:  "Past expiration test?",
			Options:   []string{"A", "B"},
			ExpiresAt: &past,
		})
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("expected ErrValidation for past expiration, got %v", err)
		}
	})
}

func TestPollServiceOwnershipExpirationAndPublicShare(t *testing.T) {
	repo := newMemoryPollRepo()
	currentTime := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	svc := &pollService{repo: repo, now: func() time.Time { return currentTime }}

	ownerA := bson.NewObjectID().Hex()
	ownerB := bson.NewObjectID().Hex()

	exp := currentTime.Add(1 * time.Hour).Format(time.RFC3339)
	created, err := svc.Create(context.Background(), ownerA, models.CreatePollRequest{
		Question:  "Next sprint priority?",
		Options:   []string{"Realtime WebSockets", "Analytics"},
		ExpiresAt: &exp,
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	// Non-owner cannot view private details, edit, or close
	if _, getErr := svc.GetByID(context.Background(), created.ID, ownerB); !errors.Is(getErr, ErrPollForbidden) {
		t.Fatalf("expected ErrPollForbidden on GetByID by non-owner, got %v", getErr)
	}
	newQ := "Hijacked question?"
	if _, updErr := svc.Update(context.Background(), created.ID, ownerB, models.UpdatePollRequest{Question: &newQ}); !errors.Is(updErr, ErrPollForbidden) {
		t.Fatalf("expected ErrPollForbidden on Update by non-owner, got %v", updErr)
	}
	if _, clsErr := svc.Close(context.Background(), created.ID, ownerB); !errors.Is(clsErr, ErrPollForbidden) {
		t.Fatalf("expected ErrPollForbidden on Close by non-owner, got %v", clsErr)
	}

	// Public share access succeeds without owner identity
	pub, err := svc.GetByShareID(context.Background(), created.ShareID)
	if err != nil {
		t.Fatalf("GetByShareID failed: %v", err)
	}
	if pub.Question != created.Question || pub.IsExpired {
		t.Errorf("unexpected public poll: %+v", pub)
	}

	// Invalid share ID returns ErrPollNotFound
	if _, badErr := svc.GetByShareID(context.Background(), "invalid share!"); !errors.Is(badErr, ErrPollNotFound) {
		t.Fatalf("expected ErrPollNotFound for invalid share ID, got %v", badErr)
	}

	// Advance clock past expiration -> effective status is closed & IsExpired true, edits rejected
	currentTime = currentTime.Add(2 * time.Hour)
	expiredPub, err := svc.GetByShareID(context.Background(), created.ShareID)
	if err != nil {
		t.Fatalf("GetByShareID after expiry failed: %v", err)
	}
	if !expiredPub.IsExpired || expiredPub.Status != models.PollStatusClosed {
		t.Errorf("expected expired poll to report closed/expired, got %+v", expiredPub)
	}
	if _, updErr := svc.Update(context.Background(), created.ID, ownerA, models.UpdatePollRequest{Question: &newQ}); !errors.Is(updErr, ErrPollClosed) {
		t.Fatalf("expected ErrPollClosed when updating expired poll, got %v", updErr)
	}
}

func TestPollServiceDeleteSoftAndPreservesVotes(t *testing.T) {
	ctx := context.Background()
	repo := newMemoryPollRepo()
	voteRepo := newMemoryVoteRepo()
	counters := newTrackingVoteCounterStore()
	currentTime := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	svc := &pollService{
		repo:         repo,
		voteRepo:     voteRepo,
		voteCounters: counters,
		now:          func() time.Time { return currentTime },
	}

	ownerA := bson.NewObjectID().Hex()
	ownerB := bson.NewObjectID().Hex()

	openPoll, err := svc.Create(ctx, ownerA, models.CreatePollRequest{
		Question: "Active poll that cannot be deleted?",
		Options:  []string{"Yes", "No"},
	})
	if err != nil {
		t.Fatalf("create openPoll failed: %v", err)
	}

	closedPoll, err := svc.Create(ctx, ownerA, models.CreatePollRequest{
		Question: "Poll with votes to close and delete?",
		Options:  []string{"Alpha", "Beta"},
	})
	if err != nil {
		t.Fatalf("create closedPoll failed: %v", err)
	}

	exp := currentTime.Add(30 * time.Minute).Format(time.RFC3339)
	expiredPoll, err := svc.Create(ctx, ownerA, models.CreatePollRequest{
		Question:  "Expiring poll eligible for delete?",
		Options:   []string{"One", "Two"},
		ExpiresAt: &exp,
	})
	if err != nil {
		t.Fatalf("create expiredPoll failed: %v", err)
	}

	closedOID, err := bson.ObjectIDFromHex(closedPoll.ID)
	if err != nil {
		t.Fatalf("invalid closedPoll ID: %v", err)
	}
	optOID, err := bson.ObjectIDFromHex(closedPoll.Options[0].ID)
	if err != nil {
		t.Fatalf("invalid option ID: %v", err)
	}
	if err := voteRepo.Create(ctx, &models.Vote{
		PollID:              closedOID,
		OptionID:            optOID,
		VoterIdentifierHash: "voter-hash-1",
		CreatedAt:           currentTime,
	}); err != nil {
		t.Fatalf("seed historical vote failed: %v", err)
	}
	if err := counters.ReconcilePollCounts(ctx, closedPoll.ID, []string{closedPoll.Options[0].ID, closedPoll.Options[1].ID}, map[string]int64{
		closedPoll.Options[0].ID: 1,
		closedPoll.Options[1].ID: 0,
	}, "v1"); err != nil {
		t.Fatalf("seed Redis counters failed: %v", err)
	}

	if _, err := svc.Close(ctx, closedPoll.ID, ownerA); err != nil {
		t.Fatalf("close closedPoll failed: %v", err)
	}

	// Active poll must be rejected.
	if err := svc.Delete(ctx, openPoll.ID, ownerA); !errors.Is(err, ErrPollActiveDeleteBlocked) {
		t.Fatalf("expected ErrPollActiveDeleteBlocked for open poll, got %v", err)
	}

	// Non-owner delete of closed poll must be rejected.
	if err := svc.Delete(ctx, closedPoll.ID, ownerB); !errors.Is(err, ErrPollForbidden) {
		t.Fatalf("expected ErrPollForbidden for non-owner delete, got %v", err)
	}

	// Advance clock past expiration so expiredPoll becomes deletable while its stored status is open.
	currentTime = currentTime.Add(1 * time.Hour)

	summaryBefore, err := svc.GetSummary(ctx, ownerA)
	if err != nil {
		t.Fatalf("GetSummary before delete failed: %v", err)
	}
	if summaryBefore.TotalPolls != 3 || summaryBefore.ActivePolls != 1 || summaryBefore.ClosedPolls != 2 || summaryBefore.TotalVotes != 1 {
		t.Fatalf("unexpected summary before delete: %+v", summaryBefore)
	}

	// Owner deletes closed poll -> hidden from reads/summary, Redis cleaned, vote preserved.
	if err := svc.Delete(ctx, closedPoll.ID, ownerA); err != nil {
		t.Fatalf("owner delete closedPoll failed: %v", err)
	}
	if _, err := svc.GetByID(ctx, closedPoll.ID, ownerA); !errors.Is(err, ErrPollNotFound) {
		t.Fatalf("expected ErrPollNotFound for deleted poll GetByID, got %v", err)
	}
	if _, err := svc.GetByShareID(ctx, closedPoll.ShareID); !errors.Is(err, ErrPollNotFound) {
		t.Fatalf("expected ErrPollNotFound for deleted poll GetByShareID, got %v", err)
	}

	counters.mu.Lock()
	stillInitialized := counters.initialized[closedPoll.ID]
	counters.mu.Unlock()
	if stillInitialized {
		t.Fatal("expected Redis poll counters to be deleted after soft delete")
	}

	preservedCounts, err := voteRepo.AggregateCountsByPoll(ctx, closedOID)
	if err != nil {
		t.Fatalf("AggregateCountsByPoll failed: %v", err)
	}
	if preservedCounts[optOID.Hex()] != 1 {
		t.Fatalf("expected historical vote record to be preserved, got %+v", preservedCounts)
	}

	summaryAfter, err := svc.GetSummary(ctx, ownerA)
	if err != nil {
		t.Fatalf("GetSummary after delete failed: %v", err)
	}
	if summaryAfter.TotalPolls != 2 || summaryAfter.ActivePolls != 1 || summaryAfter.ClosedPolls != 1 || summaryAfter.TotalVotes != 0 {
		t.Fatalf("unexpected summary after delete: %+v", summaryAfter)
	}

	// Owner deletes expired poll even if Redis cleanup fails.
	svcWithBrokenRedis := &pollService{
		repo:         repo,
		voteRepo:     voteRepo,
		voteCounters: failingVoteCounterStore{err: errors.New("redis unavailable")},
		now:          func() time.Time { return currentTime },
	}
	if err := svcWithBrokenRedis.Delete(ctx, expiredPoll.ID, ownerA); err != nil {
		t.Fatalf("expected soft delete to succeed despite Redis cleanup error, got %v", err)
	}
	if _, err := svc.GetByID(ctx, expiredPoll.ID, ownerA); !errors.Is(err, ErrPollNotFound) {
		t.Fatalf("expected ErrPollNotFound after deleting expired poll, got %v", err)
	}
}
