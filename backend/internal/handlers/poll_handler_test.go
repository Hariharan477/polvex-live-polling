package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/middleware"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/repository"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type stubPollRepo struct {
	polls map[string]models.Poll
}

func newStubPollRepo() *stubPollRepo {
	return &stubPollRepo{polls: make(map[string]models.Poll)}
}

func (s *stubPollRepo) EnsureIndexes(_ context.Context) error { return nil }
func (s *stubPollRepo) Create(_ context.Context, poll *models.Poll) error {
	if poll.ID.IsZero() {
		poll.ID = bson.NewObjectID()
	}
	s.polls[poll.ID.Hex()] = *poll
	return nil
}
func (s *stubPollRepo) FindByID(_ context.Context, id string) (*models.Poll, error) {
	p, ok := s.polls[id]
	if !ok || p.DeletedAt != nil {
		return nil, repository.ErrPollNotFound
	}
	copyPoll := p
	return &copyPoll, nil
}
func (s *stubPollRepo) FindByShareID(_ context.Context, shareID string) (*models.Poll, error) {
	for _, p := range s.polls {
		if p.ShareID == shareID && p.DeletedAt == nil {
			copyPoll := p
			return &copyPoll, nil
		}
	}
	return nil, repository.ErrPollNotFound
}
func (s *stubPollRepo) ListByCreator(_ context.Context, creatorID string, page, limit int) ([]models.Poll, int64, error) {
	var matching []models.Poll
	for _, p := range s.polls {
		if p.CreatorID.Hex() == creatorID && p.DeletedAt == nil {
			matching = append(matching, p)
		}
	}
	sort.Slice(matching, func(i, j int) bool {
		return matching[i].CreatedAt.After(matching[j].CreatedAt)
	})
	total := int64(len(matching))
	start := (page - 1) * limit
	if start >= len(matching) {
		return []models.Poll{}, total, nil
	}
	end := start + limit
	if end > len(matching) {
		end = len(matching)
	}
	return matching[start:end], total, nil
}
func (s *stubPollRepo) ListAllByCreator(_ context.Context, creatorID string) ([]models.Poll, error) {
	var matching []models.Poll
	for _, p := range s.polls {
		if p.CreatorID.Hex() == creatorID && p.DeletedAt == nil {
			matching = append(matching, p)
		}
	}
	sort.Slice(matching, func(i, j int) bool {
		return matching[i].CreatedAt.After(matching[j].CreatedAt)
	})
	return matching, nil
}
func (s *stubPollRepo) Update(_ context.Context, poll *models.Poll) error {
	existing, ok := s.polls[poll.ID.Hex()]
	if !ok || existing.DeletedAt != nil || existing.CreatorID != poll.CreatorID {
		return repository.ErrPollNotFound
	}
	m := s.polls
	m[poll.ID.Hex()] = *poll
	return nil
}
func (s *stubPollRepo) Close(_ context.Context, pollID, creatorID string, updatedAt time.Time) (*models.Poll, error) {
	existing, ok := s.polls[pollID]
	if !ok || existing.DeletedAt != nil || existing.CreatorID.Hex() != creatorID {
		return nil, repository.ErrPollNotFound
	}
	existing.Status = models.PollStatusClosed
	existing.UpdatedAt = updatedAt
	s.polls[pollID] = existing
	copyPoll := existing
	return &copyPoll, nil
}
func (s *stubPollRepo) SoftDelete(_ context.Context, pollID, creatorID string, deletedAt time.Time) (*models.Poll, error) {
	existing, ok := s.polls[pollID]
	if !ok || existing.DeletedAt != nil || existing.CreatorID.Hex() != creatorID {
		return nil, repository.ErrPollNotFound
	}
	ts := deletedAt
	existing.DeletedAt = &ts
	existing.UpdatedAt = deletedAt
	s.polls[pollID] = existing
	copyPoll := existing
	return &copyPoll, nil
}

func registerUserAndGetCookie(t *testing.T, engine http.Handler, email string) (*http.Cookie, *http.Cookie) {
	t.Helper()
	payload, _ := json.Marshal(models.RegisterRequest{
		FullName: "Test Creator",
		Email:    email,
		Password: "Password123",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register failed (%d): %s", rec.Code, rec.Body.String())
	}

	var authCookie, csrfCookie *http.Cookie
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == "polvex_access_token" {
			authCookie = ck
		}
		if ck.Name == "polvex_csrf_token" {
			csrfCookie = ck
		}
	}
	return authCookie, csrfCookie
}

func TestPollHandlersEndToEnd(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userRepo := newStubUserRepo()
	pollRepo := newStubPollRepo()
	authCfg := testAuthSettings()
	authSvc := services.NewAuthService(userRepo, authCfg)
	authHandler := NewAuthHandler(authSvc, authCfg)
	pollSvc := services.NewPollService(pollRepo)
	pollHandler := NewPollHandler(pollSvc)

	engine := gin.New()
	engine.Use(middleware.CSRFProtection([]string{"http://localhost:5173"}, []string{authCfg.CookieName}, authCfg.CSRFCookieName))
	engine.POST("/api/v1/auth/register", authHandler.Register)
	engine.GET("/api/v1/polls/share/:shareId", pollHandler.GetByShareID)

	protected := engine.Group("/api/v1/polls")
	protected.Use(middleware.RequireAuth(authSvc, authCfg.CookieName))
	{
		protected.POST("", pollHandler.Create)
		protected.GET("", pollHandler.ListMine)
		protected.GET("/summary", pollHandler.GetSummary)
		protected.GET("/:id", pollHandler.GetByID)
		protected.PATCH("/:id", pollHandler.Update)
		protected.PATCH("/:id/close", pollHandler.Close)
	}

	cookieA, csrfA := registerUserAndGetCookie(t, engine, "creatorA@example.com")
	cookieB, csrfB := registerUserAndGetCookie(t, engine, "creatorB@example.com")

	// 1. Unauthenticated poll creation rejected with 401
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/v1/polls", bytes.NewReader([]byte(`{"question":"Valid question?","options":["A","B"]}`)))
	unauthReq.Header.Set("Content-Type", "application/json")
	unauthReq.Header.Set("Origin", "http://localhost:5173")
	unauthRec := httptest.NewRecorder()
	engine.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated poll creation, got %d", unauthRec.Code)
	}

	// 2. Creator A creates valid poll (even if spoofed creatorId is sent, server ignores it)
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/polls", bytes.NewReader([]byte(`{"question":"Best realtime protocol?","description":"Select one","options":["WebSockets","SSE"],"creatorId":"000000000000000000000000"}`)))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("Origin", "http://localhost:5173")
	createReq.Header.Set(middleware.CSRFHeaderName, csrfA.Value)
	createReq.AddCookie(cookieA)
	createReq.AddCookie(csrfA)
	createRec := httptest.NewRecorder()
	engine.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d (%s)", createRec.Code, createRec.Body.String())
	}

	var createBody struct {
		Poll models.PollResponse `json:"poll"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createBody); err != nil {
		t.Fatalf("decode create response failed: %v", err)
	}
	if createBody.Poll.CreatorID == "000000000000000000000000" || createBody.Poll.ShareID == "" {
		t.Fatalf("unexpected creatorId or shareId: %+v", createBody.Poll)
	}

	// 3. Creator B lists polls -> sees 0 polls
	listBReq := httptest.NewRequest(http.MethodGet, "/api/v1/polls?page=1&limit=10", nil)
	listBReq.AddCookie(cookieB)
	listBRec := httptest.NewRecorder()
	engine.ServeHTTP(listBRec, listBReq)
	if listBRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on list, got %d", listBRec.Code)
	}
	var listB models.PollListResponse
	if err := json.Unmarshal(listBRec.Body.Bytes(), &listB); err != nil {
		t.Fatalf("decode listB failed: %v", err)
	}
	if listB.Total != 0 || len(listB.Polls) != 0 {
		t.Fatalf("creator B should see 0 polls, got %+v", listB)
	}

	// 4. Creator B cannot access private details/results setup, modify, or close Creator A's poll (401/403)
	unauthGetReq := httptest.NewRequest(http.MethodGet, "/api/v1/polls/"+createBody.Poll.ID, nil)
	unauthGetRec := httptest.NewRecorder()
	engine.ServeHTTP(unauthGetRec, unauthGetReq)
	if unauthGetRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized on unauthenticated /polls/:id, got %d", unauthGetRec.Code)
	}

	nonOwnerGetReq := httptest.NewRequest(http.MethodGet, "/api/v1/polls/"+createBody.Poll.ID, nil)
	nonOwnerGetReq.AddCookie(cookieB)
	nonOwnerGetRec := httptest.NewRecorder()
	engine.ServeHTTP(nonOwnerGetRec, nonOwnerGetReq)
	if nonOwnerGetRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden on non-owner /polls/:id, got %d", nonOwnerGetRec.Code)
	}

	ownerGetReq := httptest.NewRequest(http.MethodGet, "/api/v1/polls/"+createBody.Poll.ID, nil)
	ownerGetReq.AddCookie(cookieA)
	ownerGetRec := httptest.NewRecorder()
	engine.ServeHTTP(ownerGetRec, ownerGetReq)
	if ownerGetRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on owner /polls/:id, got %d", ownerGetRec.Code)
	}

	// Creator B cannot modify Creator A's poll (403 Forbidden)
	updBReq := httptest.NewRequest(http.MethodPatch, "/api/v1/polls/"+createBody.Poll.ID, bytes.NewReader([]byte(`{"question":"Tampered question?"}`)))
	updBReq.Header.Set("Content-Type", "application/json")
	updBReq.Header.Set("Origin", "http://localhost:5173")
	updBReq.Header.Set(middleware.CSRFHeaderName, csrfB.Value)
	updBReq.AddCookie(cookieB)
	updBReq.AddCookie(csrfB)
	updBRec := httptest.NewRecorder()
	engine.ServeHTTP(updBRec, updBReq)
	if updBRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden on unauthorized modification, got %d", updBRec.Code)
	}

	// 5. Public share endpoint works without authentication
	shareReq := httptest.NewRequest(http.MethodGet, "/api/v1/polls/share/"+createBody.Poll.ShareID, nil)
	shareRec := httptest.NewRecorder()
	engine.ServeHTTP(shareRec, shareReq)
	if shareRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on public share link, got %d", shareRec.Code)
	}

	// 6. Creator A closes poll successfully
	closeReq := httptest.NewRequest(http.MethodPatch, "/api/v1/polls/"+createBody.Poll.ID+"/close", nil)
	closeReq.Header.Set("Origin", "http://localhost:5173")
	closeReq.Header.Set(middleware.CSRFHeaderName, csrfA.Value)
	closeReq.AddCookie(cookieA)
	closeReq.AddCookie(csrfA)
	closeRec := httptest.NewRecorder()
	engine.ServeHTTP(closeRec, closeReq)
	if closeRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on poll close, got %d (%s)", closeRec.Code, closeRec.Body.String())
	}
	var closedBody struct {
		Poll models.PollResponse `json:"poll"`
	}
	if err := json.Unmarshal(closeRec.Body.Bytes(), &closedBody); err != nil {
		t.Fatalf("decode close body failed: %v", err)
	}
	if closedBody.Poll.Status != models.PollStatusClosed {
		t.Fatalf("expected status 'closed', got %q", closedBody.Poll.Status)
	}

	// 7. Authenticated summary endpoint returns exact creator metrics; unauthenticated returns 401
	unauthSummaryReq := httptest.NewRequest(http.MethodGet, "/api/v1/polls/summary", nil)
	unauthSummaryRec := httptest.NewRecorder()
	engine.ServeHTTP(unauthSummaryRec, unauthSummaryReq)
	if unauthSummaryRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated /polls/summary, got %d", unauthSummaryRec.Code)
	}

	sumReq := httptest.NewRequest(http.MethodGet, "/api/v1/polls/summary", nil)
	sumReq.AddCookie(cookieA)
	sumRec := httptest.NewRecorder()
	engine.ServeHTTP(sumRec, sumReq)
	if sumRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on authenticated /polls/summary, got %d (%s)", sumRec.Code, sumRec.Body.String())
	}
	var sumBody struct {
		Summary models.PollSummaryResponse `json:"summary"`
	}
	if err := json.Unmarshal(sumRec.Body.Bytes(), &sumBody); err != nil {
		t.Fatalf("decode summary failed: %v", err)
	}
	if sumBody.Summary.TotalPolls != 1 || sumBody.Summary.ClosedPolls != 1 || len(sumBody.Summary.RecentPolls) != 1 {
		t.Fatalf("unexpected creator A summary: %+v", sumBody.Summary)
	}
}

func TestPollDeleteHTTPAndCSRFFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)

	userRepo := newStubUserRepo()
	pollRepo := newStubPollRepo()
	voteRepo := &stubVoteRepo{}
	voteCounters := newStubVoteCounterStore()
	authCfg := testAuthSettings()
	voteCfg := config.VoteSettings{
		VoterCookieName: "polvex_voter_id",
		VoterCookieTTL:  365 * 24 * time.Hour,
		VoterHashSecret: "test-pepper",
		RateLimitPerMin: 20,
	}

	authSvc := services.NewAuthService(userRepo, authCfg)
	authHandler := NewAuthHandler(authSvc, authCfg)
	pollSvc := services.NewPollServiceWithDependencies(pollRepo, voteRepo, voteCounters)
	pollHandler := NewPollHandler(pollSvc)
	voteSvc := services.NewVoteService(pollRepo, voteRepo, voteCounters, voteCfg.VoterHashSecret)
	voteHandler := NewVoteHandler(voteSvc, authCfg, voteCfg)

	engine := gin.New()
	engine.Use(middleware.CSRFProtection([]string{"http://localhost:5173"}, []string{authCfg.CookieName, voteCfg.VoterCookieName}, authCfg.CSRFCookieName))
	engine.POST("/api/v1/auth/register", authHandler.Register)
	engine.GET("/api/v1/polls/share/:shareId", pollHandler.GetByShareID)
	engine.GET("/api/v1/polls/share/:shareId/results", voteHandler.EnsureVoterSessionMiddleware(), voteHandler.GetResults)
	engine.POST("/api/v1/polls/share/:shareId/votes", voteHandler.SubmitVote)

	protected := engine.Group("/api/v1/polls")
	protected.Use(middleware.RequireAuth(authSvc, authCfg.CookieName))
	{
		protected.POST("", pollHandler.Create)
		protected.GET("", pollHandler.ListMine)
		protected.GET("/summary", pollHandler.GetSummary)
		protected.GET("/:id", pollHandler.GetByID)
		protected.PATCH("/:id/close", pollHandler.Close)
		protected.DELETE("/:id", pollHandler.Delete)
	}

	cookieA, csrfA := registerUserAndGetCookie(t, engine, "ownerA@example.com")
	cookieB, csrfB := registerUserAndGetCookie(t, engine, "otherB@example.com")

	// Creator A creates a poll
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/polls", bytes.NewReader([]byte(`{
		"question": "Should this closed poll be soft-deleted?",
		"options": ["Keep", "Archive"]
	}`)))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("Origin", "http://localhost:5173")
	createReq.Header.Set(middleware.CSRFHeaderName, csrfA.Value)
	createReq.AddCookie(cookieA)
	createReq.AddCookie(csrfA)
	createRec := httptest.NewRecorder()
	engine.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d (%s)", createRec.Code, createRec.Body.String())
	}

	var created struct {
		Poll models.PollResponse `json:"poll"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created poll failed: %v", err)
	}

	// Seed an initial vote via public results bootstrap + vote submission so historical vote exists
	resultsBootReq := httptest.NewRequest(http.MethodGet, "/api/v1/polls/share/"+created.Poll.ShareID+"/results", nil)
	resultsBootRec := httptest.NewRecorder()
	engine.ServeHTTP(resultsBootRec, resultsBootReq)
	if resultsBootRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on results bootstrap, got %d", resultsBootRec.Code)
	}
	var voterCookie, voterCSRF *http.Cookie
	for _, ck := range resultsBootRec.Result().Cookies() {
		if ck.Name == voteCfg.VoterCookieName {
			voterCookie = ck
		}
		if ck.Name == authCfg.CSRFCookieName {
			voterCSRF = ck
		}
	}
	if voterCookie == nil || voterCSRF == nil {
		t.Fatal("expected voter session and CSRF cookies from results bootstrap")
	}

	voteBody, _ := json.Marshal(models.SubmitVoteRequest{OptionID: created.Poll.Options[0].ID})
	voteReq := httptest.NewRequest(http.MethodPost, "/api/v1/polls/share/"+created.Poll.ShareID+"/votes", bytes.NewReader(voteBody))
	voteReq.Header.Set("Content-Type", "application/json")
	voteReq.Header.Set("Origin", "http://localhost:5173")
	voteReq.Header.Set(middleware.CSRFHeaderName, voterCSRF.Value)
	voteReq.AddCookie(voterCookie)
	voteReq.AddCookie(voterCSRF)
	voteRec := httptest.NewRecorder()
	engine.ServeHTTP(voteRec, voteReq)
	if voteRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on public vote before delete, got %d (%s)", voteRec.Code, voteRec.Body.String())
	}

	// Active poll deletion must return 409 Conflict
	activeDelReq := httptest.NewRequest(http.MethodDelete, "/api/v1/polls/"+created.Poll.ID, nil)
	activeDelReq.Header.Set("Origin", "http://localhost:5173")
	activeDelReq.Header.Set(middleware.CSRFHeaderName, csrfA.Value)
	activeDelReq.AddCookie(cookieA)
	activeDelReq.AddCookie(csrfA)
	activeDelRec := httptest.NewRecorder()
	engine.ServeHTTP(activeDelRec, activeDelReq)
	if activeDelRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict deleting active poll, got %d (%s)", activeDelRec.Code, activeDelRec.Body.String())
	}

	// Close the poll
	closeReq := httptest.NewRequest(http.MethodPatch, "/api/v1/polls/"+created.Poll.ID+"/close", nil)
	closeReq.Header.Set("Origin", "http://localhost:5173")
	closeReq.Header.Set(middleware.CSRFHeaderName, csrfA.Value)
	closeReq.AddCookie(cookieA)
	closeReq.AddCookie(csrfA)
	closeRec := httptest.NewRecorder()
	engine.ServeHTTP(closeRec, closeReq)
	if closeRec.Code != http.StatusOK {
		t.Fatalf("expected 200 closing poll, got %d", closeRec.Code)
	}

	// Missing CSRF token on DELETE must return 403
	noCSRFDelReq := httptest.NewRequest(http.MethodDelete, "/api/v1/polls/"+created.Poll.ID, nil)
	noCSRFDelReq.Header.Set("Origin", "http://localhost:5173")
	noCSRFDelReq.AddCookie(cookieA)
	noCSRFDelReq.AddCookie(csrfA)
	noCSRFDelRec := httptest.NewRecorder()
	engine.ServeHTTP(noCSRFDelRec, noCSRFDelReq)
	if noCSRFDelRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden when CSRF header missing on DELETE, got %d", noCSRFDelRec.Code)
	}

	// Non-owner DELETE on closed poll must return 403
	nonOwnerDelReq := httptest.NewRequest(http.MethodDelete, "/api/v1/polls/"+created.Poll.ID, nil)
	nonOwnerDelReq.Header.Set("Origin", "http://localhost:5173")
	nonOwnerDelReq.Header.Set(middleware.CSRFHeaderName, csrfB.Value)
	nonOwnerDelReq.AddCookie(cookieB)
	nonOwnerDelReq.AddCookie(csrfB)
	nonOwnerDelRec := httptest.NewRecorder()
	engine.ServeHTTP(nonOwnerDelRec, nonOwnerDelReq)
	if nonOwnerDelRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden on non-owner DELETE, got %d", nonOwnerDelRec.Code)
	}

	// Owner DELETE on closed poll succeeds with 200 OK
	ownerDelReq := httptest.NewRequest(http.MethodDelete, "/api/v1/polls/"+created.Poll.ID, nil)
	ownerDelReq.Header.Set("Origin", "http://localhost:5173")
	ownerDelReq.Header.Set(middleware.CSRFHeaderName, csrfA.Value)
	ownerDelReq.AddCookie(cookieA)
	ownerDelReq.AddCookie(csrfA)
	ownerDelRec := httptest.NewRecorder()
	engine.ServeHTTP(ownerDelRec, ownerDelReq)
	if ownerDelRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on owner DELETE, got %d (%s)", ownerDelRec.Code, ownerDelRec.Body.String())
	}

	// Owner GET, public share, results, and vote submission must all return 404 after deletion
	for _, tc := range []struct {
		name   string
		method string
		path   string
		cookie *http.Cookie
	}{
		{"owner get by id", http.MethodGet, "/api/v1/polls/" + created.Poll.ID, cookieA},
		{"public share view", http.MethodGet, "/api/v1/polls/share/" + created.Poll.ShareID, nil},
		{"public results", http.MethodGet, "/api/v1/polls/share/" + created.Poll.ShareID + "/results", nil},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.cookie != nil {
			req.AddCookie(tc.cookie)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s expected 404 after delete, got %d", tc.name, rec.Code)
		}
	}

	voteAfterDelReq := httptest.NewRequest(http.MethodPost, "/api/v1/polls/share/"+created.Poll.ShareID+"/votes", bytes.NewReader(voteBody))
	voteAfterDelReq.Header.Set("Content-Type", "application/json")
	voteAfterDelReq.Header.Set("Origin", "http://localhost:5173")
	voteAfterDelReq.Header.Set(middleware.CSRFHeaderName, voterCSRF.Value)
	voteAfterDelReq.AddCookie(voterCookie)
	voteAfterDelReq.AddCookie(voterCSRF)
	voteAfterDelRec := httptest.NewRecorder()
	engine.ServeHTTP(voteAfterDelRec, voteAfterDelReq)
	if voteAfterDelRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when voting on deleted poll, got %d", voteAfterDelRec.Code)
	}

	// Summary excludes deleted poll and historical vote record remains intact
	sumReq := httptest.NewRequest(http.MethodGet, "/api/v1/polls/summary", nil)
	sumReq.AddCookie(cookieA)
	sumRec := httptest.NewRecorder()
	engine.ServeHTTP(sumRec, sumReq)
	if sumRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /polls/summary after delete, got %d", sumRec.Code)
	}
	var sumBody struct {
		Summary models.PollSummaryResponse `json:"summary"`
	}
	if err := json.Unmarshal(sumRec.Body.Bytes(), &sumBody); err != nil {
		t.Fatalf("decode summary after delete failed: %v", err)
	}
	if sumBody.Summary.TotalPolls != 0 || sumBody.Summary.ClosedPolls != 0 || sumBody.Summary.TotalVotes != 0 || len(sumBody.Summary.RecentPolls) != 0 {
		t.Fatalf("expected zeroed summary after delete, got %+v", sumBody.Summary)
	}

	voteRepo.mu.Lock()
	preservedVotes := len(voteRepo.votes)
	voteRepo.mu.Unlock()
	if preservedVotes != 1 {
		t.Fatalf("expected 1 historical vote preserved in voteRepo, got %d", preservedVotes)
	}

	voteCounters.mu.Lock()
	redisStillInit := voteCounters.initialized[created.Poll.ID]
	voteCounters.mu.Unlock()
	if redisStillInit {
		t.Fatal("expected Redis counters for deleted poll to be cleaned up")
	}
}
