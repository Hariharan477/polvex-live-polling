package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/redis"
)

type fakeSub struct {
	ch        chan redis.Message
	closeOnce sync.Once
	closed    atomic.Bool
}

func newFakeSub() *fakeSub {
	return &fakeSub{ch: make(chan redis.Message, 32)}
}

func (s *fakeSub) Channel() <-chan redis.Message { return s.ch }

func (s *fakeSub) Close() error {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		close(s.ch)
	})
	return nil
}

type fakeBroker struct {
	mu           sync.Mutex
	subsByChan   map[string][]*fakeSub
	subCalls     atomic.Int32
	failNextSubs atomic.Int32
	onSubscribe  func(channel string)
}

func newFakeBroker() *fakeBroker {
	return &fakeBroker{
		subsByChan: make(map[string][]*fakeSub),
	}
}

func (b *fakeBroker) Publish(_ context.Context, channel string, payload []byte) error {
	b.mu.Lock()
	targets := append([]*fakeSub(nil), b.subsByChan[channel]...)
	b.mu.Unlock()

	for _, sub := range targets {
		if sub.closed.Load() {
			continue
		}
		select {
		case sub.ch <- redis.Message{Channel: channel, Payload: payload}:
		default:
		}
	}
	return nil
}

func (b *fakeBroker) Subscribe(_ context.Context, channels ...string) (redis.Subscription, error) {
	b.subCalls.Add(1)
	if b.failNextSubs.Load() > 0 {
		b.failNextSubs.Add(-1)
		return nil, errors.New("redis unavailable")
	}
	if len(channels) == 0 {
		return nil, errors.New("missing channel")
	}
	sub := newFakeSub()
	b.mu.Lock()
	b.subsByChan[channels[0]] = append(b.subsByChan[channels[0]], sub)
	b.mu.Unlock()

	if b.onSubscribe != nil {
		b.onSubscribe(channels[0])
	}
	return sub, nil
}

func (b *fakeBroker) disconnectChannel(channel string) {
	b.mu.Lock()
	subs := b.subsByChan[channel]
	b.subsByChan[channel] = nil
	b.mu.Unlock()
	for _, s := range subs {
		_ = s.Close()
	}
}

type fakeSnapshots struct {
	pollID        string
	shareID       string
	callOrder     []string
	mu            sync.Mutex
	snapshot      models.PollRealtimeEvent
	reconciled    models.PollRealtimeEvent
	reconcileCnt  atomic.Int32
	onGetSnapshot func()
}

func (f *fakeSnapshots) ResolvePollIDByShareID(_ context.Context, _ string) (string, error) {
	return f.pollID, nil
}

func (f *fakeSnapshots) GetPublicSnapshot(_ context.Context, _ string) (models.PollRealtimeEvent, error) {
	f.mu.Lock()
	f.callOrder = append(f.callOrder, "snapshot")
	f.mu.Unlock()
	if f.onGetSnapshot != nil {
		f.onGetSnapshot()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snapshot, nil
}

func (f *fakeSnapshots) ReconcileAndGetPublicSnapshot(_ context.Context, _ string) (models.PollRealtimeEvent, error) {
	f.reconcileCnt.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reconciled, nil
}

func TestHubSubscribesBeforeSnapshotAndCleansUpResources(t *testing.T) {
	broker := newFakeBroker()
	snaps := &fakeSnapshots{
		pollID:  "poll-1",
		shareID: "share_poll_1",
		snapshot: models.PollRealtimeEvent{
			Type:       models.RealtimeEventSnapshot,
			PollID:     "poll-1",
			ShareID:    "share_poll_1",
			Question:   "Initial?",
			Status:     models.PollStatusOpen,
			TotalVotes: 1,
			Timestamp:  time.Now().UTC(),
		},
	}

	broker.onSubscribe = func(_ string) {
		snaps.mu.Lock()
		snaps.callOrder = append(snaps.callOrder, "subscribe")
		snaps.mu.Unlock()
	}

	// Simulate an event published mid-snapshot fetch; subscribe-before-snapshot guarantees buffering.
	snaps.onGetSnapshot = func() {
		ev := models.PollRealtimeEvent{
			Type:       models.RealtimeEventVoteUpdate,
			PollID:     "poll-1",
			ShareID:    "share_poll_1",
			Question:   "Initial?",
			Status:     models.PollStatusOpen,
			TotalVotes: 2,
			Timestamp:  time.Now().UTC(),
		}
		raw, _ := json.Marshal(ev)
		_ = broker.Publish(context.Background(), redis.PollUpdatesChannel("poll-1"), raw)
	}

	hub := NewHub(broker, snaps, HubConfig{MaxTotalConnections: 10, MaxConnectionsPerPoll: 5})
	defer hub.Close()

	client, initial, err := hub.RegisterClient(context.Background(), "poll-1", "share_poll_1")
	if err != nil {
		t.Fatalf("RegisterClient failed: %v", err)
	}
	if initial.TotalVotes != 1 {
		t.Fatalf("expected snapshot TotalVotes=1, got %d", initial.TotalVotes)
	}

	if len(snaps.callOrder) < 2 || snaps.callOrder[0] != "subscribe" || snaps.callOrder[1] != "snapshot" {
		t.Fatalf("expected subscribe before snapshot, got %v", snaps.callOrder)
	}

	select {
	case ev := <-client.Send():
		if ev.TotalVotes != 2 {
			t.Fatalf("expected mid-snapshot buffered event TotalVotes=2, got %d", ev.TotalVotes)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for mid-snapshot vote update")
	}

	total, rooms := hub.ActiveStats()
	if total != 1 || rooms != 1 {
		t.Fatalf("expected (1,1) stats, got (%d,%d)", total, rooms)
	}

	hub.UnregisterClient(client)
	total, rooms = hub.ActiveStats()
	if total != 0 || rooms != 0 {
		t.Fatalf("expected (0,0) stats after cleanup, got (%d,%d)", total, rooms)
	}
}

func TestHubEnforcesConnectionLimits(t *testing.T) {
	broker := newFakeBroker()
	snaps := &fakeSnapshots{
		pollID:   "poll-lim",
		shareID:  "share_lim_1",
		snapshot: models.PollRealtimeEvent{Type: models.RealtimeEventSnapshot, PollID: "poll-lim", ShareID: "share_lim_1"},
	}

	hub := NewHub(broker, snaps, HubConfig{
		MaxTotalConnections:   3,
		MaxConnectionsPerPoll: 2,
	})
	defer hub.Close()

	c1, _, err := hub.RegisterClient(context.Background(), "poll-lim", "share_lim_1")
	if err != nil {
		t.Fatalf("c1 failed: %v", err)
	}
	c2, _, err := hub.RegisterClient(context.Background(), "poll-lim", "share_lim_1")
	if err != nil {
		t.Fatalf("c2 failed: %v", err)
	}

	if _, _, err := hub.RegisterClient(context.Background(), "poll-lim", "share_lim_1"); !errors.Is(err, ErrConnectionLimitReached) {
		t.Fatalf("expected ErrConnectionLimitReached on per-poll cap, got %v", err)
	}

	c3, _, err := hub.RegisterClient(context.Background(), "poll-other", "share_other")
	if err != nil {
		t.Fatalf("c3 failed: %v", err)
	}
	if _, _, err := hub.RegisterClient(context.Background(), "poll-third", "share_third"); !errors.Is(err, ErrConnectionLimitReached) {
		t.Fatalf("expected ErrConnectionLimitReached on global cap, got %v", err)
	}

	hub.UnregisterClient(c1)
	hub.UnregisterClient(c2)
	hub.UnregisterClient(c3)
}

func TestHubReconnectsRedisAndBroadcastsReconciledSnapshot(t *testing.T) {
	broker := newFakeBroker()
	snaps := &fakeSnapshots{
		pollID:  "poll-rec",
		shareID: "share_rec_1",
		snapshot: models.PollRealtimeEvent{
			Type:       models.RealtimeEventSnapshot,
			PollID:     "poll-rec",
			ShareID:    "share_rec_1",
			TotalVotes: 1,
		},
		reconciled: models.PollRealtimeEvent{
			Type:       models.RealtimeEventSnapshot,
			PollID:     "poll-rec",
			ShareID:    "share_rec_1",
			TotalVotes: 4,
		},
	}

	hub := NewHub(broker, snaps, HubConfig{
		ReconnectBaseDelay: 25 * time.Millisecond,
		ReconnectMaxDelay:  60 * time.Millisecond,
	})
	defer hub.Close()

	client, _, err := hub.RegisterClient(context.Background(), "poll-rec", "share_rec_1")
	if err != nil {
		t.Fatalf("RegisterClient failed: %v", err)
	}

	// Simulate transient Redis Pub/Sub failure: disconnect + 1 failed reconnect attempt before recovery.
	broker.failNextSubs.Store(1)
	broker.disconnectChannel(redis.PollUpdatesChannel("poll-rec"))

	select {
	case recovered := <-client.Send():
		if recovered.Type != models.RealtimeEventSnapshot || recovered.TotalVotes != 4 {
			t.Fatalf("expected reconciled snapshot with TotalVotes=4, got %+v", recovered)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for recovered snapshot after Redis reconnect")
	}

	if snaps.reconcileCnt.Load() < 1 {
		t.Fatal("expected ReconcileAndGetPublicSnapshot to be invoked upon Redis recovery")
	}
}
