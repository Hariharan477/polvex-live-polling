package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/redis"
)

const (
	defaultMaxTotalConnections   = 500
	defaultMaxConnectionsPerPoll = 200
	defaultClientBufferSize      = 64
	defaultReconnectBaseDelay    = 150 * time.Millisecond
	defaultReconnectMaxDelay     = 3 * time.Second
	defaultSubscribeTimeout      = 3 * time.Second
	defaultSnapshotTimeout       = 5 * time.Second
)

var (
	// ErrConnectionLimitReached indicates server or per-poll WebSocket capacity has been reached.
	ErrConnectionLimitReached = errors.New("maximum live viewer connection limit reached")
	// ErrHubClosed indicates the real-time hub has been shut down.
	ErrHubClosed = errors.New("real-time hub is closed")
	// ErrRealtimeUnavailable indicates Redis Pub/Sub could not be subscribed.
	ErrRealtimeUnavailable = errors.New("real-time pub/sub subscription unavailable")
)

// SnapshotProvider fetches authoritative poll results and reconciles Redis counters when needed.
type SnapshotProvider interface {
	ResolvePollIDByShareID(ctx context.Context, shareID string) (string, error)
	GetPublicSnapshot(ctx context.Context, shareID string) (models.PollRealtimeEvent, error)
	ReconcileAndGetPublicSnapshot(ctx context.Context, shareID string) (models.PollRealtimeEvent, error)
}

// HubConfig configures connection limits, buffer sizes, and Redis reconnect backoff.
type HubConfig struct {
	MaxTotalConnections   int
	MaxConnectionsPerPoll int
	ClientBufferSize      int
	ReconnectBaseDelay    time.Duration
	ReconnectMaxDelay     time.Duration
	SubscribeTimeout      time.Duration
	SnapshotTimeout       time.Duration
}

func (c HubConfig) withDefaults() HubConfig {
	if c.MaxTotalConnections <= 0 {
		c.MaxTotalConnections = defaultMaxTotalConnections
	}
	if c.MaxConnectionsPerPoll <= 0 {
		c.MaxConnectionsPerPoll = defaultMaxConnectionsPerPoll
	}
	if c.ClientBufferSize <= 0 {
		c.ClientBufferSize = defaultClientBufferSize
	}
	if c.ReconnectBaseDelay <= 0 {
		c.ReconnectBaseDelay = defaultReconnectBaseDelay
	}
	if c.ReconnectMaxDelay <= 0 {
		c.ReconnectMaxDelay = defaultReconnectMaxDelay
	}
	if c.ReconnectMaxDelay < c.ReconnectBaseDelay {
		c.ReconnectMaxDelay = c.ReconnectBaseDelay
	}
	if c.SubscribeTimeout <= 0 {
		c.SubscribeTimeout = defaultSubscribeTimeout
	}
	if c.SnapshotTimeout <= 0 {
		c.SnapshotTimeout = defaultSnapshotTimeout
	}
	return c
}

// Client represents a single subscribed WebSocket viewer session for a poll.
type Client struct {
	hub    *Hub
	room   *pollRoom
	sendCh chan models.PollRealtimeEvent
	done   chan struct{}
	once   sync.Once
}

// Send returns the buffered outbound event channel for this client.
func (c *Client) Send() <-chan models.PollRealtimeEvent {
	return c.sendCh
}

// Done is closed when the client is unregistered or dropped due to slow consumption.
func (c *Client) Done() <-chan struct{} {
	return c.done
}

func (c *Client) markDone() {
	c.once.Do(func() {
		close(c.done)
	})
}

type pollRoom struct {
	hub     *Hub
	pollID  string
	shareID string

	subMu      sync.Mutex
	subscribed bool
	sub        redis.Subscription
	ctx        context.Context
	cancel     context.CancelFunc

	clientsMu sync.RWMutex
	clients   map[*Client]struct{}
	closed    bool
}

// Hub manages per-poll Redis Pub/Sub subscriptions and fans out events to connected WebSocket clients.
type Hub struct {
	pubSub    redis.PubSubBroker
	snapshots SnapshotProvider
	cfg       HubConfig

	mu         sync.Mutex
	rooms      map[string]*pollRoom
	totalConns int
	closed     bool
}

// NewHub creates a Redis Pub/Sub-backed real-time Hub for poll result streaming.
func NewHub(pubSub redis.PubSubBroker, snapshots SnapshotProvider, cfg HubConfig) *Hub {
	return &Hub{
		pubSub:    pubSub,
		snapshots: snapshots,
		cfg:       cfg.withDefaults(),
		rooms:     make(map[string]*pollRoom),
	}
}

// RegisterClient validates capacity, subscribes to Redis Pub/Sub first, registers the viewer's
// buffered channel so incoming events are not missed, and fetches the authoritative initial snapshot.
func (h *Hub) RegisterClient(
	ctx context.Context,
	pollID string,
	shareID string,
) (*Client, models.PollRealtimeEvent, error) {
	if h.pubSub == nil {
		return nil, models.PollRealtimeEvent{}, ErrRealtimeUnavailable
	}

	room, client, err := h.reserveSlot(pollID, shareID)
	if err != nil {
		return nil, models.PollRealtimeEvent{}, err
	}

	// Step 1: Ensure Redis Pub/Sub subscription is active before reading the snapshot.
	// Note: client.sendCh is already registered in room.clients so any concurrent vote
	// published during the snapshot read is buffered rather than lost.
	if subErr := room.ensureSubscribed(ctx); subErr != nil {
		h.UnregisterClient(client)
		return nil, models.PollRealtimeEvent{}, subErr
	}

	// Step 2: Retrieve latest authoritative results snapshot.
	snapCtx, cancel := context.WithTimeout(ctx, h.cfg.SnapshotTimeout)
	defer cancel()

	snapshot, err := h.snapshots.GetPublicSnapshot(snapCtx, shareID)
	if err != nil {
		h.UnregisterClient(client)
		return nil, models.PollRealtimeEvent{}, err
	}

	return client, snapshot, nil
}

// UnregisterClient removes a client from its poll room and tears down idle Redis subscriptions.
func (h *Hub) UnregisterClient(client *Client) {
	if client == nil {
		return
	}
	client.markDone()

	room := client.room
	if room == nil {
		return
	}

	h.mu.Lock()
	room.clientsMu.Lock()
	_, wasMember := room.clients[client]
	if wasMember {
		delete(room.clients, client)
		if h.totalConns > 0 {
			h.totalConns--
		}
	}
	remaining := len(room.clients)
	var shouldCloseRoom bool
	if remaining == 0 && !room.closed {
		if current, exists := h.rooms[room.pollID]; exists && current == room {
			delete(h.rooms, room.pollID)
			room.closed = true
			shouldCloseRoom = true
		}
	}
	room.clientsMu.Unlock()
	h.mu.Unlock()

	if shouldCloseRoom {
		room.stop()
	}
}

// ActiveStats returns the current total connected viewer count and active poll room count.
func (h *Hub) ActiveStats() (totalClients int, activeRooms int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.totalConns, len(h.rooms)
}

// Close shuts down all poll rooms and active Redis subscriptions.
func (h *Hub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	roomsToStop := make([]*pollRoom, 0, len(h.rooms))
	for pollID, room := range h.rooms {
		room.closed = true
		roomsToStop = append(roomsToStop, room)
		delete(h.rooms, pollID)
	}
	h.totalConns = 0
	h.mu.Unlock()

	for _, room := range roomsToStop {
		room.clientsMu.Lock()
		for client := range room.clients {
			client.markDone()
			delete(room.clients, client)
		}
		room.clientsMu.Unlock()
		room.stop()
	}
}

func (h *Hub) reserveSlot(pollID, shareID string) (*pollRoom, *Client, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return nil, nil, ErrHubClosed
	}
	if h.totalConns >= h.cfg.MaxTotalConnections {
		return nil, nil, ErrConnectionLimitReached
	}

	room, exists := h.rooms[pollID]
	if !exists {
		roomCtx, cancel := context.WithCancel(context.Background())
		room = &pollRoom{
			hub:     h,
			pollID:  pollID,
			shareID: shareID,
			ctx:     roomCtx,
			cancel:  cancel,
			clients: make(map[*Client]struct{}),
		}
		h.rooms[pollID] = room
	}

	room.clientsMu.RLock()
	roomCount := len(room.clients)
	room.clientsMu.RUnlock()
	if roomCount >= h.cfg.MaxConnectionsPerPoll {
		if !exists {
			delete(h.rooms, pollID)
			room.cancel()
		}
		return nil, nil, ErrConnectionLimitReached
	}

	h.totalConns++
	client := &Client{
		hub:    h,
		room:   room,
		sendCh: make(chan models.PollRealtimeEvent, h.cfg.ClientBufferSize),
		done:   make(chan struct{}),
	}
	// Reserve totalConns slot even before subscription handshake succeeds; decrement on failure.
	room.clientsMu.Lock()
	room.clients[client] = struct{}{}
	room.clientsMu.Unlock()

	return room, client, nil
}

func (r *pollRoom) ensureSubscribed(ctx context.Context) error {
	r.subMu.Lock()
	defer r.subMu.Unlock()

	if r.closed || r.ctx.Err() != nil {
		return ErrHubClosed
	}
	if r.subscribed {
		return nil
	}

	subCtx, cancel := context.WithTimeout(ctx, r.hub.cfg.SubscribeTimeout)
	defer cancel()

	sub, err := r.hub.pubSub.Subscribe(subCtx, redis.PollUpdatesChannel(r.pollID))
	if err != nil {
		return ErrRealtimeUnavailable
	}

	r.sub = sub
	r.subscribed = true
	go r.run(sub)
	return nil
}

func (r *pollRoom) stop() {
	r.cancel()

	r.subMu.Lock()
	sub := r.sub
	r.sub = nil
	r.subscribed = false
	r.subMu.Unlock()

	if sub != nil {
		_ = sub.Close()
	}
}

func (r *pollRoom) run(initialSub redis.Subscription) {
	sub := initialSub
	defer func() {
		if sub != nil {
			_ = sub.Close()
		}
	}()

	for {
		if sub != nil {
			r.consumeSubscription(sub)
			_ = sub.Close()
			r.subMu.Lock()
			if r.sub == sub {
				r.sub = nil
			}
			r.subMu.Unlock()
			sub = nil
		}

		if r.ctx.Err() != nil {
			return
		}

		reconnected, err := r.reconnectWithBackoff()
		if err != nil || reconnected == nil {
			return
		}
		sub = reconnected

		// Reconcile Redis counters from authoritative MongoDB and broadcast recovered snapshot.
		snapCtx, cancel := context.WithTimeout(r.ctx, r.hub.cfg.SnapshotTimeout)
		snapshot, snapErr := r.hub.snapshots.ReconcileAndGetPublicSnapshot(snapCtx, r.shareID)
		cancel()
		if snapErr != nil {
			log.Printf("warning: failed to reconcile poll %s after Redis reconnect: %v", r.pollID, snapErr)
			continue
		}
		r.broadcast(snapshot)
	}
}

func (r *pollRoom) consumeSubscription(sub redis.Subscription) {
	ch := sub.Channel()
	for {
		select {
		case <-r.ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var event models.PollRealtimeEvent
			if err := json.Unmarshal(msg.Payload, &event); err != nil {
				log.Printf("warning: ignored malformed Redis Pub/Sub payload on %s: %v", msg.Channel, err)
				continue
			}
			r.broadcast(event)
		}
	}
}

func (r *pollRoom) reconnectWithBackoff() (redis.Subscription, error) {
	delay := r.hub.cfg.ReconnectBaseDelay
	channel := redis.PollUpdatesChannel(r.pollID)

	for {
		if r.ctx.Err() != nil {
			return nil, r.ctx.Err()
		}

		timer := time.NewTimer(delay)
		select {
		case <-r.ctx.Done():
			timer.Stop()
			return nil, r.ctx.Err()
		case <-timer.C:
		}

		subCtx, cancel := context.WithTimeout(r.ctx, r.hub.cfg.SubscribeTimeout)
		newSub, err := r.hub.pubSub.Subscribe(subCtx, channel)
		cancel()

		if err == nil {
			r.subMu.Lock()
			if r.ctx.Err() != nil {
				r.subMu.Unlock()
				_ = newSub.Close()
				return nil, r.ctx.Err()
			}
			r.sub = newSub
			r.subMu.Unlock()
			return newSub, nil
		}

		log.Printf("warning: Redis Pub/Sub reconnect failed for poll %s: %v", r.pollID, err)
		delay *= 2
		if delay > r.hub.cfg.ReconnectMaxDelay {
			delay = r.hub.cfg.ReconnectMaxDelay
		}
	}
}

func (r *pollRoom) broadcast(event models.PollRealtimeEvent) {
	r.clientsMu.RLock()
	targets := make([]*Client, 0, len(r.clients))
	for client := range r.clients {
		targets = append(targets, client)
	}
	r.clientsMu.RUnlock()

	var slowClients []*Client
	for _, client := range targets {
		select {
		case <-client.done:
			continue
		default:
		}

		select {
		case client.sendCh <- event:
		default:
			slowClients = append(slowClients, client)
		}
	}

	for _, slow := range slowClients {
		r.hub.UnregisterClient(slow)
	}
}
