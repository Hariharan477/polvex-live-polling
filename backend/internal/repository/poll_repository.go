package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const pollsCollectionName = "polls"

var (
	// ErrPollNotFound indicates that no matching poll document exists.
	ErrPollNotFound = errors.New("poll not found")
	// ErrDuplicateShareID indicates a shareId collision.
	ErrDuplicateShareID = errors.New("share ID already exists")
)

// PollRepository defines MongoDB persistence operations for Poll entities.
type PollRepository interface {
	EnsureIndexes(ctx context.Context) error
	Create(ctx context.Context, poll *models.Poll) error
	FindByID(ctx context.Context, id string) (*models.Poll, error)
	FindByShareID(ctx context.Context, shareID string) (*models.Poll, error)
	ListByCreator(ctx context.Context, creatorID string, page, limit int) ([]models.Poll, int64, error)
	ListAllByCreator(ctx context.Context, creatorID string) ([]models.Poll, error)
	Update(ctx context.Context, poll *models.Poll) error
	Close(ctx context.Context, pollID, creatorID string, updatedAt time.Time) (*models.Poll, error)
	SoftDelete(ctx context.Context, pollID, creatorID string, deletedAt time.Time) (*models.Poll, error)
}

type mongoPollRepository struct {
	collection *mongo.Collection
}

// NewMongoPollRepository creates a MongoDB-backed PollRepository.
func NewMongoPollRepository(db *mongo.Database) PollRepository {
	return &mongoPollRepository{
		collection: db.Collection(pollsCollectionName),
	}
}

func (r *mongoPollRepository) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{
			Keys: bson.D{{Key: "shareId", Value: 1}},
			Options: options.Index().
				SetUnique(true).
				SetName("idx_polls_share_id_unique"),
		},
		{
			Keys: bson.D{
				{Key: "creatorId", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().
				SetName("idx_polls_creator_created_at"),
		},
		{
			Keys: bson.D{
				{Key: "creatorId", Value: 1},
				{Key: "deletedAt", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().
				SetName("idx_polls_creator_active_created_at"),
		},
		{
			Keys: bson.D{{Key: "expiresAt", Value: 1}},
			Options: options.Index().
				SetSparse(true).
				SetName("idx_polls_expires_at"),
		},
	}

	if _, err := r.collection.Indexes().CreateMany(ctx, indexes); err != nil {
		return fmt.Errorf("failed to create poll indexes: %w", err)
	}
	return nil
}

func (r *mongoPollRepository) Create(ctx context.Context, poll *models.Poll) error {
	if poll == nil {
		return errors.New("poll cannot be nil")
	}

	if poll.ID.IsZero() {
		poll.ID = bson.NewObjectID()
	}

	if _, err := r.collection.InsertOne(ctx, poll); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrDuplicateShareID
		}
		return fmt.Errorf("failed to insert poll: %w", err)
	}
	return nil
}

func (r *mongoPollRepository) FindByID(ctx context.Context, id string) (*models.Poll, error) {
	objectID, err := bson.ObjectIDFromHex(strings.TrimSpace(id))
	if err != nil {
		return nil, ErrPollNotFound
	}

	var poll models.Poll
	filter := bson.D{
		{Key: "_id", Value: objectID},
		{Key: "deletedAt", Value: nil},
	}
	err = r.collection.FindOne(ctx, filter).Decode(&poll)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrPollNotFound
		}
		return nil, fmt.Errorf("failed to find poll by id: %w", err)
	}
	return &poll, nil
}

func (r *mongoPollRepository) FindByShareID(ctx context.Context, shareID string) (*models.Poll, error) {
	trimmed := strings.TrimSpace(shareID)
	if trimmed == "" {
		return nil, ErrPollNotFound
	}

	var poll models.Poll
	filter := bson.D{
		{Key: "shareId", Value: trimmed},
		{Key: "deletedAt", Value: nil},
	}
	err := r.collection.FindOne(ctx, filter).Decode(&poll)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrPollNotFound
		}
		return nil, fmt.Errorf("failed to find poll by shareId: %w", err)
	}
	return &poll, nil
}

func (r *mongoPollRepository) ListByCreator(
	ctx context.Context,
	creatorID string,
	page int,
	limit int,
) ([]models.Poll, int64, error) {
	creatorObjID, err := bson.ObjectIDFromHex(strings.TrimSpace(creatorID))
	if err != nil {
		return []models.Poll{}, 0, nil
	}

	filter := bson.D{
		{Key: "creatorId", Value: creatorObjID},
		{Key: "deletedAt", Value: nil},
	}

	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count creator polls: %w", err)
	}
	if total == 0 {
		return []models.Poll{}, 0, nil
	}

	skip := int64((page - 1) * limit)
	findOpts := options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(limit))

	cursor, err := r.collection.Find(ctx, filter, findOpts)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query creator polls: %w", err)
	}
	defer cursor.Close(ctx)

	var polls []models.Poll
	if err := cursor.All(ctx, &polls); err != nil {
		return nil, 0, fmt.Errorf("failed to decode creator polls: %w", err)
	}
	if polls == nil {
		polls = []models.Poll{}
	}

	return polls, total, nil
}

func (r *mongoPollRepository) ListAllByCreator(
	ctx context.Context,
	creatorID string,
) ([]models.Poll, error) {
	creatorObjID, err := bson.ObjectIDFromHex(strings.TrimSpace(creatorID))
	if err != nil {
		return []models.Poll{}, nil
	}

	filter := bson.D{
		{Key: "creatorId", Value: creatorObjID},
		{Key: "deletedAt", Value: nil},
	}
	findOpts := options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}})

	cursor, err := r.collection.Find(ctx, filter, findOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to query creator polls: %w", err)
	}
	defer cursor.Close(ctx)

	var polls []models.Poll
	if err := cursor.All(ctx, &polls); err != nil {
		return nil, fmt.Errorf("failed to decode creator polls: %w", err)
	}
	if polls == nil {
		polls = []models.Poll{}
	}
	return polls, nil
}

func (r *mongoPollRepository) Update(ctx context.Context, poll *models.Poll) error {
	if poll == nil {
		return errors.New("poll cannot be nil")
	}

	filter := bson.D{
		{Key: "_id", Value: poll.ID},
		{Key: "creatorId", Value: poll.CreatorID},
		{Key: "deletedAt", Value: nil},
	}

	updateDoc := bson.M{
		"$set": bson.M{
			"question":    poll.Question,
			"description": poll.Description,
			"options":     poll.Options,
			"updatedAt":   poll.UpdatedAt,
		},
	}

	if poll.ExpiresAt != nil {
		updateDoc["$set"].(bson.M)["expiresAt"] = poll.ExpiresAt
	} else {
		updateDoc["$unset"] = bson.M{"expiresAt": ""}
	}

	result, err := r.collection.UpdateOne(ctx, filter, updateDoc)
	if err != nil {
		return fmt.Errorf("failed to update poll: %w", err)
	}
	if result.MatchedCount == 0 {
		return ErrPollNotFound
	}
	return nil
}

func (r *mongoPollRepository) Close(
	ctx context.Context,
	pollID string,
	creatorID string,
	updatedAt time.Time,
) (*models.Poll, error) {
	pollObjID, err := bson.ObjectIDFromHex(strings.TrimSpace(pollID))
	if err != nil {
		return nil, ErrPollNotFound
	}
	creatorObjID, err := bson.ObjectIDFromHex(strings.TrimSpace(creatorID))
	if err != nil {
		return nil, ErrPollNotFound
	}

	filter := bson.D{
		{Key: "_id", Value: pollObjID},
		{Key: "creatorId", Value: creatorObjID},
		{Key: "deletedAt", Value: nil},
	}

	updateDoc := bson.M{
		"$set": bson.M{
			"status":    models.PollStatusClosed,
			"updatedAt": updatedAt,
		},
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var updated models.Poll
	err = r.collection.FindOneAndUpdate(ctx, filter, updateDoc, opts).Decode(&updated)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrPollNotFound
		}
		return nil, fmt.Errorf("failed to close poll: %w", err)
	}
	return &updated, nil
}

func (r *mongoPollRepository) SoftDelete(
	ctx context.Context,
	pollID string,
	creatorID string,
	deletedAt time.Time,
) (*models.Poll, error) {
	pollObjID, err := bson.ObjectIDFromHex(strings.TrimSpace(pollID))
	if err != nil {
		return nil, ErrPollNotFound
	}
	creatorObjID, err := bson.ObjectIDFromHex(strings.TrimSpace(creatorID))
	if err != nil {
		return nil, ErrPollNotFound
	}

	filter := bson.D{
		{Key: "_id", Value: pollObjID},
		{Key: "creatorId", Value: creatorObjID},
		{Key: "deletedAt", Value: nil},
	}

	updateDoc := bson.M{
		"$set": bson.M{
			"deletedAt": deletedAt,
			"updatedAt": deletedAt,
		},
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var deleted models.Poll
	err = r.collection.FindOneAndUpdate(ctx, filter, updateDoc, opts).Decode(&deleted)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrPollNotFound
		}
		return nil, fmt.Errorf("failed to soft-delete poll: %w", err)
	}
	return &deleted, nil
}
