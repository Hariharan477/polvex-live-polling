package models

import (
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// User represents a registered POLVEX user persisted in MongoDB.
type User struct {
	ID           bson.ObjectID `bson:"_id,omitempty" json:"-"`
	FullName     string        `bson:"fullName" json:"-"`
	Email        string        `bson:"email" json:"-"`
	PasswordHash string        `bson:"passwordHash" json:"-"`
	CreatedAt    time.Time     `bson:"createdAt" json:"-"`
	UpdatedAt    time.Time     `bson:"updatedAt" json:"-"`
}

// UserResponse is the safe public representation of a User returned by API endpoints.
type UserResponse struct {
	ID        string    `json:"id"`
	FullName  string    `json:"fullName"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ToResponse converts a User entity into a public UserResponse without sensitive fields.
func (u *User) ToResponse() UserResponse {
	return UserResponse{
		ID:        u.ID.Hex(),
		FullName:  u.FullName,
		Email:     u.Email,
		CreatedAt: u.CreatedAt,
		UpdatedAt: u.UpdatedAt,
	}
}

// NormalizeEmail canonicalizes email addresses for consistent indexing and lookup.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// RegisterRequest defines the payload for POST /api/v1/auth/register.
type RegisterRequest struct {
	FullName string `json:"fullName"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginRequest defines the payload for POST /api/v1/auth/login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// AuthResponse represents an authenticated user response.
type AuthResponse struct {
	User UserResponse `json:"user"`
}

// MessageResponse represents a simple status message payload.
type MessageResponse struct {
	Message string `json:"message"`
}
