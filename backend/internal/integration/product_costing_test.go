package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// costingKeys are the admin-only fields. None of them may appear in a public
// response, as a key or as a settings name.
var costingKeys = []string{
	"extraCostPaise", "filamentPricePerKgPaise", "filament_price_per_kg",
	"electricity", "printerPower", "printer_power",
}

func costingBody() map[string]any {
	return productBody(map[string]any{
		"slug":                    "costed-cup",
		"extraCostPaise":          1500,
		"filamentPricePerKgPaise": 120000,
		"variants": []map[string]any{
			{"colourName": "Bone", "colourHex": "#E8E8E3", "imageUrl": "https://media.example.test/product/bone.jpg"},
			{"colourName": "Gold", "colourHex": "#C9A227", "priceDeltaPaise": 2500,
				"filamentPricePerKgPaise": 180000},
		},
	})
}

// The admin sees the costing fields and the colour image; they round-trip,
// and a colour without an override reports null rather than 0.
func TestProductCostingRoundTripsForAdmin(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products", costingBody()))
	res.ExpectStatus(t, http.StatusCreated)

	var got struct {
		ExtraCost  int  `json:"extraCostPaise"`
		FilamentKg *int `json:"filamentPricePerKgPaise"`
		Variants   []struct {
			ColourName string  `json:"colourName"`
			ImageURL   *string `json:"imageUrl"`
			FilamentKg *int    `json:"filamentPricePerKgPaise"`
		} `json:"variants"`
	}
	res.DecodeData(t, &got)

	if got.ExtraCost != 1500 || got.FilamentKg == nil || *got.FilamentKg != 120000 {
		t.Errorf("product costing = %d / %v, want 1500 / 120000", got.ExtraCost, got.FilamentKg)
	}
	for _, v := range got.Variants {
		switch v.ColourName {
		case "Bone":
			if v.ImageURL == nil || !strings.HasSuffix(*v.ImageURL, "bone.jpg") || v.FilamentKg != nil {
				t.Errorf("Bone = %+v, want an image and no filament override", v)
			}
		case "Gold":
			if v.ImageURL != nil || v.FilamentKg == nil || *v.FilamentKg != 180000 {
				t.Errorf("Gold = %+v, want no image and a 180000 override", v)
			}
		}
	}

	// PATCH null clears the product filament price; extra cost is untouched.
	id := struct {
		ID string `json:"id"`
	}{}
	res.DecodeData(t, &id)
	patch := env.Do(t, admin.AsAdmin(http.MethodPatch, "/api/v1/admin/products/"+id.ID,
		map[string]any{"filamentPricePerKgPaise": nil}))
	patch.ExpectStatus(t, http.StatusOK)
	var after struct {
		ExtraCost  int  `json:"extraCostPaise"`
		FilamentKg *int `json:"filamentPricePerKgPaise"`
	}
	patch.DecodeData(t, &after)
	if after.FilamentKg != nil || after.ExtraCost != 1500 {
		t.Errorf("after clear = %+v, want nil filament and extra cost 1500", after)
	}
}

// Costing is private. The public product endpoints and /shop-config must not
// contain any of it, even when every value is set. The colour image is public.
func TestCostingNeverLeaksIntoPublicResponses(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products", costingBody())).
		ExpectStatus(t, http.StatusCreated)
	env.Do(t, admin.AsAdmin(http.MethodPut, "/api/v1/admin/settings", map[string]any{
		"electricity_rate_per_kwh_paise": 800,
		"printer_power_watts":            150,
	})).ExpectStatus(t, http.StatusOK)

	for _, path := range []string{
		"/api/v1/products",
		"/api/v1/products/costed-cup",
		"/api/v1/shop-config",
	} {
		res := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: path})
		res.ExpectStatus(t, http.StatusOK)
		body := string(res.Raw)
		for _, key := range costingKeys {
			if strings.Contains(strings.ToLower(body), strings.ToLower(key)) {
				t.Errorf("%s leaks %q: %s", path, key, body)
			}
		}
		for _, secret := range []string{"120000", "180000", "1500"} {
			if strings.Contains(body, secret) && path != "/api/v1/shop-config" {
				t.Errorf("%s contains the private value %s", path, secret)
			}
		}
	}

	detail := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/products/costed-cup"})
	if !strings.Contains(string(detail.Raw), `"imageUrl":"https://media.example.test/product/bone.jpg"`) {
		t.Errorf("public product lacks the colour imageUrl: %s", detail.Raw)
	}
}

func TestCompareAtMustExceedPrice(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	bad := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"compareAtPaise": 49900})))
	bad.ExpectStatus(t, http.StatusUnprocessableEntity)
	if bad.Error.Fields["compareAtPaise"] == "" {
		t.Errorf("no compareAtPaise field error: %s", bad.Raw)
	}

	ok := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"compareAtPaise": 59900})))
	ok.ExpectStatus(t, http.StatusCreated)
	var p struct {
		ID string `json:"id"`
	}
	ok.DecodeData(t, &p)

	// A PATCH that sends only the price is checked against the stored
	// compare-at price.
	low := env.Do(t, admin.AsAdmin(http.MethodPatch, "/api/v1/admin/products/"+p.ID,
		map[string]any{"pricePaise": 60000}))
	low.ExpectStatus(t, http.StatusUnprocessableEntity)
	if low.Error.Fields["compareAtPaise"] == "" {
		t.Errorf("no compareAtPaise field error on a lone price change: %s", low.Raw)
	}
}

func TestCostingValidationAndSettings(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"extraCostPaise": -1})))
	res.ExpectStatus(t, http.StatusUnprocessableEntity)
	if res.Error.Fields["extraCostPaise"] == "" {
		t.Errorf("negative extra cost accepted: %s", res.Raw)
	}

	// The electricity rate may be blank (not set yet); the wattage defaults to 120.
	get := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/settings", nil))
	var s map[string]string
	get.DecodeData(t, &s)
	if s["printer_power_watts"] != "120" || s["electricity_rate_per_kwh_paise"] != "" {
		t.Errorf("costing defaults = %q / %q, want 120 / blank",
			s["printer_power_watts"], s["electricity_rate_per_kwh_paise"])
	}
	env.Do(t, admin.AsAdmin(http.MethodPut, "/api/v1/admin/settings",
		map[string]any{"electricity_rate_per_kwh_paise": ""})).ExpectStatus(t, http.StatusOK)
	env.Do(t, admin.AsAdmin(http.MethodPut, "/api/v1/admin/settings",
		map[string]any{"printer_power_watts": -5})).ExpectStatus(t, http.StatusUnprocessableEntity)
}
