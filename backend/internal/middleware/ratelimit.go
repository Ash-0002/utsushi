package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/response"
)

// limiter is an in-memory fixed-window counter.
//
// Deliberately not Redis: this API runs as a single instance and the traffic
// is a few hundred requests a day. When it runs on more than one instance the
// counters stop being shared, and that is the trigger to move this to
// Postgres or Redis -- not before.
type limiter struct {
	mu      sync.Mutex
	windows map[string]*window
	limit   int
	per     time.Duration
}

type window struct {
	count int
	reset time.Time
}

func newLimiter(limit int, per time.Duration) *limiter {
	l := &limiter{windows: make(map[string]*window), limit: limit, per: per}
	go l.reap()
	return l
}

// reap stops the map growing without bound from one-off IPs.
func (l *limiter) reap() {
	for range time.Tick(5 * time.Minute) {
		now := time.Now()
		l.mu.Lock()
		for k, w := range l.windows {
			if now.After(w.reset) {
				delete(l.windows, k)
			}
		}
		l.mu.Unlock()
	}
}

// allow reports whether the key may proceed, and how long until the window
// resets when it may not.
func (l *limiter) allow(key string) (bool, time.Duration) {
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	w, ok := l.windows[key]
	if !ok || now.After(w.reset) {
		l.windows[key] = &window{count: 1, reset: now.Add(l.per)}
		return true, 0
	}
	if w.count >= l.limit {
		return false, time.Until(w.reset)
	}
	w.count++
	return true, 0
}

// RateLimit keys on client IP. Each call to this function creates an
// independent bucket, so routes do not share an allowance.
func RateLimit(limit int, per time.Duration) gin.HandlerFunc {
	l := newLimiter(limit, per)
	return func(c *gin.Context) {
		if isInternal(c) {
			c.Next()
			return
		}
		ok, retryAfter := l.allow(ClientIP(c))
		if !ok {
			c.Header("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
			response.Error(c, http.StatusTooManyRequests, response.CodeRateLimited,
				"Too many requests. Please wait a moment and try again.")
			return
		}
		c.Next()
	}
}

// RateLimitBy is RateLimit with a caller-chosen key. The admin group uses it
// to count per account rather than per IP, because two owners behind one
// office connection must not share an allowance.
//
// A key function returning "" falls back to the client IP, so a misplaced
// limiter still limits something.
func RateLimitBy(limit int, per time.Duration, key func(*gin.Context) string) gin.HandlerFunc {
	l := newLimiter(limit, per)
	return func(c *gin.Context) {
		if isInternal(c) {
			c.Next()
			return
		}
		k := key(c)
		if k == "" {
			k = ClientIP(c)
		}
		ok, retryAfter := l.allow(k)
		if !ok {
			c.Header("Retry-After", strconv.Itoa(int(retryAfter.Seconds())+1))
			response.Error(c, http.StatusTooManyRequests, response.CodeRateLimited,
				"Too many requests. Please wait a moment and try again.")
			return
		}
		c.Next()
	}
}
