package redis

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const voteIdempotencyTTLSeconds = 86400

// PollUpdatesChannel returns the Redis Pub/Sub channel name for a poll's live updates (Phase 7).
func PollUpdatesChannel(pollID string) string {
	return "polvex:poll:" + pollID + ":updates"
}

func pollOptionCounterKey(pollID, optionID string) string {
	return "polvex:poll:" + pollID + ":option:" + optionID + ":votes"
}

func pollInitKey(pollID string) string {
	return "polvex:poll:" + pollID + ":votes:init"
}

func voteCountedKey(voteID string) string {
	return "polvex:vote:counted:" + voteID
}

// RecordVoteResult describes the outcome of an atomic Redis vote counter update.
type RecordVoteResult struct {
	Incremented bool
	Initialized bool
}

// VoteCounterStore manages atomic per-option Redis vote counters and reconciliation.
type VoteCounterStore interface {
	RecordVote(ctx context.Context, pollID, optionID, voteID string) (RecordVoteResult, error)
	GetOptionCounts(ctx context.Context, pollID string, optionIDs []string) (map[string]int64, bool, error)
	ReconcilePollCounts(ctx context.Context, pollID string, optionIDs []string, authoritativeCounts map[string]int64, countedVoteID string) error
	DeletePollCounters(ctx context.Context, pollID string, optionIDs []string) error
}

var recordVoteScript = goredis.NewScript(`
if redis.call("EXISTS", KEYS[1]) == 1 then
  return {0, tonumber(redis.call("EXISTS", KEYS[2]))}
end
if redis.call("EXISTS", KEYS[2]) == 0 then
  return {0, 0}
end
redis.call("INCR", KEYS[3])
redis.call("SET", KEYS[1], "1", "EX", ARGV[1])
return {1, 1}
`)

var getPollCountsScript = goredis.NewScript(`
if redis.call("EXISTS", KEYS[1]) == 0 then
  return {0}
end
local result = {1}
for i = 2, #KEYS do
  local val = redis.call("GET", KEYS[i])
  if not val then
    table.insert(result, "0")
  else
    table.insert(result, val)
  end
end
return result
`)

type voteCounterStore struct {
	client *goredis.Client
}

// NewVoteCounterStore creates a Redis-backed VoteCounterStore.
func NewVoteCounterStore(client *goredis.Client) VoteCounterStore {
	return &voteCounterStore{client: client}
}

func (s *voteCounterStore) RecordVote(
	ctx context.Context,
	pollID string,
	optionID string,
	voteID string,
) (RecordVoteResult, error) {
	if s.client == nil {
		return RecordVoteResult{}, errors.New("redis client is not initialized")
	}

	keys := []string{
		voteCountedKey(voteID),
		pollInitKey(pollID),
		pollOptionCounterKey(pollID, optionID),
	}

	res, err := recordVoteScript.Run(ctx, s.client, keys, voteIdempotencyTTLSeconds).Int64Slice()
	if err != nil {
		return RecordVoteResult{}, fmt.Errorf("redis RecordVote script failed: %w", err)
	}
	if len(res) < 2 {
		return RecordVoteResult{}, errors.New("unexpected redis RecordVote response")
	}

	return RecordVoteResult{
		Incremented: res[0] == 1,
		Initialized: res[1] == 1,
	}, nil
}

func (s *voteCounterStore) GetOptionCounts(
	ctx context.Context,
	pollID string,
	optionIDs []string,
) (map[string]int64, bool, error) {
	if s.client == nil {
		return nil, false, errors.New("redis client is not initialized")
	}

	keys := make([]string, 0, len(optionIDs)+1)
	keys = append(keys, pollInitKey(pollID))
	for _, optionID := range optionIDs {
		keys = append(keys, pollOptionCounterKey(pollID, optionID))
	}

	raw, err := getPollCountsScript.Run(ctx, s.client, keys).Slice()
	if err != nil {
		return nil, false, fmt.Errorf("redis GetOptionCounts script failed: %w", err)
	}
	if len(raw) == 0 {
		return nil, false, nil
	}

	initFlag, ok := raw[0].(int64)
	if !ok || initFlag == 0 {
		return nil, false, nil
	}

	counts := make(map[string]int64, len(optionIDs))
	for idx, optionID := range optionIDs {
		var count int64
		if idx+1 < len(raw) {
			switch v := raw[idx+1].(type) {
			case string:
				parsed, parseErr := strconv.ParseInt(v, 10, 64)
				if parseErr == nil && parsed >= 0 {
					count = parsed
				}
			case int64:
				if v >= 0 {
					count = v
				}
			}
		}
		counts[optionID] = count
	}

	return counts, true, nil
}

func (s *voteCounterStore) ReconcilePollCounts(
	ctx context.Context,
	pollID string,
	optionIDs []string,
	authoritativeCounts map[string]int64,
	countedVoteID string,
) error {
	if s.client == nil {
		return errors.New("redis client is not initialized")
	}

	pipe := s.client.TxPipeline()
	for _, optionID := range optionIDs {
		val := authoritativeCounts[optionID]
		if val < 0 {
			val = 0
		}
		pipe.Set(ctx, pollOptionCounterKey(pollID, optionID), val, 0)
	}
	pipe.Set(ctx, pollInitKey(pollID), "1", 0)
	if countedVoteID != "" {
		pipe.Set(ctx, voteCountedKey(countedVoteID), "1", voteIdempotencyTTLSeconds*time.Second)
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("redis ReconcilePollCounts pipeline failed: %w", err)
	}
	return nil
}

func (s *voteCounterStore) DeletePollCounters(
	ctx context.Context,
	pollID string,
	optionIDs []string,
) error {
	if s.client == nil {
		return errors.New("redis client is not initialized")
	}

	keys := make([]string, 0, len(optionIDs)+1)
	keys = append(keys, pollInitKey(pollID))
	for _, optionID := range optionIDs {
		keys = append(keys, pollOptionCounterKey(pollID, optionID))
	}

	if err := s.client.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("redis DeletePollCounters failed: %w", err)
	}
	return nil
}
