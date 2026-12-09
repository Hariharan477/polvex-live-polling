package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/middleware"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/repository"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/Hariharan477/polvex-live-polling/backend/pkg/redis"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type stubVoteRepo struct {
	mu    sync.Mutex
	votes []models.Vote
}

func (s *stubVoteRepo) EnsureIndexes(_ context.Context) error { return nil }
func (s *stubVoteRepo) Create(_ context.Context, vote *models.Vote) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.votes {
		if existing.PollID == vote.PollID && existing.VoterIdentifierHash == vote.VoterIdentifierHash {
			return repository.ErrDuplicateVote
		}
	}
	if vote.ID.IsZero() {
		vote.ID = bson.NewObjectID()
	}
	s.votes = append(s.votes, *vote)
	return nil
}
func (s *stubVoteRepo) FindByPollAndVoter(_ context.Context, pollID bson.ObjectID, voterHash string) (*models.Vote, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.votes {
		if v.PollID == pollID && v.VoterIdentifierHash == voterHash {
			copyV := v
			return &copyV, nil
		}
	}
	return nil, repository.ErrVoteNotFound
}
func (s *stubVoteRepo) AggregateCountsByPoll(_ context.Context, pollID bson.ObjectID) (map[string]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	counts := make(map[string]int64)
	for _, v := range s.votes {
		if v.PollID == pollID {
			counts[v.OptionID.Hex()]++
		}
	}
	return counts, nil
}
func (s *stubVoteRepo) AggregateTotalsByPolls(_ context.Context, pollIDs []bson.ObjectID) (map[string]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	wanted := make(map[bson.ObjectID]struct{}, len(pollIDs))
	for _, id := range pollIDs {
		wanted[id] = struct{}{}
	}
	totals := make(map[string]int64, len(pollIDs))
	for _, v := range s.votes {
		if _, ok := wanted[v.PollID]; ok {
			totals[v.PollID.Hex()]++
		}
	}
	return totals, nil
}

type stubVoteCounterStore struct {
	mu          sync.Mutex
	initialized map[string]bool
	counts      map[string]map[string]int64
	counted     map[string]bool
}

func newStubVoteCounterStore() *stubVoteCounterStore {
	return &stubVoteCounterStore{
		initialized: make(map[string]bool),
		counts:      make(map[string]map[string]int64),
		counted:     make(map[string]bool),
	}
}

func (s *stubVoteCounterStore) RecordVote(_ context.Context, pollID, optionID, voteID string) (redis.RecordVoteResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.counted[voteID] {
		return redis.RecordVoteResult{Incremented: false, Initialized: s.initialized[pollID]}, nil
	}
	if !s.initialized[pollID] {
		return redis.RecordVoteResult{Incremented: false, Initialized: false}, nil
	}
	if s.counts[pollID] == nil {
		s.counts[pollID] = make(map[string]int64)
	}
	s.counts[pollID][optionID]++
	s.counted[voteID] = true
	return redis.RecordVoteResult{Incremented: true, Initialized: true}, nil
}

func (s *stubVoteCounterStore) GetOptionCounts(_ context.Context, pollID string, optionIDs []string) (map[string]int64, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.initialized[pollID] {
		return nil, false, nil
	}
	out := make(map[string]int64, len(optionIDs))
	for _, id := range optionIDs {
		out[id] = s.counts[pollID][id]
	}
	return out, true, nil
}

func (s *stubVoteCounterStore) ReconcilePollCounts(_ context.Context, pollID string, optionIDs []string, authoritativeCounts map[string]int64, countedVoteID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[pollID] = make(map[string]int64, len(optionIDs))
	for _, id := range optionIDs {
		s.counts[pollID][id] = authoritativeCounts[id]
	}
	s.initialized[pollID] = true
	if countedVoteID != "" {
		s.counted[countedVoteID] = true
	}
	return nil
}

func (s *stubVoteCounterStore) DeletePollCounters(_ context.Context, pollID string, _ []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.counts, pollID)
	delete(s.initialized, pollID)
	return nil
}

func TestVoteHandlersCSRFConcurrencyAndRateLimiting(t *testing.T) {
	gin.SetMode(gin.TestMode)

	pollRepo := newStubPollRepo()
	voteRepo := &stubVoteRepo{}
	voteCounters := newStubVoteCounterStore()
	authCfg := testAuthSettings()
	voteCfg := config.VoteSettings{
		VoterCookieName: "polvex_voter_id",
		VoterCookieTTL:  365 * 24 * time.Hour,
		VoterHashSecret: "test-pepper",
		RateLimitPerMin: 10,
	}

	optA := bson.NewObjectID()
	optB := bson.NewObjectID()
	poll := &models.Poll{
		ID:       bson.NewObjectID(),
		ShareID:  "public_share_vote_123",
		Question: "Favorite framework?",
		Options: []models.PollOption{
			{ID: optA, Text: "Gin"},
			{ID: optB, Text: "Fiber"},
		},
		CreatorID: bson.NewObjectID(),
		Status:    models.PollStatusOpen,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	_ = pollRepo.Create(context.Background(), poll)

	voteSvc := services.NewVoteService(pollRepo, voteRepo, voteCounters, voteCfg.VoterHashSecret)
	voteHandler := NewVoteHandler(voteSvc, authCfg, voteCfg)

	engine := gin.New()
	engine.Use(middleware.CSRFProtection(
		[]string{"http://localhost:5173"},
		[]string{authCfg.CookieName, voteCfg.VoterCookieName},
		authCfg.CSRFCookieName,
	))
	engine.GET("/api/v1/polls/share/:shareId/results", voteHandler.GetResults)
	engine.POST(
		"/api/v1/polls/share/:shareId/votes",
		middleware.RateLimit(nil, "vote-test", voteCfg.RateLimitPerMin),
		voteHandler.SubmitVote,
	)

	// 1. Initial GET /results issues HttpOnly voter cookie + CSRF cookie without login
	resReq := httptest.NewRequest(http.MethodGet, "/api/v1/polls/share/"+poll.ShareID+"/results", nil)
	resRec := httptest.NewRecorder()
	engine.ServeHTTP(resRec, resReq)
	if resRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on results, got %d (%s)", resRec.Code, resRec.Body.String())
	}

	var voterCookie, csrfCookie *http.Cookie
	for _, ck := range resRec.Result().Cookies() {
		if ck.Name == voteCfg.VoterCookieName {
			voterCookie = ck
		}
		if ck.Name == authCfg.CSRFCookieName {
			csrfCookie = ck
		}
	}
	if voterCookie == nil || !voterCookie.HttpOnly || len(voterCookie.Value) != 64 {
		t.Fatalf("expected HttpOnly 64-char voter cookie, got %+v", voterCookie)
	}
	if csrfCookie == nil || csrfCookie.Value == "" {
		t.Fatalf("expected CSRF cookie, got %+v", csrfCookie)
	}

	// 2. Submitting vote with voter cookie but WITHOUT X-CSRF-Token returns 403
	noCsrfReq := httptest.NewRequest(http.MethodPost, "/api/v1/polls/share/"+poll.ShareID+"/votes", bytes.NewReader([]byte(`{"optionId":"`+optA.Hex()+`"}`)))
	noCsrfReq.Header.Set("Content-Type", "application/json")
	noCsrfReq.Header.Set("Origin", "http://localhost:5173")
	noCsrfReq.AddCookie(voterCookie)
	noCsrfReq.AddCookie(csrfCookie)
	noCsrfRec := httptest.NewRecorder()
	engine.ServeHTTP(noCsrfRec, noCsrfReq)
	if noCsrfRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden without CSRF header, got %d", noCsrfRec.Code)
	}

	// 3. Concurrent duplicate vote submissions from same voter cookie -> exactly one 201 and rest 409
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		created   int
		conflicts int
	)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/polls/share/"+poll.ShareID+"/votes", bytes.NewReader([]byte(`{"optionId":"`+optA.Hex()+`"}`)))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "http://localhost:5173")
			req.Header.Set(middleware.CSRFHeaderName, csrfCookie.Value)
			req.AddCookie(voterCookie)
			req.AddCookie(csrfCookie)
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, req)

			mu.Lock()
			defer mu.Unlock()
			switch rec.Code {
			case http.StatusCreated:
				created++
			case http.StatusConflict:
				conflicts++
			default:
				t.Errorf("unexpected status code during concurrent vote: %d (%s)", rec.Code, rec.Body.String())
			}
		}()
	}
	wg.Wait()
	if created != 1 || conflicts != 3 {
		t.Fatalf("expected 1 created and 3 conflicts, got created=%d conflicts=%d", created, conflicts)
	}

	// 4. Subsequent GET /results reflects persisted vote and hasVoted=true
	afterReq := httptest.NewRequest(http.MethodGet, "/api/v1/polls/share/"+poll.ShareID+"/results", nil)
	afterReq.AddCookie(voterCookie)
	afterRec := httptest.NewRecorder()
	engine.ServeHTTP(afterRec, afterReq)
	var afterBody struct {
		Results models.PollResultsResponse `json:"results"`
	}
	if err := json.Unmarshal(afterRec.Body.Bytes(), &afterBody); err != nil {
		t.Fatalf("decode results failed: %v", err)
	}
	if afterBody.Results.TotalVotes != 1 || !afterBody.Results.HasVoted || afterBody.Results.VotedOptionID != optA.Hex() {
		t.Fatalf("unexpected results after vote: %+v", afterBody.Results)
	}

	// 5. Rate limiter triggers 429 Too Many Requests after exceeding limitPerMinute (10)
	var gotRateLimited bool
	for i := 0; i < 12; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/polls/share/"+poll.ShareID+"/votes", bytes.NewReader([]byte(`{"optionId":"`+optA.Hex()+`"}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:5173")
		req.Header.Set(middleware.CSRFHeaderName, csrfCookie.Value)
		req.AddCookie(voterCookie)
		req.AddCookie(csrfCookie)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			gotRateLimited = true
			break
		}
	}
	if !gotRateLimited {
		t.Fatal("expected 429 Too Many Requests when exceeding vote rate limit")
	}
}
