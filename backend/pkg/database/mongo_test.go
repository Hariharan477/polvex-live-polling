package database

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
)

func TestNewClientValidation(t *testing.T) {
	t.Run("missing URI", func(t *testing.T) {
		_, err := NewClient(config.MongoSettings{
			URI:          "",
			DatabaseName: "polvex",
		})
		if err == nil {
			t.Fatal("expected error for empty URI, got nil")
		}
	})

	t.Run("missing database name", func(t *testing.T) {
		_, err := NewClient(config.MongoSettings{
			URI:          "mongodb://localhost:27017",
			DatabaseName: "",
		})
		if err == nil {
			t.Fatal("expected error for empty database name, got nil")
		}
	})

	t.Run("nil client ping returns error", func(t *testing.T) {
		var c *Client
		if err := c.Ping(context.Background()); err == nil {
			t.Fatal("expected error when pinging nil client")
		}
		if err := c.Close(context.Background()); err != nil {
			t.Fatalf("expected nil close error on nil client, got %v", err)
		}
	})
}

func TestConnectFailureOnUnreachablePort(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	_, err := Connect(ctx, config.MongoSettings{
		URI:            "mongodb://127.0.0.1:27999",
		DatabaseName:   "polvex_test",
		ConnectTimeout: 300 * time.Millisecond,
		PingTimeout:    300 * time.Millisecond,
		MaxPoolSize:    5,
		MinPoolSize:    1,
	})
	if err == nil {
		t.Fatal("expected connection error for unreachable MongoDB port, got nil")
	}
}

func TestMongoLiveIntegration(t *testing.T) {
	if os.Getenv("POLVEX_RUN_INTEGRATION_TESTS") != "true" {
		t.Skip("skipping live MongoDB integration test; set POLVEX_RUN_INTEGRATION_TESTS=true to run")
	}

	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		uri = "mongodb://127.0.0.1:27017"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := Connect(ctx, config.MongoSettings{
		URI:            uri,
		DatabaseName:   "polvex_test",
		ConnectTimeout: 3 * time.Second,
		PingTimeout:    2 * time.Second,
		MaxPoolSize:    10,
		MinPoolSize:    1,
	})
	if err != nil {
		t.Fatalf("failed to connect to live MongoDB: %v", err)
	}
	defer func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer closeCancel()
		if closeErr := client.Close(closeCtx); closeErr != nil {
			t.Errorf("failed to close MongoDB client: %v", closeErr)
		}
	}()

	if client.Database() == nil {
		t.Fatal("expected non-nil database handle")
	}
	if err := client.Ping(ctx); err != nil {
		t.Fatalf("expected live MongoDB ping to succeed, got %v", err)
	}
}
