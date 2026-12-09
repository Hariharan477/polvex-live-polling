package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	// PollStatusOpen indicates the poll is open.
	PollStatusOpen = "open"
	// PollStatusClosed indicates the poll has been closed by its creator.
	PollStatusClosed = "closed"
)

// PollOption represents a single answer choice belonging to a Poll.
type PollOption struct {
	ID   bson.ObjectID `bson:"_id" json:"-"`
	Text string        `bson:"text" json:"-"`
}

// Poll represents a poll persisted in MongoDB.
type Poll struct {
	ID          bson.ObjectID `bson:"_id,omitempty" json:"-"`
	ShareID     string        `bson:"shareId" json:"-"`
	Question    string        `bson:"question" json:"-"`
	Description string        `bson:"description,omitempty" json:"-"`
	Options     []PollOption  `bson:"options" json:"-"`
	CreatorID   bson.ObjectID `bson:"creatorId" json:"-"`
	Status      string        `bson:"status" json:"-"`
	CreatedAt   time.Time     `bson:"createdAt" json:"-"`
	UpdatedAt   time.Time     `bson:"updatedAt" json:"-"`
	ExpiresAt   *time.Time    `bson:"expiresAt,omitempty" json:"-"`
	DeletedAt   *time.Time    `bson:"deletedAt,omitempty" json:"-"`
}

// IsDeleted reports whether the poll has been soft-deleted.
func (p *Poll) IsDeleted() bool {
	return p != nil && p.DeletedAt != nil
}

// IsExpiredAt reports whether the poll has an expiration timestamp at or before now.
func (p *Poll) IsExpiredAt(now time.Time) bool {
	if p == nil || p.ExpiresAt == nil {
		return false
	}
	return !now.Before(*p.ExpiresAt)
}

// EffectiveStatus returns "closed" if closed or expired, otherwise "open".
func (p *Poll) EffectiveStatus(now time.Time) string {
	if p == nil || p.Status == PollStatusClosed || p.IsExpiredAt(now) {
		return PollStatusClosed
	}
	return PollStatusOpen
}

// PollOptionResponse is the public API representation of a PollOption.
type PollOptionResponse struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// PollResponse is the authenticated owner's API representation of a Poll.
type PollResponse struct {
	ID          string               `json:"id"`
	ShareID     string               `json:"shareId"`
	Question    string               `json:"question"`
	Description string               `json:"description"`
	Options     []PollOptionResponse `json:"options"`
	CreatorID   string               `json:"creatorId"`
	Status      string               `json:"status"`
	IsExpired   bool                 `json:"isExpired"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
	ExpiresAt   *time.Time           `json:"expiresAt,omitempty"`
}

// PublicPollResponse is the unauthenticated shared representation of a Poll.
type PublicPollResponse struct {
	ShareID     string               `json:"shareId"`
	Question    string               `json:"question"`
	Description string               `json:"description"`
	Options     []PollOptionResponse `json:"options"`
	Status      string               `json:"status"`
	IsExpired   bool                 `json:"isExpired"`
	CreatedAt   time.Time            `json:"createdAt"`
	ExpiresAt   *time.Time           `json:"expiresAt,omitempty"`
}

// PollListResponse represents a paginated list of polls owned by the authenticated user.
type PollListResponse struct {
	Polls      []PollResponse `json:"polls"`
	Page       int            `json:"page"`
	Limit      int            `json:"limit"`
	Total      int64          `json:"total"`
	TotalPages int            `json:"totalPages"`
}

// RecentPollSummary summarizes a user's poll with its authoritative vote count for the dashboard.
type RecentPollSummary struct {
	ID          string     `json:"id"`
	ShareID     string     `json:"shareId"`
	Question    string     `json:"question"`
	Status      string     `json:"status"`
	IsExpired   bool       `json:"isExpired"`
	OptionCount int        `json:"optionCount"`
	TotalVotes  int64      `json:"totalVotes"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
}

// PollSummaryResponse aggregates workspace metrics for the authenticated creator.
type PollSummaryResponse struct {
	TotalPolls  int64               `json:"totalPolls"`
	ActivePolls int64               `json:"activePolls"`
	ClosedPolls int64               `json:"closedPolls"`
	TotalVotes  int64               `json:"totalVotes"`
	RecentPolls []RecentPollSummary `json:"recentPolls"`
}

// CreatePollRequest defines the payload for POST /api/v1/polls.
type CreatePollRequest struct {
	Question    string   `json:"question"`
	Description string   `json:"description"`
	Options     []string `json:"options"`
	ExpiresAt   *string  `json:"expiresAt,omitempty"`
}

// UpdatePollRequest defines the payload for PATCH /api/v1/polls/:id.
type UpdatePollRequest struct {
	Question       *string   `json:"question,omitempty"`
	Description    *string   `json:"description,omitempty"`
	Options        *[]string `json:"options,omitempty"`
	ExpiresAt      *string   `json:"expiresAt,omitempty"`
	ClearExpiresAt bool      `json:"clearExpiresAt,omitempty"`
}

// ToResponse converts a Poll to a PollResponse for its authenticated creator.
func (p *Poll) ToResponse(now time.Time) PollResponse {
	options := make([]PollOptionResponse, 0, len(p.Options))
	for _, opt := range p.Options {
		options = append(options, PollOptionResponse{
			ID:   opt.ID.Hex(),
			Text: opt.Text,
		})
	}

	return PollResponse{
		ID:          p.ID.Hex(),
		ShareID:     p.ShareID,
		Question:    p.Question,
		Description: p.Description,
		Options:     options,
		CreatorID:   p.CreatorID.Hex(),
		Status:      p.EffectiveStatus(now),
		IsExpired:   p.IsExpiredAt(now),
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
		ExpiresAt:   p.ExpiresAt,
	}
}

// ToPublicResponse converts a Poll to a PublicPollResponse without internal IDs.
func (p *Poll) ToPublicResponse(now time.Time) PublicPollResponse {
	options := make([]PollOptionResponse, 0, len(p.Options))
	for _, opt := range p.Options {
		options = append(options, PollOptionResponse{
			ID:   opt.ID.Hex(),
			Text: opt.Text,
		})
	}

	return PublicPollResponse{
		ShareID:     p.ShareID,
		Question:    p.Question,
		Description: p.Description,
		Options:     options,
		Status:      p.EffectiveStatus(now),
		IsExpired:   p.IsExpiredAt(now),
		CreatedAt:   p.CreatedAt,
		ExpiresAt:   p.ExpiresAt,
	}
}
