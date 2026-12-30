package config

// PayU settings. The rules these protect:
//
//   - Online payment is off unless BOTH halves of the credential are set. A
//     key with no salt would boot fine and then fail every payment with a
//     signature error, which a customer sees as "the shop is broken".
//   - A live or production deployment must use https addresses, because PayU
//     sends the customer back to them.
//   - The salt is never part of any message the config produces.

import (
	"strings"
	"testing"
)

func setPayUEnv(t *testing.T, kv map[string]string) {
	t.Helper()
	setBaseEnv(t)
	// Cleared first so a developer's own backend/.env cannot change a result.
	for _, k := range []string{"PAYU_KEY", "PAYU_SALT", "PAYU_MODE", "PAYU_METHODS",
		"PUBLIC_SITE_URL", "PUBLIC_API_URL", "FRONTEND_UPSTREAM", "SITE_PROXY_SECRET"} {
		t.Setenv(k, "")
	}
	for k, v := range kv {
		t.Setenv(k, v)
	}
}

func TestPayUIsOffByDefault(t *testing.T) {
	setPayUEnv(t, nil)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.PayU.Enabled() {
		t.Error("PayU is enabled with no credentials")
	}
}

func TestPayUNeedsBothKeyAndSalt(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"key only":  {"PAYU_KEY": "k"},
		"salt only": {"PAYU_SALT": "s"},
	} {
		setPayUEnv(t, env)
		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "PAYU_KEY and PAYU_SALT must be set together") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestPayUDevelopmentDefaults(t *testing.T) {
	setPayUEnv(t, map[string]string{"PAYU_KEY": "k", "PAYU_SALT": "s"})
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	p := cfg.PayU
	if !p.Enabled() || p.Live || !p.UPIOnly {
		t.Errorf("want enabled, test mode, UPI only; got %+v", p)
	}
	if p.SiteURL != "http://localhost:3000" || p.APIURL != "http://localhost:8080" {
		t.Errorf("addresses = %q and %q", p.SiteURL, p.APIURL)
	}
	if got := p.ReturnURL(); got != "http://localhost:8080/api/v1/payments/payu/return" {
		t.Errorf("ReturnURL = %q", got)
	}
}

func TestPayUOnOneHostSharesTheSiteAddress(t *testing.T) {
	setPayUEnv(t, map[string]string{
		"PAYU_KEY": "k", "PAYU_SALT": "s",
		"FRONTEND_UPSTREAM": "http://127.0.0.1:3000",
		"PUBLIC_SITE_URL":   "https://utsushi.onrender.com/",
	})
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.PayU.SiteURL != "https://utsushi.onrender.com" || cfg.PayU.APIURL != cfg.PayU.SiteURL {
		t.Errorf("addresses = %q and %q, want one trimmed https origin twice",
			cfg.PayU.SiteURL, cfg.PayU.APIURL)
	}
}

func TestPayUProductionAndLiveNeedHTTPS(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string // empty: must load
	}{
		{"production without a site address",
			map[string]string{"APP_ENV": "production", "FRONTEND_UPSTREAM": "http://127.0.0.1:3000"},
			"PUBLIC_SITE_URL is required in production"},
		{"production with http",
			map[string]string{"APP_ENV": "production", "FRONTEND_UPSTREAM": "http://127.0.0.1:3000",
				"PUBLIC_SITE_URL": "http://shop.example"},
			"PUBLIC_SITE_URL must be https://"},
		{"production with https",
			map[string]string{"APP_ENV": "production", "FRONTEND_UPSTREAM": "http://127.0.0.1:3000",
				"PUBLIC_SITE_URL": "https://shop.example"},
			""},
		{"live mode with http in development",
			map[string]string{"PAYU_MODE": "live", "PUBLIC_SITE_URL": "http://shop.example",
				"PUBLIC_API_URL": "http://shop.example"},
			"must be https://"},
		{"test mode on plain localhost",
			map[string]string{"PAYU_MODE": "test"},
			""},
		{"a relative address",
			map[string]string{"PUBLIC_SITE_URL": "shop.example"},
			"PUBLIC_SITE_URL must be an absolute http(s) URL"},
		{"an unknown mode",
			map[string]string{"PAYU_MODE": "sandbox"},
			`PAYU_MODE must be "test" or "live"`},
	}
	for _, tc := range cases {
		env := map[string]string{"PAYU_KEY": "k", "PAYU_SALT": "s"}
		for k, v := range tc.env {
			env[k] = v
		}
		setPayUEnv(t, env)
		_, err := Load()
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: unexpected error: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: err = %v, want it to contain %q", tc.name, err, tc.want)
		}
	}
}

func TestPayUMethods(t *testing.T) {
	setPayUEnv(t, map[string]string{"PAYU_KEY": "k", "PAYU_SALT": "s", "PAYU_METHODS": "ALL"})
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.PayU.UPIOnly {
		t.Error("PAYU_METHODS=all still limits PayU to UPI")
	}

	setPayUEnv(t, map[string]string{"PAYU_KEY": "k", "PAYU_SALT": "s", "PAYU_METHODS": "cards"})
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), `PAYU_METHODS must be "upi" or "all"`) {
		t.Errorf("an unknown method list was accepted: %v", err)
	}
}

func TestPayUSaltNeverAppearsInAnError(t *testing.T) {
	const salt = "TOP-SECRET-SALT-VALUE"
	setPayUEnv(t, map[string]string{
		"PAYU_KEY": "k", "PAYU_SALT": salt, "PAYU_MODE": "nonsense", "PUBLIC_SITE_URL": "not a url",
	})
	_, err := Load()
	if err == nil {
		t.Fatal("expected a configuration error")
	}
	if strings.Contains(err.Error(), salt) {
		t.Errorf("the salt is in the error text: %v", err)
	}
}

// On AWS the API sits behind the storefront's address, so PayU returns there
// without a second variable to set.
func TestPayUReturnsThroughTheStorefrontWhenItProxies(t *testing.T) {
	setPayUEnv(t, map[string]string{
		"APP_ENV": "production", "PAYU_KEY": "k", "PAYU_SALT": "s",
		"PUBLIC_SITE_URL":   "https://main.example.amplify.app",
		"SITE_PROXY_SECRET": strings.Repeat("s", 32),
	})
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.PayU.ReturnURL(); got != "https://main.example.amplify.app/api/v1/payments/payu/return" {
		t.Errorf("return URL = %s", got)
	}
}

func TestShortSiteProxySecretIsRefused(t *testing.T) {
	setPayUEnv(t, map[string]string{"SITE_PROXY_SECRET": "short"})
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "SITE_PROXY_SECRET") {
		t.Errorf("err = %v", err)
	}
}
