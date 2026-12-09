package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/middleware"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
)

// PollHandler handles authenticated poll management and public share endpoints.
type PollHandler struct {
	pollService services.PollService
}

// NewPollHandler constructs a PollHandler.
func NewPollHandler(pollService services.PollService) *PollHandler {
	return &PollHandler{
		pollService: pollService,
	}
}

// Create handles POST /api/v1/polls.
func (h *PollHandler) Create(c *gin.Context) {
	creatorID, ok := middleware.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{
			Error:      "unauthorized",
			Message:    "Authentication is required",
			StatusCode: http.StatusUnauthorized,
		})
		return
	}

	var req models.CreatePollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:      "invalid_request",
			Message:    "Invalid JSON request payload",
			StatusCode: http.StatusBadRequest,
		})
		return
	}

	poll, err := h.pollService.Create(c.Request.Context(), creatorID, req)
	if err != nil {
		h.writePollError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"poll": poll})
}

// ListMine handles GET /api/v1/polls with pagination.
func (h *PollHandler) ListMine(c *gin.Context) {
	creatorID, ok := middleware.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{
			Error:      "unauthorized",
			Message:    "Authentication is required",
			StatusCode: http.StatusUnauthorized,
		})
		return
	}

	page, limit, ok := parsePaginationParams(c)
	if !ok {
		return
	}

	list, err := h.pollService.ListMine(c.Request.Context(), creatorID, page, limit)
	if err != nil {
		h.writePollError(c, err)
		return
	}

	c.JSON(http.StatusOK, list)
}

// GetSummary handles GET /api/v1/polls/summary for authenticated dashboard metrics.
func (h *PollHandler) GetSummary(c *gin.Context) {
	requesterID, ok := middleware.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{
			Error:      "unauthorized",
			Message:    "Authentication is required",
			StatusCode: http.StatusUnauthorized,
		})
		return
	}

	summary, err := h.pollService.GetSummary(c.Request.Context(), requesterID)
	if err != nil {
		h.writePollError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"summary": summary})
}

// GetByID handles GET /api/v1/polls/:id for the poll creator.
func (h *PollHandler) GetByID(c *gin.Context) {
	requesterID, ok := middleware.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{
			Error:      "unauthorized",
			Message:    "Authentication is required",
			StatusCode: http.StatusUnauthorized,
		})
		return
	}

	poll, err := h.pollService.GetByID(c.Request.Context(), c.Param("id"), requesterID)
	if err != nil {
		h.writePollError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"poll": poll})
}

// GetByShareID handles GET /api/v1/polls/share/:shareId without authentication.
func (h *PollHandler) GetByShareID(c *gin.Context) {
	poll, err := h.pollService.GetByShareID(c.Request.Context(), c.Param("shareId"))
	if err != nil {
		h.writePollError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"poll": poll})
}

// Update handles PATCH /api/v1/polls/:id for the poll creator.
func (h *PollHandler) Update(c *gin.Context) {
	requesterID, ok := middleware.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{
			Error:      "unauthorized",
			Message:    "Authentication is required",
			StatusCode: http.StatusUnauthorized,
		})
		return
	}

	var req models.UpdatePollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.ErrorResponse{
			Error:      "invalid_request",
			Message:    "Invalid JSON request payload",
			StatusCode: http.StatusBadRequest,
		})
		return
	}

	poll, err := h.pollService.Update(c.Request.Context(), c.Param("id"), requesterID, req)
	if err != nil {
		h.writePollError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"poll": poll})
}

// Close handles PATCH /api/v1/polls/:id/close for the poll creator.
func (h *PollHandler) Close(c *gin.Context) {
	requesterID, ok := middleware.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{
			Error:      "unauthorized",
			Message:    "Authentication is required",
			StatusCode: http.StatusUnauthorized,
		})
		return
	}

	poll, err := h.pollService.Close(c.Request.Context(), c.Param("id"), requesterID)
	if err != nil {
		h.writePollError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"poll": poll})
}

// Delete handles DELETE /api/v1/polls/:id for closing/expired polls owned by the authenticated creator.
func (h *PollHandler) Delete(c *gin.Context) {
	requesterID, ok := middleware.GetAuthUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, models.ErrorResponse{
			Error:      "unauthorized",
			Message:    "Authentication is required",
			StatusCode: http.StatusUnauthorized,
		})
		return
	}

	if err := h.pollService.Delete(c.Request.Context(), c.Param("id"), requesterID); err != nil {
		h.writePollError(c, err)
		return
	}

	c.JSON(http.StatusOK, models.MessageResponse{
		Message: "Poll deleted successfully",
	})
}

func parsePaginationParams(c *gin.Context) (int, int, bool) {
	page := 1
	limit := 10

	if rawPage := c.Query("page"); rawPage != "" {
		parsed, err := strconv.Atoi(rawPage)
		if err != nil || parsed < 1 {
			c.JSON(http.StatusBadRequest, models.ErrorResponse{
				Error:      "validation_error",
				Message:    "Query parameter 'page' must be an integer greater than 0",
				StatusCode: http.StatusBadRequest,
			})
			return 0, 0, false
		}
		page = parsed
	}

	if rawLimit := c.Query("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 {
			c.JSON(http.StatusBadRequest, models.ErrorResponse{
				Error:      "validation_error",
				Message:    "Query parameter 'limit' must be an integer greater than 0",
				StatusCode: http.StatusBadRequest,
			})
			return 0, 0, false
		}
		limit = parsed
	}

	return page, limit, true
}

func (h *PollHandler) writePollError(c *gin.Context, err error) {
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

	if errors.Is(err, services.ErrPollForbidden) {
		c.JSON(http.StatusForbidden, models.ErrorResponse{
			Error:      "forbidden",
			Message:    "You do not have permission to access or modify this poll",
			StatusCode: http.StatusForbidden,
		})
		return
	}

	if errors.Is(err, services.ErrPollClosed) {
		c.JSON(http.StatusConflict, models.ErrorResponse{
			Error:      "poll_closed",
			Message:    "Closed or expired polls cannot be modified",
			StatusCode: http.StatusConflict,
		})
		return
	}

	if errors.Is(err, services.ErrPollActiveDeleteBlocked) {
		c.JSON(http.StatusConflict, models.ErrorResponse{
			Error:      "poll_active",
			Message:    "Active polls must be closed or expired before deletion",
			StatusCode: http.StatusConflict,
		})
		return
	}

	c.JSON(http.StatusInternalServerError, models.ErrorResponse{
		Error:      "internal_server_error",
		Message:    "Poll request could not be completed",
		StatusCode: http.StatusInternalServerError,
	})
}
