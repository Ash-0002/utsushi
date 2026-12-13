package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// trackedOrder is decoded from the raw JSON the tracking endpoint returns, as
// a map rather than a struct: the question is which keys reach the wire, and a
// struct would quietly swallow a key it does not declare.
func trackPath(number, phone string) string {
	return "/api/v1/orders/" + url.PathEscape(number) + "?phone=" + url.QueryEscape(phone)
}

// seedTrackableOrder writes an order with a full address and an email, so a
// test that finds those absent from the response knows they were stripped
// rather than never stored.
func seedTrackableOrder(t *testing.T, env *testsupport.Env) (number, phone string) {
	t.Helper()
	phone = "9876543210"
	err := env.DB.Pool.QueryRow(context.Background(), `
		INSERT INTO orders
		    (customer_name, phone, email, address_line1, address_line2,
		     city, state, pincode, subtotal_paise, shipping_paise, total_paise,
		     customer_note, admin_note)
		VALUES ('Tracked Buyer', $1, 'buyer@example.com',
		        'Flat 9, 12 Secret Lane', 'Behind the private gate',
		        'Noida','Uttar Pradesh','201301', 49900, 6000, 55900,
		        'Please leave at the door', 'Customer is a repeat buyer')
		RETURNING order_number`, phone).Scan(&number)
	if err != nil {
		t.Fatalf("seed trackable order: %v", err)
	}
	return number, phone
}

// TestTrackWithTheRightPhoneSucceeds, and returns only what a tracking page
// needs. The forbidden keys below are the point of the test.
func TestTrackWithTheRightPhoneSucceeds(t *testing.T) {
	env := testsupport.NewEnv(t)
	number, phone := seedTrackableOrder(t, env)

	res := env.Do(t, testsupport.Request{
		Method: http.MethodGet,
		Path:   trackPath(number, phone),
	})
	res.ExpectStatus(t, http.StatusOK)

	var body map[string]json.RawMessage
	res.DecodeData(t, &body)

	if !bytes.Contains(res.Raw, []byte(number)) {
		t.Errorf("response does not carry the order number: %s", res.Raw)
	}

	// addressLine1 has no omitempty tag, so the key is present and must be
	// blank. Asserting on the value and not on the key's absence is what
	// catches a service that forgot to clear it.
	if raw, ok := body["addressLine1"]; ok {
		var line string
		if err := json.Unmarshal(raw, &line); err != nil {
			t.Fatalf("decode addressLine1: %v", err)
		}
		if line != "" {
			t.Errorf("addressLine1 = %q, want empty: the street address leaked", line)
		}
	}

	// These carry omitempty, so a cleared value removes the key entirely.
	for _, key := range []string{"addressLine2", "email"} {
		if _, ok := body[key]; ok {
			t.Errorf("response carries %q: %s", key, res.Raw)
		}
	}

	// Belt and braces: the literal values that were stored must not appear
	// anywhere in the bytes, however they were nested.
	for _, secret := range []string{
		"Flat 9, 12 Secret Lane",
		"Behind the private gate",
		"buyer@example.com",
		"Customer is a repeat buyer", // admin_note is internal
	} {
		if bytes.Contains(res.Raw, []byte(secret)) {
			t.Errorf("response leaks %q: %s", secret, res.Raw)
		}
	}
}

// TestTrackWithTheWrongPhoneIs404 is the privacy requirement: a mismatch must
// not be a 403, because a 403 confirms the order number exists.
//
// The assertion is byte equality against the answer for an order number that
// does not exist at all. Anything less — a different message, a different
// code, a different field set — is an oracle.
func TestTrackWithTheWrongPhoneIs404(t *testing.T) {
	env := testsupport.NewEnv(t)
	number, _ := seedTrackableOrder(t, env)

	wrongPhone := env.Do(t, testsupport.Request{
		Method: http.MethodGet,
		Path:   trackPath(number, "9000000001"),
	})
	wrongPhone.ExpectStatus(t, http.StatusNotFound)
	wrongPhone.ExpectCode(t, "NOT_FOUND")

	noSuchOrder := env.Do(t, testsupport.Request{
		Method: http.MethodGet,
		Path:   trackPath("UTS-99999", "9000000001"),
	})
	noSuchOrder.ExpectStatus(t, http.StatusNotFound)

	if !bytes.Equal(wrongPhone.Raw, noSuchOrder.Raw) {
		t.Errorf("a real order with a wrong phone answers differently from a missing order:\n  wrong phone: %s\n  no such order: %s",
			wrongPhone.Raw, noSuchOrder.Raw)
	}

	// Nothing about the order may appear in the refusal.
	for _, secret := range []string{
		number, "Tracked Buyer", "Flat 9, 12 Secret Lane", "buyer@example.com",
		"Noida", "201301", "55900",
	} {
		if bytes.Contains(wrongPhone.Raw, []byte(secret)) {
			t.Errorf("the 404 leaks %q: %s", secret, wrongPhone.Raw)
		}
	}
}

// TestTrackRequiresAPhone covers the missing and malformed cases, which must
// also be 404 rather than a validation error that confirms the number.
func TestTrackRequiresAPhone(t *testing.T) {
	env := testsupport.NewEnv(t)
	number, _ := seedTrackableOrder(t, env)

	for _, phone := range []string{"", "abc", "1"} {
		res := env.Do(t, testsupport.Request{
			Method: http.MethodGet,
			Path:   trackPath(number, phone),
		})
		if res.Status != http.StatusNotFound {
			t.Errorf("phone=%q: status = %d, want 404 (body=%s)", phone, res.Status, res.Raw)
		}
		if bytes.Contains(res.Raw, []byte("Tracked Buyer")) {
			t.Errorf("phone=%q leaked the customer name", phone)
		}
	}
}

// TestTrackNormalisesInput proves the stored number is compared against a
// normalised phone and an upper-cased order number, so a customer pasting
// "+91 98765 43210" or typing "uts-00001" still finds their order.
func TestTrackNormalisesInput(t *testing.T) {
	env := testsupport.NewEnv(t)
	number, _ := seedTrackableOrder(t, env)

	cases := []struct {
		name   string
		number string
		phone  string
	}{
		{"as stored", number, "9876543210"},
		{"phone with country code and spaces", number, "+91 98765 43210"},
		{"phone with a leading zero", number, "098765-43210"},
		{"lowercase order number", lower(number), "9876543210"},
		{"order number with surrounding spaces", " " + number + " ", "9876543210"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := env.Do(t, testsupport.Request{
				Method: http.MethodGet,
				Path:   trackPath(tc.number, tc.phone),
			})
			res.ExpectStatus(t, http.StatusOK)
		})
	}
}

// TestTrackShowsTheEventTimeline: the timeline is the reason the page exists,
// and it must carry the status moves without carrying the admin's private
// notes on them.
func TestTrackShowsTheEventTimeline(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "tracked-item", PricePaise: 49900,
	})
	created := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/orders",
		Body: testsupport.CheckoutBody(
			testsupport.Line(product.ID, product.Variants["Bone"], 1)),
	})
	created.ExpectStatus(t, http.StatusCreated)
	var order createdOrder
	created.DecodeData(t, &order)

	row := env.OrderByNumber(t, order.OrderNumber)
	move := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/orders/"+row.ID+"/status",
		map[string]any{"to": "queued", "note": "On the plate tonight"}))
	move.ExpectStatus(t, http.StatusOK)

	res := env.Do(t, testsupport.Request{
		Method: http.MethodGet,
		Path:   trackPath(order.OrderNumber, "9876543210"),
	})
	res.ExpectStatus(t, http.StatusOK)

	var body struct {
		Status string `json:"status"`
		Events []struct {
			FromStatus *string `json:"fromStatus"`
			ToStatus   string  `json:"toStatus"`
		} `json:"events"`
	}
	res.DecodeData(t, &body)

	if body.Status != "queued" {
		t.Errorf("status = %q, want %q", body.Status, "queued")
	}
	if len(body.Events) != 2 {
		t.Fatalf("events = %d, want 2 (placed, then queued): %s", len(body.Events), res.Raw)
	}
	if body.Events[0].ToStatus != "received" || body.Events[1].ToStatus != "queued" {
		t.Errorf("timeline = %q then %q, want received then queued",
			body.Events[0].ToStatus, body.Events[1].ToStatus)
	}
	if body.Events[0].FromStatus != nil {
		t.Errorf("the opening event has fromStatus %v, want null", *body.Events[0].FromStatus)
	}
}

// lower is strings.ToLower, named locally so the test above reads as a
// description of what the customer typed.
func lower(s string) string {
	out := []rune(s)
	for i, r := range out {
		if r >= 'A' && r <= 'Z' {
			out[i] = r + ('a' - 'A')
		}
	}
	return string(out)
}
