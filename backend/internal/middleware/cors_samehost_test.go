package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func corsRun(t *testing.T, host, origin string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	var logs bytes.Buffer
	r := gin.New()
	r.Use(CORS([]string{"https://allowed.example.test"}, slog.New(slog.NewTextHandler(&logs, nil))))
	r.POST("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req.Host = host
	req.Header.Set("Origin", origin)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec, logs.String()
}

// One address for site and API: the browser's Origin is this server itself.
func TestSameOriginRequestsAreNotFlaggedAsCORSProblems(t *testing.T) {
	rec, logs := corsRun(t, "shop.example.test", "https://shop.example.test")
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d", rec.Code)
	}
	if strings.Contains(logs, "CORS") {
		t.Errorf("a same-origin request was reported as a CORS rejection:\n%s", logs)
	}
}

// A page on another site must still be refused, whatever Host it can send.
func TestForeignOriginsAreStillRefused(t *testing.T) {
	rec, logs := corsRun(t, "shop.example.test", "https://evil.example.test")
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("a foreign origin was granted access")
	}
	if !strings.Contains(logs, "origin not allowed") {
		t.Errorf("a foreign origin was not reported:\n%s", logs)
	}

	rec, _ = corsRun(t, "shop.example.test", "https://allowed.example.test")
	if rec.Header().Get("Access-Control-Allow-Origin") != "https://allowed.example.test" {
		t.Error("a configured origin lost its access")
	}
}
