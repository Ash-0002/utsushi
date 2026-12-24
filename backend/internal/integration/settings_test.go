package integration

import (
	"context"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// knownSettings is the whole settings vocabulary. A key outside this list does
// not exist, and PUT must refuse it rather than create a dead row nothing
// will ever read.
var knownSettings = []string{
	"whatsapp_number",
	"upi_vpa",
	"upi_payee_name",
	"flat_shipping_paise",
	"free_shipping_threshold_paise",
	"dispatch_days_min",
	"dispatch_days_max",
	"accepting_orders",
	"shop_announcement",
	"electricity_rate_per_kwh_paise",
	"printer_power_watts",
}

type shopConfig struct {
	WhatsAppNumber             string `json:"whatsappNumber"`
	UPIVpa                     string `json:"upiVpa"`
	UPIPayeeName               string `json:"upiPayeeName"`
	AcceptingOrders            bool   `json:"acceptingOrders"`
	FlatShippingPaise          int    `json:"flatShippingPaise"`
	FreeShippingThresholdPaise int    `json:"freeShippingThresholdPaise"`
	DispatchDaysMin            int    `json:"dispatchDaysMin"`
	DispatchDaysMax            int    `json:"dispatchDaysMax"`
}

// TestSettingsGetReturnsEveryKnownKey, including the ones seeded empty, so the
// admin form never has to cope with a missing field.
func TestSettingsGetReturnsEveryKnownKey(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	res := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/settings", nil))
	res.ExpectStatus(t, http.StatusOK)

	var settings map[string]string
	res.DecodeData(t, &settings)

	for _, key := range knownSettings {
		if _, ok := settings[key]; !ok {
			t.Errorf("settings is missing %q: %s", key, res.Raw)
		}
	}
	if len(settings) != len(knownSettings) {
		t.Errorf("settings has %d keys, want %d: %v", len(settings), len(knownSettings), settings)
	}
}

// TestSettingsSeedsMatchTheMigrations pins the values the migrations put in
// the table, including the one migration 0009 changed. The storefront banner
// and the checkout price both read this number, so a drift here is a promise
// the shop cannot keep.
func TestSettingsSeedsMatchTheMigrations(t *testing.T) {
	env := testsupport.NewEnv(t)

	res := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/shop-config"})
	res.ExpectStatus(t, http.StatusOK)

	var cfg shopConfig
	res.DecodeData(t, &cfg)

	// Read the table directly and require the endpoint to agree with it,
	// rather than hard-coding a number a future migration will move.
	var stored string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT value FROM settings WHERE key = 'free_shipping_threshold_paise'`).
		Scan(&stored); err != nil {
		t.Fatalf("read threshold: %v", err)
	}
	if itoa(cfg.FreeShippingThresholdPaise) != stored {
		t.Errorf("shop-config freeShippingThresholdPaise = %d, table says %q",
			cfg.FreeShippingThresholdPaise, stored)
	}
	if cfg.FlatShippingPaise != 6000 {
		t.Errorf("flatShippingPaise = %d, want the seeded 6000", cfg.FlatShippingPaise)
	}
	if !cfg.AcceptingOrders {
		t.Error("acceptingOrders = false, want the seeded true")
	}
	// Seeded empty on purpose: an empty VPA has to yield an empty link
	// rather than a broken one.
	if cfg.UPIVpa != "" || cfg.UPIPayeeName != "" || cfg.WhatsAppNumber != "" {
		t.Errorf("payee details are not empty by default: %+v", cfg)
	}
}

// TestSettingsPutFlattensScalars: the admin form sends whatever JSON type it
// feels like, and every one has to land in a TEXT column in the canonical
// form the readers expect.
func TestSettingsPutFlattensScalars(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPut,
		Path:   "/api/v1/admin/settings",
		// Numbers as numbers, a bool as a bool, a number as a string, and a
		// phone with the decoration a person actually types.
		Body: `{
		  "flat_shipping_paise": 7500,
		  "free_shipping_threshold_paise": "120000",
		  "accepting_orders": false,
		  "whatsapp_number": "+91 98765 43210",
		  "upi_vpa": "utsushi@okhdfcbank",
		  "upi_payee_name": "Utsushi 3D",
		  "shop_announcement": "PRINT QUEUE OPEN"
		}`,
		Cookies: admin.Cookies,
	})
	res.ExpectStatus(t, http.StatusOK)

	want := map[string]string{
		"flat_shipping_paise":           "7500",
		"free_shipping_threshold_paise": "120000",
		"accepting_orders":              "false",
		// Normalised once, here, so every reader can trust the column.
		"whatsapp_number": "9876543210",
		"upi_vpa":         "utsushi@okhdfcbank",
		"upi_payee_name":  "Utsushi 3D",
	}
	for key, expected := range want {
		var stored string
		if err := env.DB.Pool.QueryRow(context.Background(),
			`SELECT value FROM settings WHERE key = $1`, key).Scan(&stored); err != nil {
			t.Fatalf("read %s: %v", key, err)
		}
		if stored != expected {
			t.Errorf("stored %s = %q, want %q", key, stored, expected)
		}
	}

	// The storefront sees the new values typed.
	cfgRes := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/shop-config"})
	cfgRes.ExpectStatus(t, http.StatusOK)
	var cfg shopConfig
	cfgRes.DecodeData(t, &cfg)
	if cfg.FlatShippingPaise != 7500 || cfg.FreeShippingThresholdPaise != 120000 {
		t.Errorf("shop-config shipping = (%d, %d), want (7500, 120000)",
			cfg.FlatShippingPaise, cfg.FreeShippingThresholdPaise)
	}
	if cfg.AcceptingOrders {
		t.Error("acceptingOrders = true, want false")
	}
}

// TestSettingsPutRejectsUnknownKeysAtomically: a typo must not create a dead
// row, and a batch with one bad key must write none of it.
func TestSettingsPutRejectsUnknownKeysAtomically(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPut,
		Path:   "/api/v1/admin/settings",
		Body: `{
		  "flat_shipping_paise": 9900,
		  "flat_shippping_paise": 1
		}`,
		Cookies: admin.Cookies,
	})
	res.ExpectStatus(t, http.StatusUnprocessableEntity)
	res.ExpectCode(t, "VALIDATION_FAILED")
	if res.Error.Fields["flat_shippping_paise"] == "" {
		t.Errorf("the typo was not named as a field error: %s", res.Raw)
	}

	if n := env.CountRows(t, "settings", "key = 'flat_shippping_paise'"); n != 0 {
		t.Error("the unknown key was written anyway")
	}
	var stored string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT value FROM settings WHERE key = 'flat_shipping_paise'`).Scan(&stored); err != nil {
		t.Fatalf("read flat_shipping_paise: %v", err)
	}
	if stored != "6000" {
		t.Errorf("flat_shipping_paise = %q, want the untouched seed %q: a rejected batch was half applied",
			stored, "6000")
	}
}

// TestSettingsPutValidatesValues covers each settingKind's refusal path.
func TestSettingsPutValidatesValues(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	cases := []struct {
		name string
		body string
		key  string
	}{
		{"an integer setting given words", `{"flat_shipping_paise": "lots"}`, "flat_shipping_paise"},
		{"a negative integer", `{"flat_shipping_paise": -1}`, "flat_shipping_paise"},
		{"a bool given a word", `{"accepting_orders": "perhaps"}`, "accepting_orders"},
		{"a phone that is not one", `{"whatsapp_number": "12345"}`, "whatsapp_number"},
		{"a VPA with no bank handle", `{"upi_vpa": "utsushi"}`, "upi_vpa"},
		{"an object instead of a scalar", `{"upi_vpa": {"a": 1}}`, "upi_vpa"},
		{"an array instead of a scalar", `{"upi_vpa": ["a"]}`, "upi_vpa"},
		{"an explicit null", `{"upi_vpa": null}`, "upi_vpa"},
		{"an announcement over the limit", `{"shop_announcement": "` + repeat("x", 161) + `"}`, "shop_announcement"},
		{"an empty patch", `{}`, "settings"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := env.Do(t, testsupport.Request{
				Method:  http.MethodPut,
				Path:    "/api/v1/admin/settings",
				Body:    tc.body,
				Cookies: admin.Cookies,
			})
			res.ExpectStatus(t, http.StatusUnprocessableEntity)
			res.ExpectCode(t, "VALIDATION_FAILED")
			if res.Error.Fields[tc.key] == "" {
				t.Errorf("no %s field error: %s", tc.key, res.Raw)
			}
		})
	}
}

// TestSettingsDispatchWindowIsCheckedAgainstStoredValues is the cross-field
// rule: changing only one end of the dispatch window must still be validated
// against the end already in the table, or two individually valid requests
// leave the shop promising dispatch in a negative number of days.
func TestSettingsDispatchWindowIsCheckedAgainstStoredValues(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	// Seeded window is 3..5. Lowering only the maximum below the stored
	// minimum must be refused.
	lowerMax := env.Do(t, testsupport.Request{
		Method:  http.MethodPut,
		Path:    "/api/v1/admin/settings",
		Body:    `{"dispatch_days_max": 2}`,
		Cookies: admin.Cookies,
	})
	lowerMax.ExpectStatus(t, http.StatusUnprocessableEntity)
	if lowerMax.Error.Fields["dispatch_days_max"] == "" {
		t.Errorf("the dispatch window was not named: %s", lowerMax.Raw)
	}

	// Raising only the minimum above the stored maximum, likewise.
	raiseMin := env.Do(t, testsupport.Request{
		Method:  http.MethodPut,
		Path:    "/api/v1/admin/settings",
		Body:    `{"dispatch_days_min": 9}`,
		Cookies: admin.Cookies,
	})
	raiseMin.ExpectStatus(t, http.StatusUnprocessableEntity)

	// Both at once is fine, because the pair is consistent.
	both := env.Do(t, testsupport.Request{
		Method:  http.MethodPut,
		Path:    "/api/v1/admin/settings",
		Body:    `{"dispatch_days_min": 7, "dispatch_days_max": 9}`,
		Cookies: admin.Cookies,
	})
	both.ExpectStatus(t, http.StatusOK)

	// Equal ends are a one-day promise, not an error.
	equal := env.Do(t, testsupport.Request{
		Method:  http.MethodPut,
		Path:    "/api/v1/admin/settings",
		Body:    `{"dispatch_days_min": 9}`,
		Cookies: admin.Cookies,
	})
	equal.ExpectStatus(t, http.StatusOK)

	var min, max string
	if err := env.DB.Pool.QueryRow(context.Background(), `
		SELECT
		  (SELECT value FROM settings WHERE key = 'dispatch_days_min'),
		  (SELECT value FROM settings WHERE key = 'dispatch_days_max')`).
		Scan(&min, &max); err != nil {
		t.Fatalf("read window: %v", err)
	}
	if min != "9" || max != "9" {
		t.Errorf("dispatch window = (%q, %q), want (9, 9)", min, max)
	}
}

// TestSettingsUpsertTouchesUpdatedAt proves the ON CONFLICT DO UPDATE path is
// taken on an existing key rather than silently doing nothing, which is what
// a DO NOTHING there would have given.
func TestSettingsUpsertUpdatesAnExistingRow(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	var before string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT updated_at::TEXT FROM settings WHERE key = 'shop_announcement'`).
		Scan(&before); err != nil {
		t.Fatalf("read updated_at: %v", err)
	}

	res := env.Do(t, testsupport.Request{
		Method:  http.MethodPut,
		Path:    "/api/v1/admin/settings",
		Body:    `{"shop_announcement": "QUEUE PAUSED UNTIL MONDAY"}`,
		Cookies: admin.Cookies,
	})
	res.ExpectStatus(t, http.StatusOK)

	var value, after string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT value, updated_at::TEXT FROM settings WHERE key = 'shop_announcement'`).
		Scan(&value, &after); err != nil {
		t.Fatalf("read setting: %v", err)
	}
	if value != "QUEUE PAUSED UNTIL MONDAY" {
		t.Errorf("value = %q, want the new announcement", value)
	}
	if after == before {
		t.Error("updated_at did not move: the settings_set_updated_at trigger is not firing")
	}
	// One row per key, always.
	if n := env.CountRows(t, "settings", "key = 'shop_announcement'"); n != 1 {
		t.Errorf("rows for shop_announcement = %d, want 1", n)
	}
}

// TestSettingsRequireAuthentication: these are the numbers checkout prices
// with, so the write must be behind the admin guard.
func TestSettingsRequireAuthentication(t *testing.T) {
	env := testsupport.NewEnv(t)

	get := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/admin/settings"})
	get.ExpectStatus(t, http.StatusUnauthorized)

	put := env.Do(t, testsupport.Request{
		Method: http.MethodPut,
		Path:   "/api/v1/admin/settings",
		Body:   `{"accepting_orders": false}`,
	})
	put.ExpectStatus(t, http.StatusUnauthorized)

	var stored string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT value FROM settings WHERE key = 'accepting_orders'`).Scan(&stored); err != nil {
		t.Fatalf("read setting: %v", err)
	}
	if stored != "true" {
		t.Errorf("accepting_orders = %q after an unauthenticated PUT, want %q", stored, "true")
	}
}
