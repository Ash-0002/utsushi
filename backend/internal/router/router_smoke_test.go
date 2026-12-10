package router

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/config"
)

// TestRoutesRegister builds the engine with a nil database. Route
// registration must not panic on a wildcard conflict, and every expected
// path must be present. The handlers are never called here.
func TestRoutesRegister(t *testing.T) {
	cfg := &config.Config{
		Env:             "development",
		Port:            8080,
		CORSOrigins:     []string{"http://localhost:3000"},
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 720 * time.Hour,
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	engine := New(cfg, nil, log)

	want := map[string]string{
		"GET /health":                     "",
		"GET /api/v1/categories":          "",
		"GET /api/v1/products":            "",
		"GET /api/v1/products/:slug":      "",
		"POST /api/v1/orders":             "",
		"GET /api/v1/orders/:orderNumber": "",
	}
	for _, r := range engine.Routes() {
		delete(want, r.Method+" "+r.Path)
	}
	for missing := range want {
		t.Errorf("route not registered: %s", missing)
	}
}
