package integration

import (
	"context"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// TestProductSoftDeleteAndRestore proves the delete is soft, that a withdrawn
// product leaves the public catalogue and the admin list but stays reachable
// by id, and that restore brings it back.
func TestProductSoftDeleteAndRestore(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	created := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"slug": "withdrawn-cup"})))
	created.ExpectStatus(t, http.StatusCreated)
	var product adminProduct
	created.DecodeData(t, &product)

	// Visible to the storefront while live.
	public := env.Do(t, testsupport.Request{
		Method: http.MethodGet, Path: "/api/v1/products/withdrawn-cup"})
	public.ExpectStatus(t, http.StatusOK)

	del := env.Do(t, admin.AsAdmin(http.MethodDelete,
		"/api/v1/admin/products/"+product.ID, nil))
	del.ExpectStatus(t, http.StatusOK)

	// Nothing was removed.
	if n := env.CountRows(t, "products", "id = $1", product.ID); n != 1 {
		t.Fatalf("the product row was deleted; the delete must be soft")
	}
	if n := env.CountRows(t, "products", "id = $1 AND deleted_at IS NOT NULL", product.ID); n != 1 {
		t.Error("deleted_at was not set")
	}
	// Variants and media survive, because an old order still has to render.
	if n := env.CountRows(t, "product_variants", "product_id = $1", product.ID); n != 2 {
		t.Errorf("variants after a soft delete = %d, want 2", n)
	}

	gone := env.Do(t, testsupport.Request{
		Method: http.MethodGet, Path: "/api/v1/products/withdrawn-cup"})
	gone.ExpectStatus(t, http.StatusNotFound)

	// Absent from the admin list, present by id: a withdrawn product must
	// not reappear in a list by accident but must still be inspectable.
	list := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/products", nil))
	list.ExpectStatus(t, http.StatusOK)
	var listed []adminProduct
	list.DecodeData(t, &listed)
	for _, p := range listed {
		if p.ID == product.ID {
			t.Error("a soft-deleted product is still in the admin list")
		}
	}
	byID := env.Do(t, admin.AsAdmin(http.MethodGet,
		"/api/v1/admin/products/"+product.ID, nil))
	byID.ExpectStatus(t, http.StatusOK)

	// A second delete is a 404: there is nothing left to withdraw.
	again := env.Do(t, admin.AsAdmin(http.MethodDelete,
		"/api/v1/admin/products/"+product.ID, nil))
	again.ExpectStatus(t, http.StatusNotFound)

	restore := env.Do(t, admin.AsAdmin(http.MethodPost,
		"/api/v1/admin/products/"+product.ID+"/restore", nil))
	restore.ExpectStatus(t, http.StatusOK)

	back := env.Do(t, testsupport.Request{
		Method: http.MethodGet, Path: "/api/v1/products/withdrawn-cup"})
	back.ExpectStatus(t, http.StatusOK)

	// Restoring a live product is a 404 for the same reason.
	restoreAgain := env.Do(t, admin.AsAdmin(http.MethodPost,
		"/api/v1/admin/products/"+product.ID+"/restore", nil))
	restoreAgain.ExpectStatus(t, http.StatusNotFound)
}

// TestSoftDeleteFreesTheSlugAndRestoreCanClash is the behaviour the partial
// unique index was chosen for, and the error path nobody exercises by hand.
//
// A withdrawn product frees its slug. If a replacement takes it, restoring
// the original must be refused with a 409 rather than exploding on the index.
func TestSoftDeleteFreesTheSlugAndRestoreCanClash(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	first := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"slug": "contested", "name": "Original"})))
	first.ExpectStatus(t, http.StatusCreated)
	var original adminProduct
	first.DecodeData(t, &original)

	env.Do(t, admin.AsAdmin(http.MethodDelete,
		"/api/v1/admin/products/"+original.ID, nil)).ExpectStatus(t, http.StatusOK)

	// The slug is free again.
	replacement := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"slug": "contested", "name": "Replacement"})))
	replacement.ExpectStatus(t, http.StatusCreated)

	// Now the original cannot come back under that slug.
	restore := env.Do(t, admin.AsAdmin(http.MethodPost,
		"/api/v1/admin/products/"+original.ID+"/restore", nil))
	restore.ExpectStatus(t, http.StatusConflict)
	restore.ExpectCode(t, "CONFLICT")

	// And it is still withdrawn, not half-restored.
	if n := env.CountRows(t, "products",
		"id = $1 AND deleted_at IS NOT NULL", original.ID); n != 1 {
		t.Error("the refused restore cleared deleted_at anyway")
	}
}

// TestProductStatusGatesTheStorefront: only an active product is public, and
// the admin sees drafts and archived rows.
func TestProductStatusGatesTheStorefront(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for _, status := range []string{"draft", "active", "archived"} {
		res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
			productBody(map[string]any{
				"slug": status + "-cup", "name": status + " cup", "status": status,
			})))
		res.ExpectStatus(t, http.StatusCreated)
	}

	for _, tc := range []struct {
		slug string
		want int
	}{
		{"draft-cup", http.StatusNotFound},
		{"active-cup", http.StatusOK},
		{"archived-cup", http.StatusNotFound},
	} {
		res := env.Do(t, testsupport.Request{
			Method: http.MethodGet, Path: "/api/v1/products/" + tc.slug})
		if res.Status != tc.want {
			t.Errorf("GET /products/%s = %d, want %d", tc.slug, res.Status, tc.want)
		}
	}

	list := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/products"})
	list.ExpectStatus(t, http.StatusOK)
	var listed []adminProduct
	list.DecodeData(t, &listed)
	if len(listed) != 1 {
		t.Errorf("public product list = %d, want 1 (only the active one)", len(listed))
	}

	adminList := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/products", nil))
	adminList.ExpectStatus(t, http.StatusOK)
	var adminListed []adminProduct
	adminList.DecodeData(t, &adminListed)
	if len(adminListed) != 3 {
		t.Errorf("admin product list = %d, want 3", len(adminListed))
	}
}

// TestVariantSKUIsUniqueAcrossProducts: product_variants.sku is a global
// UNIQUE, so two products cannot share one. It must surface as a 409 with a
// sentence rather than a 500 with a constraint name in the log.
func TestVariantSKUIsUniqueAcrossProducts(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	first := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{
			"slug": "sku-a", "name": "SKU A",
			"variants": []map[string]any{
				{"colourName": "Bone", "colourHex": "#E8E8E3", "sku": "UTS-CUP-BONE"},
			},
		})))
	first.ExpectStatus(t, http.StatusCreated)

	second := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{
			"slug": "sku-b", "name": "SKU B",
			"variants": []map[string]any{
				{"colourName": "Bone", "colourHex": "#E8E8E3", "sku": "UTS-CUP-BONE"},
			},
		})))
	second.ExpectStatus(t, http.StatusConflict)
	second.ExpectCode(t, "CONFLICT")
	if !containsAll(second.Error.Message, "SKU") {
		t.Errorf("conflict message does not mention the SKU: %q", second.Error.Message)
	}

	// The whole second product rolled back, variants and all: a product with
	// half its colours is not a product.
	if n := env.CountRows(t, "products", ""); n != 1 {
		t.Errorf("products = %d, want 1", n)
	}
	if n := env.CountRows(t, "product_variants", ""); n != 1 {
		t.Errorf("product_variants = %d, want 1: the failed insert left rows behind", n)
	}

	// An empty SKU is stored as NULL rather than "", so any number of
	// variants may have none.
	third := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{
			"slug": "sku-c", "name": "SKU C",
			"variants": []map[string]any{
				{"colourName": "Bone", "colourHex": "#E8E8E3", "sku": ""},
				{"colourName": "Black", "colourHex": "#1A1A1A", "sku": "   "},
			},
		})))
	third.ExpectStatus(t, http.StatusCreated)
	if n := env.CountRows(t, "product_variants", "sku IS NULL"); n != 2 {
		t.Errorf("variants with a null sku = %d, want 2: a blank SKU was stored as a string", n)
	}
}

// TestDuplicateColourInOnePayloadIsAValidationError, caught before the
// database so the admin form can mark the offending row rather than being
// handed variants_unique_colour.
func TestDuplicateColourInOnePayloadIsAValidationError(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{
			"slug": "twice-bone",
			"variants": []map[string]any{
				{"colourName": "Bone", "colourHex": "#E8E8E3"},
				// Different casing: the check is case-insensitive, because
				// "Bone" and "bone" are one colour to a customer.
				{"colourName": "bone", "colourHex": "#E8E8E4"},
			},
		})))
	res.ExpectStatus(t, http.StatusUnprocessableEntity)
	res.ExpectCode(t, "VALIDATION_FAILED")
	if res.Error.Fields["variants.1.colourName"] == "" {
		t.Errorf("the duplicate colour was not named per row: %s", res.Raw)
	}
	if n := env.CountRows(t, "products", ""); n != 0 {
		t.Errorf("products = %d, want 0", n)
	}
}

// TestProductRequiresAtLeastOneColour: a product with no variants cannot be
// bought, because checkout prices a line from product plus variant.
func TestProductRequiresAtLeastOneColour(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for _, variants := range []any{[]map[string]any{}, nil} {
		body := productBody(map[string]any{"slug": "colourless"})
		if variants == nil {
			delete(body, "variants")
		} else {
			body["variants"] = variants
		}
		res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products", body))
		res.ExpectStatus(t, http.StatusUnprocessableEntity)
		if res.Error.Fields["variants"] == "" {
			t.Errorf("no variants field error: %s", res.Raw)
		}
	}
}

// TestVariantsAreReplacedWholesale: the admin form always posts the complete
// list it is showing, so a supplied list replaces what is stored rather than
// merging into it.
func TestVariantsAreReplacedWholesale(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	created := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products",
		productBody(map[string]any{"slug": "wholesale"})))
	created.ExpectStatus(t, http.StatusCreated)
	var product adminProduct
	created.DecodeData(t, &product)
	if n := env.CountRows(t, "product_variants", "product_id = $1", product.ID); n != 2 {
		t.Fatalf("setup variants = %d, want 2", n)
	}

	// A one-colour list replaces the two-colour one.
	replaced := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/products/"+product.ID, map[string]any{
			"variants": []map[string]any{
				{"colourName": "Cyan", "colourHex": "#5AC8E8"},
			},
		}))
	replaced.ExpectStatus(t, http.StatusOK)
	var after adminProduct
	replaced.DecodeData(t, &after)
	if len(after.Variants) != 1 || after.Variants[0].ColourName != "Cyan" {
		t.Errorf("variants = %v, want only Cyan", after.Variants)
	}
	if n := env.CountRows(t, "product_variants", "product_id = $1", product.ID); n != 1 {
		t.Errorf("stored variants = %d, want 1", n)
	}

	// An absent list leaves the collection alone, which is what makes a
	// one-field PATCH safe.
	renamed := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/products/"+product.ID, map[string]any{"name": "Renamed"}))
	renamed.ExpectStatus(t, http.StatusOK)
	if n := env.CountRows(t, "product_variants", "product_id = $1", product.ID); n != 1 {
		t.Errorf("stored variants = %d after a name-only PATCH, want 1", n)
	}

	// An empty list is an instruction, not an omission — but the service
	// refuses it, because a product with no colours cannot be sold.
	emptied := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/products/"+product.ID, map[string]any{"variants": []map[string]any{}}))
	emptied.ExpectStatus(t, http.StatusUnprocessableEntity)
	if n := env.CountRows(t, "product_variants", "product_id = $1", product.ID); n != 1 {
		t.Errorf("stored variants = %d after a refused empty list, want 1", n)
	}
}

// TestProductRejectsOutOfRangeNumbers keeps the CHECK constraints and the
// NUMERIC(3,2) precision from being what answers the admin.
func TestProductRejectsOutOfRangeNumbers(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	cases := []struct {
		name  string
		patch map[string]any
		field string
	}{
		{"zero weight", map[string]any{"weightG": 0}, "weightG"},
		{"negative weight", map[string]any{"weightG": -5}, "weightG"},
		{"zero print time", map[string]any{"printTimeMinutes": 0}, "printTimeMinutes"},
		{"negative price", map[string]any{"pricePaise": -1}, "pricePaise"},
		{"negative lead time", map[string]any{"leadTimeDays": -1}, "leadTimeDays"},
		// NUMERIC(3,2) holds one digit before the point: anything over 9.99
		// would be a numeric overflow in Postgres.
		{"layer height over the column precision", map[string]any{"layerHeightMm": 10.5}, "layerHeightMm"},
		{"zero layer height", map[string]any{"layerHeightMm": 0}, "layerHeightMm"},
		{"a heat limit no filament survives", map[string]any{"heatLimitC": 401}, "heatLimitC"},
		{"an unknown material", map[string]any{"material": "ABS"}, "material"},
		{"an unknown status", map[string]any{"status": "live"}, "status"},
		{"a colour that is not hex", map[string]any{
			"variants": []map[string]any{{"colourName": "Bone", "colourHex": "bone"}},
		}, "variants.0.colourHex"},
		{"an unknown media kind", map[string]any{
			"media": []map[string]any{{"url": "https://example.test/a.jpg", "kind": "hologram"}},
		}, "media.0.kind"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := productBody(tc.patch)
			body["slug"] = "range-check"
			res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products", body))
			res.ExpectStatus(t, http.StatusUnprocessableEntity)
			res.ExpectCode(t, "VALIDATION_FAILED")
			if res.Error.Fields[tc.field] == "" {
				t.Errorf("no %s field error: %s", tc.field, res.Raw)
			}
		})
	}

	if n := env.CountRows(t, "products", ""); n != 0 {
		t.Errorf("products = %d, want 0", n)
	}
}

// TestLayerHeightSurvivesTheNumericColumn: 0.24 mm must come back as 0.24 and
// not as 0 or 0.2. NUMERIC(3,2) scanned into a float64 is the one place in
// the schema where a non-integer crosses the boundary.
func TestLayerHeightSurvivesTheNumericColumn(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for i, height := range []float64{0.08, 0.24, 0.3, 9.99} {
		body := productBody(map[string]any{
			"slug": "layer-" + itoa(i), "layerHeightMm": height,
		})
		res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/products", body))
		res.ExpectStatus(t, http.StatusCreated)
		var got adminProduct
		res.DecodeData(t, &got)

		var stored float64
		if err := env.DB.Pool.QueryRow(context.Background(),
			`SELECT layer_height_mm FROM products WHERE id = $1`, got.ID).Scan(&stored); err != nil {
			t.Fatalf("read layer height: %v", err)
		}
		if stored != height {
			t.Errorf("stored layer_height_mm = %v, want %v", stored, height)
		}
	}
}
