package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/config"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/middleware"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// VoteHandler handles public voting and poll results endpoints.
type VoteHandler struct {
	voteService services.VoteService
	authCfg     config.AuthSettings
	voteCfg     config.VoteSettings
}

// NewVoteHandler constructs a VoteHandler.
func NewVoteHandler(
	voteService services.VoteService,
	authCfg config.AuthSettings,
	voteCfg config.VoteSettings,
) *VoteHandler {
	return &VoteHandler{
		voteService: voteService,
		authCfg:     authCfg,
		voteCfg:     voteCfg,
	}
}

// EnsureVoterSessionMiddleware ensures anonymous visitors receive a persistent HttpOnly
// voter cookie and a CSRF token cookie before submitting a vote.
func (h *VoteHandler) EnsureVoterSessionMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = h.ensureVoterCookies(c)
		c.Next()
	}
}

// SubmitVote handles POST /api/v1/polls/share/:shareId/votes without requiring login.
func (h *VoteHandler) SubmitVote(c *gin.Context) {
	var req models.SubmitVoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:      "invalid_request",
			Message:    "Invalid JSON request payload",
			StatusCode: http.StatusBadRequest,
		})
		return
	}

	rawVoterID, err := h.ensureVoterCookies(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:      "internal_server_error",
			Message:    "Unable to initialize voter session",
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	resp, err := h.voteService.SubmitVote(
		c.Request.Context(),
		c.Param("shareId"),
		req.OptionID,
		rawVoterID,
	)
	if err != nil {
		h.writeVoteError(c, err)
		return
	}

	c.JSON(http.StatusCreated, resp)
}

// GetResults handles GET /api/v1/polls/share/:shareId/results without requiring login.
func (h *VoteHandler) GetResults(c *gin.Context) {
	rawVoterID, err := h.ensureVoterCookies(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:      "internal_server_error",
			Message:    "Unable to initialize voter session",
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	results, err := h.voteService.GetResults(c.Request.Context(), c.Param("shareId"), rawVoterID)
	if err != nil {
		h.writeVoteError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"results": results})
}

func (h *VoteHandler) ensureVoterCookies(c *gin.Context) (string, error) {
	rawVoterID, err := c.Cookie(h.voteCfg.VoterCookieName)
	if err != nil || !isValidVoterTokenFormat(rawVoterID) {
		generated, genErr := generateRandomHexToken(32)
		if genErr != nil {
			return "", genErr
		}
		rawVoterID = generated
		http.SetCookie(c.Writer, &http.Cookie{
			Name:     h.voteCfg.VoterCookieName,
			Value:    rawVoterID,
			Path:     "/",
			Domain:   h.authCfg.CookieDomain,
			MaxAge:   int(h.voteCfg.VoterCookieTTL.Seconds()),
			Secure:   h.authCfg.CookieSecure,
			HttpOnly: true,
			SameSite: h.authCfg.CookieSameSite,
		})
	}

	if existingCSRF, csrfErr := c.Cookie(h.authCfg.CSRFCookieName); csrfErr != nil || existingCSRF == "" {
		csrfToken, genErr := generateRandomHexToken(32)
		if genErr == nil {
			csrfDomain := h.authCfg.CSRFCookieDomain
			if csrfDomain == "" {
				csrfDomain = h.authCfg.CookieDomain
			}
			http.SetCookie(c.Writer, &http.Cookie{
				Name:     h.authCfg.CSRFCookieName,
				Value:    csrfToken,
				Path:     "/",
				Domain:   csrfDomain,
				MaxAge:   int(h.voteCfg.VoterCookieTTL.Seconds()),
				Secure:   h.authCfg.CookieSecure,
				HttpOnly: false,
				SameSite: h.authCfg.CookieSameSite,
			})
			c.Header(middleware.CSRFHeaderName, csrfToken)
		}
	} else {
		c.Header(middleware.CSRFHeaderName, existingCSRF)
	}

	return rawVoterID, nil
}

func (h *VoteHandler) writeVoteError(c *gin.Context, err error) {
	var valErr *services.ValidationError
	if errors.As(err, &valErr) {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:      "validation_error",
			Message:    valErr.Message,
			StatusCode: http.StatusBadRequest,
		})
		return
	}

	if errors.Is(err, services.ErrPollNotFound) {
		c.JSON(http.StatusNotFound, models.ErrorResponse{
			Error:      "poll_not_found",
			Message:    "Poll was not found",
			StatusCode: http.StatusNotFound,
		})
		return
	}

	if errors.Is(err, services.ErrInvalidVoteOption) {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:      "invalid_option",
			Message:    "Selected option does not belong to this poll",
			StatusCode: http.StatusBadRequest,
		})
		return
	}

	if errors.Is(err, services.ErrVoteOnClosedPoll) {
		c.JSON(http.StatusConflict, models.ErrorResponse{
			Error:      "poll_closed",
			Message:    "This poll is closed and no longer accepting votes",
			StatusCode: http.StatusConflict,
		})
		return
	}

	if errors.Is(err, services.ErrDuplicateVote) {
		c.JSON(http.StatusConflict, models.ErrorResponse{
			Error:      "duplicate_vote",
			Message:    "You have already voted on this poll",
			StatusCode: http.StatusConflict,
		})
		return
	}

	c.JSON(http.StatusInternalServerError, models.ErrorResponse{
		Error:      "internal_server_error",
		Message:    "Vote request could not be completed",
		StatusCode: http.StatusInternalServerError,
	})
}

func isValidVoterTokenFormat(token string) bool {
	if len(token) != 64 {
		return false
	}
	_, err := hex.DecodeString(token)
	return err == nil
}

func generateRandomHexToken(byteLen int) (string, error) {
	buf := make([]byte, byteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
