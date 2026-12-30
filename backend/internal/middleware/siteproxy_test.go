package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSiteProxy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	secret := strings.Repeat("s", 32)

	for _, tc := range []struct {
		name, configured, given, client, wantIP string
		wantInternal                            bool
	}{
		{"visitor passed on", secret, secret, "198.51.100.9", "198.51.100.9", false},
		{"page render", secret, secret, "", "203.0.113.7", true},
		{"wrong secret is ignored", secret, "guess", "198.51.100.9", "203.0.113.7", false},
		{"wrong secret is not internal", secret, "guess", "", "203.0.113.7", false},
		{"switched off", "", "", "", "203.0.113.7", false},
		{"nonsense address", secret, secret, "<script>", "203.0.113.7", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(SiteProxy(tc.configured))
			r.GET("/", func(c *gin.Context) {
				if got := ClientIP(c); got != tc.wantIP {
					t.Errorf("ip = %q, want %q", got, tc.wantIP)
				}
				if isInternal(c) != tc.wantInternal {
					t.Errorf("internal = %v", isInternal(c))
				}
				if c.GetHeader(siteSecretHeader) != "" {
					t.Error("the secret reached a handler")
				}
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = "203.0.113.7:1234"
			req.Header.Set(siteSecretHeader, tc.given)
			req.Header.Set(siteClientHeader, tc.client)
			r.ServeHTTP(httptest.NewRecorder(), req)
		})
	}
}
