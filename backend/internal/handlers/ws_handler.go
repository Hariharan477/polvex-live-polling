package handlers

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/realtime"
	"github.com/Hariharan477/polvex-live-polling/backend/internal/services"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

const (
	defaultWSWriteWait       = 10 * time.Second
	defaultWSPongWait        = 60 * time.Second
	defaultWSPingPeriod      = 25 * time.Second
	defaultWSMaxMessageBytes = 1024
)

// WebSocketOptions configures WebSocket heartbeats, deadlines, and frame size limits.
type WebSocketOptions struct {
	WriteWait       time.Duration
	PongWait        time.Duration
	PingPeriod      time.Duration
	MaxMessageBytes int64
}

func (o WebSocketOptions) withDefaults() WebSocketOptions {
	if o.WriteWait <= 0 {
		o.WriteWait = defaultWSWriteWait
	}
	if o.PongWait <= 0 {
		o.PongWait = defaultWSPongWait
	}
	if o.PingPeriod <= 0 || o.PingPeriod >= o.PongWait {
		o.PingPeriod = defaultWSPingPeriod
		if o.PingPeriod >= o.PongWait {
			o.PingPeriod = (o.PongWait * 9) / 10
		}
		if o.PingPeriod <= 0 {
			o.PingPeriod = 10 * time.Millisecond
		}
	}
	if o.MaxMessageBytes <= 0 {
		o.MaxMessageBytes = defaultWSMaxMessageBytes
	}
	return o
}

// WebSocketHandler handles live public poll result subscriptions over WebSockets.
type WebSocketHandler struct {
	hub            *realtime.Hub
	snapshots      realtime.SnapshotProvider
	allowedOrigins []string
	opts           WebSocketOptions
	upgrader       websocket.Upgrader
}

// NewWebSocketHandler constructs a WebSocketHandler with strict origin validation and default limits.
func NewWebSocketHandler(
	hub *realtime.Hub,
	snapshots realtime.SnapshotProvider,
	allowedOrigins []string,
) *WebSocketHandler {
	return NewWebSocketHandlerWithOptions(hub, snapshots, allowedOrigins, WebSocketOptions{})
}

// NewWebSocketHandlerWithOptions constructs a WebSocketHandler with custom timing/limit options.
func NewWebSocketHandlerWithOptions(
	hub *realtime.Hub,
	snapshots realtime.SnapshotProvider,
	allowedOrigins []string,
	opts WebSocketOptions,
) *WebSocketHandler {
	cleanedOrigins := make([]string, 0, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		trimmed := strings.TrimSpace(origin)
		if trimmed != "" && trimmed != "*" {
			cleanedOrigins = append(cleanedOrigins, trimmed)
		}
	}

	h := &WebSocketHandler{
		hub:            hub,
		snapshots:      snapshots,
		allowedOrigins: cleanedOrigins,
		opts:           opts.withDefaults(),
	}

	h.upgrader = websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 4096,
		CheckOrigin: func(r *http.Request) bool {
			return h.isOriginAllowed(r.Header.Get("Origin"))
		},
		Error: func(w http.ResponseWriter, _ *http.Request, status int, _ error) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(status)
		},
	}

	return h
}

func (h *WebSocketHandler) isOriginAllowed(origin string) bool {
	trimmed := strings.TrimSpace(origin)
	if trimmed == "" || trimmed == "*" {
		return false
	}
	return slices.Contains(h.allowedOrigins, trimmed)
}

// StreamPollResults handles GET /api/v1/polls/share/:shareId/ws without requiring authentication.
func (h *WebSocketHandler) StreamPollResults(c *gin.Context) {
	if !h.isOriginAllowed(c.GetHeader("Origin")) {
		c.JSON(http.StatusForbidden, models.ErrorResponse{
			Error:      "forbidden_origin",
			Message:    "WebSocket origin is not allowed",
			StatusCode: http.StatusForbidden,
		})
		return
	}

	if h.hub == nil || h.snapshots == nil {
		c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
			Error:      "realtime_unavailable",
			Message:    "Live results service is unavailable",
			StatusCode: http.StatusServiceUnavailable,
		})
		return
	}

	shareID := c.Param("shareId")
	pollID, err := h.snapshots.ResolvePollIDByShareID(c.Request.Context(), shareID)
	if err != nil {
		if errors.Is(err, services.ErrPollNotFound) {
			c.JSON(http.StatusNotFound, models.ErrorResponse{
				Error:      "poll_not_found",
				Message:    "Poll was not found",
				StatusCode: http.StatusNotFound,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, models.ErrorResponse{
			Error:      "internal_server_error",
			Message:    "Unable to load shared poll",
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	client, snapshot, err := h.hub.RegisterClient(c.Request.Context(), pollID, shareID)
	if err != nil {
		switch {
		case errors.Is(err, services.ErrPollNotFound):
			c.JSON(http.StatusNotFound, models.ErrorResponse{
				Error:      "poll_not_found",
				Message:    "Poll was not found",
				StatusCode: http.StatusNotFound,
			})
		case errors.Is(err, realtime.ErrConnectionLimitReached):
			c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
				Error:      "connection_limit_reached",
				Message:    "Too many active live viewers; retry shortly",
				StatusCode: http.StatusServiceUnavailable,
			})
		default:
			c.JSON(http.StatusServiceUnavailable, models.ErrorResponse{
				Error:      "realtime_unavailable",
				Message:    "Live updates temporarily unavailable",
				StatusCode: http.StatusServiceUnavailable,
			})
		}
		return
	}

	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		h.hub.UnregisterClient(client)
		return
	}

	// Send initial authoritative snapshot before launching pumps so frame #1 is always
	// the consistent baseline snapshot, and single-writer ownership stays strict.
	if writeErr := writeJSONWithDeadline(conn, snapshot, h.opts.WriteWait); writeErr != nil {
		_ = conn.Close()
		h.hub.UnregisterClient(client)
		return
	}

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		h.writePump(conn, client, snapshot)
	}()

	go func() {
		defer wg.Done()
		h.readPump(conn, client)
	}()

	wg.Wait()
}

func (h *WebSocketHandler) writePump(
	conn *websocket.Conn,
	client *realtime.Client,
	initialSnapshot models.PollRealtimeEvent,
) {
	ticker := time.NewTicker(h.opts.PingPeriod)
	defer func() {
		ticker.Stop()
		h.hub.UnregisterClient(client)
		_ = conn.Close()
	}()

	lastTotalVotes := initialSnapshot.TotalVotes
	lastStatus := initialSnapshot.Status
	lastExpired := initialSnapshot.IsExpired
	lastOptionCount := len(initialSnapshot.Options)

	for {
		select {
		case <-client.Done():
			_ = conn.SetWriteDeadline(time.Now().Add(h.opts.WriteWait))
			_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
			return

		case event := <-client.Send():
			// Deduplicate any Pub/Sub vote_update already included in the initial snapshot.
			if event.Type == models.RealtimeEventVoteUpdate &&
				event.TotalVotes <= lastTotalVotes &&
				event.Status == lastStatus &&
				event.IsExpired == lastExpired &&
				len(event.Options) == lastOptionCount {
				continue
			}

			if err := writeJSONWithDeadline(conn, event, h.opts.WriteWait); err != nil {
				return
			}
			if event.Type == models.RealtimeEventSnapshot || event.TotalVotes > lastTotalVotes {
				lastTotalVotes = event.TotalVotes
			}
			lastStatus = event.Status
			lastExpired = event.IsExpired
			lastOptionCount = len(event.Options)

		case <-ticker.C:
			if err := conn.SetWriteDeadline(time.Now().Add(h.opts.WriteWait)); err != nil {
				return
			}
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (h *WebSocketHandler) readPump(conn *websocket.Conn, client *realtime.Client) {
	defer func() {
		h.hub.UnregisterClient(client)
		_ = conn.Close()
	}()

	conn.SetReadLimit(h.opts.MaxMessageBytes)
	_ = conn.SetReadDeadline(time.Now().Add(h.opts.PongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(h.opts.PongWait))
	})

	for {
		// Viewers only send control frames (pongs); reject oversized frames via ReadLimit
		// and ignore any untrusted client payloads.
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func writeJSONWithDeadline(conn *websocket.Conn, payload any, writeWait time.Duration) error {
	if err := conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
		return err
	}
	return conn.WriteJSON(payload)
}
