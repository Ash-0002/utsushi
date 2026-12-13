package integration

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// TestMultiLineOrderSumsEveryLine is the money test with more than one
// product in the cart, which is the case where a subtotal built by assignment
// rather than addition would still pass every single-line test.
func TestMultiLineOrderSumsEveryLine(t *testing.T) {
	env := testsupport.NewEnv(t)
	env.SetSettings(t, map[string]string{
		"flat_shipping_paise":           "6000",
		"free_shipping_threshold_paise": "150000",
	})

	cup := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "multi-cup", PricePaise: 49900,
		Variants: []testsupport.VariantSpec{
			{ColourName: "Bone", IsAvailable: true},
			{ColourName: "Slate", PriceDeltaPaise: 2500, IsAvailable: true},
		},
	})
	clip := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "multi-clip", PricePaise: 19900,
		Variants: []testsupport.VariantSpec{
			{ColourName: "Black", IsAvailable: true},
		},
	})

	// 1 x 49900 + 2 x 52400 + 3 x 19900 = 49900 + 104800 + 59700 = 214400
	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/orders",
		Body: testsupport.CheckoutBody(
			testsupport.Line(cup.ID, cup.Variants["Bone"], 1),
			testsupport.Line(cup.ID, cup.Variants["Slate"], 2),
			testsupport.Line(clip.ID, clip.Variants["Black"], 3)),
	})
	res.ExpectStatus(t, http.StatusCreated)

	var got createdOrder
	res.DecodeData(t, &got)

	const wantSubtotal = 214400
	// Past the 150000 free-shipping bar, so shipping is nothing.
	if got.SubtotalPaise != wantSubtotal || got.ShippingPaise != 0 || got.TotalPaise != wantSubtotal {
		t.Errorf("money = (%d, %d, %d), want (%d, 0, %d)",
			got.SubtotalPaise, got.ShippingPaise, got.TotalPaise, wantSubtotal, wantSubtotal)
	}

	stored := env.OrderByNumber(t, got.OrderNumber)
	if stored.SubtotalPaise != wantSubtotal || stored.TotalPaise != wantSubtotal {
		t.Errorf("stored money = (%d, %d, %d), want (%d, 0, %d)",
			stored.SubtotalPaise, stored.ShippingPaise, stored.TotalPaise,
			wantSubtotal, wantSubtotal)
	}

	// Three lines, and the line totals must add to the subtotal exactly.
	var lines, sum int
	err := env.DB.Pool.QueryRow(context.Background(), `
		SELECT count(*), COALESCE(sum(line_total_paise), 0)
		  FROM order_items WHERE order_id = $1`, stored.ID).Scan(&lines, &sum)
	if err != nil {
		t.Fatalf("read items: %v", err)
	}
	if lines != 3 {
		t.Errorf("order_items = %d, want 3", lines)
	}
	if sum != wantSubtotal {
		t.Errorf("line totals sum to %d, want the subtotal %d", sum, wantSubtotal)
	}

	// The two lines of the same product carry different unit prices because
	// one is a variant with a delta. A snapshot that collapsed them would
	// invoice the customer for the cheaper colour.
	var units []int
	rows, err := env.DB.Pool.Query(context.Background(), `
		SELECT unit_price_paise FROM order_items
		 WHERE order_id = $1 AND product_id = $2 ORDER BY unit_price_paise`,
		stored.ID, cup.ID)
	if err != nil {
		t.Fatalf("read unit prices: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var u int
		if err := rows.Scan(&u); err != nil {
			t.Fatalf("scan unit price: %v", err)
		}
		units = append(units, u)
	}
	if len(units) != 2 || units[0] != 49900 || units[1] != 52400 {
		t.Errorf("unit prices for the cup = %v, want [49900 52400]", units)
	}
}

// TestOrderNumberFormat pins the human-readable number the customer quotes
// over WhatsApp. It comes from a sequence and a lpad in SQL, so the width is
// a property of the database and not of Go.
func TestOrderNumberFormat(t *testing.T) {
	env := testsupport.NewEnv(t)
	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "numbered", PricePaise: 10000,
	})

	for i, want := range []string{"UTS-00001", "UTS-00002"} {
		res := env.Do(t, testsupport.Request{
			Method: http.MethodPost,
			Path:   "/api/v1/orders",
			Body: testsupport.CheckoutBody(
				testsupport.Line(product.ID, product.Variants["Bone"], 1)),
		})
		res.ExpectStatus(t, http.StatusCreated)
		var got createdOrder
		res.DecodeData(t, &got)
		if got.OrderNumber != want {
			t.Errorf("order %d number = %q, want %q", i+1, got.OrderNumber, want)
		}
	}
}

// TestUPILinkCarriesRupeesNotPaise is the unit trap named in payment_link.go,
// proved end to end against a stored total.
//
// Every amount in this codebase is paise and the UPI `am` parameter is RUPEES
// with two decimals. 55900 paise must appear as am=559.00. Getting it wrong
// asks the customer for a hundred times the price and the UPI app shows it
// without complaint.
func TestUPILinkCarriesRupeesNotPaise(t *testing.T) {
	env := testsupport.NewEnv(t)
	env.SetSettings(t, map[string]string{
		"flat_shipping_paise":           "6000",
		"free_shipping_threshold_paise": "150000",
		"upi_vpa":                       "utsushi@okhdfcbank",
		"upi_payee_name":                "Utsushi 3D",
	})

	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "upi-item", PricePaise: 49900,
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

	stored := env.OrderByNumber(t, got.OrderNumber)
	if stored.TotalPaise != 55900 {
		t.Fatalf("stored total = %d, want 55900", stored.TotalPaise)
	}

	if got.UPIURI == "" {
		t.Fatal("upiUri is empty although a VPA is configured")
	}
	parsed, err := url.Parse(got.UPIURI)
	if err != nil {
		t.Fatalf("upiUri is not a URL: %v (%q)", err, got.UPIURI)
	}
	if parsed.Scheme != "upi" {
		t.Errorf("upiUri scheme = %q, want upi", parsed.Scheme)
	}
	q := parsed.Query()
	if q.Get("am") != "559.00" {
		t.Errorf("am = %q, want %q: the deep link is not in rupees", q.Get("am"), "559.00")
	}
	if q.Get("pa") != "utsushi@okhdfcbank" {
		t.Errorf("pa = %q, want the configured VPA", q.Get("pa"))
	}
	if q.Get("cu") != "INR" {
		t.Errorf("cu = %q, want INR", q.Get("cu"))
	}
	if q.Get("tn") != stored.OrderNumber || q.Get("tr") != stored.OrderNumber {
		t.Errorf("tn/tr = %q/%q, want the order number %q",
			q.Get("tn"), q.Get("tr"), stored.OrderNumber)
	}
	// A "+" in the payee name is rendered literally by some UPI apps, so a
	// space must be %20.
	if strings.Contains(got.UPIURI, "Utsushi+3D") {
		t.Errorf("the payee name uses + for a space: %q", got.UPIURI)
	}
	if !strings.Contains(got.UPIURI, "Utsushi%203D") {
		t.Errorf("the payee name is not %%20-escaped: %q", got.UPIURI)
	}
}

// TestNoVPAYieldsNoUPILink: the settings rows are seeded empty on purpose, so
// the checkout screen degrades to showing the order number rather than
// opening a broken deep link.
func TestNoVPAYieldsNoUPILink(t *testing.T) {
	env := testsupport.NewEnv(t)
	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "no-vpa", PricePaise: 10000,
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
	if got.UPIURI != "" {
		t.Errorf("upiUri = %q with no VPA configured, want empty", got.UPIURI)
	}
}

// TestWhatsAppLinkIsBuiltFromTheStoredOrder, including the shop number from
// the settings table taking precedence over the environment fallback.
func TestWhatsAppLinkIsBuiltFromTheStoredOrder(t *testing.T) {
	env := testsupport.NewEnv(t)
	env.SetSettings(t, map[string]string{
		"whatsapp_number":               "9123456789",
		"flat_shipping_paise":           "6000",
		"free_shipping_threshold_paise": "150000",
	})
	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "wa-item", PricePaise: 49900,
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
	if got.WhatsAppURL == "" {
		t.Fatal("whatsappUrl is empty although a shop number is configured")
	}
	// wa.me wants the country code without a plus, and a ten-digit Indian
	// number gets 91 prefixed.
	if !strings.HasPrefix(got.WhatsAppURL, "https://wa.me/919123456789?text=") {
		t.Errorf("whatsappUrl = %q, want it addressed to 919123456789", got.WhatsAppURL)
	}

	parsed, err := url.Parse(got.WhatsAppURL)
	if err != nil {
		t.Fatalf("whatsappUrl is not a URL: %v", err)
	}
	text := parsed.Query().Get("text")
	// The message is a receipt: integer paise rendered as rupees.
	for _, want := range []string{got.OrderNumber, "Rs 499", "Rs 60", "Rs 559", "201301"} {
		if !strings.Contains(text, want) {
			t.Errorf("the WhatsApp message does not contain %q: %q", want, text)
		}
	}
}
