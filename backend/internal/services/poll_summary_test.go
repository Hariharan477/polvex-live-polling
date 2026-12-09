package services

import (
	"context"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestPollServiceDashboardSummaryMetrics(t *testing.T) {
	pollRepo := newMemoryPollRepo()
	voteRepo := newMemoryVoteRepo()
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	svc := &pollService{
		repo:     pollRepo,
		voteRepo: voteRepo,
		now:      func() time.Time { return now },
	}

	creatorA := bson.NewObjectID()
	creatorB := bson.NewObjectID()

	opt1 := bson.NewObjectID()
	opt2 := bson.NewObjectID()
	activePoll := &models.Poll{
		ID:        bson.NewObjectID(),
		ShareID:   "summary_active_1",
		Question:  "Active question?",
		Options:   []models.PollOption{{ID: opt1, Text: "A"}, {ID: opt2, Text: "B"}},
		CreatorID: creatorA,
		Status:    models.PollStatusOpen,
		CreatedAt: now.Add(-1 * time.Hour),
		UpdatedAt: now.Add(-1 * time.Hour),
	}
	closedPoll := &models.Poll{
		ID:        bson.NewObjectID(),
		ShareID:   "summary_closed_2",
		Question:  "Closed question?",
		Options:   []models.PollOption{{ID: bson.NewObjectID(), Text: "Yes"}, {ID: bson.NewObjectID(), Text: "No"}},
		CreatorID: creatorA,
		Status:    models.PollStatusClosed,
		CreatedAt: now.Add(-2 * time.Hour),
		UpdatedAt: now.Add(-90 * time.Minute),
	}
	past := now.Add(-5 * time.Minute)
	expiredPoll := &models.Poll{
		ID:        bson.NewObjectID(),
		ShareID:   "summary_expired_3",
		Question:  "Expired question?",
		Options:   []models.PollOption{{ID: bson.NewObjectID(), Text: "X"}, {ID: bson.NewObjectID(), Text: "Y"}},
		CreatorID: creatorA,
		Status:    models.PollStatusOpen,
		ExpiresAt: &past,
		CreatedAt: now.Add(-3 * time.Hour),
		UpdatedAt: now.Add(-3 * time.Hour),
	}
	otherUserPoll := &models.Poll{
		ID:        bson.NewObjectID(),
		ShareID:   "summary_other_user",
		Question:  "Other user poll?",
		Options:   []models.PollOption{{ID: bson.NewObjectID(), Text: "1"}, {ID: bson.NewObjectID(), Text: "2"}},
		CreatorID: creatorB,
		Status:    models.PollStatusOpen,
		CreatedAt: now,
		UpdatedAt: now,
	}

	_ = pollRepo.Create(context.Background(), activePoll)
	_ = pollRepo.Create(context.Background(), closedPoll)
	_ = pollRepo.Create(context.Background(), expiredPoll)
	_ = pollRepo.Create(context.Background(), otherUserPoll)

	_ = voteRepo.Create(context.Background(), &models.Vote{PollID: activePoll.ID, OptionID: opt1, VoterIdentifierHash: "v1"})
	_ = voteRepo.Create(context.Background(), &models.Vote{PollID: activePoll.ID, OptionID: opt2, VoterIdentifierHash: "v2"})
	_ = voteRepo.Create(context.Background(), &models.Vote{PollID: closedPoll.ID, OptionID: closedPoll.Options[0].ID, VoterIdentifierHash: "v3"})
	// Vote on Creator B's poll must not leak into Creator A's total votes.
	_ = voteRepo.Create(context.Background(), &models.Vote{PollID: otherUserPoll.ID, OptionID: otherUserPoll.Options[0].ID, VoterIdentifierHash: "v4"})

	summary, err := svc.GetSummary(context.Background(), creatorA.Hex())
	if err != nil {
		t.Fatalf("GetSummary failed: %v", err)
	}

	if summary.TotalPolls != 3 {
		t.Errorf("expected TotalPolls=3, got %d", summary.TotalPolls)
	}
	if summary.ActivePolls != 1 {
		t.Errorf("expected ActivePolls=1, got %d", summary.ActivePolls)
	}
	if summary.ClosedPolls != 2 {
		t.Errorf("expected ClosedPolls=2 (1 closed + 1 expired), got %d", summary.ClosedPolls)
	}
	if summary.TotalVotes != 3 {
		t.Errorf("expected TotalVotes=3, got %d", summary.TotalVotes)
	}
	if len(summary.RecentPolls) != 3 {
		t.Fatalf("expected 3 recent polls, got %d", len(summary.RecentPolls))
	}
	if summary.RecentPolls[0].ID != activePoll.ID.Hex() || summary.RecentPolls[0].TotalVotes != 2 {
		t.Errorf("unexpected first recent poll: %+v", summary.RecentPolls[0])
	}
	if !summary.RecentPolls[2].IsExpired || summary.RecentPolls[2].Status != models.PollStatusClosed {
		t.Errorf("expected expired recent poll to show closed/expired: %+v", summary.RecentPolls[2])
	}
}
