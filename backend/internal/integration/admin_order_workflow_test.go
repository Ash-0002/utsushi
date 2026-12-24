package integration

// The owner's order workflow: the production checklist, hand-entered orders
// with a source tag, and returns or replacements linked to the original.

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

type workflowItem struct {
	ID             string `json:"id"`
	ProductName    string `json:"productName"`
	Colour         string `json:"colour"`
	UnitPricePaise int    `json:"unitPricePaise"`
	Quantity       int    `json:"quantity"`
	LineTotalPaise int    `json:"lineTotalPaise"`
	IsDone         bool   `json:"isDone"`
}

type workflowLink struct {
	ID          string `json:"id"`
	OrderNumber string `json:"orderNumber"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
}

type workflowOrder struct {
	ID            string         `json:"id"`
	OrderNumber   string         `json:"orderNumber"`
	Status        string         `json:"status"`
	PaymentStatus string         `json:"paymentStatus"`
	PaymentRef    string         `json:"paymentRef"`
	PaymentMethod string         `json:"paymentMethod"`
	Source        string         `json:"source"`
	AdminNote     string         `json:"adminNote"`
	SubtotalPaise int            `json:"subtotalPaise"`
	ShippingPaise int            `json:"shippingPaise"`
	TotalPaise    int            `json:"totalPaise"`
	ItemsDone     *int           `json:"itemsDone"`
	ItemsTotal    *int           `json:"itemsTotal"`
	Items         []workflowItem `json:"items"`
	RelatedOrder  *workflowLink  `json:"relatedOrder"`
	LinkedOrders  []workflowLink `json:"linkedOrders"`
}

type workflowEnvelope struct {
	Order workflowOrder `json:"order"`
}

const ordersPath = "/api/v1/admin/orders"

func customerBody() map[string]any {
	return map[string]any{
		"name": "Hand Entered", "phone": "98765 43210", "email": "he@example.com",
		"addressLine1": "7 Lake Road", "city": "Noida", "state": "Uttar Pradesh",
		"pincode": "201301",
	}
}

func manualBody(source string, items ...map[string]any) map[string]any {
	return map[string]any{
		"customer": customerBody(),
		"source":   source,
		"items":    items,
	}
}

func customLine(name string, price, qty int) map[string]any {
	return map[string]any{"name": name, "unitPricePaise": price, "quantity": qty}
}

func catalogueLine(productID, variantID string, qty int) map[string]any {
	return map[string]any{"productId": productID, "variantId": variantID, "quantity": qty}
}

func createManual(t *testing.T, env *testsupport.Env, admin *testsupport.AdminSession, body map[string]any) workflowOrder {
	t.Helper()
	res := env.Do(t, admin.AsAdmin(http.MethodPost, ordersPath, body))
	res.ExpectStatus(t, http.StatusCreated)
	var env2 workflowEnvelope
	res.DecodeData(t, &env2)
	return env2.Order
}

func getWorkflowOrder(t *testing.T, env *testsupport.Env, admin *testsupport.AdminSession, id string) workflowOrder {
	t.Helper()
	res := env.Do(t, admin.AsAdmin(http.MethodGet, ordersPath+"/"+id, nil))
	res.ExpectStatus(t, http.StatusOK)
	var e workflowEnvelope
	res.DecodeData(t, &e)
	return e.Order
}

func seedWorkflowProduct(t *testing.T, env *testsupport.Env) testsupport.SeededProduct {
	t.Helper()
	return env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "wf-vase", PricePaise: 49900,
		Variants: []testsupport.VariantSpec{
			{ColourName: "Bone", IsAvailable: true},
			{ColourName: "Slate", PriceDeltaPaise: 5000, IsAvailable: true},
		},
	})
}

/* ---------------------------------------------------- production checklist */

func TestChecklistTicksItemsWithoutMovingTheOrder(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	order := createManual(t, env, admin, manualBody("instagram",
		customLine("Desk plate", 10000, 1), customLine("Key hook", 5000, 2)))
	if order.ItemsTotal == nil || *order.ItemsTotal != 2 || *order.ItemsDone != 0 {
		t.Fatalf("itemsDone/itemsTotal = %v/%v, want 0/2", order.ItemsDone, order.ItemsTotal)
	}
	if order.Items[0].IsDone {
		t.Fatal("a new line starts ticked")
	}

	// Tick every line. The order must stay exactly where it was.
	for _, it := range order.Items {
		res := env.Do(t, admin.AsAdmin(http.MethodPatch,
			ordersPath+"/"+order.ID+"/items/"+it.ID, map[string]any{"isDone": true}))
		res.ExpectStatus(t, http.StatusOK)
	}
	after := getWorkflowOrder(t, env, admin, order.ID)
	if *after.ItemsDone != 2 || !after.Items[0].IsDone || !after.Items[1].IsDone {
		t.Errorf("after ticking, itemsDone = %v, want 2 with both lines done", after.ItemsDone)
	}
	if after.Status != "received" {
		t.Errorf("status = %q after the last tick, want it unchanged at received", after.Status)
	}
	if n := env.CountRows(t, "order_events", "order_id = $1", order.ID); n != 1 {
		t.Errorf("order_events = %d, want 1: ticking a line is not a transition", n)
	}

	// The list carries the count too.
	res := env.Do(t, admin.AsAdmin(http.MethodGet, ordersPath, nil))
	res.ExpectStatus(t, http.StatusOK)
	var rows []workflowOrder
	res.DecodeData(t, &rows)
	if len(rows) != 1 || rows[0].ItemsDone == nil || *rows[0].ItemsDone != 2 || *rows[0].ItemsTotal != 2 {
		t.Errorf("list row = %+v, want itemsDone 2 of 2", rows)
	}

	// And it can be unticked.
	env.Do(t, admin.AsAdmin(http.MethodPatch,
		ordersPath+"/"+order.ID+"/items/"+order.Items[0].ID, map[string]any{"isDone": false})).
		ExpectStatus(t, http.StatusOK)
	if got := getWorkflowOrder(t, env, admin, order.ID); *got.ItemsDone != 1 {
		t.Errorf("itemsDone = %d after unticking one, want 1", *got.ItemsDone)
	}
}

func TestChecklistRefusesACancelledOrder(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	order := createManual(t, env, admin, manualBody("website", customLine("Plate", 10000, 1)))

	env.Do(t, admin.AsAdmin(http.MethodPatch, ordersPath+"/"+order.ID+"/status",
		map[string]any{"to": "cancelled"})).ExpectStatus(t, http.StatusOK)

	res := env.Do(t, admin.AsAdmin(http.MethodPatch,
		ordersPath+"/"+order.ID+"/items/"+order.Items[0].ID, map[string]any{"isDone": true}))
	res.ExpectStatus(t, http.StatusConflict)

	if n := env.CountRows(t, "order_items", "order_id = $1 AND is_done", order.ID); n != 0 {
		t.Errorf("%d lines were ticked on a cancelled order", n)
	}
}

func TestChecklistItemMustBelongToTheOrder(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	a := createManual(t, env, admin, manualBody("website", customLine("A", 1000, 1)))
	b := createManual(t, env, admin, manualBody("website", customLine("B", 1000, 1)))

	// B's item through A's url is not found, and B's item stays unticked.
	env.Do(t, admin.AsAdmin(http.MethodPatch,
		ordersPath+"/"+a.ID+"/items/"+b.Items[0].ID, map[string]any{"isDone": true})).
		ExpectStatus(t, http.StatusNotFound)
	if n := env.CountRows(t, "order_items", "is_done"); n != 0 {
		t.Errorf("%d lines ticked, want 0", n)
	}

	const missing = "00000000-0000-4000-8000-000000000000"
	env.Do(t, admin.AsAdmin(http.MethodPatch,
		ordersPath+"/"+a.ID+"/items/"+missing, map[string]any{"isDone": true})).
		ExpectStatus(t, http.StatusNotFound)
	env.Do(t, admin.AsAdmin(http.MethodPatch,
		ordersPath+"/"+missing+"/items/"+a.Items[0].ID, map[string]any{"isDone": true})).
		ExpectStatus(t, http.StatusNotFound)

	// The body must say which way.
	env.Do(t, admin.AsAdmin(http.MethodPatch,
		ordersPath+"/"+a.ID+"/items/"+a.Items[0].ID, map[string]any{})).
		ExpectStatus(t, http.StatusUnprocessableEntity)
}

func TestChecklistNeedsAnAdminSession(t *testing.T) {
	env := testsupport.NewEnv(t)
	const id = "00000000-0000-4000-8000-000000000000"
	env.Do(t, testsupport.Request{Method: http.MethodPatch,
		Path: ordersPath + "/" + id + "/items/" + id, Body: map[string]any{"isDone": true}}).
		ExpectStatus(t, http.StatusUnauthorized)
	env.Do(t, testsupport.Request{Method: http.MethodPost, Path: ordersPath,
		Body: manualBody("website", customLine("X", 100, 1))}).
		ExpectStatus(t, http.StatusUnauthorized)
	env.Do(t, testsupport.Request{Method: http.MethodGet, Path: ordersPath + "/sources"}).
		ExpectStatus(t, http.StatusUnauthorized)
}

/* ------------------------------------------------------------ manual orders */

func TestManualOrderPricesCatalogueLinesOnTheServer(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	product := seedWorkflowProduct(t, env)

	body := manualBody("  Instagram ",
		catalogueLine(product.ID, product.Variants["Slate"], 2), // 49900 + 5000 each
		customLine("Name plate", 12000, 1),
		map[string]any{"productId": product.ID, "variantId": product.Variants["Bone"],
			"quantity": 1, "noCharge": true})
	body["shippingPaise"] = 6000
	body["adminNote"] = "Paid on the day"

	order := createManual(t, env, admin, body)

	if order.SubtotalPaise != 2*54900+12000 || order.ShippingPaise != 6000 ||
		order.TotalPaise != 2*54900+12000+6000 {
		t.Errorf("money = (%d, %d, %d), want (121800, 6000, 127800)",
			order.SubtotalPaise, order.ShippingPaise, order.TotalPaise)
	}
	if order.Source != "instagram" {
		t.Errorf("source = %q, want the normalised instagram", order.Source)
	}
	if order.Status != "received" || order.PaymentStatus != "pending" || order.PaymentMethod != "upi_manual" {
		t.Errorf("(status, payment, method) = (%q, %q, %q), want (received, pending, upi_manual)",
			order.Status, order.PaymentStatus, order.PaymentMethod)
	}
	if order.AdminNote != "Paid on the day" {
		t.Errorf("adminNote = %q, want it saved and returned", order.AdminNote)
	}
	if len(order.Items) != 3 {
		t.Fatalf("items = %d, want 3", len(order.Items))
	}
	// The catalogue line carries snapshots; the free line costs nothing.
	var free *workflowItem
	for i := range order.Items {
		if order.Items[i].ProductName == product.Slug || order.Items[i].Colour == "Bone" {
			free = &order.Items[i]
		}
	}
	if free == nil || free.UnitPricePaise != 0 || free.LineTotalPaise != 0 {
		t.Errorf("no-charge line = %+v, want a zero price", free)
	}

	// The opening event names the admin who entered it.
	var by *string
	var note string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT created_by::TEXT, note FROM order_events WHERE order_id = $1`, order.ID).
		Scan(&by, &note); err != nil {
		t.Fatalf("read event: %v", err)
	}
	if by == nil || *by != admin.UserID {
		t.Errorf("event created_by = %v, want the admin %s", by, admin.UserID)
	}
	if !containsAll(note, "by hand", "instagram") {
		t.Errorf("event note = %q, want it to say the order was added by hand", note)
	}
}

func TestManualOrderNeverTrustsAClientPrice(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	product := seedWorkflowProduct(t, env)

	line := catalogueLine(product.ID, product.Variants["Bone"], 1)
	line["unitPricePaise"] = 1 // a cheaper price than the catalogue's
	res := env.Do(t, admin.AsAdmin(http.MethodPost, ordersPath, manualBody("website", line)))
	res.ExpectStatus(t, http.StatusUnprocessableEntity)
	if _, ok := res.Error.Fields["items.0.unitPricePaise"]; !ok {
		t.Errorf("fields = %v, want items.0.unitPricePaise", res.Error.Fields)
	}
	if n := env.CountRows(t, "orders", ""); n != 0 {
		t.Errorf("orders = %d, want 0 after a refused request", n)
	}
}

func TestManualOrderValidation(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	product := seedWorkflowProduct(t, env)
	good := customLine("Plate", 1000, 1)

	cases := map[string]struct {
		mutate func(b map[string]any)
		field  string
	}{
		"bad phone":     {func(b map[string]any) { b["customer"].(map[string]any)["phone"] = "123" }, "phone"},
		"bad pincode":   {func(b map[string]any) { b["customer"].(map[string]any)["pincode"] = "012345" }, "pincode"},
		"no source":     {func(b map[string]any) { b["source"] = "" }, "source"},
		"odd source":    {func(b map[string]any) { b["source"] = "insta_gram!" }, "source"},
		"no items":      {func(b map[string]any) { b["items"] = []map[string]any{} }, "items"},
		"paid, no ref":  {func(b map[string]any) { b["paymentStatus"] = "paid" }, "paymentRef"},
		"refunded":      {func(b map[string]any) { b["paymentStatus"] = "refunded" }, "paymentStatus"},
		"negative ship": {func(b map[string]any) { b["shippingPaise"] = -1 }, "shippingPaise"},
		"zero quantity": {func(b map[string]any) { b["items"] = []map[string]any{customLine("P", 100, 0)} }, "items.0.quantity"},
		"unnamed line":  {func(b map[string]any) { b["items"] = []map[string]any{customLine("", 100, 1)} }, "items.0.name"},
		"negative line": {func(b map[string]any) { b["items"] = []map[string]any{customLine("Plate", -5, 1)} }, "items.0.unitPricePaise"},
		"unknown product": {func(b map[string]any) {
			b["items"] = []map[string]any{catalogueLine("00000000-0000-4000-8000-000000000000", "", 1)}
		}, "items.0.productId"},
		"foreign colour": {func(b map[string]any) {
			b["items"] = []map[string]any{catalogueLine(product.ID, "00000000-0000-4000-8000-000000000000", 1)}
		}, "items.0.variantId"},
		"kind, no order": {func(b map[string]any) { b["relationKind"] = "return" }, "relatedOrderId"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			b := manualBody("website", good)
			tc.mutate(b)
			res := env.Do(t, admin.AsAdmin(http.MethodPost, ordersPath, b))
			res.ExpectStatus(t, http.StatusUnprocessableEntity)
			if _, ok := res.Error.Fields[tc.field]; !ok {
				t.Errorf("fields = %v, want %q", res.Error.Fields, tc.field)
			}
		})
	}
	if n := env.CountRows(t, "orders", ""); n != 0 {
		t.Errorf("orders = %d, want 0: every case above was refused", n)
	}
}

func TestManualOrderMarkedPaidKeepsTheReference(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	b := manualBody("referral", customLine("Plate", 20000, 1))
	b["paymentStatus"] = "paid"
	b["paymentRef"] = "UPI-424242"
	order := createManual(t, env, admin, b)

	if order.PaymentStatus != "paid" || order.PaymentRef != "UPI-424242" {
		t.Errorf("payment = (%q, %q), want (paid, UPI-424242)", order.PaymentStatus, order.PaymentRef)
	}
}

// TestManualOrderSendsNoOwnerAlert: the owner typed this order, so the "an
// order just came in" email must not fire. A real checkout through the same
// stack is the control, so a silent provider cannot pass the test by being
// miswired.
func TestManualOrderSendsNoOwnerAlert(t *testing.T) {
	testsupport.RequireDB(t)

	provider := newMailProvider(t, http.StatusOK, nil)
	env := alertEnv(t, provider, nil)
	admin := env.LoginAdmin(t, "owner@example.com")
	product := seedAlertProduct(t, env)

	createManual(t, env, admin, manualBody("instagram", customLine("Plate", 1000, 1)))

	time.Sleep(500 * time.Millisecond)
	if n := provider.calls.Load(); n != 0 {
		t.Fatalf("the mail provider was called %d times for a hand-entered order, want 0", n)
	}

	env.Do(t, testsupport.Request{
		Method: http.MethodPost, Path: "/api/v1/orders",
		Body: testsupport.CheckoutBody(testsupport.Line(product.ID, product.Variants["Bone"], 1)),
	}).ExpectStatus(t, http.StatusCreated)
	select {
	case <-provider.requests:
	case <-time.After(5 * time.Second):
		t.Fatal("control failed: a real checkout did not send the alert either")
	}
}

/* -------------------------------------------------------------- source tags */

func TestPublicCheckoutKeepsSourceWebsite(t *testing.T) {
	env := testsupport.NewEnv(t)
	product := seedWorkflowProduct(t, env)

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost, Path: "/api/v1/orders",
		Body: testsupport.CheckoutBody(testsupport.Line(product.ID, product.Variants["Bone"], 1)),
	})
	res.ExpectStatus(t, http.StatusCreated)

	var got createdOrder
	res.DecodeData(t, &got)
	var source string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT source FROM orders WHERE order_number = $1`, got.OrderNumber).Scan(&source); err != nil {
		t.Fatalf("read source: %v", err)
	}
	if source != "website" {
		t.Errorf("source = %q, want website for a checkout order", source)
	}
}

func TestSourcesAndSourceFilter(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	insta1 := createManual(t, env, admin, manualBody("instagram", customLine("A", 100, 1)))
	createManual(t, env, admin, manualBody("Instagram", customLine("B", 100, 1)))
	createManual(t, env, admin, manualBody("nobroker hood", customLine("C", 100, 1)))

	res := env.Do(t, admin.AsAdmin(http.MethodGet, ordersPath+"/sources", nil))
	res.ExpectStatus(t, http.StatusOK)
	var sources []struct {
		Source string `json:"source"`
		Count  int    `json:"count"`
	}
	res.DecodeData(t, &sources)
	if len(sources) != 2 || sources[0].Source != "instagram" || sources[0].Count != 2 ||
		sources[1].Source != "nobroker hood" || sources[1].Count != 1 {
		t.Errorf("sources = %+v, want instagram x2 then nobroker hood x1", sources)
	}

	list := env.Do(t, admin.AsAdmin(http.MethodGet, ordersPath+"?source=INSTAGRAM", nil))
	list.ExpectStatus(t, http.StatusOK)
	var rows []workflowOrder
	list.DecodeData(t, &rows)
	if len(rows) != 2 {
		t.Fatalf("filtered rows = %d, want 2", len(rows))
	}
	for _, r := range rows {
		if r.Source != "instagram" {
			t.Errorf("row source = %q, want instagram", r.Source)
		}
	}
	if rows[0].ID != insta1.ID && rows[1].ID != insta1.ID {
		t.Error("the first instagram order is missing from the filtered list")
	}

	env.Do(t, admin.AsAdmin(http.MethodGet, ordersPath+"?source=bad_tag!", nil)).
		ExpectStatus(t, http.StatusUnprocessableEntity)
}

func TestSourceColumnRefusesAnUnnormalisedTag(t *testing.T) {
	env := testsupport.NewEnv(t)
	for _, tag := range []string{"", "Instagram", "a_b", "1234567890123456789012345678901"} {
		_, err := env.DB.Pool.Exec(context.Background(), `
			INSERT INTO orders
			    (customer_name, phone, address_line1, city, state, pincode,
			     subtotal_paise, shipping_paise, total_paise, source)
			VALUES ('X','9876543210','1 Test Road','Noida','UP','201301',0,0,0,$1)`, tag)
		if err == nil {
			t.Errorf("the database accepted source %q", tag)
		}
	}
}

func TestDashboardCountsOrdersBySourceForThirtyDays(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	createManual(t, env, admin, manualBody("instagram", customLine("A", 100, 1)))
	createManual(t, env, admin, manualBody("instagram", customLine("B", 100, 1)))
	createManual(t, env, admin, manualBody("referral", customLine("C", 100, 1)))
	cancelled := createManual(t, env, admin, manualBody("referral", customLine("D", 100, 1)))
	env.Do(t, admin.AsAdmin(http.MethodPatch, ordersPath+"/"+cancelled.ID+"/status",
		map[string]any{"to": "cancelled"})).ExpectStatus(t, http.StatusOK)

	// An old order must fall outside the window.
	old := createManual(t, env, admin, manualBody("whatsapp", customLine("E", 100, 1)))
	if _, err := env.DB.Pool.Exec(context.Background(),
		`UPDATE orders SET created_at = now() - interval '45 days' WHERE id = $1`, old.ID); err != nil {
		t.Fatalf("age order: %v", err)
	}

	res := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/dashboard", nil))
	res.ExpectStatus(t, http.StatusOK)
	var body struct {
		OrdersBySource []struct {
			Source string `json:"source"`
			Count  int    `json:"count"`
		} `json:"ordersBySource"`
	}
	res.DecodeData(t, &body)
	if len(body.OrdersBySource) != 2 ||
		body.OrdersBySource[0].Source != "instagram" || body.OrdersBySource[0].Count != 2 ||
		body.OrdersBySource[1].Source != "referral" || body.OrdersBySource[1].Count != 1 {
		t.Errorf("ordersBySource = %+v, want instagram 2 then referral 1 (no old, no cancelled)",
			body.OrdersBySource)
	}
}

/* ------------------------------------------------- returns and replacements */

func TestReplacementLinksBothWays(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	original := createManual(t, env, admin, manualBody("instagram", customLine("Vase", 50000, 1)))

	b := manualBody("instagram", customLine("Vase, reprint", 0, 1))
	b["relatedOrderId"] = original.ID
	b["relationKind"] = "replacement"
	replacement := createManual(t, env, admin, b)

	if replacement.RelatedOrder == nil || replacement.RelatedOrder.ID != original.ID ||
		replacement.RelatedOrder.OrderNumber != original.OrderNumber ||
		replacement.RelatedOrder.Kind != "replacement" {
		t.Errorf("relatedOrder = %+v, want the original as a replacement", replacement.RelatedOrder)
	}
	if replacement.TotalPaise != 0 {
		t.Errorf("replacement total = %d, want 0", replacement.TotalPaise)
	}

	orig := getWorkflowOrder(t, env, admin, original.ID)
	if len(orig.LinkedOrders) != 1 || orig.LinkedOrders[0].ID != replacement.ID ||
		orig.LinkedOrders[0].OrderNumber != replacement.OrderNumber ||
		orig.LinkedOrders[0].Kind != "replacement" || orig.LinkedOrders[0].Status != "received" {
		t.Errorf("linkedOrders = %+v, want the replacement", orig.LinkedOrders)
	}
	if orig.RelatedOrder != nil {
		t.Errorf("the original points at %+v, want nothing", orig.RelatedOrder)
	}
}

func TestRelatedOrderMustExist(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for _, id := range []string{"00000000-0000-4000-8000-000000000000", "not-a-uuid"} {
		b := manualBody("website", customLine("Vase", 100, 1))
		b["relatedOrderId"] = id
		b["relationKind"] = "return"
		res := env.Do(t, admin.AsAdmin(http.MethodPost, ordersPath, b))
		res.ExpectStatus(t, http.StatusUnprocessableEntity)
		if _, ok := res.Error.Fields["relatedOrderId"]; !ok {
			t.Errorf("id %q: fields = %v, want relatedOrderId", id, res.Error.Fields)
		}
	}

	b := manualBody("website", customLine("Vase", 100, 1))
	b["relatedOrderId"] = "00000000-0000-4000-8000-000000000000"
	b["relationKind"] = "swap"
	env.Do(t, admin.AsAdmin(http.MethodPost, ordersPath, b)).
		ExpectStatus(t, http.StatusUnprocessableEntity)

	if n := env.CountRows(t, "orders", ""); n != 0 {
		t.Errorf("orders = %d, want 0", n)
	}
}

// TestRelationConstraints covers the three CHECKs on the link columns.
func TestRelationConstraints(t *testing.T) {
	env := testsupport.NewEnv(t)
	id := seedOrderAt(t, env, "received")
	ctx := context.Background()

	// An order cannot be a replacement for itself.
	if _, err := env.DB.Pool.Exec(ctx,
		`UPDATE orders SET related_order_id = id, relation_kind = 'return' WHERE id = $1`, id); err == nil {
		t.Error("the database let an order reference itself")
	}
	// A link needs both halves.
	if _, err := env.DB.Pool.Exec(ctx,
		`UPDATE orders SET relation_kind = 'return' WHERE id = $1`, id); err == nil {
		t.Error("the database accepted a kind with no related order")
	}
	// The app has no way to delete an order. If someone does it by hand, the
	// pair check stops them orphaning a return's kind, so the link has to be
	// cleared first.
	other := seedOrderAt(t, env, "received")
	if _, err := env.DB.Pool.Exec(ctx,
		`UPDATE orders SET related_order_id = $2, relation_kind = 'issue' WHERE id = $1`, id, other); err != nil {
		t.Fatalf("link orders: %v", err)
	}
	if _, err := env.DB.Pool.Exec(ctx, `DELETE FROM orders WHERE id = $1`, other); err == nil {
		t.Error("the database let an order with a linked return be deleted")
	}
	if _, err := env.DB.Pool.Exec(ctx,
		`UPDATE orders SET related_order_id = NULL, relation_kind = NULL WHERE id = $1`, id); err != nil {
		t.Fatalf("clear link: %v", err)
	}
	if _, err := env.DB.Pool.Exec(ctx, `DELETE FROM orders WHERE id = $1`, other); err != nil {
		t.Errorf("delete after clearing the link: %v", err)
	}
}
