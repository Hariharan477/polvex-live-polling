package redis

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	goredis "github.com/redis/go-redis/v9"
)

const defaultPingTimeout = 3 * time.Second

// Client wraps a go-redis client with explicit timeouts, pooling, and lifecycle helpers.
type Client struct {
	client      *goredis.Client
	pingTimeout time.Duration
}

// NewClient initializes a configured Redis client pool without performing a blocking ping.
func NewClient(cfg config.RedisSettings) (*Client, error) {
	opts, err := buildRedisOptions(cfg)
	if err != nil {
		return nil, err
	}

	pingTimeout := cfg.ReadTimeout
	if pingTimeout <= 0 {
		pingTimeout = defaultPingTimeout
	}

	return &Client{
		client:      goredis.NewClient(opts),
		pingTimeout: pingTimeout,
	}, nil
}

func buildRedisOptions(cfg config.RedisSettings) (*goredis.Options, error) {
	var opts *goredis.Options

	if rawURL := strings.TrimSpace(cfg.URL); rawURL != "" {
		parsed, err := goredis.ParseURL(rawURL)
		if err != nil {
			return nil, errors.New("invalid redis URL configuration")
		}
		opts = parsed
		if opts.Username == "" && strings.TrimSpace(cfg.Username) != "" {
			opts.Username = strings.TrimSpace(cfg.Username)
		}
		if opts.Password == "" && cfg.Password != "" {
			opts.Password = cfg.Password
		}
		if cfg.TLSEnabled && opts.TLSConfig == nil {
			opts.TLSConfig = buildRedisTLSConfig(opts.Addr)
		}
	} else {
		if strings.TrimSpace(cfg.Addr) == "" {
			return nil, errors.New("redis address is required")
		}
		if cfg.DB < 0 {
			return nil, errors.New("redis DB index cannot be negative")
		}
		opts = &goredis.Options{
			Addr:     strings.TrimSpace(cfg.Addr),
			Username: strings.TrimSpace(cfg.Username),
			Password: cfg.Password,
			DB:       cfg.DB,
		}
		if cfg.TLSEnabled {
			opts.TLSConfig = buildRedisTLSConfig(opts.Addr)
		}
	}

	if cfg.DialTimeout > 0 {
		opts.DialTimeout = cfg.DialTimeout
	}
	if cfg.ReadTimeout > 0 {
		opts.ReadTimeout = cfg.ReadTimeout
	}
	if cfg.WriteTimeout > 0 {
		opts.WriteTimeout = cfg.WriteTimeout
	}
	if cfg.PoolSize > 0 {
		opts.PoolSize = cfg.PoolSize
	}
	if cfg.MinIdleConns >= 0 {
		opts.MinIdleConns = cfg.MinIdleConns
	}

	return opts, nil
}

func buildRedisTLSConfig(addr string) *tls.Config {
	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}
	if host, _, err := net.SplitHostPort(strings.TrimSpace(addr)); err == nil && host != "" {
		tlsCfg.ServerName = host
	}
	return tlsCfg
}

// Connect initializes a Redis client and verifies connectivity using Ping.
func Connect(ctx context.Context, cfg config.RedisSettings) (*Client, error) {
	c, err := NewClient(cfg)
	if err != nil {
		return nil, err
	}

	if pingErr := c.Ping(ctx); pingErr != nil {
		_ = c.Close()
		return nil, pingErr
	}

	return c, nil
}

// Ping verifies that the Redis server responds with PONG within the configured timeout.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.client == nil {
		return errors.New("redis client is not initialized")
	}

	pingCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		pingCtx, cancel = context.WithTimeout(ctx, c.pingTimeout)
		defer cancel()
	}

	pong, err := c.client.Ping(pingCtx).Result()
	if err != nil {
		return fmt.Errorf("redis ping failed: %w", err)
	}
	if pong != "PONG" {
		return fmt.Errorf("unexpected redis ping response %q", pong)
	}
	return nil
}

// Raw exposes the underlying go-redis client for infrastructure adapters.
func (c *Client) Raw() *goredis.Client {
	if c == nil {
		return nil
	}
	return c.client
}

// Counters returns a Redis-backed CounterStore adapter.
func (c *Client) Counters() CounterStore {
	return NewCounterStore(c.client)
}

// PubSub returns a Redis-backed PubSubBroker adapter.
func (c *Client) PubSub() PubSubBroker {
	return NewPubSubBroker(c.client)
}

// SessionRevocations returns a Redis-backed SessionRevocationStore adapter.
func (c *Client) SessionRevocations() SessionRevocationStore {
	return NewSessionRevocationStore(c.client)
}

// VoteCounters returns a Redis-backed VoteCounterStore adapter.
func (c *Client) VoteCounters() VoteCounterStore {
	return NewVoteCounterStore(c.client)
}

// Close gracefully closes the Redis client and its connection pool.
func (c *Client) Close() error {
	if c == nil || c.client == nil {
		return nil
	}
	if err := c.client.Close(); err != nil {
		return fmt.Errorf("failed to close redis client: %w", err)
	}
	return nil
}
