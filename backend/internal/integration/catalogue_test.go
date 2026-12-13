package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

type publicProduct struct {
	ID       string `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Material string `json:"material"`
	// LayerHeightMm is NUMERIC(3,2) in Postgres and float64 in Go: this is
	// the one non-integer number in the schema, and it is a measurement
	// rather than money.
	LayerHeightMm float64 `json:"layerHeightMm"`
	PricePaise    int     `json:"pricePaise"`
	LeadTimeDays  int     `json:"leadTimeDays"`
	CategorySlug  *string `json:"categorySlug"`
	Variants      []struct {
		ColourName string `json:"colourName"`
	} `json:"variants"`
	Media []struct {
		URL string `json:"url"`
	} `json:"media"`
}

// seedCatalogue builds a small shop the filter tests all share.
func seedCatalogue(t *testing.T, env *testsupport.Env) {
	t.Helper()
	deskID := env.SeedCategory(t, "desk", "Desk")
	kitchenID := env.SeedCategory(t, "kitchen", "Kitchen")

	env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "pen-cup", CategoryID: &deskID, Material: "PLA+",
		PricePaise: 49900, LeadTimeDays: 4,
		Variants: []testsupport.VariantSpec{
			{ColourName: "Bone", IsAvailable: true},
			{ColourName: "Slate", IsAvailable: false},
		},
	})
	env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "cable-clip", CategoryID: &deskID, Material: "TPU",
		PricePaise: 19900, LeadTimeDays: 2,
		Variants: []testsupport.VariantSpec{
			{ColourName: "Black", IsAvailable: true},
		},
	})
	env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "trivet", CategoryID: &kitchenID, Material: "PETG",
		PricePaise: 89900, LeadTimeDays: 7,
		Variants: []testsupport.VariantSpec{
			{ColourName: "Bone", IsAvailable: true},
		},
	})
}

// TestProductFiltersAndSorts drives every branch of the storefront query
// builder. Each case names the slugs it expects, in order where the case is
// about ordering.
func TestProductFiltersAndSorts(t *testing.T) {
	env := testsupport.NewEnv(t)
	seedCatalogue(t, env)

	cases := []struct {
		name    string
		query   string
		want    []string
		ordered bool
	}{
		{name: "everything", query: "", want: []string{"cable-clip", "pen-cup", "trivet"}},
		{
			// A CITEXT column compared against a text[] parameter: the cast
			// has to resolve or this is an error rather than a filter.
			name: "one category", query: "?category=desk",
			want: []string{"cable-clip", "pen-cup"},
		},
		{
			name: "two categories", query: "?category=desk&category=kitchen",
			want: []string{"cable-clip", "pen-cup", "trivet"},
		},
		{name: "a category with nothing in it", query: "?category=gifts", want: nil},
		{name: "one material", query: "?material=TPU", want: []string{"cable-clip"}},
		{
			name: "two materials", query: "?material=TPU&material=PETG",
			want: []string{"cable-clip", "trivet"},
		},
		{
			// colour_name ILIKE with no wildcards: a whole-string,
			// case-insensitive match.
			name: "colour, lowercased", query: "?colour=bone",
			want: []string{"pen-cup", "trivet"},
		},
		{
			name:  "colour on an unavailable variant still matches the product",
			query: "?colour=slate", want: []string{"pen-cup"},
		},
		{name: "colour fragment matches nothing", query: "?colour=bon", want: nil},
		{name: "minimum price", query: "?minPaise=20000", want: []string{"pen-cup", "trivet"}},
		{name: "maximum price", query: "?maxPaise=50000", want: []string{"cable-clip", "pen-cup"}},
		{
			name: "a price window", query: "?minPaise=20000&maxPaise=50000",
			want: []string{"pen-cup"},
		},
		{
			name: "price ascending", query: "?sort=price_asc", ordered: true,
			want: []string{"cable-clip", "pen-cup", "trivet"},
		},
		{
			name: "price descending", query: "?sort=price_desc", ordered: true,
			want: []string{"trivet", "pen-cup", "cable-clip"},
		},
		{
			name: "fastest first", query: "?sort=fastest", ordered: true,
			want: []string{"cable-clip", "pen-cup", "trivet"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := env.Do(t, testsupport.Request{
				Method: http.MethodGet, Path: "/api/v1/products" + tc.query})
			res.ExpectStatus(t, http.StatusOK)

			var products []publicProduct
			res.DecodeData(t, &products)

			got := make([]string, len(products))
			for i, p := range products {
				got[i] = p.Slug
			}
			if tc.ordered {
				if strings.Join(got, ",") != strings.Join(tc.want, ",") {
					t.Errorf("order = %v, want %v", got, tc.want)
				}
				return
			}
			if !sameSet(got, tc.want) {
				t.Errorf("matched %v, want %v", got, tc.want)
			}
		})
	}
}

// TestProductFilterByIDsServesTheCart, which stores product ids rather than
// slugs. A UUID[] parameter against a uuid column is the shape that would
// break first if pgx could not encode the slice.
func TestProductFilterByIDsServesTheCart(t *testing.T) {
	env := testsupport.NewEnv(t)
	a := env.SeedProduct(t, testsupport.ProductSpec{Slug: "cart-a", PricePaise: 10000})
	b := env.SeedProduct(t, testsupport.ProductSpec{Slug: "cart-b", PricePaise: 20000})
	env.SeedProduct(t, testsupport.ProductSpec{Slug: "cart-c", PricePaise: 30000})

	res := env.Do(t, testsupport.Request{
		Method: http.MethodGet,
		Path:   "/api/v1/products?ids=" + a.ID + "&ids=" + b.ID,
	})
	res.ExpectStatus(t, http.StatusOK)

	var products []publicProduct
	res.DecodeData(t, &products)
	got := make([]string, len(products))
	for i, p := range products {
		got[i] = p.Slug
	}
	if !sameSet(got, []string{"cart-a", "cart-b"}) {
		t.Errorf("matched %v, want cart-a and cart-b", got)
	}

	// A malformed id must be a field error, not a 500. products.id is a uuid
	// and Postgres refuses a malformed bind parameter outright rather than
	// matching no rows, so this used to take the whole shop page down when a
	// visitor's cart held a stale entry.
	for _, bad := range []string{"not-a-uuid", "", "0", a.ID + "x"} {
		res := env.Do(t, testsupport.Request{
			Method: http.MethodGet, Path: "/api/v1/products?ids=" + bad})
		res.ExpectStatus(t, http.StatusUnprocessableEntity)
		res.ExpectCode(t, "VALIDATION_FAILED")
		if res.Error.Fields["ids"] == "" {
			t.Errorf("ids=%q: no ids field error: %s", bad, res.Raw)
		}
	}

	// A good id mixed with a bad one is still refused: a query that cannot
	// run must not half-run.
	mixed := env.Do(t, testsupport.Request{
		Method: http.MethodGet, Path: "/api/v1/products?ids=" + a.ID + "&ids=nonsense"})
	mixed.ExpectStatus(t, http.StatusUnprocessableEntity)
}

// TestProductListRejectsBadQueries: an unknown sort is a 422 rather than a
// silent default, so a broken caller is visible instead of quietly getting
// the wrong order.
func TestProductListRejectsBadQueries(t *testing.T) {
	env := testsupport.NewEnv(t)
	seedCatalogue(t, env)

	cases := []struct {
		query string
		field string
	}{
		{"?sort=cheapest", "sort"},
		{"?material=ABS", "material"},
		{"?limit=49", "limit"},
		{"?limit=-1", "limit"},
		{"?minPaise=-1", "minPaise"},
		{"?minPaise=50000&maxPaise=1000", "maxPaise"},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			res := env.Do(t, testsupport.Request{
				Method: http.MethodGet, Path: "/api/v1/products" + tc.query})
			res.ExpectStatus(t, http.StatusUnprocessableEntity)
			res.ExpectCode(t, "VALIDATION_FAILED")
			if res.Error.Fields[tc.field] == "" {
				t.Errorf("no %s field error: %s", tc.field, res.Raw)
			}
		})
	}

	// A non-numeric limit is a 422 too, and not a crash in strconv.
	res := env.Do(t, testsupport.Request{
		Method: http.MethodGet, Path: "/api/v1/products?limit=lots"})
	res.ExpectStatus(t, http.StatusUnprocessableEntity)

	// limit=0 is NOT an error: zero is the service's "no limit supplied"
	// value, so it silently becomes the default page size while limit=-1 is
	// refused. Pinned here because it is inconsistent rather than wrong, and
	// a later tightening should be a deliberate change with this test
	// updated alongside it.
	zero := env.Do(t, testsupport.Request{
		Method: http.MethodGet, Path: "/api/v1/products?limit=0"})
	zero.ExpectStatus(t, http.StatusOK)
	var meta pageMeta
	if err := json.Unmarshal(zero.Meta, &meta); err != nil {
		t.Fatalf("decode meta: %v", err)
	}
	if meta.Limit != 12 {
		t.Errorf("limit=0 gave a page size of %d, want the default 12", meta.Limit)
	}
}

// TestProductListPaginationMeta checks the page arithmetic the frontend
// renders as "page 2 of 3".
func TestProductListPaginationMeta(t *testing.T) {
	env := testsupport.NewEnv(t)
	for i := 0; i < 5; i++ {
		env.SeedProduct(t, testsupport.ProductSpec{
			Slug: "page-item-" + itoa(i), PricePaise: 10000 + i})
	}

	cases := []struct {
		query     string
		wantRows  int
		wantPage  int
		wantPages int
	}{
		{"?limit=2", 2, 1, 3},
		{"?limit=2&page=2", 2, 2, 3},
		{"?limit=2&page=3", 1, 3, 3},
		{"?limit=2&page=4", 0, 4, 3},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			res := env.Do(t, testsupport.Request{
				Method: http.MethodGet, Path: "/api/v1/products" + tc.query})
			res.ExpectStatus(t, http.StatusOK)

			var products []publicProduct
			res.DecodeData(t, &products)
			if len(products) != tc.wantRows {
				t.Errorf("rows = %d, want %d", len(products), tc.wantRows)
			}
			var meta pageMeta
			if err := json.Unmarshal(res.Meta, &meta); err != nil {
				t.Fatalf("decode meta: %v", err)
			}
			if meta.Total != 5 || meta.Page != tc.wantPage || meta.TotalPages != tc.wantPages {
				t.Errorf("meta = %+v, want total 5, page %d, totalPages %d",
					meta, tc.wantPage, tc.wantPages)
			}
		})
	}
}

// TestProductDetailCarriesChildrenAndRelated: the detail page needs variants,
// media and a handful of siblings, and none of it may come from an N+1.
func TestProductDetailCarriesChildrenAndRelated(t *testing.T) {
	env := testsupport.NewEnv(t)
	seedCatalogue(t, env)

	res := env.Do(t, testsupport.Request{
		Method: http.MethodGet, Path: "/api/v1/products/pen-cup"})
	res.ExpectStatus(t, http.StatusOK)

	var body struct {
		Product publicProduct   `json:"product"`
		Related []publicProduct `json:"related"`
	}
	res.DecodeData(t, &body)

	if body.Product.Slug != "pen-cup" {
		t.Fatalf("slug = %q, want pen-cup", body.Product.Slug)
	}
	if body.Product.CategorySlug == nil || *body.Product.CategorySlug != "desk" {
		t.Errorf("categorySlug = %v, want desk", body.Product.CategorySlug)
	}
	// NUMERIC(3,2) has to survive the round trip as 0.24 and not 0 or 24.
	if body.Product.LayerHeightMm != 0.24 {
		t.Errorf("layerHeightMm = %v, want 0.24", body.Product.LayerHeightMm)
	}
	if len(body.Product.Variants) != 2 {
		t.Errorf("variants = %d, want 2", len(body.Product.Variants))
	}
	// Media is an empty array rather than null, because the card renders a
	// placeholder slot rather than crashing on a nil.
	if body.Product.Media == nil {
		t.Error("media is null, want an empty array")
	}

	// Related is other active products in the same category, never itself.
	if len(body.Related) != 1 || body.Related[0].Slug != "cable-clip" {
		t.Errorf("related = %v, want only cable-clip", slugsOf(body.Related))
	}
}

// TestProductDetailOfNothing is a 404 with the storefront's sentence.
func TestProductDetailOfNothing(t *testing.T) {
	env := testsupport.NewEnv(t)
	res := env.Do(t, testsupport.Request{
		Method: http.MethodGet, Path: "/api/v1/products/no-such-thing"})
	res.ExpectStatus(t, http.StatusNotFound)
	res.ExpectCode(t, "NOT_FOUND")
}

// TestHealthReportsTheDatabase: the platform's liveness probe has to actually
// touch Postgres, or a dead database reads as a healthy service.
func TestHealthReportsTheDatabase(t *testing.T) {
	env := testsupport.NewEnv(t)
	res := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/health"})
	res.ExpectStatus(t, http.StatusOK)
	if !containsAll(string(res.Raw), `"db":"ok"`) {
		t.Errorf("health body = %s, want db ok", res.Raw)
	}
}

func sameSet(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]int{}
	for _, g := range got {
		seen[g]++
	}
	for _, w := range want {
		seen[w]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

func slugsOf(products []publicProduct) []string {
	out := make([]string, len(products))
	for i, p := range products {
		out[i] = p.Slug
	}
	return out
}
