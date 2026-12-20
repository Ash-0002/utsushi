package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func ipSeen(t *testing.T, hops int, remote string, xff ...string) string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.Use(TrustedProxyHops(hops))
	var got string
	r.GET("/", func(c *gin.Context) { got = ClientIP(c); c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = remote
	for _, v := range xff {
		req.Header.Add("X-Forwarded-For", v)
	}
	r.ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestClientIPBehindProxies(t *testing.T) {
	const proxy = "10.1.2.3:4444"
	cases := []struct {
		name string
		hops int
		xff  []string
		want string
	}{
		{"no proxy configured ignores the header entirely", 0, []string{"198.51.100.7"}, "10.1.2.3"},
		{"one hop reads the rightmost entry", 1, []string{"198.51.100.7"}, "198.51.100.7"},
		// The client typed 1.1.1.1 itself; the proxy appended the real address.
		{"one hop ignores what the client wrote on the left", 1, []string{"1.1.1.1, 198.51.100.7"}, "198.51.100.7"},
		{"two hops skips our own second proxy", 2, []string{"198.51.100.7, 172.16.0.9"}, "198.51.100.7"},
		{"two hops, spoof on the left still ignored", 2, []string{"1.1.1.1, 198.51.100.7, 172.16.0.9"}, "198.51.100.7"},
		{"repeated header lines count as one list", 1, []string{"1.1.1.1", "198.51.100.7"}, "198.51.100.7"},
		{"too few entries: not through our proxies, fall back", 2, []string{"198.51.100.7"}, "10.1.2.3"},
		{"no header at all falls back", 1, nil, "10.1.2.3"},
		{"garbage falls back instead of becoming a rate-limit key", 1, []string{"not-an-ip"}, "10.1.2.3"},
		{"port is stripped", 1, []string{"198.51.100.7:5555"}, "198.51.100.7"},
		{"ipv6", 1, []string{"[2001:db8::1]"}, "2001:db8::1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ipSeen(t, tc.hops, proxy, tc.xff...); got != tc.want {
				t.Errorf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func limited(t *testing.T, hops int, remote string) bool {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.Use(TrustedProxyHops(hops))
	r.GET("/", RateLimit(2, time.Minute), func(c *gin.Context) { c.Status(http.StatusOK) })

	var last int
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", "198.51.100.7")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		last = rec.Code
	}
	return last == http.StatusTooManyRequests
}

// The storefront renders pages by calling this API from the same container.
// Behind a proxy that peer is loopback, and it must not share one visitor's
// allowance. Everything else keeps its limit.
func TestOnlyTheStorefrontProcessSkipsTheRateLimit(t *testing.T) {
	if limited(t, 1, "127.0.0.1:5000") {
		t.Error("a loopback caller behind a proxy was rate limited")
	}
	if !limited(t, 1, "10.1.2.3:5000") {
		t.Error("a request through the proxy was not rate limited")
	}
	// No proxy configured: loopback is just a developer's own browser, and the
	// limits stay on so they can be seen working.
	if !limited(t, 0, "127.0.0.1:5000") {
		t.Error("with no proxy configured, loopback lost its rate limit")
	}
}
