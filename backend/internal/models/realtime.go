package models

import "time"

const (
	// RealtimeEventSnapshot delivers a full authoritative poll results snapshot.
	RealtimeEventSnapshot = "results_snapshot"
	// RealtimeEventVoteUpdate delivers an incremental live tally update after a committed vote.
	RealtimeEventVoteUpdate = "vote_update"
)

// PollRealtimeEvent represents a public live poll update distributed via Redis Pub/Sub and WebSockets.
// It contains strictly public poll state and aggregated tallies without leaking creator or voter identities.
type PollRealtimeEvent struct {
	Type       string                 `json:"type"`
	PollID     string                 `json:"pollId"`
	ShareID    string                 `json:"shareId"`
	Question   string                 `json:"question"`
	Status     string                 `json:"status"`
	IsExpired  bool                   `json:"isExpired"`
	TotalVotes int64                  `json:"totalVotes"`
	Options    []OptionResultResponse `json:"options"`
	Timestamp  time.Time              `json:"timestamp"`
}
