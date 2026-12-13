// Package integration drives the real router over a real PostgreSQL database.
//
// These tests exist because every query in this backend was written against a
// mental model of Postgres rather than against Postgres. They assert on stored
// rows, not only on response bodies: a handler that renders the right number
// while storing the wrong one is the failure mode worth catching.
package integration

import (
	"context"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// createdOrder is the POST /orders response body.
type createdOrder struct {
	OrderNumber   string `json:"orderNumber"`
	SubtotalPaise int    `json:"subtotalPaise"`
	ShippingPaise int    `json:"shippingPaise"`
	TotalPaise    int    `json:"totalPaise"`
	Status        string `json:"status"`
	PaymentStatus string `json:"paymentStatus"`
	WhatsAppURL   string `json:"whatsappUrl"`
	UPIURI        string `json:"upiUri"`
	Items         []struct {
		UnitPricePaise int `json:"unitPricePaise"`
		Quantity       int `json:"quantity"`
		LineTotalPaise int `json:"lineTotalPaise"`
	} `json:"items"`
}

// TestOrderMoneyIsExactIntegerPaise prices orders through the whole stack and
// asserts on the integers Postgres actually stored.
//
// Every expected value below is worked out by hand in paise. If any of them
// ever has to be written as a float, something in the pricing path has gone
// wrong by definition.
func TestOrderMoneyIsExactIntegerPaise(t *testing.T) {
	cases := []struct {
		name string
		// flat shipping and free-shipping threshold for this case
		flatShipping  int
		freeOver      int
		priceA        int
		deltaSlate    int
		quantityA     int
		useSlate      bool
		wantSubtotal  int
		wantShipping  int
		wantTotal     int
		wantUnitPrice int
	}{
		{
			name: "one item below the free shipping bar",
			// 49900 paise = Rs 499.00, flat shipping 6000 = Rs 60.00
			flatShipping: 6000, freeOver: 150000,
			priceA: 49900, quantityA: 1,
			wantSubtotal: 49900, wantShipping: 6000, wantTotal: 55900,
			wantUnitPrice: 49900,
		},
		{
			name:         "three of the same item, still below the bar",
			flatShipping: 6000, freeOver: 150000,
			priceA: 49900, quantityA: 3,
			wantSubtotal: 149700, wantShipping: 6000, wantTotal: 155700,
			wantUnitPrice: 49900,
		},
		{
			name: "subtotal exactly on the bar ships free",
			// The comparison is >=, so landing exactly on the threshold must
			// be free. An off-by-one here charges Rs 60 to the one customer
			// who hit the number precisely.
			flatShipping: 6000, freeOver: 100000,
			priceA: 50000, quantityA: 2,
			wantSubtotal: 100000, wantShipping: 0, wantTotal: 100000,
			wantUnitPrice: 50000,
		},
		{
			name:         "one paise under the bar still pays shipping",
			flatShipping: 6000, freeOver: 100000,
			priceA: 99999, quantityA: 1,
			wantSubtotal: 99999, wantShipping: 6000, wantTotal: 105999,
			wantUnitPrice: 99999,
		},
		{
			name:         "variant price delta is added to the unit price",
			flatShipping: 6000, freeOver: 150000,
			priceA: 49900, deltaSlate: 2500, quantityA: 2, useSlate: true,
			wantSubtotal: 104800, wantShipping: 6000, wantTotal: 110800,
			wantUnitPrice: 52400,
		},
		{
			name: "a zero threshold never gives free shipping",
			// freeOver == 0 is the "no free shipping" switch, not "everything
			// is free", which is what a bare >= comparison would have given.
			flatShipping: 6000, freeOver: 0,
			priceA: 500000, quantityA: 1,
			wantSubtotal: 500000, wantShipping: 6000, wantTotal: 506000,
			wantUnitPrice: 500000,
		},
		{
			name:         "a free product is an order of zero rupees plus shipping",
			flatShipping: 6000, freeOver: 150000,
			priceA: 0, quantityA: 1,
			wantSubtotal: 0, wantShipping: 6000, wantTotal: 6000,
			wantUnitPrice: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := testsupport.NewEnv(t)
			env.SetSettings(t, map[string]string{
				"flat_shipping_paise":           itoa(tc.flatShipping),
				"free_shipping_threshold_paise": itoa(tc.freeOver),
				"accepting_orders":              "true",
			})

			product := env.SeedProduct(t, testsupport.ProductSpec{
				Slug: "money-item", PricePaise: tc.priceA,
				Variants: []testsupport.VariantSpec{
					{ColourName: "Bone", IsAvailable: true},
					{ColourName: "Slate", PriceDeltaPaise: tc.deltaSlate, IsAvailable: true},
				},
			})

			colour := "Bone"
			if tc.useSlate {
				colour = "Slate"
			}

			res := env.Do(t, testsupport.Request{
				Method: http.MethodPost,
				Path:   "/api/v1/orders",
				Body: testsupport.CheckoutBody(
					testsupport.Line(product.ID, product.Variants[colour], tc.quantityA)),
			})
			res.ExpectStatus(t, http.StatusCreated)

			var got createdOrder
			res.DecodeData(t, &got)

			if got.SubtotalPaise != tc.wantSubtotal ||
				got.ShippingPaise != tc.wantShipping ||
				got.TotalPaise != tc.wantTotal {
				t.Errorf("response money = (subtotal %d, shipping %d, total %d), want (%d, %d, %d)",
					got.SubtotalPaise, got.ShippingPaise, got.TotalPaise,
					tc.wantSubtotal, tc.wantShipping, tc.wantTotal)
			}

			// The response is not the system of record. Read the row.
			stored := env.OrderByNumber(t, got.OrderNumber)
			if stored.SubtotalPaise != tc.wantSubtotal {
				t.Errorf("stored subtotal_paise = %d, want %d", stored.SubtotalPaise, tc.wantSubtotal)
			}
			if stored.ShippingPaise != tc.wantShipping {
				t.Errorf("stored shipping_paise = %d, want %d", stored.ShippingPaise, tc.wantShipping)
			}
			if stored.TotalPaise != tc.wantTotal {
				t.Errorf("stored total_paise = %d, want %d", stored.TotalPaise, tc.wantTotal)
			}
			// orders_total_check promises this in SQL. Assert it in Go too,
			// so a future migration that drops the constraint is caught here
			// rather than in a customer's invoice.
			if stored.TotalPaise != stored.SubtotalPaise+stored.ShippingPaise {
				t.Errorf("total_paise %d != subtotal_paise %d + shipping_paise %d",
					stored.TotalPaise, stored.SubtotalPaise, stored.ShippingPaise)
			}

			if len(got.Items) != 1 {
				t.Fatalf("items = %d, want 1", len(got.Items))
			}
			if got.Items[0].UnitPricePaise != tc.wantUnitPrice {
				t.Errorf("unit price = %d, want %d", got.Items[0].UnitPricePaise, tc.wantUnitPrice)
			}
			if got.Items[0].LineTotalPaise != tc.wantUnitPrice*tc.quantityA {
				t.Errorf("line total = %d, want %d",
					got.Items[0].LineTotalPaise, tc.wantUnitPrice*tc.quantityA)
			}

			// order_items_line_check in migration 0004 says the same thing;
			// this reads the row to prove the constraint was satisfied by the
			// values written rather than by a rounded version of them.
			var unit, qty, line int
			err := env.DB.Pool.QueryRow(context.Background(), `
				SELECT unit_price_paise, quantity, line_total_paise
				  FROM order_items WHERE order_id = $1`, stored.ID).Scan(&unit, &qty, &line)
			if err != nil {
				t.Fatalf("read order item: %v", err)
			}
			if line != unit*qty {
				t.Errorf("stored line_total_paise %d != unit %d * qty %d", line, unit, qty)
			}
		})
	}
}

// TestTotalCheckConstraintIsReal proves the CHECK exists and bites, rather
// than trusting that the migration text was applied.
//
// This is the one place the suite writes an inconsistent order on purpose:
// if the constraint were ever dropped, every other money test would still
// pass and only this one would notice.
func TestTotalCheckConstraintIsReal(t *testing.T) {
	env := testsupport.NewEnv(t)

	_, err := env.DB.Pool.Exec(context.Background(), `
		INSERT INTO orders
		    (customer_name, phone, address_line1, city, state, pincode,
		     subtotal_paise, shipping_paise, total_paise)
		VALUES ('Mismatch','9876543210','1 Test Road','Noida','UP','201301',
		        10000, 6000, 15000)`)
	if err == nil {
		t.Fatal("inserting total_paise != subtotal + shipping succeeded; " +
			"orders_total_check is not enforcing anything")
	}
	if !containsAll(err.Error(), "orders_total_check") {
		t.Errorf("rejected for the wrong reason: %v", err)
	}
}

// TestClientCannotInfluencePrice is the security assertion of this file.
//
// The checkout body carries product ids and quantities and nothing else. A
// client that sends prices anyway must be ignored: the stored amount comes
// from the products table. The bogus values below are deliberately absurd and
// deliberately include the field names a naive implementation would bind.
func TestClientCannotInfluencePrice(t *testing.T) {
	env := testsupport.NewEnv(t)
	env.SetSettings(t, map[string]string{
		"flat_shipping_paise":           "6000",
		"free_shipping_threshold_paise": "150000",
	})

	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "honest-price", PricePaise: 49900,
		Variants: []testsupport.VariantSpec{
			{ColourName: "Bone", IsAvailable: true},
		},
	})

	// Hand-written JSON: the point is to send keys the Go request struct does
	// not declare, which a map built from that struct could not express.
	body := `{
	  "customer": {
	    "name": "Price Liar",
	    "phone": "9876543210",
	    "addressLine1": "12 Test Street",
	    "city": "Noida",
	    "state": "Uttar Pradesh",
	    "pincode": "201301"
	  },
	  "items": [{
	    "productId": "` + product.ID + `",
	    "variantId": "` + product.Variants["Bone"] + `",
	    "quantity": 1,
	    "unitPricePaise": 1,
	    "pricePaise": 1,
	    "price": 0.01,
	    "lineTotalPaise": 1
	  }],
	  "subtotalPaise": 1,
	  "shippingPaise": 0,
	  "totalPaise": 1,
	  "status": "delivered",
	  "paymentStatus": "paid",
	  "channel": "web"
	}`

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/orders",
		Body:   body,
	})
	res.ExpectStatus(t, http.StatusCreated)

	var got createdOrder
	res.DecodeData(t, &got)

	stored := env.OrderByNumber(t, got.OrderNumber)
	if stored.SubtotalPaise != 49900 || stored.ShippingPaise != 6000 || stored.TotalPaise != 55900 {
		t.Errorf("client-supplied prices leaked into the order: stored (%d, %d, %d), want (49900, 6000, 55900)",
			stored.SubtotalPaise, stored.ShippingPaise, stored.TotalPaise)
	}
	// The client also tried to award itself a paid, delivered order.
	if stored.Status != "received" {
		t.Errorf("stored status = %q, want %q: the client set its own status", stored.Status, "received")
	}
	if stored.PaymentStatus != "pending" {
		t.Errorf("stored payment_status = %q, want %q: the client marked itself paid",
			stored.PaymentStatus, "pending")
	}

	var unit, line int
	if err := env.DB.Pool.QueryRow(context.Background(), `
		SELECT unit_price_paise, line_total_paise
		  FROM order_items WHERE order_id = $1`, stored.ID).Scan(&unit, &line); err != nil {
		t.Fatalf("read order item: %v", err)
	}
	if unit != 49900 || line != 49900 {
		t.Errorf("stored item money = (unit %d, line %d), want (49900, 49900)", unit, line)
	}
}

// TestOrderRejectsUnavailableVariant closes the other half of the pricing
// path: a colour the owner has switched off cannot be bought at any price.
func TestOrderRejectsUnavailableVariant(t *testing.T) {
	env := testsupport.NewEnv(t)
	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "out-of-filament", PricePaise: 49900,
		Variants: []testsupport.VariantSpec{
			{ColourName: "Slate", IsAvailable: false},
		},
	})

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/orders",
		Body: testsupport.CheckoutBody(
			testsupport.Line(product.ID, product.Variants["Slate"], 1)),
	})
	res.ExpectStatus(t, http.StatusUnprocessableEntity)
	res.ExpectCode(t, "VALIDATION_FAILED")

	if n := env.CountRows(t, "orders", ""); n != 0 {
		t.Errorf("orders = %d, want 0: a rejected checkout wrote a row", n)
	}
}

// TestOrderRefusedWhileShopPaused proves the accepting_orders setting is read
// from the database on every checkout, not cached at boot.
func TestOrderRefusedWhileShopPaused(t *testing.T) {
	env := testsupport.NewEnv(t)
	env.SetSettings(t, map[string]string{"accepting_orders": "false"})

	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "paused-shop", PricePaise: 10000,
	})

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/orders",
		Body: testsupport.CheckoutBody(
			testsupport.Line(product.ID, product.Variants["Bone"], 1)),
	})
	res.ExpectStatus(t, http.StatusConflict)
	res.ExpectCode(t, "ORDERS_CLOSED")

	if n := env.CountRows(t, "orders", ""); n != 0 {
		t.Errorf("orders = %d, want 0", n)
	}
}
