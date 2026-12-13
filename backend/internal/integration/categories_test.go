package integration

import (
	"context"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

type listedCategory struct {
	ID           string `json:"id"`
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	IsActive     bool   `json:"isActive"`
	Position     int    `json:"position"`
	ProductCount int    `json:"productCount"`
}

// TestCategoryProductCountsDifferByAudience is the lateral-subquery test.
//
// The public count is active, non-deleted products; the admin count is every
// non-deleted product whatever its status. Getting these the same way round
// would either hide a draft from the owner or advertise it to a customer.
func TestCategoryProductCountsDifferByAudience(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	deskID := env.SeedCategory(t, "desk", "Desk")
	env.SeedCategory(t, "empty", "Empty")

	env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "desk-active", CategoryID: &deskID, Status: "active", PricePaise: 10000})
	env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "desk-draft", CategoryID: &deskID, Status: "draft", PricePaise: 10000})
	withdrawn := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "desk-gone", CategoryID: &deskID, Status: "active", PricePaise: 10000})
	if _, err := env.DB.Pool.Exec(context.Background(),
		`UPDATE products SET deleted_at = now() WHERE id = $1`, withdrawn.ID); err != nil {
		t.Fatalf("withdraw product: %v", err)
	}

	public := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/categories"})
	public.ExpectStatus(t, http.StatusOK)
	var publicCats []listedCategory
	public.DecodeData(t, &publicCats)

	bySlug := map[string]listedCategory{}
	for _, c := range publicCats {
		bySlug[c.Slug] = c
	}
	if got := bySlug["desk"].ProductCount; got != 1 {
		t.Errorf("public productCount for desk = %d, want 1 (active and not deleted)", got)
	}
	// A category with nothing in it must still appear, which is why the
	// count is a subquery and not a GROUP BY join.
	if _, ok := bySlug["empty"]; !ok {
		t.Error("an empty category is missing from the public list")
	}
	if got := bySlug["empty"].ProductCount; got != 0 {
		t.Errorf("public productCount for empty = %d, want 0", got)
	}

	adminRes := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/categories", nil))
	adminRes.ExpectStatus(t, http.StatusOK)
	var adminCats []listedCategory
	adminRes.DecodeData(t, &adminCats)
	for _, c := range adminCats {
		if c.Slug == "desk" && c.ProductCount != 2 {
			t.Errorf("admin productCount for desk = %d, want 2 (active + draft, not the deleted one)",
				c.ProductCount)
		}
	}
}

// TestInactiveCategoryIsHiddenFromTheStorefront but visible to the owner, who
// needs to see the one they switched off in order to switch it back on.
func TestInactiveCategoryIsHiddenFromTheStorefront(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	hiddenID := env.SeedCategory(t, "hidden", "Hidden")
	env.SeedCategory(t, "shown", "Shown")

	if _, err := env.DB.Pool.Exec(context.Background(),
		`UPDATE categories SET is_active = FALSE WHERE id = $1`, hiddenID); err != nil {
		t.Fatalf("deactivate category: %v", err)
	}

	public := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/categories"})
	public.ExpectStatus(t, http.StatusOK)
	var publicCats []listedCategory
	public.DecodeData(t, &publicCats)
	if len(publicCats) != 1 || publicCats[0].Slug != "shown" {
		t.Errorf("public categories = %v, want only the active one", publicCats)
	}

	adminRes := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/categories", nil))
	adminRes.ExpectStatus(t, http.StatusOK)
	var adminCats []listedCategory
	adminRes.DecodeData(t, &adminCats)
	if len(adminCats) != 2 {
		t.Errorf("admin categories = %d, want 2", len(adminCats))
	}
}

// TestCategoryCreateAndSlugUniqueness: the slug column is a CITEXT UNIQUE, so
// a repeat in any casing is a 409 and not a 500.
func TestCategoryCreateAndSlugUniqueness(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	created := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/categories",
		map[string]any{"name": "Cable & tech", "description": "Keeping wires put."}))
	created.ExpectStatus(t, http.StatusCreated)
	var category listedCategory
	created.DecodeData(t, &category)
	// The slug was derived from the name: "&" is dropped and runs of
	// non-alphanumerics collapse to one dash.
	if category.Slug != "cable-tech" {
		t.Errorf("derived slug = %q, want %q", category.Slug, "cable-tech")
	}
	if !category.IsActive {
		t.Error("a new category is inactive; the default must be active")
	}

	for _, slug := range []string{"cable-tech", "CABLE-TECH"} {
		dup := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/categories",
			map[string]any{"name": "Another", "slug": slug}))
		dup.ExpectStatus(t, http.StatusConflict)
		dup.ExpectCode(t, "CONFLICT")
		if !containsAll(dup.Error.Message, "slug") {
			t.Errorf("conflict message does not mention the slug: %q", dup.Error.Message)
		}
	}
	if n := env.CountRows(t, "categories", ""); n != 1 {
		t.Errorf("categories = %d, want 1", n)
	}

	// Updating one category onto another's slug is the same conflict.
	second := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/categories",
		map[string]any{"name": "Kitchen"}))
	second.ExpectStatus(t, http.StatusCreated)
	var kitchen listedCategory
	second.DecodeData(t, &kitchen)

	clash := env.Do(t, admin.AsAdmin(http.MethodPatch, "/api/v1/admin/categories/"+kitchen.ID,
		map[string]any{"slug": "cable-tech"}))
	clash.ExpectStatus(t, http.StatusConflict)
}

// TestCategoryRejectsABadSlug: the slug is in a URL, so the rule is lowercase
// letters, numbers and dashes, enforced before the database sees it.
func TestCategoryRejectsABadSlug(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for _, slug := range []string{"Has Spaces", "trailing-", "under_score", "-leading"} {
		res := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/categories",
			map[string]any{"name": "Bad slug", "slug": slug}))
		res.ExpectStatus(t, http.StatusUnprocessableEntity)
		if res.Error.Fields["slug"] == "" {
			t.Errorf("slug %q: no slug field error: %s", slug, res.Raw)
		}
	}
}

// TestCategoryDeleteIsRefusedWhileProductsPointAtIt.
//
// products.category_id is ON DELETE SET NULL, so the database would accept
// the delete and quietly strand the catalogue. The 409 is what makes the
// reassignment a decision instead of an accident, and this test proves the
// products survive the refusal with their category intact.
func TestCategoryDeleteIsRefusedWhileProductsPointAtIt(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	categoryID := env.SeedCategory(t, "desk", "Desk")

	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "desk-cup", CategoryID: &categoryID, PricePaise: 10000})

	res := env.Do(t, admin.AsAdmin(http.MethodDelete,
		"/api/v1/admin/categories/"+categoryID, nil))
	res.ExpectStatus(t, http.StatusConflict)
	res.ExpectCode(t, "CONFLICT")
	if !containsAll(res.Error.Message, "1 product") {
		t.Errorf("the conflict does not say how many products are in the way: %q",
			res.Error.Message)
	}

	if n := env.CountRows(t, "categories", "id = $1", categoryID); n != 1 {
		t.Fatal("the category was deleted despite the 409")
	}
	var stored *string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT category_id FROM products WHERE id = $1`, product.ID).Scan(&stored); err != nil {
		t.Fatalf("read product category: %v", err)
	}
	if stored == nil || *stored != categoryID {
		t.Error("the product lost its category during a refused delete")
	}
}

// TestCategoryDeleteStrandsSoftDeletedProducts records a real consequence of
// counting only live products in the refusal.
//
// A category whose only product has been withdrawn can be deleted, and the
// foreign key then sets that withdrawn product's category_id to NULL. If the
// product is later restored it comes back with no category. That is defensible
// — a withdrawn product is not in the catalogue — but it is behaviour worth
// pinning rather than rediscovering.
func TestCategoryDeleteStrandsSoftDeletedProducts(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	categoryID := env.SeedCategory(t, "desk", "Desk")

	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "desk-cup", CategoryID: &categoryID, PricePaise: 10000})
	env.Do(t, admin.AsAdmin(http.MethodDelete,
		"/api/v1/admin/products/"+product.ID, nil)).ExpectStatus(t, http.StatusOK)

	del := env.Do(t, admin.AsAdmin(http.MethodDelete,
		"/api/v1/admin/categories/"+categoryID, nil))
	del.ExpectStatus(t, http.StatusOK)

	var stored *string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT category_id FROM products WHERE id = $1`, product.ID).Scan(&stored); err != nil {
		t.Fatalf("read product category: %v", err)
	}
	if stored != nil {
		t.Errorf("category_id = %q, want null: ON DELETE SET NULL did not fire", *stored)
	}

	// Restoring it brings back a product with no category.
	restore := env.Do(t, admin.AsAdmin(http.MethodPost,
		"/api/v1/admin/products/"+product.ID+"/restore", nil))
	restore.ExpectStatus(t, http.StatusOK)
	var restored adminProduct
	restore.DecodeData(t, &restored)
	if restored.CategoryID != nil {
		t.Errorf("categoryId = %v after restore, want null", *restored.CategoryID)
	}
}

// TestCategoryDeleteOfNothing is a 404, not a 200 that pretends to have done
// something.
func TestCategoryDeleteOfNothing(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	res := env.Do(t, admin.AsAdmin(http.MethodDelete,
		"/api/v1/admin/categories/11111111-1111-1111-1111-111111111111", nil))
	res.ExpectStatus(t, http.StatusNotFound)
	res.ExpectCode(t, "NOT_FOUND")
}

// TestCategoryUpdateIsPartial: an absent field is left alone, which is what
// the COALESCE pattern in the UPDATE is for.
func TestCategoryUpdateIsPartial(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	created := env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/categories",
		map[string]any{
			"name": "Desk", "slug": "desk",
			"description": "Things between a keyboard and a wall.",
			"position":    3,
		}))
	created.ExpectStatus(t, http.StatusCreated)
	var category listedCategory
	created.DecodeData(t, &category)

	renamed := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/categories/"+category.ID, map[string]any{"name": "Desk things"}))
	renamed.ExpectStatus(t, http.StatusOK)
	var after listedCategory
	renamed.DecodeData(t, &after)

	if after.Name != "Desk things" {
		t.Errorf("name = %q, want %q", after.Name, "Desk things")
	}
	if after.Slug != "desk" {
		t.Errorf("slug = %q, want it untouched at %q", after.Slug, "desk")
	}
	if after.Position != 3 {
		t.Errorf("position = %d, want it untouched at 3", after.Position)
	}
	var description string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT description FROM categories WHERE id = $1`, category.ID).
		Scan(&description); err != nil {
		t.Fatalf("read description: %v", err)
	}
	if description != "Things between a keyboard and a wall." {
		t.Errorf("description = %q, want it untouched", description)
	}

	// is_active is a bool, so false has to be distinguishable from absent.
	switchedOff := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/categories/"+category.ID, map[string]any{"isActive": false}))
	switchedOff.ExpectStatus(t, http.StatusOK)
	switchedOff.DecodeData(t, &after)
	if after.IsActive {
		t.Error("isActive = true, want false: a false bool was treated as absent")
	}
}
