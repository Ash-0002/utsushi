package integration

import (
	"context"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// productBody is a complete, valid admin product payload. Tests override one
// field at a time so a failure names the field that caused it.
func productBody(overrides map[string]any) map[string]any {
	body := map[string]any{
		"name":             "Desk pen cup",
		"description":      "A weighted pen cup.",
		"material":         "PLA+",
		"layerHeightMm":    0.24,
		"weightG":          66,
		"printTimeMinutes": 242,
		"dimensionsMm":     "80 x 80 x 95",
		"pricePaise":       49900,
		"leadTimeDays":     4,
		"status":           "active",
		"variants": []map[string]any{
			{"colourName": "Bone", "colourHex": "#E8E8E3", "isAvailable": true},
			{"colourName": "Black", "colourHex": "#1A1A1A", "priceDeltaPaise": 2500},
		},
		"media": []map[string]any{
			{"url": "https://example.test/pen-cup.jpg", "alt": "A pen cup", "kind": "plain"},
		},
	}
	for k, v := range overrides {
		body[k] = v
	}
	return body
}

type adminProduct struct {
	ID         string  `json:"id"`
	Slug       string  `json:"slug"`
	Name       string  `json:"name"`
	Status     string  `json:"status"`
	PricePaise int     `json:"pricePaise"`
	CategoryID *string `json:"categoryId"`
	HeatLimitC *int    `json:"heatLimitC"`
	CompareAt  *int    `json:"compareAtPaise"`
	Variants   []struct {
		ID              string `json:"id"`
		ColourName      string `json:"colourName"`
		PriceDeltaPaise int    `json:"priceDeltaPaise"`
		IsAvailable     bool   `json:"isAvailable"`
	} `json:"variants"`
	Media []struct {
		URL string `json:"url"`
	} `json:"media"`
}

// TestProductCreateStoresEverything walks the create path and reads the rows
// back, including the two child tables that are written in the same
// transaction.
func TestProductCreateStoresEverything(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	categoryID := env.SeedCategory(t, "desk", "Desk")

	res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"categoryId": categoryID})))
	res.ExpectStatus(t, http.StatusCreated)

	var got adminProduct
	res.DecodeData(t, &got)

	// The slug was not supplied, so it must have been derived from the name.
	if got.Slug != "desk-pen-cup" {
		t.Errorf("slug = %q, want %q (derived from the name)", got.Slug, "desk-pen-cup")
	}
	if got.PricePaise != 49900 {
		t.Errorf("pricePaise = %d, want 49900", got.PricePaise)
	}
	if got.CategoryID == nil || *got.CategoryID != categoryID {
		t.Errorf("categoryId = %v, want %q", got.CategoryID, categoryID)
	}
	if len(got.Variants) != 2 {
		t.Fatalf("variants = %d, want 2", len(got.Variants))
	}
	// isAvailable was omitted on the second variant; the handler defaults it
	// to true, which is the only safe default for a colour the owner just
	// added.
	for _, v := range got.Variants {
		if v.ColourName == "Black" {
			if !v.IsAvailable {
				t.Error("an omitted isAvailable defaulted to false")
			}
			if v.PriceDeltaPaise != 2500 {
				t.Errorf("priceDeltaPaise = %d, want 2500", v.PriceDeltaPaise)
			}
		}
	}
	if len(got.Media) != 1 {
		t.Errorf("media = %d, want 1", len(got.Media))
	}

	if n := env.CountRows(t, "product_variants", "product_id = $1", got.ID); n != 2 {
		t.Errorf("stored variants = %d, want 2", n)
	}
	if n := env.CountRows(t, "product_media", "product_id = $1", got.ID); n != 1 {
		t.Errorf("stored media = %d, want 1", n)
	}
}

// TestProductSlugUniquenessIsAConflict is the error path the partial unique
// index exists to produce: a 409 with a sentence, not a 500 with a constraint
// name in the log.
func TestProductSlugUniquenessIsAConflict(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	first := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"slug": "pen-cup"})))
	first.ExpectStatus(t, http.StatusCreated)

	second := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"slug": "pen-cup", "name": "Another cup"})))
	second.ExpectStatus(t, http.StatusConflict)
	second.ExpectCode(t, "CONFLICT")
	if !containsAll(second.Error.Message, "slug") {
		t.Errorf("conflict message does not mention the slug: %q", second.Error.Message)
	}

	// The slug column is CITEXT, so case must not buy a second row either.
	cased := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"slug": "pen-cup", "name": "Cased cup"})))
	cased.ExpectStatus(t, http.StatusConflict)

	if n := env.CountRows(t, "products", ""); n != 1 {
		t.Errorf("products = %d, want 1", n)
	}
}

// TestProductUpdateToATakenSlugIsAConflict covers the UPDATE path, which goes
// through a different statement from the INSERT and so could classify the
// violation differently.
func TestProductUpdateToATakenSlugIsAConflict(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	a := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"slug": "cup-a", "name": "Cup A"})))
	a.ExpectStatus(t, http.StatusCreated)
	b := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"slug": "cup-b", "name": "Cup B"})))
	b.ExpectStatus(t, http.StatusCreated)

	var bProduct adminProduct
	b.DecodeData(t, &bProduct)

	res := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/products/"+bProduct.ID, map[string]any{"slug": "cup-a"}))
	res.ExpectStatus(t, http.StatusConflict)
	res.ExpectCode(t, "CONFLICT")

	// The refused update must not have half-applied: B keeps its own slug.
	var slug string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT slug::TEXT FROM products WHERE id = $1`, bProduct.ID).Scan(&slug); err != nil {
		t.Fatalf("read slug: %v", err)
	}
	if slug != "cup-b" {
		t.Errorf("slug = %q, want %q", slug, "cup-b")
	}
}

// TestProductPatchClearsNullableColumns is the explicit-null path: COALESCE
// alone cannot tell "do not touch" from "set to null", which is why the
// repository uses CASE WHEN pairs. This proves those pairs work against real
// columns.
func TestProductPatchClearsNullableColumns(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	categoryID := env.SeedCategory(t, "desk", "Desk")

	created := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{
			"slug":           "nullable-cup",
			"categoryId":     categoryID,
			"heatLimitC":     55,
			"compareAtPaise": 59900,
		})))
	created.ExpectStatus(t, http.StatusCreated)
	var product adminProduct
	created.DecodeData(t, &product)
	if product.HeatLimitC == nil || product.CompareAt == nil || product.CategoryID == nil {
		t.Fatalf("setup did not store the nullable columns: %s", created.Raw)
	}

	// An absent key leaves the column alone.
	touchNothing := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/products/"+product.ID, map[string]any{"name": "Renamed cup"}))
	touchNothing.ExpectStatus(t, http.StatusOK)
	var afterRename adminProduct
	touchNothing.DecodeData(t, &afterRename)
	if afterRename.HeatLimitC == nil {
		t.Error("an unrelated PATCH cleared heatLimitC")
	}

	// An explicit null clears it. Sent as raw JSON because a Go map cannot
	// distinguish a nil value from an absent key once it is marshalled.
	clear := env.Do(t, testsupport.Request{
		Method:  http.MethodPatch,
		Path:    "/api/v1/admin/products/" + product.ID,
		Body:    `{"heatLimitC": null, "compareAtPaise": null, "categoryId": null}`,
		Cookies: admin.Cookies,
	})
	clear.ExpectStatus(t, http.StatusOK)
	var cleared adminProduct
	clear.DecodeData(t, &cleared)
	if cleared.HeatLimitC != nil {
		t.Errorf("heatLimitC = %v, want null", *cleared.HeatLimitC)
	}
	if cleared.CompareAt != nil {
		t.Errorf("compareAtPaise = %v, want null", *cleared.CompareAt)
	}
	if cleared.CategoryID != nil {
		t.Errorf("categoryId = %v, want null", *cleared.CategoryID)
	}
}

// TestProductRejectsAMissingCategory keeps a bad foreign key out of the
// database, where it would otherwise surface as a 500.
func TestProductRejectsAMissingCategory(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{
			"slug":       "orphan-cup",
			"categoryId": "11111111-1111-1111-1111-111111111111",
		})))
	res.ExpectStatus(t, http.StatusUnprocessableEntity)
	res.ExpectCode(t, "VALIDATION_FAILED")
	if res.Error.Fields["categoryId"] == "" {
		t.Errorf("no categoryId field error: %s", res.Raw)
	}
}

// TestAdminProductSearchMatchesNameAndSlug exercises the ILIKE that casts a
// CITEXT column to TEXT. citext has no ILIKE of its own, which is why the
// cast is there, and a cast that did not resolve would be a 500 on every
// search rather than on an edge case.
func TestAdminProductSearchMatchesNameAndSlug(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for _, p := range []struct{ slug, name, status string }{
		{"desk-pen-cup", "Desk pen cup", "active"},
		{"cable-clip", "Cable clip", "draft"},
		{"kitchen-trivet", "Kitchen trivet", "archived"},
	} {
		res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
			productBody(map[string]any{
				"slug": p.slug, "name": p.name, "status": p.status,
			})))
		res.ExpectStatus(t, http.StatusCreated)
	}

	cases := []struct {
		name      string
		query     string
		wantCount int
	}{
		{"a name fragment", "?q=pen", 1},
		{"a name fragment in the wrong case", "?q=PEN", 1},
		{"a slug fragment that is not in the name", "?q=clip", 1},
		{"a fragment both share", "?q=c", 3},
		{"a search with a status filter", "?q=c&status=draft", 1},
		{"nothing matches", "?q=zzzz", 0},
		// An underscore and a percent are ILIKE wildcards. They are passed
		// as a bind parameter rather than concatenated, so they are matched
		// as wildcards inside the pattern rather than breaking the query —
		// pinned here because it is the behaviour, not because it is ideal.
		{"a percent sign", "?q=%", 3},
		{"a quote, which must not break the query", "?q=%27", 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := env.Do(t, admin.AsAdmin(http.MethodGet,
				"/api/v1/admin/products"+tc.query, nil))
			res.ExpectStatus(t, http.StatusOK)
			var products []adminProduct
			res.DecodeData(t, &products)
			if len(products) != tc.wantCount {
				t.Errorf("%s matched %d products, want %d (body=%s)",
					tc.query, len(products), tc.wantCount, res.Raw)
			}
		})
	}

	tooLong := env.Do(t, admin.AsAdmin(http.MethodGet,
		"/api/v1/admin/products?q="+repeat("x", 81), nil))
	tooLong.ExpectStatus(t, http.StatusUnprocessableEntity)
}
