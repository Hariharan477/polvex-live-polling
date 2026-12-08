package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/middleware"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/realtime"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/redis"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type testPubSubSub struct {
	ch     chan redis.Message
	closed atomic.Bool
	once   sync.Once
}

func (s *testPubSubSub) Channel() <-chan redis.Message { return s.ch }
func (s *testPubSubSub) Close() error {
	s.once.Do(func() {
		s.closed.Store(true)
		close(s.ch)
	})
	return nil
}

type testPubSubBroker struct {
	mu            sync.Mutex
	subs          map[string][]*testPubSubSub
	failSubscribe atomic.Bool
	failPublish   atomic.Bool
	publishCount  atomic.Int32
}

func newTestPubSubBroker() *testPubSubBroker {
	return &testPubSubBroker{
		subs: make(map[string][]*testPubSubSub),
	}
}

func (b *testPubSubBroker) Publish(_ context.Context, channel string, payload []byte) error {
	if b.failPublish.Load() {
		return errors.New("redis publish unavailable")
	}
	b.publishCount.Add(1)
	b.mu.Lock()
	targets := append([]*testPubSubSub(nil), b.subs[channel]...)
	b.mu.Unlock()

	copied := make([]byte, len(payload))
	copy(copied, payload)
	for _, s := range targets {
		if s.closed.Load() {
			continue
		}
		select {
		case s.ch <- redis.Message{Channel: channel, Payload: copied}:
		default:
		}
	}
	return nil
}

func (b *testPubSubBroker) Subscribe(_ context.Context, channels ...string) (redis.Subscription, error) {
	if b.failSubscribe.Load() {
		return nil, errors.New("redis subscribe unavailable")
	}
	if len(channels) == 0 {
		return nil, errors.New("channel required")
	}
	s := &testPubSubSub{ch: make(chan redis.Message, 64)}
	b.mu.Lock()
	b.subs[channels[0]] = append(b.subs[channels[0]], s)
	b.mu.Unlock()
	return s, nil
}

func (b *testPubSubBroker) simulateDisconnect(channel string) {
	b.mu.Lock()
	targets := b.subs[channel]
	b.subs[channel] = nil
	b.mu.Unlock()
	for _, s := range targets {
		_ = s.Close()
	}
}

type wsTestHarness struct {
	server       *httptest.Server
	poll         *models.Poll
	optA         bson.ObjectID
	optB         bson.ObjectID
	broker       *testPubSubBroker
	voteCounters *stubVoteCounterStore
	hub          *realtime.Hub
	allowedOrig  string
}

func newWSTestHarness(t *testing.T, hubCfg realtime.HubConfig, wsOpts WebSocketOptions) *wsTestHarness {
	t.Helper()
	gin.SetMode(gin.TestMode)

	pollRepo := newStubPollRepo()
	voteRepo := &stubVoteRepo{}
	voteCounters := newStubVoteCounterStore()
	broker := newTestPubSubBroker()
	authCfg := testAuthSettings()
	voteCfg := config.VoteSettings{
		VoterCookieName: "polvex_voter_id",
		VoterCookieTTL:  365 * 24 * time.Hour,
		VoterHashSecret: "test-ws-secret",
		RateLimitPerMin: 100,
	}

	optA := bson.NewObjectID()
	optB := bson.NewObjectID()
	poll := &models.Poll{
		ID:       bson.NewObjectID(),
		ShareID:  "live_share_poll_123",
		Question: "Realtime consensus?",
		Options: []models.PollOption{
			{ID: optA, Text: "Yes"},
			{ID: optB, Text: "No"},
		},
		CreatorID: bson.NewObjectID(),
		Status:    models.PollStatusOpen,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	_ = pollRepo.Create(context.Background(), poll)

	voteSvc := services.NewVoteServiceWithPubSub(pollRepo, voteRepo, voteCounters, broker, voteCfg.VoterHashSecret)
	voteHandler := NewVoteHandler(voteSvc, authCfg, voteCfg)
	hub := realtime.NewHub(broker, voteSvc, hubCfg)
	allowedOrigin := "http://localhost:5173"
	wsHandler := NewWebSocketHandlerWithOptions(hub, voteSvc, []string{allowedOrigin}, wsOpts)

	engine := gin.New()
	engine.Use(middleware.CORS([]string{allowedOrigin}))
	engine.Use(middleware.CSRFProtection(
		[]string{allowedOrigin},
		[]string{authCfg.CookieName, voteCfg.VoterCookieName},
		authCfg.CSRFCookieName,
	))
	engine.GET("/api/v1/polls/share/:shareId/results", voteHandler.GetResults)
	engine.GET("/api/v1/polls/share/:shareId/ws", wsHandler.StreamPollResults)
	engine.POST("/api/v1/polls/share/:shareId/votes", voteHandler.SubmitVote)

	srv := httptest.NewServer(engine)
	t.Cleanup(func() {
		hub.Close()
		srv.Close()
	})

	return &wsTestHarness{
		server:       srv,
		poll:         poll,
		optA:         optA,
		optB:         optB,
		broker:       broker,
		voteCounters: voteCounters,
		hub:          hub,
		allowedOrig:  allowedOrigin,
	}
}

func (h *wsTestHarness) dialWS(t *testing.T, shareID, origin string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(h.server.URL, "http") + "/api/v1/polls/share/" + shareID + "/ws"
	hdr := http.Header{}
	if origin != "" {
		hdr.Set("Origin", origin)
	}
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
	return dialer.Dial(wsURL, hdr)
}

func (h *wsTestHarness) submitVoteHTTP(t *testing.T, optionID string, cookies []*http.Cookie) (*http.Response, []*http.Cookie) {
	t.Helper()
	client := &http.Client{Timeout: 3 * time.Second}
	if len(cookies) == 0 {
		req, _ := http.NewRequest(http.MethodGet, h.server.URL+"/api/v1/polls/share/"+h.poll.ShareID+"/results", nil)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET results failed: %v", err)
		}
		cookies = res.Cookies()
		_ = res.Body.Close()
	}

	var csrfVal string
	for _, c := range cookies {
		if c.Name == "polvex_csrf_token" {
			csrfVal = c.Value
		}
	}

	body, _ := json.Marshal(models.SubmitVoteRequest{OptionID: optionID})
	postReq, _ := http.NewRequest(http.MethodPost, h.server.URL+"/api/v1/polls/share/"+h.poll.ShareID+"/votes", bytes.NewReader(body))
	postReq.Header.Set("Origin", h.allowedOrig)
	postReq.Header.Set("Content-Type", "application/json")
	if csrfVal != "" {
		postReq.Header.Set("X-CSRF-Token", csrfVal)
	}
	for _, c := range cookies {
		postReq.AddCookie(c)
	}

	postRes, err := client.Do(postReq)
	if err != nil {
		t.Fatalf("POST vote failed: %v", err)
	}
	return postRes, cookies
}

func readEvent(t *testing.T, conn *websocket.Conn) models.PollRealtimeEvent {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("failed reading WS event: %v", err)
	}
	var ev models.PollRealtimeEvent
	if err := json.Unmarshal(msg, &ev); err != nil {
		t.Fatalf("invalid WS JSON payload: %v", err)
	}
	// Security invariant: ensure private creatorId/voterIdentifierHash fields never appear.
	rawStr := string(msg)
	if strings.Contains(rawStr, "creatorId") || strings.Contains(rawStr, "voterIdentifier") {
		t.Fatalf("private field leaked in WS payload: %s", rawStr)
	}
	return ev
}

func TestWebSocketEndToEndBroadcastDuplicateRedisRecoveryAndCleanup(t *testing.T) {
	h := newWSTestHarness(t, realtime.HubConfig{
		ReconnectBaseDelay: 25 * time.Millisecond,
		ReconnectMaxDelay:  60 * time.Millisecond,
	}, WebSocketOptions{
		PingPeriod:      100 * time.Millisecond,
		PongWait:        500 * time.Millisecond,
		MaxMessageBytes: 256,
	})

	// Test 9: Invalid and nonexistent share IDs rejected cleanly before WS upgrade.
	if _, resp, err := h.dialWS(t, "bad!id", h.allowedOrig); err == nil || resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for malformed shareId, got resp=%v err=%v", resp, err)
	}
	if _, resp, err := h.dialWS(t, "missing_share_id_999", h.allowedOrig); err == nil || resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for nonexistent shareId, got resp=%v err=%v", resp, err)
	}

	// Test 10: Unauthorized and empty Origins rejected with 403 before WS upgrade.
	if _, resp, err := h.dialWS(t, h.poll.ShareID, "https://evil.example"); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for evil origin, got resp=%v err=%v", resp, err)
	}
	if _, resp, err := h.dialWS(t, h.poll.ShareID, ""); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for missing origin, got resp=%v err=%v", resp, err)
	}

	// Test 1 & 8: Two browser clients connect and both receive initial consistent snapshot.
	clientA, _, err := h.dialWS(t, h.poll.ShareID, h.allowedOrig)
	if err != nil {
		t.Fatalf("clientA connect failed: %v", err)
	}
	clientB, _, err := h.dialWS(t, h.poll.ShareID, h.allowedOrig)
	if err != nil {
		t.Fatalf("clientB connect failed: %v", err)
	}

	snapA := readEvent(t, clientA)
	snapB := readEvent(t, clientB)
	if snapA.Type != models.RealtimeEventSnapshot || snapB.Type != models.RealtimeEventSnapshot || snapA.TotalVotes != 0 || snapB.TotalVotes != 0 {
		t.Fatalf("unexpected initial snapshots: A=%+v B=%+v", snapA, snapB)
	}

	// Test 2 & 3: Client A votes; Client B receives automatic live update.
	res1, cookiesA := h.submitVoteHTTP(t, h.optA.Hex(), nil)
	_ = res1.Body.Close()
	if res1.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created for vote 1, got %d", res1.StatusCode)
	}

	updA := readEvent(t, clientA)
	updB := readEvent(t, clientB)
	if updA.TotalVotes != 1 || updB.TotalVotes != 1 || updB.Type != models.RealtimeEventVoteUpdate {
		t.Fatalf("expected TotalVotes=1 update on both clients: A=%+v B=%+v", updA, updB)
	}

	// Test 4 & 5: Duplicate vote from Client A returns 409 and publishes zero extra Redis events;
	// Vote 2 from a new voter delivers consecutive update TotalVotes=2.
	beforeCount := h.broker.publishCount.Load()
	dupRes, _ := h.submitVoteHTTP(t, h.optB.Hex(), cookiesA)
	_ = dupRes.Body.Close()
	if dupRes.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for duplicate vote, got %d", dupRes.StatusCode)
	}
	if h.broker.publishCount.Load() != beforeCount {
		t.Fatalf("duplicate vote triggered extra Redis publish")
	}

	res2, _ := h.submitVoteHTTP(t, h.optB.Hex(), nil)
	_ = res2.Body.Close()
	if res2.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created for vote 2, got %d", res2.StatusCode)
	}
	updB2 := readEvent(t, clientB)
	_ = readEvent(t, clientA)
	if updB2.TotalVotes != 2 {
		t.Fatalf("expected consecutive TotalVotes=2 on Client B, got %+v", updB2)
	}

	// Test 7: Client B disconnects and reconnects, receiving fresh snapshot + subsequent vote.
	_ = clientB.Close()
	clientBReconn, _, err := h.dialWS(t, h.poll.ShareID, h.allowedOrig)
	if err != nil {
		t.Fatalf("clientB reconnect failed: %v", err)
	}
	snapReconn := readEvent(t, clientBReconn)
	if snapReconn.Type != models.RealtimeEventSnapshot || snapReconn.TotalVotes != 2 {
		t.Fatalf("expected authoritative reconnect snapshot TotalVotes=2, got %+v", snapReconn)
	}

	// Test 6: Simulate Redis outage while a vote commits to MongoDB, then Redis recovers.
	h.broker.failPublish.Store(true)
	h.broker.failSubscribe.Store(true)
	h.broker.simulateDisconnect(redis.PollUpdatesChannel(h.poll.ID.Hex()))

	res3, _ := h.submitVoteHTTP(t, h.optA.Hex(), nil)
	_ = res3.Body.Close()
	if res3.StatusCode != http.StatusCreated {
		t.Fatalf("expected vote during Redis outage to persist in MongoDB, got %d", res3.StatusCode)
	}

	h.broker.failPublish.Store(false)
	h.broker.failSubscribe.Store(false)

	recA := readEvent(t, clientA)
	recB := readEvent(t, clientBReconn)
	if recA.Type != models.RealtimeEventSnapshot || recA.TotalVotes != 3 || recB.TotalVotes != 3 {
		t.Fatalf("expected reconciled recovery snapshot TotalVotes=3, got A=%+v B=%+v", recA, recB)
	}

	// Oversized incoming frame terminates client cleanly without affecting other viewers.
	oversized := bytes.Repeat([]byte("x"), 512)
	_ = clientBReconn.WriteMessage(websocket.TextMessage, oversized)
	_ = clientBReconn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, readErr := clientBReconn.ReadMessage(); readErr == nil {
		t.Fatal("expected oversized message sender to be disconnected")
	}
	_ = clientBReconn.Close()

	// Test 12: Closing remaining viewer cleans up Hub rooms and connections to zero.
	_ = clientA.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		total, rooms := h.hub.ActiveStats()
		if total == 0 && rooms == 0 {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	total, rooms := h.hub.ActiveStats()
	t.Fatalf("expected (0,0) active stats after disconnect cleanup, got (%d,%d)", total, rooms)
}

func TestWebSocketConcurrentVoting(t *testing.T) {
	h := newWSTestHarness(t, realtime.HubConfig{}, WebSocketOptions{})

	viewer, _, err := h.dialWS(t, h.poll.ShareID, h.allowedOrig)
	if err != nil {
		t.Fatalf("viewer dial failed: %v", err)
	}
	defer func() { _ = viewer.Close() }()
	_ = readEvent(t, viewer)

	const voters = 8
	var wg sync.WaitGroup
	wg.Add(voters)
	for i := 0; i < voters; i++ {
		opt := h.optA.Hex()
		if i%2 == 1 {
			opt = h.optB.Hex()
		}
		go func(choice string) {
			defer wg.Done()
			res, _ := h.submitVoteHTTP(t, choice, nil)
			_ = res.Body.Close()
			if res.StatusCode != http.StatusCreated {
				t.Errorf("concurrent vote failed with status %d", res.StatusCode)
			}
		}(opt)
	}
	wg.Wait()

	var latest models.PollRealtimeEvent
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && latest.TotalVotes < voters {
		latest = readEvent(t, viewer)
	}

	if latest.TotalVotes != voters {
		t.Fatalf("expected final live TotalVotes=%d, got %d", voters, latest.TotalVotes)
	}
}
