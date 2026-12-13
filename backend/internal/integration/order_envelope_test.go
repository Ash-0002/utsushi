package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// TestAdminOrderEndpointsShareOneShape pins the response shape of all four
// admin order endpoints to {order, allowedTransitions}.
//
// They did not always agree: GET and status were nested while payment and
// note returned the bare order. The admin detail page was written against
// the flat shape, so reading order.items off the GET envelope gave
// "Cannot read properties of undefined (reading 'map')" and the screen was
// blank for every order.
//
// A per-endpoint test would not have caught that, because each endpoint was
// self-consistent. Only comparing them to each other shows the drift, which
// is why this asserts the set of keys rather than any one response.
func TestAdminOrderEndpointsShareOneShape(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "envelope-item", PricePaise: 50000,
	})

	// Placed through the public endpoint so the order has real line items:
	// the crash this test guards against was order.items being absent.
	placed := env.Do(t, testsupport.Request{
		Method: http.MethodPost, Path: "/api/v1/orders",
		Body: testsupport.CheckoutBody(
			testsupport.Line(product.ID, product.Variants["Bone"], 1)),
	})
	placed.ExpectStatus(t, http.StatusCreated)
	var created struct {
		OrderNumber string `json:"orderNumber"`
	}
	placed.DecodeData(t, &created)

	var orderID string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT id FROM orders WHERE order_number = $1`, created.OrderNumber,
	).Scan(&orderID); err != nil {
		t.Fatalf("look up order id: %v", err)
	}

	calls := []struct {
		name   string
		method string
		path   string
		body   map[string]any
	}{
		{"GET detail", http.MethodGet, "/api/v1/admin/orders/" + orderID, nil},
		{"PATCH note", http.MethodPatch, "/api/v1/admin/orders/" + orderID + "/note",
			map[string]any{"note": "packed tight"}},
		{"PATCH payment", http.MethodPatch, "/api/v1/admin/orders/" + orderID + "/payment",
			map[string]any{"paymentStatus": "paid", "paymentRef": "UPI/99887766"}},
		{"PATCH status", http.MethodPatch, "/api/v1/admin/orders/" + orderID + "/status",
			map[string]any{"to": "queued"}},
	}

	for _, call := range calls {
		t.Run(call.name, func(t *testing.T) {
			res := env.Do(t, testsupport.Request{
				Method: call.method, Path: call.path, Body: call.body, Cookies: admin.Cookies,
			})
			res.ExpectStatus(t, http.StatusOK)

			var envelope struct {
				Order              json.RawMessage `json:"order"`
				AllowedTransitions []string        `json:"allowedTransitions"`
			}
			res.DecodeData(t, &envelope)

			if len(envelope.Order) == 0 {
				t.Fatalf("no order key: %s", res.Raw)
			}
			// nil, not merely empty: a terminal status legitimately has no
			// moves out of it, but the key must still be an array so the
			// client can map over it without a guard.
			if envelope.AllowedTransitions == nil {
				t.Errorf("allowedTransitions is null, want an array: %s", res.Raw)
			}

			// The field the admin page actually crashed on.
			var order struct {
				ID     string            `json:"id"`
				Items  []json.RawMessage `json:"items"`
				Status string            `json:"status"`
			}
			if err := json.Unmarshal(envelope.Order, &order); err != nil {
				t.Fatalf("decode order: %v", err)
			}
			if order.ID == "" {
				t.Errorf("order has no id: %s", envelope.Order)
			}
			if len(order.Items) != 1 {
				t.Errorf("order.items = %d, want 1 — the detail page maps over this: %s",
					len(order.Items), envelope.Order)
			}
		})
	}
}
