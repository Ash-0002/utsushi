package integration

import (
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// TestCheckoutRejectsAMalformedProductID is a regression test for a real bug
// this suite found.
//
// The service looks products up with `products.id = ANY($1)` against a uuid
// column. Postgres refuses a malformed uuid bind parameter outright rather
// than matching no rows, so before the fix a cart holding a stale or garbled
// id took the whole checkout down with a 500 — on the one request in the
// application a customer cannot shrug off. It must be a field error.
func TestCheckoutRejectsAMalformedProductID(t *testing.T) {
	env := testsupport.NewEnv(t)
	good := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "malformed-id-guard", PricePaise: 10000,
	})

	cases := []struct {
		name  string
		lines []map[string]any
		field string
	}{
		{
			name:  "a product id that is not a uuid",
			lines: []map[string]any{testsupport.Line("not-a-uuid", good.Variants["Bone"], 1)},
			field: "items.0.productId",
		},
		{
			name:  "a product id that is nearly a uuid",
			lines: []map[string]any{testsupport.Line(good.ID+"x", good.Variants["Bone"], 1)},
			field: "items.0.productId",
		},
		{
			name: "one good line and one malformed one",
			lines: []map[string]any{
				testsupport.Line(good.ID, good.Variants["Bone"], 1),
				testsupport.Line("garbage", good.Variants["Bone"], 1),
			},
			field: "items.1.productId",
		},
		{
			name:  "an empty product id",
			lines: []map[string]any{testsupport.Line("", good.Variants["Bone"], 1)},
			field: "items.0.productId",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := env.Do(t, testsupport.Request{
				Method: http.MethodPost,
				Path:   "/api/v1/orders",
				Body:   testsupport.CheckoutBody(tc.lines...),
			})
			res.ExpectStatus(t, http.StatusUnprocessableEntity)
			res.ExpectCode(t, "VALIDATION_FAILED")
			if res.Error.Fields[tc.field] == "" {
				t.Errorf("no %s field error: %s", tc.field, res.Raw)
			}
		})
	}

	if n := env.CountRows(t, "orders", ""); n != 0 {
		t.Errorf("orders = %d, want 0", n)
	}
}

// TestCheckoutRejectsAnUnknownButWellFormedProductID is the neighbouring
// case: a real uuid that is simply not in the catalogue. This one always
// reached the database happily and must still be a field error rather than an
// order for nothing.
func TestCheckoutRejectsAnUnknownButWellFormedProductID(t *testing.T) {
	env := testsupport.NewEnv(t)
	good := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "unknown-id-guard", PricePaise: 10000,
	})

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/orders",
		Body: testsupport.CheckoutBody(testsupport.Line(
			"11111111-1111-1111-1111-111111111111", good.Variants["Bone"], 1)),
	})
	res.ExpectStatus(t, http.StatusUnprocessableEntity)
	if res.Error.Fields["items.0.productId"] == "" {
		t.Errorf("no productId field error: %s", res.Raw)
	}

	// A draft product is not buyable either, however well formed its id.
	draft := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "draft-guard", PricePaise: 10000, Status: "draft",
	})
	draftRes := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/orders",
		Body:   testsupport.CheckoutBody(testsupport.Line(draft.ID, draft.Variants["Bone"], 1)),
	})
	draftRes.ExpectStatus(t, http.StatusUnprocessableEntity)

	if n := env.CountRows(t, "orders", ""); n != 0 {
		t.Errorf("orders = %d, want 0", n)
	}
}
