package database

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const defaultPingTimeout = 3 * time.Second

// Client wraps the official MongoDB driver client with lifecycle and health helpers.
type Client struct {
	client      *mongo.Client
	database    *mongo.Database
	pingTimeout time.Duration
}

// NewClient initializes a configured MongoDB client pool without performing a blocking ping.
func NewClient(cfg config.MongoSettings) (*Client, error) {
	if strings.TrimSpace(cfg.URI) == "" {
		return nil, errors.New("mongodb URI is required")
	}
	if strings.TrimSpace(cfg.DatabaseName) == "" {
		return nil, errors.New("mongodb database name is required")
	}

	clientOpts := options.Client().ApplyURI(cfg.URI)
	if cfg.ConnectTimeout > 0 {
		clientOpts.SetConnectTimeout(cfg.ConnectTimeout)
		clientOpts.SetServerSelectionTimeout(cfg.ConnectTimeout)
	}
	if cfg.MaxPoolSize > 0 {
		clientOpts.SetMaxPoolSize(cfg.MaxPoolSize)
	}
	if cfg.MinPoolSize > 0 {
		clientOpts.SetMinPoolSize(cfg.MinPoolSize)
	}

	mongoClient, err := mongo.Connect(clientOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to create mongodb client: %w", err)
	}

	pingTimeout := cfg.PingTimeout
	if pingTimeout <= 0 {
		pingTimeout = defaultPingTimeout
	}

	return &Client{
		client:      mongoClient,
		database:    mongoClient.Database(cfg.DatabaseName),
		pingTimeout: pingTimeout,
	}, nil
}

// Connect initializes a MongoDB client and verifies connectivity using Ping.
func Connect(ctx context.Context, cfg config.MongoSettings) (*Client, error) {
	c, err := NewClient(cfg)
	if err != nil {
		return nil, err
	}

	if pingErr := c.Ping(ctx); pingErr != nil {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = c.Close(closeCtx)
		return nil, pingErr
	}

	return c, nil
}

// Ping verifies that the MongoDB primary node is reachable within the configured timeout.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.client == nil {
		return errors.New("mongodb client is not initialized")
	}

	pingCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		pingCtx, cancel = context.WithTimeout(ctx, c.pingTimeout)
		defer cancel()
	}

	if err := c.client.Ping(pingCtx, readpref.Primary()); err != nil {
		return fmt.Errorf("mongodb ping failed: %w", err)
	}
	return nil
}

// Database returns the configured MongoDB database handle.
func (c *Client) Database() *mongo.Database {
	if c == nil {
		return nil
	}
	return c.database
}

// Close gracefully disconnects the MongoDB client pool.
func (c *Client) Close(ctx context.Context) error {
	if c == nil || c.client == nil {
		return nil
	}
	if err := c.client.Disconnect(ctx); err != nil {
		return fmt.Errorf("failed to disconnect mongodb client: %w", err)
	}
	return nil
}
