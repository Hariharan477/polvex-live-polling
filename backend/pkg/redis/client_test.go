package redis

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
)

func TestNewClientValidation(t *testing.T) {
	t.Run("missing address", func(t *testing.T) {
		_, err := NewClient(config.RedisSettings{
			Addr: "",
			DB:   0,
		})
		if err == nil {
			t.Fatal("expected error for empty address, got nil")
		}
	})

	t.Run("negative DB", func(t *testing.T) {
		_, err := NewClient(config.RedisSettings{
			Addr: "localhost:6379",
			DB:   -1,
		})
		if err == nil {
			t.Fatal("expected error for negative DB index, got nil")
		}
	})

	t.Run("nil client ping returns error", func(t *testing.T) {
		var c *Client
		if err := c.Ping(context.Background()); err == nil {
			t.Fatal("expected error when pinging nil client")
		}
		if err := c.Close(); err != nil {
			t.Fatalf("expected nil close error on nil client, got %v", err)
		}
	})
}

func TestConnectFailureOnUnreachablePort(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	_, err := Connect(ctx, config.RedisSettings{
		Addr:         "127.0.0.1:6399",
		DB:           0,
		DialTimeout:  300 * time.Millisecond,
		ReadTimeout:  300 * time.Millisecond,
		WriteTimeout: 300 * time.Millisecond,
		PoolSize:     5,
		MinIdleConns: 1,
	})
	if err == nil {
		t.Fatal("expected connection error for unreachable Redis port, got nil")
	}
}

func TestRedisLiveIntegration(t *testing.T) {
	if os.Getenv("POLVEX_RUN_INTEGRATION_TESTS") != "true" {
		t.Skip("skipping live Redis integration test; set POLVEX_RUN_INTEGRATION_TESTS=true to run")
	}

	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := Connect(ctx, config.RedisSettings{
		Addr:         addr,
		Password:     os.Getenv("REDIS_PASSWORD"),
		DB:           0,
		DialTimeout:  3 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
		PoolSize:     10,
		MinIdleConns: 2,
	})
	if err != nil {
		t.Fatalf("failed to connect to live Redis: %v", err)
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil {
			t.Errorf("failed to close Redis client: %v", closeErr)
		}
	}()

	if err := client.Ping(ctx); err != nil {
		t.Fatalf("expected live Redis ping to succeed, got %v", err)
	}

	counters := client.Counters()
	testKey := "polvex:test:counter"
	_ = client.Raw().Del(ctx, testKey).Err()
	t.Cleanup(func() {
		_ = client.Raw().Del(context.Background(), testKey).Err()
	})

	count, err := counters.Increment(ctx, testKey)
	if err != nil {
		t.Fatalf("counter Increment failed: %v", err)
	}
	if count != 1 {
		t.Errorf("expected count 1, got %d", count)
	}

	if err := counters.SetTTL(ctx, testKey, 30*time.Second); err != nil {
		t.Fatalf("counter SetTTL failed: %v", err)
	}

	broker := client.PubSub()
	sub, err := broker.Subscribe(ctx, "polvex:test:channel")
	if err != nil {
		t.Fatalf("PubSub Subscribe failed: %v", err)
	}
	defer func() {
		_ = sub.Close()
	}()

	if err := broker.Publish(ctx, "polvex:test:channel", []byte("ping-event")); err != nil {
		t.Fatalf("PubSub Publish failed: %v", err)
	}

	select {
	case msg := <-sub.Channel():
		if string(msg.Payload) != "ping-event" {
			t.Errorf("expected payload 'ping-event', got %q", string(msg.Payload))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Redis Pub/Sub message")
	}

	revocations := client.SessionRevocations()
	jti := "test-jti-123"
	t.Cleanup(func() {
		_ = client.Raw().Del(context.Background(), revokedSessionKeyPrefix+jti).Err()
	})
	revokedBefore, err := revocations.IsRevoked(ctx, jti)
	if err != nil {
		t.Fatalf("IsRevoked failed: %v", err)
	}
	if revokedBefore {
		t.Fatal("expected token not to be revoked initially")
	}
	if err := revocations.Revoke(ctx, jti, 30*time.Second); err != nil {
		t.Fatalf("Revoke failed: %v", err)
	}
	revokedAfter, err := revocations.IsRevoked(ctx, jti)
	if err != nil {
		t.Fatalf("IsRevoked after Revoke failed: %v", err)
	}
	if !revokedAfter {
		t.Fatal("expected token to be marked revoked in Redis")
	}
}

func TestBuildRedisOptionsURLAndTLSAndACL(t *testing.T) {
	opts, err := buildRedisOptions(config.RedisSettings{
		URL: "rediss://acl_user:secret_pwd@redis-cloud.example.com:12345/1",
	})
	if err != nil {
		t.Fatalf("buildRedisOptions failed: %v", err)
	}
	if opts.Addr != "redis-cloud.example.com:12345" || opts.Username != "acl_user" || opts.Password != "secret_pwd" || opts.DB != 1 {
		t.Fatalf("unexpected parsed options: %+v", opts)
	}
	if opts.TLSConfig == nil || opts.TLSConfig.ServerName != "redis-cloud.example.com" {
		t.Fatalf("expected TLSConfig for rediss://, got %+v", opts.TLSConfig)
	}

	tlsOpts, err := buildRedisOptions(config.RedisSettings{
		Addr:       "cache.example.net:6379",
		Username:   "service_user",
		Password:   "pwd",
		TLSEnabled: true,
	})
	if err != nil {
		t.Fatalf("buildRedisOptions manual TLS failed: %v", err)
	}
	if tlsOpts.TLSConfig == nil || tlsOpts.TLSConfig.ServerName != "cache.example.net" || tlsOpts.Username != "service_user" {
		t.Fatalf("unexpected manual TLS/ACL options: %+v", tlsOpts)
	}

	if _, badErr := buildRedisOptions(config.RedisSettings{URL: "https://secret:pass@host:6379"}); badErr == nil || badErr.Error() != "invalid redis URL configuration" {
		t.Fatalf("expected sanitized URL error, got %v", badErr)
	}
}
