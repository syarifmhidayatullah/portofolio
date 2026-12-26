package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// RateLimiter is a small in-memory fixed-window limiter keyed by client IP.
// The app runs as a single instance, so no shared store is needed; counters
// reset on redeploy.
type RateLimiter struct {
	mu     sync.Mutex
	hits   map[string]window
	limit  int
	period time.Duration
	now    func() time.Time
}

type window struct {
	count int
	reset time.Time
}

func NewRateLimiter(limit int, period time.Duration) *RateLimiter {
	return &RateLimiter{hits: map[string]window{}, limit: limit, period: period, now: time.Now}
}

// Allow records one hit for key and reports whether it is within the limit.
func (l *RateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	// Drop expired windows once the map grows, so it cannot leak memory.
	if len(l.hits) > 1000 {
		for k, w := range l.hits {
			if now.After(w.reset) {
				delete(l.hits, k)
			}
		}
	}

	w, ok := l.hits[key]
	if !ok || now.After(w.reset) {
		w = window{reset: now.Add(l.period)}
	}
	w.count++
	l.hits[key] = w
	return w.count <= l.limit
}

// Limit rejects requests over the limit by calling onLimit with status 429.
func (l *RateLimiter) Limit(onLimit func(c *gin.Context, status int)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.Allow(c.ClientIP()) {
			onLimit(c, http.StatusTooManyRequests)
			c.Abort()
			return
		}
		c.Next()
	}
}
