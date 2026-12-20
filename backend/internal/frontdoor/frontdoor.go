// Package frontdoor lets one process serve the whole site.
//
// The storefront is a Next.js server and the API is this Go server. On a free
// host they would get two web addresses, and two addresses means two origins:
// the admin login cookie (SameSite=Lax, so it is never sent on a cross-site
// request) would not travel from the admin pages to the API, and every call
// would need CORS. Putting the Go server in front removes the whole class of
// problem: it answers /api/v1 and the health checks itself and passes
// everything else to Next.js on the loopback interface. The browser sees one
// address.
//
// Pages are passed through untouched, which matters: the API's own security
// headers (a Content-Security-Policy of default-src 'none') would blank every
// page if they were applied to HTML.
package frontdoor

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// Wrap returns a handler that sends API paths to api and everything else to
// the Next.js server at upstream.
func Wrap(api http.Handler, upstream *url.URL, log *slog.Logger) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(upstream)
			// Next.js builds absolute URLs from the Host it was asked for, so
			// keep the one the browser used rather than 127.0.0.1:3000.
			pr.Out.Host = pr.In.Host

			// SetXForwarded replaces X-Forwarded-Proto with what this hop saw
			// (plain http, because the platform ends TLS before us). Keep the
			// platform's value so Next.js knows the page is served over https.
			proto := pr.In.Header.Get("X-Forwarded-Proto")
			pr.SetXForwarded()
			if proto != "" {
				pr.Out.Header.Set("X-Forwarded-Proto", proto)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			// Almost always: the first seconds after a cold start, before
			// Next.js is listening. Say so, and ask the browser to retry.
			if !errors.Is(err, http.ErrAbortHandler) && log != nil {
				log.Warn("storefront unavailable", "path", r.URL.Path, "error", err)
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Retry-After", "5")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(waking))
		},
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) {
			api.ServeHTTP(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

// isAPIPath is the whole routing rule. Anything under /api/v1/ is the API,
// including paths that do not exist: those must get the API's JSON 404, not a
// storefront page.
func isAPIPath(p string) bool {
	return p == "/health" || p == "/livez" ||
		p == "/api/v1" || strings.HasPrefix(p, "/api/v1/")
}

const waking = `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="refresh" content="5"><title>Utsushi</title>
<style>body{font-family:system-ui,sans-serif;margin:0;min-height:100vh;display:grid;place-items:center;background:#faf8f3;color:#222}
main{max-width:28rem;padding:2rem}h1{font-size:1.25rem;margin:0 0 .5rem}p{margin:0;line-height:1.5}</style></head>
<body><main><h1>One moment.</h1><p>The shop is starting up. This page reloads by itself in a few seconds.</p></main></body></html>`
