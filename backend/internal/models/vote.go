package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Vote represents an authoritative persisted vote in MongoDB.
type Vote struct {
	ID                  bson.ObjectID `bson:"_id,omitempty" json:"-"`
	PollID              bson.ObjectID `bson:"pollId" json:"-"`
	OptionID            bson.ObjectID `bson:"optionId" json:"-"`
	VoterIdentifierHash string        `bson:"voterIdentifierHash" json:"-"`
	CreatedAt           time.Time     `bson:"createdAt" json:"-"`
}

// SubmitVoteRequest defines the JSON payload for POST /api/v1/polls/share/:shareId/votes.
type SubmitVoteRequest struct {
	OptionID string `json:"optionId"`
}

// OptionResultResponse represents the vote total and percentage for a single poll option.
type OptionResultResponse struct {
	OptionID   string  `json:"optionId"`
	Text       string  `json:"text"`
	Votes      int64   `json:"votes"`
	Percentage float64 `json:"percentage"`
}

// PollResultsResponse represents aggregated vote totals for a shared poll.
type PollResultsResponse struct {
	ShareID       string                 `json:"shareId"`
	Question      string                 `json:"question"`
	Status        string                 `json:"status"`
	IsExpired     bool                   `json:"isExpired"`
	TotalVotes    int64                  `json:"totalVotes"`
	Options       []OptionResultResponse `json:"options"`
	HasVoted      bool                   `json:"hasVoted"`
	VotedOptionID string                 `json:"votedOptionId,omitempty"`
}

// SubmitVoteResponse is returned after a vote is accepted and persisted.
type SubmitVoteResponse struct {
	Message string              `json:"message"`
	Results PollResultsResponse `json:"results"`
}
