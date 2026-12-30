package middleware

import (
	"crypto/subtle"
	"net"

	"github.com/gin-gonic/gin"
)

const (
	siteSecretHeader = "X-Site-Proxy-Secret"
	siteClientHeader = "X-Site-Client-IP"
)

// SiteProxy recognises calls passed on by our own storefront when it runs on a
// different host from this API (Amplify in front, Lambda behind).
//
// Without it every visitor would arrive from the storefront's address and
// share one rate limit. The storefront proves itself with a shared secret and
// names the visitor it is speaking for. With the secret but no visitor, it is
// rendering a page for itself, and per-visitor limits do not apply.
//
// The headers are removed before any handler can see or log them, and without
// the right secret the visitor header is ignored.
func SiteProxy(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		given := c.GetHeader(siteSecretHeader)
		client := c.GetHeader(siteClientHeader)
		c.Request.Header.Del(siteSecretHeader)
		c.Request.Header.Del(siteClientHeader)

		if secret != "" && subtle.ConstantTimeCompare([]byte(given), []byte(secret)) == 1 {
			if client == "" {
				c.Set(internalKey, true)
			} else if ip := net.ParseIP(client); ip != nil {
				c.Set(clientIPKey, ip.String())
			}
		}
		c.Next()
	}
}
