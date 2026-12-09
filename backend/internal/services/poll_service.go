package services

import (
	"context"
	"crypto/rand"
	"encoding/base64"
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

const (
	minPollQuestionLength = 5
	maxPollQuestionLength = 280
	maxPollDescLength     = 1000
	minPollOptionsCount   = 2
	maxPollOptionsCount   = 10
	maxPollOptionLength   = 120
	shareIDByteLength     = 16
	defaultPollPage       = 1
	defaultPollLimit      = 10
	maxPollLimit          = 50
)

var (
	// ErrPollNotFound indicates the requested poll does not exist.
	ErrPollNotFound = errors.New("poll not found")
	// ErrPollForbidden indicates the authenticated user does not own the poll.
	ErrPollForbidden = errors.New("you do not have permission to access or modify this poll")
	// ErrPollClosed indicates a closed or expired poll cannot be modified.
	ErrPollClosed = errors.New("closed or expired polls cannot be modified")
	// ErrPollActiveDeleteBlocked indicates an active open poll must be closed or expired before deletion.
	ErrPollActiveDeleteBlocked = errors.New("only closed or expired polls can be deleted")
)

// PollService encapsulates business rules and authorization for polls.
type PollService interface {
	Create(ctx context.Context, creatorID string, req models.CreatePollRequest) (models.PollResponse, error)
	ListMine(ctx context.Context, creatorID string, page, limit int) (models.PollListResponse, error)
	GetSummary(ctx context.Context, creatorID string) (models.PollSummaryResponse, error)
	GetByID(ctx context.Context, pollID, requesterID string) (models.PollResponse, error)
	GetByShareID(ctx context.Context, shareID string) (models.PublicPollResponse, error)
	Update(ctx context.Context, pollID, requesterID string, req models.UpdatePollRequest) (models.PollResponse, error)
	Close(ctx context.Context, pollID, requesterID string) (models.PollResponse, error)
	Delete(ctx context.Context, pollID, requesterID string) error
}

type pollService struct {
	repo         repository.PollRepository
	voteRepo     repository.VoteRepository
	voteCounters redis.VoteCounterStore
	now          func() time.Time
}

// NewPollService constructs a PollService backed by PollRepository.
func NewPollService(repo repository.PollRepository) PollService {
	return NewPollServiceWithDependencies(repo, nil, nil)
}

// NewPollServiceWithVotes constructs a PollService with VoteRepository access for dashboard vote summaries.
func NewPollServiceWithVotes(repo repository.PollRepository, voteRepo repository.VoteRepository) PollService {
	return NewPollServiceWithDependencies(repo, voteRepo, nil)
}

// NewPollServiceWithDependencies constructs a PollService with dashboard summary and Redis cleanup support.
func NewPollServiceWithDependencies(
	repo repository.PollRepository,
	voteRepo repository.VoteRepository,
	voteCounters redis.VoteCounterStore,
) PollService {
	return &pollService{
		repo:         repo,
		voteRepo:     voteRepo,
		voteCounters: voteCounters,
		now:          func() time.Time { return time.Now().UTC() },
	}
}

func (s *pollService) Create(
	ctx context.Context,
	creatorID string,
	req models.CreatePollRequest,
) (models.PollResponse, error) {
	creatorObjID, err := bson.ObjectIDFromHex(strings.TrimSpace(creatorID))
	if err != nil {
		return models.PollResponse{}, &ValidationError{Message: "Invalid authenticated user identifier"}
	}

	question, err := validateQuestion(req.Question)
	if err != nil {
		return models.PollResponse{}, err
	}

	description, err := validateDescription(req.Description)
	if err != nil {
		return models.PollResponse{}, err
	}

	options, err := validateAndBuildOptions(req.Options)
	if err != nil {
		return models.PollResponse{}, err
	}

	now := s.now()
	expiresAt, err := parseFutureExpiration(req.ExpiresAt, now)
	if err != nil {
		return models.PollResponse{}, err
	}

	var created *models.Poll
	for attempt := 0; attempt < 3; attempt++ {
		shareID, genErr := generateShareID()
		if genErr != nil {
			return models.PollResponse{}, fmt.Errorf("failed to generate share ID: %w", genErr)
		}

		poll := &models.Poll{
			ID:          bson.NewObjectID(),
			ShareID:     shareID,
			Question:    question,
			Description: description,
			Options:     options,
			CreatorID:   creatorObjID,
			Status:      models.PollStatusOpen,
			CreatedAt:   now,
			UpdatedAt:   now,
			ExpiresAt:   expiresAt,
		}

		if createErr := s.repo.Create(ctx, poll); createErr != nil {
			if errors.Is(createErr, repository.ErrDuplicateShareID) {
				continue
			}
			return models.PollResponse{}, fmt.Errorf("failed to persist poll: %w", createErr)
		}

		created = poll
		break
	}

	if created == nil {
		return models.PollResponse{}, errors.New("unable to allocate unique poll share ID")
	}

	return created.ToResponse(now), nil
}

func (s *pollService) ListMine(
	ctx context.Context,
	creatorID string,
	page int,
	limit int,
) (models.PollListResponse, error) {
	if page <= 0 {
		page = defaultPollPage
	}
	if limit <= 0 {
		limit = defaultPollLimit
	}
	if limit > maxPollLimit {
		return models.PollListResponse{}, &ValidationError{
			Message: fmt.Sprintf("Page limit cannot exceed %d", maxPollLimit),
		}
	}

	polls, total, err := s.repo.ListByCreator(ctx, creatorID, page, limit)
	if err != nil {
		return models.PollListResponse{}, fmt.Errorf("failed to list user polls: %w", err)
	}

	now := s.now()
	items := make([]models.PollResponse, 0, len(polls))
	for i := range polls {
		items = append(items, polls[i].ToResponse(now))
	}

	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(limit)))
	}

	return models.PollListResponse{
		Polls:      items,
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

func (s *pollService) GetSummary(ctx context.Context, creatorID string) (models.PollSummaryResponse, error) {
	if _, err := bson.ObjectIDFromHex(strings.TrimSpace(creatorID)); err != nil {
		return models.PollSummaryResponse{}, &ValidationError{Message: "Invalid authenticated user identifier"}
	}

	polls, err := s.repo.ListAllByCreator(ctx, creatorID)
	if err != nil {
		return models.PollSummaryResponse{}, fmt.Errorf("failed to load poll summary: %w", err)
	}

	now := s.now()
	var activePolls, closedPolls int64
	pollIDs := make([]bson.ObjectID, 0, len(polls))
	for _, p := range polls {
		pollIDs = append(pollIDs, p.ID)
		if p.EffectiveStatus(now) == models.PollStatusOpen {
			activePolls++
		} else {
			closedPolls++
		}
	}

	voteTotals := make(map[string]int64, len(polls))
	if s.voteRepo != nil && len(pollIDs) > 0 {
		voteTotals, err = s.voteRepo.AggregateTotalsByPolls(ctx, pollIDs)
		if err != nil {
			return models.PollSummaryResponse{}, fmt.Errorf("failed to aggregate poll vote summary: %w", err)
		}
	}

	var totalVotes int64
	for _, p := range polls {
		totalVotes += voteTotals[p.ID.Hex()]
	}

	const maxRecent = 5
	recentLimit := len(polls)
	if recentLimit > maxRecent {
		recentLimit = maxRecent
	}

	recentPolls := make([]models.RecentPollSummary, 0, recentLimit)
	for i := 0; i < recentLimit; i++ {
		p := polls[i]
		recentPolls = append(recentPolls, models.RecentPollSummary{
			ID:          p.ID.Hex(),
			ShareID:     p.ShareID,
			Question:    p.Question,
			Status:      p.EffectiveStatus(now),
			IsExpired:   p.IsExpiredAt(now),
			OptionCount: len(p.Options),
			TotalVotes:  voteTotals[p.ID.Hex()],
			CreatedAt:   p.CreatedAt,
			ExpiresAt:   p.ExpiresAt,
		})
	}

	return models.PollSummaryResponse{
		TotalPolls:  int64(len(polls)),
		ActivePolls: activePolls,
		ClosedPolls: closedPolls,
		TotalVotes:  totalVotes,
		RecentPolls: recentPolls,
	}, nil
}

func (s *pollService) GetByID(ctx context.Context, pollID, requesterID string) (models.PollResponse, error) {
	poll, err := s.loadOwnedPoll(ctx, pollID, requesterID)
	if err != nil {
		return models.PollResponse{}, err
	}
	return poll.ToResponse(s.now()), nil
}

func (s *pollService) GetByShareID(ctx context.Context, shareID string) (models.PublicPollResponse, error) {
	trimmed := strings.TrimSpace(shareID)
	if !isValidShareIDFormat(trimmed) {
		return models.PublicPollResponse{}, ErrPollNotFound
	}

	poll, err := s.repo.FindByShareID(ctx, trimmed)
	if err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return models.PublicPollResponse{}, ErrPollNotFound
		}
		return models.PublicPollResponse{}, fmt.Errorf("failed to load shared poll: %w", err)
	}

	return poll.ToPublicResponse(s.now()), nil
}

func (s *pollService) Update(
	ctx context.Context,
	pollID string,
	requesterID string,
	req models.UpdatePollRequest,
) (models.PollResponse, error) {
	if req.Question == nil && req.Description == nil && req.Options == nil && req.ExpiresAt == nil && !req.ClearExpiresAt {
		return models.PollResponse{}, &ValidationError{Message: "At least one poll field must be provided to update"}
	}

	poll, err := s.loadOwnedPoll(ctx, pollID, requesterID)
	if err != nil {
		return models.PollResponse{}, err
	}

	now := s.now()
	if poll.EffectiveStatus(now) == models.PollStatusClosed {
		return models.PollResponse{}, ErrPollClosed
	}

	if req.Question != nil {
		q, qErr := validateQuestion(*req.Question)
		if qErr != nil {
			return models.PollResponse{}, qErr
		}
		poll.Question = q
	}

	if req.Description != nil {
		d, dErr := validateDescription(*req.Description)
		if dErr != nil {
			return models.PollResponse{}, dErr
		}
		poll.Description = d
	}

	if req.Options != nil {
		opts, oErr := validateAndBuildOptions(*req.Options)
		if oErr != nil {
			return models.PollResponse{}, oErr
		}
		poll.Options = opts
	}

	if req.ClearExpiresAt {
		poll.ExpiresAt = nil
	} else if req.ExpiresAt != nil {
		exp, expErr := parseFutureExpiration(req.ExpiresAt, now)
		if expErr != nil {
			return models.PollResponse{}, expErr
		}
		poll.ExpiresAt = exp
	}

	poll.UpdatedAt = now
	if updateErr := s.repo.Update(ctx, poll); updateErr != nil {
		if errors.Is(updateErr, repository.ErrPollNotFound) {
			return models.PollResponse{}, ErrPollNotFound
		}
		return models.PollResponse{}, fmt.Errorf("failed to update poll: %w", updateErr)
	}

	return poll.ToResponse(now), nil
}

func (s *pollService) Close(ctx context.Context, pollID, requesterID string) (models.PollResponse, error) {
	poll, err := s.loadOwnedPoll(ctx, pollID, requesterID)
	if err != nil {
		return models.PollResponse{}, err
	}

	now := s.now()
	if poll.Status == models.PollStatusClosed {
		return poll.ToResponse(now), nil
	}

	closed, err := s.repo.Close(ctx, poll.ID.Hex(), requesterID, now)
	if err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return models.PollResponse{}, ErrPollNotFound
		}
		return models.PollResponse{}, fmt.Errorf("failed to close poll: %w", err)
	}

	return closed.ToResponse(now), nil
}

func (s *pollService) Delete(ctx context.Context, pollID, requesterID string) error {
	poll, err := s.loadOwnedPoll(ctx, pollID, requesterID)
	if err != nil {
		return err
	}

	now := s.now()
	if poll.EffectiveStatus(now) != models.PollStatusClosed {
		return ErrPollActiveDeleteBlocked
	}

	if _, delErr := s.repo.SoftDelete(ctx, poll.ID.Hex(), requesterID, now); delErr != nil {
		if errors.Is(delErr, repository.ErrPollNotFound) {
			return ErrPollNotFound
		}
		return fmt.Errorf("failed to delete poll: %w", delErr)
	}

	if s.voteCounters != nil {
		optionIDs := extractOptionIDs(poll)
		if redisErr := s.voteCounters.DeletePollCounters(ctx, poll.ID.Hex(), optionIDs); redisErr != nil {
			log.Printf("warning: failed to clean up Redis counters for deleted poll %s (MongoDB soft delete preserved): %v", poll.ID.Hex(), redisErr)
		}
	}

	return nil
}

func (s *pollService) loadOwnedPoll(ctx context.Context, pollID, requesterID string) (*models.Poll, error) {
	poll, err := s.repo.FindByID(ctx, pollID)
	if err != nil {
		if errors.Is(err, repository.ErrPollNotFound) {
			return nil, ErrPollNotFound
		}
		return nil, fmt.Errorf("failed to fetch poll: %w", err)
	}

	if poll.CreatorID.Hex() != strings.TrimSpace(requesterID) {
		return nil, ErrPollForbidden
	}

	return poll, nil
}

func validateQuestion(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) < minPollQuestionLength || len(trimmed) > maxPollQuestionLength {
		return "", &ValidationError{
			Message: fmt.Sprintf("Poll question must be between %d and %d characters", minPollQuestionLength, maxPollQuestionLength),
		}
	}
	return trimmed, nil
}

func validateDescription(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > maxPollDescLength {
		return "", &ValidationError{
			Message: fmt.Sprintf("Poll description must not exceed %d characters", maxPollDescLength),
		}
	}
	return trimmed, nil
}

func validateAndBuildOptions(rawOptions []string) ([]models.PollOption, error) {
	if len(rawOptions) < minPollOptionsCount || len(rawOptions) > maxPollOptionsCount {
		return nil, &ValidationError{
			Message: fmt.Sprintf("A poll must have between %d and %d options", minPollOptionsCount, maxPollOptionsCount),
		}
	}

	seen := make(map[string]struct{}, len(rawOptions))
	options := make([]models.PollOption, 0, len(rawOptions))

	for _, raw := range rawOptions {
		text := strings.TrimSpace(raw)
		if text == "" {
			return nil, &ValidationError{Message: "Answer options cannot be empty"}
		}
		if len(text) > maxPollOptionLength {
			return nil, &ValidationError{
				Message: fmt.Sprintf("Each answer option must not exceed %d characters", maxPollOptionLength),
			}
		}

		key := strings.ToLower(text)
		if _, exists := seen[key]; exists {
			return nil, &ValidationError{Message: "Duplicate answer options are not allowed"}
		}
		seen[key] = struct{}{}

		options = append(options, models.PollOption{
			ID:   bson.NewObjectID(),
			Text: text,
		})
	}

	return options, nil
}

func parseFutureExpiration(raw *string, now time.Time) (*time.Time, error) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}

	parsed, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return nil, &ValidationError{Message: "Expiration date must be a valid RFC3339 timestamp"}
	}
	utc := parsed.UTC()
	if !utc.After(now) {
		return nil, &ValidationError{Message: "Expiration date must be in the future"}
	}
	return &utc, nil
}

func generateShareID() (string, error) {
	buf := make([]byte, shareIDByteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func isValidShareIDFormat(shareID string) bool {
	if len(shareID) < 8 || len(shareID) > 64 {
		return false
	}
	for _, r := range shareID {
		isValidChar := (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '-' || r == '_'
		if !isValidChar {
			return false
		}
	}
	return true
}
