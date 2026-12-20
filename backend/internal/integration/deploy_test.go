package integration

// What a hosting platform changes: a proxy in front of the process, and a
// pinger that calls it every few minutes.

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/config"
	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// promoPreview hits a route limited to 15 requests per client per 10 minutes.
func promoPreview(t *testing.T, env *testsupport.Env, forwardedFor string) int {
	t.Helper()
	res := env.Do(t, testsupport.Request{
		Method:  http.MethodPost,
		Path:    "/api/v1/promo/preview",
		Headers: map[string]string{"X-Forwarded-For": forwardedFor},
		Body:    map[string]any{"code": "NOPE", "subtotalPaise": 10000},
	})
	return res.Status
}

// Behind a platform proxy every request arrives from the proxy's address. If
// the API keyed on that, one customer's retries would lock out all the others.
func TestRateLimitsAreKeyedPerVisitorBehindAProxy(t *testing.T) {
	testsupport.RequireDB(t)
	env := testsupport.NewEnvWithOptions(t, testsupport.EnvOptions{
		Config: func(c *config.Config) { c.TrustedProxyHops = 1 },
	})

	var last int
	for i := 0; i < 16; i++ {
		last = promoPreview(t, env, "198.51.100.1")
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("the 16th request from one visitor got %d, want 429", last)
	}
	if got := promoPreview(t, env, "198.51.100.2"); got == http.StatusTooManyRequests {
		t.Errorf("a different visitor was throttled by the first one's requests")
	}
}

// With no proxy configured the header is somebody typing, never a reason to
// give them a fresh allowance.
func TestForwardedForIsIgnoredWithoutAProxy(t *testing.T) {
	testsupport.RequireDB(t)
	env := testsupport.NewEnvWithOptions(t, testsupport.EnvOptions{})

	var last int
	for i := 0; i < 16; i++ {
		// A new made-up address each time: a client trying to dodge the limit.
		last = promoPreview(t, env, "198.51.100."+strconv.Itoa(i+1))
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("rotating X-Forwarded-For dodged the rate limit: 16th request got %d", last)
	}
}

// /livez is what the uptime pinger calls. It must answer without a database.
func TestLivezNeverTouchesTheDatabase(t *testing.T) {
	testsupport.RequireDB(t)
	env := testsupport.NewEnv(t)

	res := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/livez"})
	res.ExpectStatus(t, http.StatusOK)
	if cc := res.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store so a CDN never answers for the process", cc)
	}

	// Close the pool, as a database outage would leave it: /livez still
	// answers while /health reports the problem.
	env.DB.Close()
	env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/livez"}).ExpectStatus(t, http.StatusOK)
	env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/health"}).ExpectStatus(t, http.StatusServiceUnavailable)
}
