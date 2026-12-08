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

const usersCollectionName = "users"

var (
	// ErrUserNotFound indicates that no matching user document exists.
	ErrUserNotFound = errors.New("user not found")
	// ErrDuplicateEmail indicates a unique email constraint violation.
	ErrDuplicateEmail = errors.New("email already exists")
	// ErrDuplicateGoogleSub indicates a unique Google subject constraint violation.
	ErrDuplicateGoogleSub = errors.New("google account already exists")
)

// UserRepository defines persistence operations for User entities.
type UserRepository interface {
	EnsureIndexes(ctx context.Context) error
	Create(ctx context.Context, user *models.User) error
	FindByEmail(ctx context.Context, email string) (*models.User, error)
	FindByGoogleSub(ctx context.Context, googleSub string) (*models.User, error)
	FindByID(ctx context.Context, id string) (*models.User, error)
}

type mongoUserRepository struct {
	collection *mongo.Collection
}

// NewMongoUserRepository creates a MongoDB-backed UserRepository.
func NewMongoUserRepository(db *mongo.Database) UserRepository {
	return &mongoUserRepository{
		collection: db.Collection(usersCollectionName),
	}
}

func (r *mongoUserRepository) EnsureIndexes(ctx context.Context) error {
	indexes := []mongo.IndexModel{
		{
			Keys: bson.D{{Key: "email", Value: 1}},
			Options: options.Index().
				SetUnique(true).
				SetName("idx_users_email_unique"),
		},
		{
			Keys: bson.D{{Key: "googleSub", Value: 1}},
			Options: options.Index().
				SetUnique(true).
				SetName("idx_users_google_sub_unique").
				SetPartialFilterExpression(bson.D{
					{Key: "googleSub", Value: bson.D{{Key: "$type", Value: "string"}}},
				}),
		},
	}

	if _, err := r.collection.Indexes().CreateMany(ctx, indexes); err != nil {
		return fmt.Errorf("failed to create user indexes: %w", err)
	}
	return nil
}

func (r *mongoUserRepository) Create(ctx context.Context, user *models.User) error {
	if user == nil {
		return errors.New("user cannot be nil")
	}

	now := time.Now().UTC()
	user.Email = models.NormalizeEmail(user.Email)
	user.GoogleSub = strings.TrimSpace(user.GoogleSub)
	if user.AuthProvider == "" {
		user.AuthProvider = models.AuthProviderLocal
	}
	if user.ID.IsZero() {
		user.ID = bson.NewObjectID()
	}
	if user.CreatedAt.IsZero() {
		user.CreatedAt = now
	}
	user.UpdatedAt = now

	if _, err := r.collection.InsertOne(ctx, user); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			if strings.Contains(err.Error(), "googleSub") {
				return ErrDuplicateGoogleSub
			}
			return ErrDuplicateEmail
		}
		return fmt.Errorf("failed to insert user: %w", err)
	}
	return nil
}

func (r *mongoUserRepository) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	normalized := models.NormalizeEmail(email)
	var user models.User
	err := r.collection.FindOne(ctx, bson.D{{Key: "email", Value: normalized}}).Decode(&user)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("failed to find user by email: %w", err)
	}
	return &user, nil
}

func (r *mongoUserRepository) FindByGoogleSub(ctx context.Context, googleSub string) (*models.User, error) {
	trimmed := strings.TrimSpace(googleSub)
	if trimmed == "" {
		return nil, ErrUserNotFound
	}
	var user models.User
	err := r.collection.FindOne(ctx, bson.D{{Key: "googleSub", Value: trimmed}}).Decode(&user)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("failed to find user by google sub: %w", err)
	}
	return &user, nil
}

func (r *mongoUserRepository) FindByID(ctx context.Context, id string) (*models.User, error) {
	objectID, err := bson.ObjectIDFromHex(id)
	if err != nil {
		return nil, ErrUserNotFound
	}

	var user models.User
	err = r.collection.FindOne(ctx, bson.D{{Key: "_id", Value: objectID}}).Decode(&user)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("failed to find user by id: %w", err)
	}
	return &user, nil
}
