package config

// These tests cover the order alert settings only.
//
// The rule they protect: a Resend key with nothing to send to must stop the
// process at boot. The alternative is a server that starts, takes orders, and
// never emails anybody -- and nobody finds out until an order is missed.

import (
	"strings"
	"testing"
)

// setBaseEnv satisfies everything Load insists on apart from the alert, so a
// test's assertions are about the alert and nothing else.
func setBaseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV", "development")
	t.Setenv("PORT", "8080")
	t.Setenv("DATABASE_URL", "postgres://utsushi@127.0.0.1:5432/utsushi?sslmode=disable")
	t.Setenv("JWT_SECRET", "test-only-jwt-secret-not-a-real-key-0123456789ab")
	t.Setenv("CORS_ORIGINS", "http://localhost:3000")
	t.Setenv("WHATSAPP_NUMBER", "9000000000")

	// Cleared explicitly: these tests must not read the developer's own
	// environment, and a stray RESEND_API_KEY would change what they prove.
	t.Setenv("RESEND_API_KEY", "")
	t.Setenv("ORDER_ALERT_TO", "")
	t.Setenv("ORDER_ALERT_FROM", "")
	t.Setenv("ADMIN_BASE_URL", "")
	// A developer's own PayU keys must not change what these tests mean.
	for _, k := range []string{"PAYU_KEY", "PAYU_SALT", "PAYU_MODE", "PAYU_METHODS", "PUBLIC_SITE_URL", "PUBLIC_API_URL"} {
		t.Setenv(k, "")
	}
}

func TestOrderAlertIsOffByDefault(t *testing.T) {
	setBaseEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.OrderAlert.Enabled() {
		t.Error("order alerts are enabled with no RESEND_API_KEY set")
	}
	// The link still has a sensible default, so turning the feature on is one
	// variable and not three.
	if cfg.OrderAlert.AdminBaseURL != defaultAdminBaseURL {
		t.Errorf("AdminBaseURL = %q, want %q",
			cfg.OrderAlert.AdminBaseURL, defaultAdminBaseURL)
	}
}

func TestOrderAlertValidation(t *testing.T) {
	cases := []struct {
		name     string
		key      string
		to       string
		from     string
		adminURL string
		// wantProblems are substrings every one of which must appear in the
		// error. Empty means the configuration must load.
		wantProblems []string
	}{
		{
			name: "fully configured",
			key:  "re_test_key", to: "owner@utsushi.in", from: "Utsushi <orders@utsushi.in>",
			adminURL: "https://utsushi.in/admin",
		},
		{
			name: "plain addresses are fine",
			key:  "re_test_key", to: "owner@utsushi.in", from: "orders@utsushi.in",
			adminURL: "https://utsushi.in/admin",
		},
		{
			name: "a key with no recipient",
			key:  "re_test_key", from: "orders@utsushi.in",
			adminURL:     "https://utsushi.in/admin",
			wantProblems: []string{"ORDER_ALERT_TO is required when RESEND_API_KEY is set"},
		},
		{
			name: "a key with no sender",
			key:  "re_test_key", to: "owner@utsushi.in",
			adminURL:     "https://utsushi.in/admin",
			wantProblems: []string{"ORDER_ALERT_FROM is required when RESEND_API_KEY is set"},
		},
		{
			name:     "a key with neither",
			key:      "re_test_key",
			adminURL: "https://utsushi.in/admin",
			wantProblems: []string{
				"ORDER_ALERT_TO is required",
				"ORDER_ALERT_FROM is required",
			},
		},
		{
			name: "a recipient that is not an address",
			key:  "re_test_key", to: "the owner", from: "orders@utsushi.in",
			adminURL:     "https://utsushi.in/admin",
			wantProblems: []string{"ORDER_ALERT_TO must be an email address"},
		},
		{
			name: "a recipient with no domain dot",
			key:  "re_test_key", to: "owner@localhost", from: "orders@utsushi.in",
			adminURL:     "https://utsushi.in/admin",
			wantProblems: []string{"ORDER_ALERT_TO must be an email address"},
		},
		{
			name: "a sender that is only a display name",
			key:  "re_test_key", to: "owner@utsushi.in", from: "Utsushi",
			adminURL:     "https://utsushi.in/admin",
			wantProblems: []string{"ORDER_ALERT_FROM must be an email address"},
		},
		{
			name: "a relative admin URL would render as text in the email",
			key:  "re_test_key", to: "owner@utsushi.in", from: "orders@utsushi.in",
			adminURL:     "/admin",
			wantProblems: []string{"ADMIN_BASE_URL must be an absolute http(s) URL"},
		},
		{
			name: "nonsense is only a problem once the feature is on",
			to:   "the owner", from: "Utsushi", adminURL: "/admin",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnv(t)
			t.Setenv("RESEND_API_KEY", tc.key)
			t.Setenv("ORDER_ALERT_TO", tc.to)
			t.Setenv("ORDER_ALERT_FROM", tc.from)
			t.Setenv("ADMIN_BASE_URL", tc.adminURL)

			cfg, err := Load()

			if len(tc.wantProblems) == 0 {
				if err != nil {
					t.Fatalf("Load: %v", err)
				}
				if cfg.OrderAlert.Enabled() != (tc.key != "") {
					t.Errorf("Enabled() = %v for key %q", cfg.OrderAlert.Enabled(), tc.key)
				}
				return
			}

			if err == nil {
				t.Fatal("Load succeeded; a half-configured alert must refuse to start")
			}
			for _, want := range tc.wantProblems {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("problem list is missing %q\n---\n%v", want, err)
				}
			}
			// Whatever goes wrong, the key never appears in the message.
			if tc.key != "" && strings.Contains(err.Error(), tc.key) {
				t.Errorf("the API key appears in the startup error:\n%v", err)
			}
		})
	}
}

// TestAdminBaseURLTrailingSlashIsTrimmed: the link is built by appending
// "/orders/<id>", so a trailing slash here would double up.
func TestAdminBaseURLTrailingSlashIsTrimmed(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("ADMIN_BASE_URL", "https://utsushi.in/admin/")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if want := "https://utsushi.in/admin"; cfg.OrderAlert.AdminBaseURL != want {
		t.Errorf("AdminBaseURL = %q, want %q", cfg.OrderAlert.AdminBaseURL, want)
	}
}
