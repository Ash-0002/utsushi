package frontdoor

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func newFront(t *testing.T) (front *httptest.Server, apiHits, pageHits *[]string, lastIn *http.Request) {
	t.Helper()
	var api, pages []string
	var seen http.Request

	apiH := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api = append(api, r.URL.Path)
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		w.WriteHeader(http.StatusTeapot)
	})
	next := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages = append(pages, r.URL.Path)
		seen = *r.Clone(r.Context())
		w.Header().Set("Set-Cookie", "next=1; Path=/")
		_, _ = io.WriteString(w, "<html>page</html>")
	}))
	t.Cleanup(next.Close)

	u, _ := url.Parse(next.URL)
	front = httptest.NewServer(Wrap(apiH, u, slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(front.Close)
	return front, &api, &pages, &seen
}

func get(t *testing.T, srv *httptest.Server, path string, hdr map[string]string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v // net/http sends req.Host, not a Host header
			continue
		}
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func TestRoutingSendsOnlyAPIPathsToTheAPI(t *testing.T) {
	front, api, pages, _ := newFront(t)

	for _, p := range []string{"/api/v1/products", "/api/v1/admin/orders", "/api/v1/nope", "/api/v1", "/health", "/livez"} {
		res, _ := get(t, front, p, nil)
		if res.StatusCode != http.StatusTeapot {
			t.Errorf("%s: status %d, want the API's", p, res.StatusCode)
		}
	}
	for _, p := range []string{"/", "/shop", "/admin/login", "/_next/static/x.js", "/api/revalidate", "/api/v10/x", "/healthy"} {
		res, body := get(t, front, p, nil)
		if res.StatusCode != http.StatusOK || !strings.Contains(body, "page") {
			t.Errorf("%s: status %d body %q, want the storefront", p, res.StatusCode, body)
		}
	}
	if len(*api) != 6 || len(*pages) != 7 {
		t.Errorf("api hits %v, page hits %v", *api, *pages)
	}
}

// The API's CSP is default-src 'none'. If it ever reached an HTML page the
// whole storefront would render blank.
func TestPagesCarryNoAPISecurityHeaders(t *testing.T) {
	front, _, _, _ := newFront(t)
	res, _ := get(t, front, "/shop", nil)
	if csp := res.Header.Get("Content-Security-Policy"); csp != "" {
		t.Errorf("a page got the API's CSP: %q", csp)
	}
	if res.Header.Get("Set-Cookie") == "" {
		t.Error("Set-Cookie from the storefront was dropped")
	}
}

func TestForwardedHeadersTellNextTheTruth(t *testing.T) {
	front, _, _, seen := newFront(t)
	get(t, front, "/shop", map[string]string{
		"X-Forwarded-Proto": "https",
		"X-Forwarded-For":   "203.0.113.9",
		"Host":              "shop.example.test",
	})
	if got := seen.Header.Get("X-Forwarded-Proto"); got != "https" {
		t.Errorf("X-Forwarded-Proto = %q, want the platform's https", got)
	}
	if seen.Host != "shop.example.test" {
		t.Errorf("Host = %q, want the browser's host so Next.js builds correct absolute URLs", seen.Host)
	}
}

func TestStorefrontDownGivesARetryPageNotAnError(t *testing.T) {
	dead, _ := url.Parse("http://127.0.0.1:1") // nothing listens here
	front := httptest.NewServer(Wrap(http.NotFoundHandler(), dead, nil))
	defer front.Close()

	res, body := get(t, front, "/", nil)
	if res.StatusCode != http.StatusBadGateway || res.Header.Get("Retry-After") == "" {
		t.Errorf("status %d, Retry-After %q", res.StatusCode, res.Header.Get("Retry-After"))
	}
	if !strings.Contains(body, "starting up") || strings.Contains(body, "dial tcp") {
		t.Errorf("body should be friendly and leak nothing: %q", body)
	}
}
