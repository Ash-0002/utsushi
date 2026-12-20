// Package middleware holds the cross-cutting HTTP concerns. Order matters and
// is fixed in internal/router: requestID, recover, logger, CORS, rate limit.
package middleware

import (
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Ash-0002/utsushi/backend/internal/response"
)

const RequestIDKey = "request_id"

// RequestID stamps every request and echoes it in a header. A customer
// complaint plus this id is enough to find the exact log line.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-Id")
		if id == "" {
			id = uuid.NewString()
		}
		c.Set(RequestIDKey, id)
		c.Header("X-Request-Id", id)
		c.Next()
	}
}

func RequestIDOf(c *gin.Context) string {
	if v, ok := c.Get(RequestIDKey); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// Recover turns a panic into a logged 500 instead of a dropped connection.
func Recover(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic recovered",
					"request_id", RequestIDOf(c),
					"path", c.Request.URL.Path,
					"panic", r,
				)
				response.Internal(c)
			}
		}()
		c.Next()
	}
}

// Logger writes one structured line per request. Query strings are dropped:
// they can carry a customer's phone number on the tracking endpoint.
func Logger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		level := slog.LevelInfo
		switch status := c.Writer.Status(); {
		case status >= 500:
			level = slog.LevelError
		case status >= 400:
			level = slog.LevelWarn
		}

		log.Log(c.Request.Context(), level, "request",
			"request_id", RequestIDOf(c),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
	}
}

// CORS allows exactly the configured origins, with credentials. Never "*",
// because admin requests carry cookies.
func CORS(origins []string, log *slog.Logger) gin.HandlerFunc {
	// Rejections are logged once per distinct origin. Without this a CORS
	// mismatch is completely invisible from the server side: the browser
	// blocks the response, the customer sees an empty cart or a dead
	// button, and the log shows a perfectly ordinary 200. The commonest
	// cause is a near-miss that looks identical to a human -- 127.0.0.1
	// against localhost, http against https, or a trailing slash -- so the
	// message prints both sides to compare.
	var seen sync.Map
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		// When the site and the API share one address, the browser still
		// sends an Origin on a POST. It is this server's own address, which
		// the browser never blocks, so it needs no header and deserves no
		// warning. Host is what the browser asked for; a page on another
		// site cannot make it match.
		if origin != "" && sameHost(origin, c.Request.Host) {
			c.Next()
			return
		}
		if origin != "" && !slices.Contains(origins, origin) {
			if _, dup := seen.LoadOrStore(origin, true); !dup {
				log.Warn("CORS: origin not allowed, browser will block the response",
					"origin", origin,
					"allowed", origins,
				)
			}
		}
		if origin != "" && slices.Contains(origins, origin) {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers",
				"Content-Type, Authorization, X-Request-Id, Idempotency-Key")
			c.Header("Access-Control-Max-Age", "600")
			c.Header("Vary", "Origin")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// sameHost reports whether an Origin names the host the request was sent to.
func sameHost(origin, host string) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, host)
}

// SecurityHeaders are set on every response. The CSP is deliberately strict:
// this API serves JSON, never HTML.
func SecurityHeaders(isProd bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		if isProd {
			c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

// ClientIP is the address rate limits and the login log key on. It prefers the
// address TrustedProxyHops worked out, then Gin's own resolution.
func ClientIP(c *gin.Context) string {
	if v, ok := c.Get(clientIPKey); ok {
		if ip, ok := v.(string); ok && ip != "" {
			return ip
		}
	}
	ip := c.ClientIP()
	if ip == "" {
		ip = strings.Split(c.Request.RemoteAddr, ":")[0]
	}
	return ip
}
