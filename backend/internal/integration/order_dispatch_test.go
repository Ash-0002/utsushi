package integration

import (
	"context"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// TestOrderRejectsTooManyLinesAndQuantities keeps a cart of absurd size out of
// the database, where it would be a slow transaction rather than a refusal.
func TestOrderRejectsTooManyLinesAndQuantities(t *testing.T) {
	// Each case gets its own env. POST /orders allows five calls per ten
	// minutes per IP and the limiter lives as long as the engine, so a table
	// of refusals sharing one engine would start answering 429 part way
	// through and the test would be asserting on the rate limiter.
	t.Run("an empty cart", func(t *testing.T) {
		env := testsupport.NewEnv(t)
		res := env.Do(t, testsupport.Request{
			Method: http.MethodPost, Path: "/api/v1/orders",
			Body: testsupport.CheckoutBody(),
		})
		res.ExpectStatus(t, http.StatusUnprocessableEntity)
		if res.Error.Fields["items"] == "" {
			t.Errorf("no items field error: %s", res.Raw)
		}
		if n := env.CountRows(t, "orders", ""); n != 0 {
			t.Errorf("orders = %d, want 0", n)
		}
	})

	t.Run("twenty one lines", func(t *testing.T) {
		env := testsupport.NewEnv(t)
		product := env.SeedProduct(t, testsupport.ProductSpec{
			Slug: "limits-item", PricePaise: 10000,
		})
		lines := make([]map[string]any, 0, 21)
		for i := 0; i < 21; i++ {
			lines = append(lines, testsupport.Line(product.ID, product.Variants["Bone"], 1))
		}
		res := env.Do(t, testsupport.Request{
			Method: http.MethodPost, Path: "/api/v1/orders",
			Body: testsupport.CheckoutBody(lines...),
		})
		res.ExpectStatus(t, http.StatusUnprocessableEntity)
		if res.Error.Fields["items"] == "" {
			t.Errorf("no items field error: %s", res.Raw)
		}
		if n := env.CountRows(t, "orders", ""); n != 0 {
			t.Errorf("orders = %d, want 0", n)
		}
	})

	for _, qty := range []int{0, -1, 51} {
		t.Run("quantity "+itoa(qty), func(t *testing.T) {
			env := testsupport.NewEnv(t)
			product := env.SeedProduct(t, testsupport.ProductSpec{
				Slug: "limits-item", PricePaise: 10000,
			})
			res := env.Do(t, testsupport.Request{
				Method: http.MethodPost, Path: "/api/v1/orders",
				Body: testsupport.CheckoutBody(
					testsupport.Line(product.ID, product.Variants["Bone"], qty)),
			})
			res.ExpectStatus(t, http.StatusUnprocessableEntity)
			if res.Error.Fields["items.0.quantity"] == "" {
				t.Errorf("no quantity field error: %s", res.Raw)
			}
			if n := env.CountRows(t, "orders", ""); n != 0 {
				t.Errorf("orders = %d, want 0", n)
			}
		})
	}
}

// TestOrderValidatesCustomerFields covers the pincode and phone CHECK
// constraints, which must never be the thing that answers the buyer.
func TestOrderValidatesCustomerFields(t *testing.T) {
	cases := []struct {
		name  string
		field string
		value any
		key   string
	}{
		// orders_pincode_check: six digits and not starting with zero.
		{"a pincode starting with zero", "pincode", "012345", "pincode"},
		{"a five digit pincode", "pincode", "20130", "pincode"},
		{"a pincode with letters", "pincode", "20130A", "pincode"},
		// orders_phone_check: ten to fifteen digits once normalised.
		{"a short phone", "phone", "98765", "phone"},
		{"a phone with letters", "phone", "nine-eight", "phone"},
		{"an empty name", "name", "", "name"},
		{"a one character name", "name", "A", "name"},
		{"a short address", "addressLine1", "12", "addressLine1"},
		{"an email with no at sign", "email", "buyer.example.com", "email"},
	}

	// One env per case, for the rate-limit reason explained above.
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := testsupport.NewEnv(t)
			product := env.SeedProduct(t, testsupport.ProductSpec{
				Slug: "customer-fields", PricePaise: 10000,
			})
			body := testsupport.CheckoutBody(
				testsupport.Line(product.ID, product.Variants["Bone"], 1))
			customer := body["customer"].(map[string]any)
			customer[tc.field] = tc.value

			res := env.Do(t, testsupport.Request{
				Method: http.MethodPost, Path: "/api/v1/orders", Body: body})
			res.ExpectStatus(t, http.StatusUnprocessableEntity)
			res.ExpectCode(t, "VALIDATION_FAILED")
			if res.Error.Fields[tc.key] == "" {
				t.Errorf("no %s field error: %s", tc.key, res.Raw)
			}
			if n := env.CountRows(t, "orders", ""); n != 0 {
				t.Errorf("orders = %d, want 0", n)
			}
		})
	}
}

// TestDispatchByIsCountedFromTheShopsCalendarDay pins a real off-by-one this
// suite found and that is now fixed.
//
// dispatch_by is a DATE, and order_service used to compute it from
// time.Now() in whatever zone the process ran in. Hosted in UTC that was
// wrong for five and a half hours of every day: between 00:00 and 05:30 IST
// it is still yesterday in UTC, so every order placed overnight promised
// dispatch a day earlier than the shop intended.
//
// Observed before the fix, on a scratch database at 19:17 UTC (00:47 IST):
//
//	dispatch_by stored = 2026-12-15
//	today in UTC   + 4 = 2026-12-15
//	today in Noida + 4 = 2026-12-16
//
// The service now counts from Asia/Kolkata, matching dashboard_repo.go,
// which already treats that zone as the shop's wall clock. This assertion is
// no longer the time bomb it would have been against the old code: both
// sides are IST, so it holds at every hour rather than failing only between
// 18:30 and 24:00 UTC.
//
// It does assume the zone database is present. If tzdata is missing from a
// deployment image the service falls back to the server clock on purpose --
// taking the order matters more than the date -- and this test is how you
// find out that happened.
func TestDispatchByIsCountedFromTheShopsCalendarDay(t *testing.T) {
	env := testsupport.NewEnv(t)
	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "dispatch-zone", PricePaise: 10000, LeadTimeDays: 4,
	})

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/orders",
		Body: testsupport.CheckoutBody(
			testsupport.Line(product.ID, product.Variants["Bone"], 1)),
	})
	res.ExpectStatus(t, http.StatusCreated)
	var got createdOrder
	res.DecodeData(t, &got)

	var stored, wantIST string
	err := env.DB.Pool.QueryRow(context.Background(), `
		SELECT dispatch_by::TEXT,
		       ((timezone('Asia/Kolkata', now())::date) + 4)::TEXT
		  FROM orders WHERE order_number = $1`, got.OrderNumber).Scan(&stored, &wantIST)
	if err != nil {
		t.Fatalf("read dispatch_by: %v", err)
	}
	if stored != wantIST {
		t.Errorf("dispatch_by = %s, want %s (today in Noida plus the 4 day lead time)",
			stored, wantIST)
	}
}
