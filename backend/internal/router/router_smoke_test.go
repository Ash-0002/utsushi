package router

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/config"
)

// wantRoutes is every path this service serves. It is written out by hand on
// purpose: a route that disappears in a refactor fails this test instead of
// failing a customer, and a route added without being listed here is a
// prompt to decide whether it should exist at all.
var wantRoutes = []string{
	"GET /health",
	"GET /livez",

	// Public storefront.
	"GET /api/v1/categories",
	"GET /api/v1/products",
	"GET /api/v1/products/:slug",
	"GET /api/v1/shop-config",
	"POST /api/v1/orders",
	"GET /api/v1/orders/:orderNumber",
	"POST /api/v1/quotes",
	"POST /api/v1/uploads/sign",
	"POST /api/v1/promo/preview",
	"GET /api/v1/instagram",

	// PayU. Start is called by the customer's browser; return and webhook are
	// called by PayU. All three answer "not available" when PayU is off.
	"POST /api/v1/payments/payu/start",
	"POST /api/v1/payments/payu/return",
	"GET /api/v1/payments/payu/return",
	"POST /api/v1/payments/payu/webhook",

	// Admin authentication. The first three are deliberately outside
	// RequireAdmin: login has no token yet, and refresh and logout are
	// reached exactly when the access token has expired.
	"POST /api/v1/admin/auth/login",
	"POST /api/v1/admin/auth/refresh",
	"POST /api/v1/admin/auth/logout",
	"GET /api/v1/admin/auth/me",
	"POST /api/v1/admin/auth/password",

	// Admin screens.
	"GET /api/v1/admin/dashboard",

	"GET /api/v1/admin/products",
	"POST /api/v1/admin/products",
	"GET /api/v1/admin/products/:id",
	"PATCH /api/v1/admin/products/:id",
	"DELETE /api/v1/admin/products/:id",
	"POST /api/v1/admin/products/:id/restore",

	"GET /api/v1/admin/categories",
	"POST /api/v1/admin/categories",
	"GET /api/v1/admin/categories/:id",
	"PATCH /api/v1/admin/categories/:id",
	"DELETE /api/v1/admin/categories/:id",

	"GET /api/v1/admin/orders",
	"POST /api/v1/admin/orders",
	"GET /api/v1/admin/orders/sources",
	"GET /api/v1/admin/orders/:id",
	"PATCH /api/v1/admin/orders/:id/items/:itemId",
	"PATCH /api/v1/admin/orders/:id/status",
	"PATCH /api/v1/admin/orders/:id/payment",
	"POST /api/v1/admin/orders/:id/payment/recheck",
	"PATCH /api/v1/admin/orders/:id/note",

	"GET /api/v1/admin/quotes",
	"GET /api/v1/admin/quotes/:id",
	"PATCH /api/v1/admin/quotes/:id",

	"POST /api/v1/admin/uploads/sign",

	"GET /api/v1/admin/promos",
	"POST /api/v1/admin/promos",
	"PATCH /api/v1/admin/promos/:id",
	"DELETE /api/v1/admin/promos/:id",

	"GET /api/v1/admin/instagram",
	"POST /api/v1/admin/instagram",
	"PATCH /api/v1/admin/instagram/:id",
	"DELETE /api/v1/admin/instagram/:id",

	"GET /api/v1/admin/settings",
	"PUT /api/v1/admin/settings",
}

func testConfig() *config.Config {
	return &config.Config{
		Env:         "development",
		Port:        8080,
		CORSOrigins: []string{"http://localhost:3000"},
		// Not a real secret: this engine never signs a token that leaves the
		// test, and config.Load is what enforces a real one in a deployment.
		JWTSecret:       strings.Repeat("t", 48),
		AccessTokenTTL:  15 * time.Minute,
		RefreshTokenTTL: 720 * time.Hour,
	}
}

// TestRoutesRegister builds the engine with a nil database. Route
// registration must not panic on a wildcard conflict, and every expected
// path must be present. The handlers are never called here.
func TestRoutesRegister(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := New(testConfig(), nil, log)

	registered := make(map[string]bool, len(wantRoutes))
	for _, r := range engine.Routes() {
		registered[r.Method+" "+r.Path] = true
	}

	for _, want := range wantRoutes {
		if !registered[want] {
			t.Errorf("route not registered: %s", want)
		}
	}
}

// TestNoUnexpectedRoutes is the other half of the check: an endpoint that
// exists but is not in wantRoutes is a route somebody added without deciding
// it was public API.
func TestNoUnexpectedRoutes(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := New(testConfig(), nil, log)

	expected := make(map[string]bool, len(wantRoutes))
	for _, want := range wantRoutes {
		expected[want] = true
	}

	for _, r := range engine.Routes() {
		key := r.Method + " " + r.Path
		if !expected[key] {
			t.Errorf("route registered but not expected: %s", key)
		}
	}
}
