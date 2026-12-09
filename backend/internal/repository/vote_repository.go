package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const votesCollectionName = "votes"

var (
	// ErrDuplicateVote indicates the voter has already cast a vote on this poll.
	ErrDuplicateVote = errors.New("you have already voted on this poll")
	// ErrVoteNotFound indicates no existing vote was found for the given poll and voter.
	ErrVoteNotFound = errors.New("vote not found")
)

// VoteRepository defines authoritative MongoDB persistence operations for votes.
type VoteRepository interface {
	EnsureIndexes(ctx context.Context) error
	Create(ctx context.Context, vote *models.Vote) error
	FindByPollAndVoter(ctx context.Context, pollID bson.ObjectID, voterHash string) (*models.Vote, error)
	AggregateCountsByPoll(ctx context.Context, pollID bson.ObjectID) (map[string]int64, error)
	AggregateTotalsByPolls(ctx context.Context, pollIDs []bson.ObjectID) (map[string]int64, error)
}

type mongoVoteRepository struct {
	collection *mongo.Collection
}

// NewMongoVoteRepository creates a MongoDB-backed VoteRepository.
func NewMongoVoteRepository(db *mongo.Database) VoteRepository {
	return &mongoVoteRepository{
		collection: db.Collection(votesCollectionName),
	}
}

func (r *mongoVoteRepository) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "pollId", Value: 1},
				{Key: "voterIdentifierHash", Value: 1},
			},
			Options: options.Index().
				SetUnique(true).
				SetName("idx_votes_poll_voter_unique"),
		},
		{
			Keys: bson.D{
				{Key: "pollId", Value: 1},
				{Key: "optionId", Value: 1},
			},
			Options: options.Index().
				SetName("idx_votes_poll_option"),
		},
	}

	if _, err := r.collection.Indexes().CreateMany(ctx, indexes); err != nil {
		return fmt.Errorf("failed to create vote indexes: %w", err)
	}
	return nil
}

func (r *mongoVoteRepository) Create(ctx context.Context, vote *models.Vote) error {
	if vote == nil {
		return errors.New("vote cannot be nil")
	}

	if vote.ID.IsZero() {
		vote.ID = bson.NewObjectID()
	}
	if vote.CreatedAt.IsZero() {
		vote.CreatedAt = time.Now().UTC()
	}

	if _, err := r.collection.InsertOne(ctx, vote); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrDuplicateVote
		}
		return fmt.Errorf("failed to insert vote: %w", err)
	}
	return nil
}

func (r *mongoVoteRepository) FindByPollAndVoter(
	ctx context.Context,
	pollID bson.ObjectID,
	voterHash string,
) (*models.Vote, error) {
	if pollID.IsZero() || voterHash == "" {
		return nil, ErrVoteNotFound
	}

	filter := bson.D{
		{Key: "pollId", Value: pollID},
		{Key: "voterIdentifierHash", Value: voterHash},
	}

	var vote models.Vote
	err := r.collection.FindOne(ctx, filter).Decode(&vote)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrVoteNotFound
		}
		return nil, fmt.Errorf("failed to query voter record: %w", err)
	}
	return &vote, nil
}

func (r *mongoVoteRepository) AggregateCountsByPoll(
	ctx context.Context,
	pollID bson.ObjectID,
) (map[string]int64, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.D{{Key: "pollId", Value: pollID}}}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: "$optionId"},
			{Key: "count", Value: bson.D{{Key: "$sum", Value: 1}}},
		}}},
	}

	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, fmt.Errorf("failed to aggregate poll votes: %w", err)
	}
	defer cursor.Close(ctx)

	type aggRow struct {
		OptionID bson.ObjectID `bson:"_id"`
		Count    int64         `bson:"count"`
	}

	counts := make(map[string]int64)
	for cursor.Next(ctx) {
		var row aggRow
		if decodeErr := cursor.Decode(&row); decodeErr != nil {
			return nil, fmt.Errorf("failed to decode aggregated vote row: %w", decodeErr)
		}
		counts[row.OptionID.Hex()] = row.Count
	}

	if err := cursor.Err(); err != nil {
		return nil, fmt.Errorf("vote aggregation cursor error: %w", err)
	}

	return counts, nil
}

func (r *mongoVoteRepository) AggregateTotalsByPolls(
	ctx context.Context,
	pollIDs []bson.ObjectID,
) (map[string]int64, error) {
	totals := make(map[string]int64, len(pollIDs))
	if len(pollIDs) == 0 {
		return totals, nil
	}

	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.D{{Key: "pollId", Value: bson.D{{Key: "$in", Value: pollIDs}}}}}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: "$pollId"},
			{Key: "count", Value: bson.D{{Key: "$sum", Value: 1}}},
		}}},
	}

	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, fmt.Errorf("failed to aggregate vote totals by poll: %w", err)
	}
	defer cursor.Close(ctx)

	type aggRow struct {
		PollID bson.ObjectID `bson:"_id"`
		Count  int64         `bson:"count"`
	}

	for cursor.Next(ctx) {
		var row aggRow
		if decodeErr := cursor.Decode(&row); decodeErr != nil {
			return nil, fmt.Errorf("failed to decode poll vote total row: %w", decodeErr)
		}
		totals[row.PollID.Hex()] = row.Count
	}

	if err := cursor.Err(); err != nil {
		return nil, fmt.Errorf("poll vote totals cursor error: %w", err)
	}

	return totals, nil
}
