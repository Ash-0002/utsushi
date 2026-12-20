package config

// Settings that only matter once the site is deployed behind a hosting
// platform: the proxy hop count and the front-door upstream.

import (
	"strings"
	"testing"
)

func TestDeploySettingsDefaultToLocalDevelopment(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("TRUSTED_PROXY_HOPS", "")
	t.Setenv("FRONTEND_UPSTREAM", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.TrustedProxyHops != 0 || cfg.FrontendUpstream != "" {
		t.Errorf("defaults are hops=%d upstream=%q, want 0 and empty", cfg.TrustedProxyHops, cfg.FrontendUpstream)
	}
}

func TestDeploySettingsAreValidated(t *testing.T) {
	cases := []struct {
		name, hops, upstream, want string
	}{
		{"fine", "1", "http://127.0.0.1:3000/", ""},
		{"hops not a number", "one", "", "TRUSTED_PROXY_HOPS"},
		{"hops negative", "-1", "", "TRUSTED_PROXY_HOPS"},
		{"hops too many to be believed", "9", "", "TRUSTED_PROXY_HOPS"},
		{"upstream without a scheme", "0", "127.0.0.1:3000", "FRONTEND_UPSTREAM"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnv(t)
			t.Setenv("TRUSTED_PROXY_HOPS", tc.hops)
			t.Setenv("FRONTEND_UPSTREAM", tc.upstream)

			cfg, err := Load()
			if tc.want == "" {
				if err != nil {
					t.Fatalf("Load: %v", err)
				}
				if cfg.FrontendUpstream != "http://127.0.0.1:3000" {
					t.Errorf("trailing slash not trimmed: %q", cfg.FrontendUpstream)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to name %s", err, tc.want)
			}
		})
	}
}
