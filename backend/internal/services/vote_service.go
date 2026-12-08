package services

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/repository"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/redis"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var (
	// ErrInvalidVoteOption indicates the submitted optionId does not belong to the poll.
	ErrInvalidVoteOption = errors.New("selected option does not belong to this poll")
	// ErrVoteOnClosedPoll indicates voting is disabled because the poll is closed or expired.
	ErrVoteOnClosedPoll = errors.New("this poll is closed and no longer accepting votes")
	// ErrDuplicateVote indicates the voter has already cast a vote on this poll.
	ErrDuplicateVote = errors.New("you have already voted on this poll")
)

// VoteService coordinates authoritative vote persistence, atomic Redis counters, and live broadcasts.
type VoteService interface {
	SubmitVote(ctx context.Context, shareID, optionID, rawVoterID string) (models.SubmitVoteResponse, error)
	GetResults(ctx context.Context, shareID, rawVoterID string) (models.PollResultsResponse, error)
	ResolvePollIDByShareID(ctx context.Context, shareID string) (string, error)
	GetPublicSnapshot(ctx context.Context, shareID string) (models.PollRealtimeEvent, error)
	ReconcileAndGetPublicSnapshot(ctx context.Context, shareID string) (models.PollRealtimeEvent, error)
	HashVoterIdentifier(rawVoterID string) string
}

type voteService struct {
	pollRepo        repository.PollRepository
	voteRepo        repository.VoteRepository
	voteCounters    redis.VoteCounterStore
	pubSub          redis.PubSubBroker
	voterHashSecret string
	now             func() time.Time
}

// NewVoteService constructs a VoteService with MongoDB persistence and Redis vote counters.
func NewVoteService(
	pollRepo repository.PollRepository,
	voteRepo repository.VoteRepository,
	voteCounters redis.VoteCounterStore,
	voterHashSecret string,
) VoteService {
	return NewVoteServiceWithPubSub(pollRepo, voteRepo, voteCounters, nil, voterHashSecret)
}

// NewVoteServiceWithPubSub constructs a VoteService configured with a Redis Pub/Sub broker
// to publish committed vote updates for connected WebSocket viewers.
func NewVoteServiceWithPubSub(
	pollRepo repository.PollRepository,
	voteRepo repository.VoteRepository,
	voteCounters redis.VoteCounterStore,
	pubSub redis.PubSubBroker,
	voterHashSecret string,
) VoteService {
	return &voteService{
		pollRepo:        pollRepo,
		voteRepo:        voteRepo,
		voteCounters:    voteCounters,
		pubSub:          pubSub,
		voterHashSecret: voterHashSecret,
		now:             func() time.Time { return time.Now().UTC() },
	}
}

func (s *voteService) HashVoterIdentifier(rawVoterID string) string {
	trimmed := strings.TrimSpace(rawVoterID)
	if trimmed == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(s.voterHashSecret))
	_, _ = mac.Write([]byte(trimmed))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *voteService) SubmitVote(
	ctx context.Context,
	shareID string,
	optionID string,
	rawVoterID string,
) (models.SubmitVoteResponse, error) {
	trimmedShareID := strings.TrimSpace(shareID)
	if !isValidShareIDFormat(trimmedShareID) {
		return models.SubmitVoteResponse{}, ErrPollNotFound
	}

	voterHash := s.HashVoterIdentifier(rawVoterID)
	if voterHash == "" {
		return models.SubmitVoteResponse{}, &ValidationError{Message: "Valid voter session is required"}
	}

	poll, err := s.pollRepo.FindByShareID(ctx, trimmedShareID)
	if err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return models.SubmitVoteResponse{}, ErrPollNotFound
		}
		return models.SubmitVoteResponse{}, fmt.Errorf("failed to load poll: %w", err)
	}

	now := s.now()
	if poll.EffectiveStatus(now) == models.PollStatusClosed {
		return models.SubmitVoteResponse{}, ErrVoteOnClosedPoll
	}

	selectedOptionID, err := findPollOptionObjectID(poll, optionID)
	if err != nil {
		return models.SubmitVoteResponse{}, err
	}

	// MongoDB is the authoritative persistent store and enforces uniqueness under concurrency.
	vote := &models.Vote{
		ID:                  bson.NewObjectID(),
		PollID:              poll.ID,
		OptionID:            selectedOptionID,
		VoterIdentifierHash: voterHash,
		CreatedAt:           now,
	}

	if createErr := s.voteRepo.Create(ctx, vote); createErr != nil {
		if errors.Is(createErr, repository.ErrDuplicateVote) {
			return models.SubmitVoteResponse{}, ErrDuplicateVote
		}
		return models.SubmitVoteResponse{}, fmt.Errorf("failed to persist vote: %w", createErr)
	}

	// Update Redis atomic counters only after MongoDB confirms persistence.
	shouldPublish := s.updateRedisAfterAcceptedVote(ctx, poll, selectedOptionID.Hex(), vote.ID.Hex())

	results, resErr := s.buildResults(ctx, poll, voterHash, selectedOptionID.Hex())
	if resErr != nil {
		return models.SubmitVoteResponse{}, resErr
	}

	if shouldPublish {
		s.publishVoteUpdate(ctx, poll, results)
	}

	return models.SubmitVoteResponse{
		Message: "Vote recorded successfully",
		Results: results,
	}, nil
}

func (s *voteService) GetResults(
	ctx context.Context,
	shareID string,
	rawVoterID string,
) (models.PollResultsResponse, error) {
	poll, err := s.loadPollByShareID(ctx, shareID)
	if err != nil {
		return models.PollResultsResponse{}, err
	}

	voterHash := s.HashVoterIdentifier(rawVoterID)
	return s.buildResults(ctx, poll, voterHash, "")
}

func (s *voteService) ResolvePollIDByShareID(ctx context.Context, shareID string) (string, error) {
	poll, err := s.loadPollByShareID(ctx, shareID)
	if err != nil {
		return "", err
	}
	return poll.ID.Hex(), nil
}

func (s *voteService) GetPublicSnapshot(
	ctx context.Context,
	shareID string,
) (models.PollRealtimeEvent, error) {
	poll, err := s.loadPollByShareID(ctx, shareID)
	if err != nil {
		return models.PollRealtimeEvent{}, err
	}

	optionIDs := extractOptionIDs(poll)
	counts, err := s.resolveCounts(ctx, poll, optionIDs)
	if err != nil {
		return models.PollRealtimeEvent{}, err
	}

	return s.buildPublicEvent(models.RealtimeEventSnapshot, poll, counts), nil
}

func (s *voteService) ReconcileAndGetPublicSnapshot(
	ctx context.Context,
	shareID string,
) (models.PollRealtimeEvent, error) {
	poll, err := s.loadPollByShareID(ctx, shareID)
	if err != nil {
		return models.PollRealtimeEvent{}, err
	}

	counts, err := s.reconcileFromMongoDB(ctx, poll, "")
	if err != nil {
		return models.PollRealtimeEvent{}, err
	}

	return s.buildPublicEvent(models.RealtimeEventSnapshot, poll, counts), nil
}

func (s *voteService) loadPollByShareID(ctx context.Context, shareID string) (*models.Poll, error) {
	trimmedShareID := strings.TrimSpace(shareID)
	if !isValidShareIDFormat(trimmedShareID) {
		return nil, ErrPollNotFound
	}

	poll, err := s.pollRepo.FindByShareID(ctx, trimmedShareID)
	if err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return nil, ErrPollNotFound
		}
		return nil, fmt.Errorf("failed to load poll: %w", err)
	}
	return poll, nil
}

func (s *voteService) updateRedisAfterAcceptedVote(
	ctx context.Context,
	poll *models.Poll,
	optionIDHex string,
	voteIDHex string,
) bool {
	if s.voteCounters == nil {
		return true
	}

	res, err := s.voteCounters.RecordVote(ctx, poll.ID.Hex(), optionIDHex, voteIDHex)
	if err != nil {
		log.Printf("warning: failed to update Redis vote counter (MongoDB vote preserved): %v", err)
		return true
	}

	if !res.Initialized {
		if _, recErr := s.reconcileFromMongoDB(ctx, poll, voteIDHex); recErr != nil {
			log.Printf("warning: failed to reconcile Redis vote counters from MongoDB: %v", recErr)
		}
		return true
	}

	return res.Incremented
}

func (s *voteService) publishVoteUpdate(
	ctx context.Context,
	poll *models.Poll,
	results models.PollResultsResponse,
) {
	if s.pubSub == nil || poll == nil {
		return
	}

	event := models.PollRealtimeEvent{
		Type:       models.RealtimeEventVoteUpdate,
		PollID:     poll.ID.Hex(),
		ShareID:    poll.ShareID,
		Question:   poll.Question,
		Status:     results.Status,
		IsExpired:  results.IsExpired,
		TotalVotes: results.TotalVotes,
		Options:    results.Options,
		Timestamp:  s.now(),
	}

	payload, err := json.Marshal(event)
	if err != nil {
		log.Printf("warning: failed to marshal live vote update event: %v", err)
		return
	}

	pubCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	channel := redis.PollUpdatesChannel(poll.ID.Hex())
	if err := s.pubSub.Publish(pubCtx, channel, payload); err != nil {
		log.Printf("warning: failed to publish vote update to Redis channel %s: %v", channel, err)
	}
}

func (s *voteService) buildPublicEvent(
	eventType string,
	poll *models.Poll,
	counts map[string]int64,
) models.PollRealtimeEvent {
	var totalVotes int64
	for _, opt := range poll.Options {
		totalVotes += counts[opt.ID.Hex()]
	}

	optionResults := make([]models.OptionResultResponse, 0, len(poll.Options))
	for _, opt := range poll.Options {
		optID := opt.ID.Hex()
		optVotes := counts[optID]
		pct := 0.0
		if totalVotes > 0 {
			pct = math.Round((float64(optVotes)/float64(totalVotes))*1000) / 10
		}
		optionResults = append(optionResults, models.OptionResultResponse{
			OptionID:   optID,
			Text:       opt.Text,
			Votes:      optVotes,
			Percentage: pct,
		})
	}

	now := s.now()
	return models.PollRealtimeEvent{
		Type:       eventType,
		PollID:     poll.ID.Hex(),
		ShareID:    poll.ShareID,
		Question:   poll.Question,
		Status:     poll.EffectiveStatus(now),
		IsExpired:  poll.IsExpiredAt(now),
		TotalVotes: totalVotes,
		Options:    optionResults,
		Timestamp:  now,
	}
}

func (s *voteService) buildResults(
	ctx context.Context,
	poll *models.Poll,
	voterHash string,
	knownVotedOptionID string,
) (models.PollResultsResponse, error) {
	optionIDs := extractOptionIDs(poll)
	counts, err := s.resolveCounts(ctx, poll, optionIDs)
	if err != nil {
		return models.PollResultsResponse{}, err
	}

	hasVoted := knownVotedOptionID != ""
	votedOptionID := knownVotedOptionID
	if !hasVoted && voterHash != "" {
		existingVote, findErr := s.voteRepo.FindByPollAndVoter(ctx, poll.ID, voterHash)
		if findErr == nil && existingVote != nil {
			hasVoted = true
			votedOptionID = existingVote.OptionID.Hex()
		} else if findErr != nil && !errors.Is(findErr, repository.ErrVoteNotFound) {
			return models.PollResultsResponse{}, fmt.Errorf("failed to check voter status: %w", findErr)
		}
	}

	var totalVotes int64
	for _, opt := range poll.Options {
		totalVotes += counts[opt.ID.Hex()]
	}

	optionResults := make([]models.OptionResultResponse, 0, len(poll.Options))
	for _, opt := range poll.Options {
		optID := opt.ID.Hex()
		optVotes := counts[optID]
		pct := 0.0
		if totalVotes > 0 {
			pct = math.Round((float64(optVotes)/float64(totalVotes))*1000) / 10
		}
		optionResults = append(optionResults, models.OptionResultResponse{
			OptionID:   optID,
			Text:       opt.Text,
			Votes:      optVotes,
			Percentage: pct,
		})
	}

	now := s.now()
	return models.PollResultsResponse{
		ShareID:       poll.ShareID,
		Question:      poll.Question,
		Status:        poll.EffectiveStatus(now),
		IsExpired:     poll.IsExpiredAt(now),
		TotalVotes:    totalVotes,
		Options:       optionResults,
		HasVoted:      hasVoted,
		VotedOptionID: votedOptionID,
	}, nil
}

func (s *voteService) resolveCounts(
	ctx context.Context,
	poll *models.Poll,
	optionIDs []string,
) (map[string]int64, error) {
	if s.voteCounters != nil {
		counts, initialized, err := s.voteCounters.GetOptionCounts(ctx, poll.ID.Hex(), optionIDs)
		if err == nil && initialized {
			return counts, nil
		}
		if err != nil {
			log.Printf("warning: Redis GetOptionCounts unavailable, falling back to MongoDB: %v", err)
			return s.voteRepo.AggregateCountsByPoll(ctx, poll.ID)
		}
		return s.reconcileFromMongoDB(ctx, poll, "")
	}

	return s.voteRepo.AggregateCountsByPoll(ctx, poll.ID)
}

func (s *voteService) reconcileFromMongoDB(
	ctx context.Context,
	poll *models.Poll,
	countedVoteID string,
) (map[string]int64, error) {
	counts, err := s.voteRepo.AggregateCountsByPoll(ctx, poll.ID)
	if err != nil {
		return nil, err
	}

	if s.voteCounters != nil {
		optionIDs := extractOptionIDs(poll)
		if recErr := s.voteCounters.ReconcilePollCounts(ctx, poll.ID.Hex(), optionIDs, counts, countedVoteID); recErr != nil {
			log.Printf("warning: failed to persist reconciled counts to Redis: %v", recErr)
		}
	}

	return counts, nil
}

func findPollOptionObjectID(poll *models.Poll, rawOptionID string) (bson.ObjectID, error) {
	targetID, err := bson.ObjectIDFromHex(strings.TrimSpace(rawOptionID))
	if err != nil {
		return bson.ObjectID{}, ErrInvalidVoteOption
	}

	for _, opt := range poll.Options {
		if opt.ID == targetID {
			return opt.ID, nil
		}
	}
	return bson.ObjectID{}, ErrInvalidVoteOption
}

func extractOptionIDs(poll *models.Poll) []string {
	ids := make([]string, 0, len(poll.Options))
	for _, opt := range poll.Options {
		ids = append(ids, opt.ID.Hex())
	}
	return ids
}
