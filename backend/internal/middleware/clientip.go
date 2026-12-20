package middleware

import (
	"net"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	clientIPKey = "utsushi.client_ip"
	internalKey = "utsushi.internal_caller"
)

// TrustedProxyHops makes ClientIP right behind a hosting platform's proxy.
//
// Every proxy that forwards a request appends the address of whoever it
// received it from to X-Forwarded-For, so the list grows on the right and
// anything on the left of it can have been typed by the client. With hops
// proxies of ours in front of this process, the entry hops places from the
// right is the first address one of OUR proxies actually saw -- the real
// client -- and everything left of it is ignored.
//
// hops == 0 does nothing: the TCP peer is the client, which is correct for
// local development and for any deployment with no proxy in front.
//
// If the header has fewer entries than hops, the request did not come through
// the proxy chain that was configured (someone reached the process directly),
// so the header is not believed and the TCP peer is used.
//
// With a proxy configured, a request whose TCP peer is the loopback interface
// cannot have come through that proxy: it is the storefront process in this
// same container, rendering a page. Those calls are marked internal and skip
// the per-visitor rate limits, or every page render would draw on one shared
// allowance and a busy hour would blank the shop.
func TrustedProxyHops(hops int) gin.HandlerFunc {
	return func(c *gin.Context) {
		if hops > 0 && peerIsLoopback(c.Request.RemoteAddr) {
			c.Set(internalKey, true)
		}
		if hops > 0 {
			if ip := forwardedClient(c.Request.Header.Values("X-Forwarded-For"), hops); ip != "" {
				c.Set(clientIPKey, ip)
			}
		}
		c.Next()
	}
}

// forwardedClient returns the address hops places from the right, or "" when
// it is missing or is not an address.
func forwardedClient(values []string, hops int) string {
	var entries []string
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			entries = append(entries, strings.TrimSpace(part))
		}
	}
	if hops < 1 || len(entries) < hops {
		return ""
	}
	raw := entries[len(entries)-hops]

	// Some proxies write host:port, and IPv6 may be bracketed.
	if host, _, err := net.SplitHostPort(raw); err == nil {
		raw = host
	}
	raw = strings.Trim(raw, "[]")
	ip := net.ParseIP(raw)
	if ip == nil {
		return ""
	}
	return ip.String()
}

func peerIsLoopback(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// isInternal reports whether TrustedProxyHops marked this request as coming
// from the storefront process in the same container.
func isInternal(c *gin.Context) bool { return c.GetBool(internalKey) }
