package integration

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// TestIdempotentCheckoutCreatesOneOrder is the double-tapped checkout button.
//
// The second call must not create a second order and must not be a 500: the
// customer sees whatever this returns, and "something went wrong" after a
// successful payment hand-off is the worst possible answer.
func TestIdempotentCheckoutCreatesOneOrder(t *testing.T) {
	env := testsupport.NewEnv(t)
	env.SetSettings(t, map[string]string{
		"flat_shipping_paise":           "6000",
		"free_shipping_threshold_paise": "150000",
	})

	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "idem-item", PricePaise: 49900,
	})
	body := testsupport.CheckoutBody(
		testsupport.Line(product.ID, product.Variants["Bone"], 2))

	const key = "checkout-key-0001"
	req := testsupport.Request{
		Method:  http.MethodPost,
		Path:    "/api/v1/orders",
		Body:    body,
		Headers: map[string]string{"Idempotency-Key": key},
	}

	first := env.Do(t, req)
	first.ExpectStatus(t, http.StatusCreated)
	var firstOrder createdOrder
	first.DecodeData(t, &firstOrder)

	second := env.Do(t, req)
	// 201 again is the deliberate choice in the service: the repeat returns
	// the order that already exists rather than inventing a 200/409
	// distinction the frontend would have to learn.
	if second.Status != http.StatusCreated {
		t.Fatalf("repeat submission status = %d, want %d (body=%s)",
			second.Status, http.StatusCreated, second.Raw)
	}
	var secondOrder createdOrder
	second.DecodeData(t, &secondOrder)

	if secondOrder.OrderNumber != firstOrder.OrderNumber {
		t.Errorf("repeat returned order %q, want the original %q",
			secondOrder.OrderNumber, firstOrder.OrderNumber)
	}
	if secondOrder.TotalPaise != firstOrder.TotalPaise {
		t.Errorf("repeat total = %d, want %d", secondOrder.TotalPaise, firstOrder.TotalPaise)
	}

	if n := env.CountRows(t, "orders", "idempotency_key = $1", key); n != 1 {
		t.Errorf("orders with idempotency_key %q = %d, want 1", key, n)
	}
	if n := env.CountRows(t, "orders", ""); n != 1 {
		t.Errorf("total orders = %d, want 1", n)
	}
	// One order means one opening event; a repeat that re-ran the insert
	// would have left a second one even if it rolled the order back.
	if n := env.CountRows(t, "order_events", ""); n != 1 {
		t.Errorf("order_events = %d, want 1", n)
	}
	if n := env.CountRows(t, "order_items", ""); n != 1 {
		t.Errorf("order_items = %d, want 1", n)
	}
}

// TestIdempotencyKeysAreIndependent proves the key is what makes the call
// idempotent, not the body: the same cart under a different key is a second,
// genuine order.
func TestIdempotencyKeysAreIndependent(t *testing.T) {
	env := testsupport.NewEnv(t)
	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "idem-two", PricePaise: 10000,
	})
	body := testsupport.CheckoutBody(
		testsupport.Line(product.ID, product.Variants["Bone"], 1))

	numbers := map[string]bool{}
	for _, key := range []string{"key-a", "key-b"} {
		res := env.Do(t, testsupport.Request{
			Method:  http.MethodPost,
			Path:    "/api/v1/orders",
			Body:    body,
			Headers: map[string]string{"Idempotency-Key": key},
		})
		res.ExpectStatus(t, http.StatusCreated)
		var o createdOrder
		res.DecodeData(t, &o)
		numbers[o.OrderNumber] = true
	}

	if len(numbers) != 2 {
		t.Errorf("distinct order numbers = %d, want 2", len(numbers))
	}
	if n := env.CountRows(t, "orders", ""); n != 2 {
		t.Errorf("orders = %d, want 2", n)
	}
}

// TestNoIdempotencyKeyIsNotDeduplicated pins the behaviour of the partial
// index: it covers only rows where idempotency_key IS NOT NULL, so two
// keyless submissions are two orders. A plain unique index would have made
// the second one fail on a NULL collision.
func TestNoIdempotencyKeyIsNotDeduplicated(t *testing.T) {
	env := testsupport.NewEnv(t)
	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "idem-none", PricePaise: 10000,
	})
	body := testsupport.CheckoutBody(
		testsupport.Line(product.ID, product.Variants["Bone"], 1))

	for i := 0; i < 2; i++ {
		res := env.Do(t, testsupport.Request{
			Method: http.MethodPost,
			Path:   "/api/v1/orders",
			Body:   body,
		})
		res.ExpectStatus(t, http.StatusCreated)
	}
	if n := env.CountRows(t, "orders", ""); n != 2 {
		t.Errorf("orders = %d, want 2: the partial index is matching NULLs", n)
	}
}

// TestIdempotencyIndexRejectsASecondRow proves the unique partial index
// itself fires, independently of the service's pre-flight lookup.
//
// The service checks for an existing key before inserting, so in the happy
// path the index is never reached. This test writes straight to the table to
// show the index is the thing that actually settles a race.
func TestIdempotencyIndexRejectsASecondRow(t *testing.T) {
	env := testsupport.NewEnv(t)

	const insert = `
		INSERT INTO orders
		    (customer_name, phone, address_line1, city, state, pincode,
		     subtotal_paise, shipping_paise, total_paise, idempotency_key)
		VALUES ('Racer','9876543210','1 Test Road','Noida','UP','201301',
		        10000, 0, 10000, $1)`

	if _, err := env.DB.Pool.Exec(context.Background(), insert, "race-key"); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	_, err := env.DB.Pool.Exec(context.Background(), insert, "race-key")
	if err == nil {
		t.Fatal("a second row with the same idempotency_key was accepted; " +
			"orders_idempotency_key_idx is not unique")
	}
	// The repository matches on this exact constraint name to turn the
	// violation into "return the existing order". If the index is ever
	// renamed, that mapping silently stops working and a duplicate
	// submission becomes a 500 — so the name is asserted here.
	if !containsAll(err.Error(), "orders_idempotency_key_idx") {
		t.Errorf("violation did not name orders_idempotency_key_idx: %v", err)
	}
}

// TestConcurrentIdempotentCheckout fires two identical submissions at once,
// which is the case the pre-flight lookup cannot win: both calls can read
// "no such key" before either inserts. The unique index settles it and the
// loser must come back with the winner's order, not a 500.
func TestConcurrentIdempotentCheckout(t *testing.T) {
	env := testsupport.NewEnv(t)
	product := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "idem-race", PricePaise: 49900,
	})
	body := testsupport.CheckoutBody(
		testsupport.Line(product.ID, product.Variants["Bone"], 1))

	const key = "simultaneous-tap"
	req := testsupport.Request{
		Method:  http.MethodPost,
		Path:    "/api/v1/orders",
		Body:    body,
		Headers: map[string]string{"Idempotency-Key": key},
	}

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		results []*testsupport.Response
		start   = make(chan struct{})
	)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			res := env.Do(t, req)
			mu.Lock()
			results = append(results, res)
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()

	for i, res := range results {
		if res.Status != http.StatusCreated {
			t.Errorf("call %d status = %d, want %d (body=%s)",
				i, res.Status, http.StatusCreated, res.Raw)
		}
	}
	if n := env.CountRows(t, "orders", ""); n != 1 {
		t.Errorf("orders = %d, want exactly 1", n)
	}
}
