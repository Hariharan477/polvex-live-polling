package redis

import (
	"context"
	"errors"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// CounterStore defines atomic Redis counter operations for real-time vote tallies.
type CounterStore interface {
	Increment(ctx context.Context, key string) (int64, error)
	IncrementBy(ctx context.Context, key string, delta int64) (int64, error)
	GetCount(ctx context.Context, key string) (int64, error)
	SetTTL(ctx context.Context, key string, ttl time.Duration) error
}

// Message represents a message delivered over a Redis Pub/Sub channel.
type Message struct {
	Channel string
	Payload []byte
}

// Subscription represents an active Redis Pub/Sub subscription.
type Subscription interface {
	Channel() <-chan Message
	Close() error
}

// PubSubBroker defines publish/subscribe operations for multi-instance WebSocket fan-out.
type PubSubBroker interface {
	Publish(ctx context.Context, channel string, payload []byte) error
	Subscribe(ctx context.Context, channels ...string) (Subscription, error)
}

// SessionRevocationStore tracks invalidated JWT session IDs (jti) in Redis until expiry.
type SessionRevocationStore interface {
	Revoke(ctx context.Context, tokenID string, ttl time.Duration) error
	IsRevoked(ctx context.Context, tokenID string) (bool, error)
}

type counterStore struct {
	client *goredis.Client
}

// NewCounterStore creates a Redis-backed CounterStore.
func NewCounterStore(client *goredis.Client) CounterStore {
	return &counterStore{client: client}
}

func (s *counterStore) Increment(ctx context.Context, key string) (int64, error) {
	if s.client == nil {
		return 0, errors.New("redis client is not initialized")
	}
	return s.client.Incr(ctx, key).Result()
}

func (s *counterStore) IncrementBy(ctx context.Context, key string, delta int64) (int64, error) {
	if s.client == nil {
		return 0, errors.New("redis client is not initialized")
	}
	return s.client.IncrBy(ctx, key, delta).Result()
}

func (s *counterStore) GetCount(ctx context.Context, key string) (int64, error) {
	if s.client == nil {
		return 0, errors.New("redis client is not initialized")
	}
	val, err := s.client.Get(ctx, key).Result()
	if errors.Is(err, goredis.Nil) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(val, 10, 64)
}

func (s *counterStore) SetTTL(ctx context.Context, key string, ttl time.Duration) error {
	if s.client == nil {
		return errors.New("redis client is not initialized")
	}
	return s.client.Expire(ctx, key, ttl).Err()
}

type pubSubBroker struct {
	client *goredis.Client
}

// NewPubSubBroker creates a Redis-backed PubSubBroker.
func NewPubSubBroker(client *goredis.Client) PubSubBroker {
	return &pubSubBroker{client: client}
}

func (b *pubSubBroker) Publish(ctx context.Context, channel string, payload []byte) error {
	if b.client == nil {
		return errors.New("redis client is not initialized")
	}
	return b.client.Publish(ctx, channel, payload).Err()
}

func (b *pubSubBroker) Subscribe(ctx context.Context, channels ...string) (Subscription, error) {
	if b.client == nil {
		return nil, errors.New("redis client is not initialized")
	}
	if len(channels) == 0 {
		return nil, errors.New("at least one channel is required")
	}

	ps := b.client.Subscribe(ctx, channels...)
	if _, err := ps.Receive(ctx); err != nil {
		_ = ps.Close()
		return nil, err
	}

	out := make(chan Message, 64)
	sub := &redisSubscription{
		ps:   ps,
		out:  out,
		done: make(chan struct{}),
	}

	go sub.pump()
	return sub, nil
}

type redisSubscription struct {
	ps   *goredis.PubSub
	out  chan Message
	done chan struct{}
}

func (s *redisSubscription) pump() {
	defer close(s.out)
	ch := s.ps.Channel()
	for {
		select {
		case <-s.done:
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			select {
			case s.out <- Message{Channel: msg.Channel, Payload: []byte(msg.Payload)}:
			case <-s.done:
				return
			}
		}
	}
}

func (s *redisSubscription) Channel() <-chan Message {
	return s.out
}

func (s *redisSubscription) Close() error {
	select {
	case <-s.done:
	default:
		close(s.done)
	}
	return s.ps.Close()
}

const revokedSessionKeyPrefix = "polvex:auth:revoked:"

type sessionRevocationStore struct {
	client *goredis.Client
}

// NewSessionRevocationStore creates a Redis-backed SessionRevocationStore.
func NewSessionRevocationStore(client *goredis.Client) SessionRevocationStore {
	return &sessionRevocationStore{client: client}
}

func (s *sessionRevocationStore) Revoke(ctx context.Context, tokenID string, ttl time.Duration) error {
	if s.client == nil {
		return errors.New("redis client is not initialized")
	}
	if tokenID == "" || ttl <= 0 {
		return nil
	}
	return s.client.Set(ctx, revokedSessionKeyPrefix+tokenID, "1", ttl).Err()
}

func (s *sessionRevocationStore) IsRevoked(ctx context.Context, tokenID string) (bool, error) {
	if s.client == nil {
		return true, errors.New("redis client is not initialized")
	}
	if tokenID == "" {
		return true, nil
	}
	count, err := s.client.Exists(ctx, revokedSessionKeyPrefix+tokenID).Result()
	if err != nil {
		return true, err
	}
	return count > 0, nil
}
