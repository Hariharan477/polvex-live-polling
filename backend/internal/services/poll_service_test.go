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
	if !ok {
		return nil, repository.ErrPollNotFound
	}
	copyPoll := p
	return &copyPoll, nil
}

func (m *memoryPollRepo) FindByShareID(_ context.Context, shareID string) (*models.Poll, error) {
	for _, p := range m.polls {
		if p.ShareID == shareID {
			copyPoll := p
			return &copyPoll, nil
		}
	}
	return nil, repository.ErrPollNotFound
}

func (m *memoryPollRepo) ListByCreator(_ context.Context, creatorID string, page, limit int) ([]models.Poll, int64, error) {
	var matching []models.Poll
	for _, p := range m.polls {
		if p.CreatorID.Hex() == creatorID {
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
		if p.CreatorID.Hex() == creatorID {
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
	if !ok || existing.CreatorID != poll.CreatorID {
		return repository.ErrPollNotFound
	}
	m.polls[poll.ID.Hex()] = *poll
	return nil
}

func (m *memoryPollRepo) Close(_ context.Context, pollID, creatorID string, updatedAt time.Time) (*models.Poll, error) {
	existing, ok := m.polls[pollID]
	if !ok || existing.CreatorID.Hex() != creatorID {
		return nil, repository.ErrPollNotFound
	}
	existing.Status = models.PollStatusClosed
	existing.UpdatedAt = updatedAt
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
