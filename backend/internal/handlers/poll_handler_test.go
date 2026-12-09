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
	if !ok {
		return nil, repository.ErrPollNotFound
	}
	copyPoll := p
	return &copyPoll, nil
}
func (s *stubPollRepo) FindByShareID(_ context.Context, shareID string) (*models.Poll, error) {
	for _, p := range s.polls {
		if p.ShareID == shareID {
			copyPoll := p
			return &copyPoll, nil
		}
	}
	return nil, repository.ErrPollNotFound
}
func (s *stubPollRepo) ListByCreator(_ context.Context, creatorID string, page, limit int) ([]models.Poll, int64, error) {
	var matching []models.Poll
	for _, p := range s.polls {
		if p.CreatorID.Hex() == creatorID {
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
		if p.CreatorID.Hex() == creatorID {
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
	if !ok || existing.CreatorID != poll.CreatorID {
		return repository.ErrPollNotFound
	}
	m := s.polls
	m[poll.ID.Hex()] = *poll
	return nil
}
func (s *stubPollRepo) Close(_ context.Context, pollID, creatorID string, updatedAt time.Time) (*models.Poll, error) {
	existing, ok := s.polls[pollID]
	if !ok || existing.CreatorID.Hex() != creatorID {
		return nil, repository.ErrPollNotFound
	}
	existing.Status = models.PollStatusClosed
	existing.UpdatedAt = updatedAt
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
