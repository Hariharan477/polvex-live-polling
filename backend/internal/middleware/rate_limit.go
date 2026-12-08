package middleware

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
	"github.com/gin-gonic/gin"
	goredis "github.com/redis/go-redis/v9"
)

type memoryRateEntry struct {
	count     int
	expiresAt time.Time
}

type memoryRateLimiter struct {
	mu      sync.Mutex
	entries map[string]memoryRateEntry
}

func newMemoryRateLimiter() *memoryRateLimiter {
	return &memoryRateLimiter{entries: make(map[string]memoryRateEntry)}
}

func (m *memoryRateLimiter) allow(key string, limit int, window time.Duration, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, exists := m.entries[key]
	if !exists || now.After(entry.expiresAt) {
		m.entries[key] = memoryRateEntry{
			count:     1,
			expiresAt: now.Add(window),
		}
		return true
	}

	if entry.count >= limit {
		return false
	}

	entry.count++
	m.entries[key] = entry
	return true
}

var rateLimitIncrScript = goredis.NewScript(`
local current = redis.call("INCR", KEYS[1])
if current == 1 then
  redis.call("EXPIRE", KEYS[1], ARGV[1])
end
return current
`)

// RateLimit enforces a per-minute request cap backed by Redis with an in-memory fallback
// when Redis is temporarily unavailable.
func RateLimit(redisClient *goredis.Client, scope string, limitPerMinute int) gin.HandlerFunc {
	if limitPerMinute <= 0 {
		limitPerMinute = 30
	}

	fallback := newMemoryRateLimiter()
	const window = time.Minute

	return func(c *gin.Context) {
		clientKey := fmt.Sprintf("polvex:ratelimit:%s:%s", scope, c.ClientIP())

		allowed := false
		if redisClient != nil {
			ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
			count, err := rateLimitIncrScript.Run(ctx, redisClient, []string{clientKey}, int(window.Seconds())).Int()
			cancel()
			if err == nil {
				allowed = count <= limitPerMinute
			} else {
				allowed = fallback.allow(clientKey, limitPerMinute, window, time.Now().UTC())
			}
		} else {
			allowed = fallback.allow(clientKey, limitPerMinute, window, time.Now().UTC())
		}

		if !allowed {
			c.Header("Retry-After", "60")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, models.ErrorResponse{
				Error:      "rate_limit_exceeded",
				Message:    "Too many requests. Please wait a moment before trying again.",
				StatusCode: http.StatusTooManyRequests,
			})
			return
		}

		c.Next()
	}
}
