package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

type listedOrder struct {
	ID            string `json:"id"`
	OrderNumber   string `json:"orderNumber"`
	Status        string `json:"status"`
	PaymentStatus string `json:"paymentStatus"`
	Phone         string `json:"phone"`
	TotalPaise    int    `json:"totalPaise"`
}

type pageMeta struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}

// insertOrder writes one order with an explicit status, payment status, phone
// and age, which is everything the queue's sort and filters key on.
func insertOrder(t *testing.T, env *testsupport.Env, status, paymentStatus, phone string, ageMinutes int) string {
	t.Helper()
	var number string
	err := env.DB.Pool.QueryRow(context.Background(), `
		INSERT INTO orders
		    (customer_name, phone, address_line1, city, state, pincode,
		     subtotal_paise, shipping_paise, total_paise,
		     status, payment_status, created_at)
		VALUES ('Queue Buyer', $1, '1 Test Road','Noida','UP','201301',
		        10000, 0, 10000, $2, $3, now() - make_interval(mins => $4))
		RETURNING order_number`, phone, status, paymentStatus, ageMinutes).Scan(&number)
	if err != nil {
		t.Fatalf("insert order: %v", err)
	}
	return number
}

// TestAdminOrderQueueSortsUnfulfilledOldestFirst exercises the ORDER BY that
// is written as a boolean expression rather than a column.
//
// `(o.status NOT IN ('delivered','cancelled')) DESC` puts true before false,
// so unfinished work comes first and finished orders sink. Within each group
// the oldest is first, because this screen is a to-do list.
func TestAdminOrderQueueSortsUnfulfilledOldestFirst(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	// Deliberately inserted in the wrong order, with ages that make the
	// intended result unambiguous.
	oldestOpen := insertOrder(t, env, "received", "pending", "9876500001", 500)
	newestOpen := insertOrder(t, env, "printing", "paid", "9876500002", 10)
	oldDelivered := insertOrder(t, env, "delivered", "paid", "9876500003", 900)
	newCancelled := insertOrder(t, env, "cancelled", "pending", "9876500004", 5)

	res := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/orders", nil))
	res.ExpectStatus(t, http.StatusOK)

	var orders []listedOrder
	res.DecodeData(t, &orders)
	if len(orders) != 4 {
		t.Fatalf("orders = %d, want 4: %s", len(orders), res.Raw)
	}

	got := []string{orders[0].OrderNumber, orders[1].OrderNumber,
		orders[2].OrderNumber, orders[3].OrderNumber}
	want := []string{oldestOpen, newestOpen, oldDelivered, newCancelled}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("queue order = %v, want %v (unfulfilled first, then oldest)", got, want)
		}
	}
}

// TestAdminOrderQueueFiltersAndPaginates covers the WHERE builder and the
// page meta the admin table renders.
func TestAdminOrderQueueFiltersAndPaginates(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for i := 0; i < 3; i++ {
		insertOrder(t, env, "received", "pending", "9876500001", 100+i)
	}
	insertOrder(t, env, "printing", "paid", "9876500002", 50)
	insertOrder(t, env, "shipped", "paid", "9876500003", 20)

	cases := []struct {
		name      string
		query     string
		wantCount int
		wantTotal int
	}{
		{"no filter", "", 5, 5},
		{"status received", "?status=received", 3, 3},
		{"payment paid", "?paymentStatus=paid", 2, 2},
		{"both", "?status=printing&paymentStatus=paid", 1, 1},
		{"a status nothing is in", "?status=delivered", 0, 0},
		{"page one of two", "?limit=3", 3, 5},
		{"page two of two", "?limit=3&page=2", 2, 5},
		{"page past the end", "?limit=3&page=9", 0, 5},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/orders"+tc.query, nil))
			res.ExpectStatus(t, http.StatusOK)

			var orders []listedOrder
			res.DecodeData(t, &orders)
			if len(orders) != tc.wantCount {
				t.Errorf("rows = %d, want %d (body=%s)", len(orders), tc.wantCount, res.Raw)
			}

			var meta pageMeta
			if err := json.Unmarshal(res.Meta, &meta); err != nil {
				t.Fatalf("decode meta: %v (body=%s)", err, res.Raw)
			}
			if meta.Total != tc.wantTotal {
				t.Errorf("meta.total = %d, want %d", meta.Total, tc.wantTotal)
			}
			wantPages := 0
			if meta.Limit > 0 {
				wantPages = (tc.wantTotal + meta.Limit - 1) / meta.Limit
			}
			if meta.TotalPages != wantPages {
				t.Errorf("meta.totalPages = %d, want %d", meta.TotalPages, wantPages)
			}
		})
	}
}

// TestAdminOrderSearch covers both halves of the OR: an order number carries
// letters and is matched as typed, while a letterless search is normalised as
// a phone number first so "+91 98765 00001" finds the order it placed.
func TestAdminOrderSearch(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	target := insertOrder(t, env, "received", "pending", "9876500001", 100)
	insertOrder(t, env, "received", "pending", "9000000002", 90)

	cases := []struct {
		name      string
		q         string
		wantCount int
	}{
		{"full order number", target, 1},
		{"order number lowercased", lower(target), 1},
		{"order number fragment", "UTS-", 2},
		{"plain phone", "9876500001", 1},
		{"phone with country code and spaces", "+91 98765 00001", 1},
		{"phone with a leading zero", "09876500001", 1},
		{"phone tail", "0001", 1},
		{"nothing matches", "UTS-90000", 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := env.Do(t, admin.AsAdmin(http.MethodGet,
				"/api/v1/admin/orders?q="+urlQueryEscape(tc.q), nil))
			res.ExpectStatus(t, http.StatusOK)
			var orders []listedOrder
			res.DecodeData(t, &orders)
			if len(orders) != tc.wantCount {
				t.Errorf("q=%q matched %d orders, want %d (body=%s)",
					tc.q, len(orders), tc.wantCount, res.Raw)
			}
		})
	}
}

// TestAdminOrderListRejectsBadFilters: an unknown status is a caller bug and
// must be a 422, not an empty list that looks like "no such orders".
func TestAdminOrderListRejectsBadFilters(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for _, query := range []string{
		"?status=exploded",
		"?paymentStatus=maybe",
		"?limit=101",
		"?limit=-1",
	} {
		res := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/orders"+query, nil))
		res.ExpectStatus(t, http.StatusUnprocessableEntity)
		res.ExpectCode(t, "VALIDATION_FAILED")
	}
}

// TestAdminOrderDetailCarriesTheFullAddress: this is the pick-and-pack screen,
// so unlike the public tracking endpoint it must show where the parcel goes.
func TestAdminOrderDetailCarriesTheFullAddress(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	number, _ := seedTrackableOrder(t, env)
	row := env.OrderByNumber(t, number)

	res := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/orders/"+row.ID, nil))
	res.ExpectStatus(t, http.StatusOK)

	var body struct {
		Order struct {
			AddressLine1 string  `json:"addressLine1"`
			AddressLine2 *string `json:"addressLine2"`
			Email        *string `json:"email"`
		} `json:"order"`
	}
	res.DecodeData(t, &body)

	if body.Order.AddressLine1 == "" {
		t.Error("the admin order detail has no address: the packer cannot ship it")
	}
	if body.Order.AddressLine2 == nil {
		t.Error("addressLine2 is missing from the admin order detail")
	}
	if body.Order.Email == nil {
		t.Error("email is missing from the admin order detail")
	}
}

// TestAdminOrderDetailNotFound covers both shapes of a bad id: a well-formed
// uuid that matches nothing, and a string that is not a uuid at all. Both are
// 404 and neither may reach the database as a cast error.
func TestAdminOrderDetailNotFound(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for _, id := range []string{
		"11111111-1111-1111-1111-111111111111",
		"not-a-uuid",
		"11111111-1111-1111-1111-11111111111",
	} {
		res := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/orders/"+id, nil))
		res.ExpectStatus(t, http.StatusNotFound)
		res.ExpectCode(t, "NOT_FOUND")
	}
}

// TestPaymentMarkedPaidWritesAnEvent is the manual UPI confirmation. It must
// store the reference, leave the fulfilment status alone, and leave a trace:
// order_events is the only audit log here, so a payment change with no row
// would be invisible.
func TestPaymentMarkedPaidWritesAnEvent(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	id := seedOrderAt(t, env, "queued")

	// "paid" without a reference is refused: writing the reference down is
	// the closest a form can get to asking "did you actually look?".
	missingRef := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/orders/"+id+"/payment",
		map[string]any{"paymentStatus": "paid"}))
	missingRef.ExpectStatus(t, http.StatusUnprocessableEntity)
	missingRef.ExpectCode(t, "VALIDATION_FAILED")
	if missingRef.Error.Fields["paymentRef"] == "" {
		t.Errorf("no paymentRef field error: %s", missingRef.Raw)
	}

	res := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/orders/"+id+"/payment",
		map[string]any{"paymentStatus": "paid", "paymentRef": "UPI-9988776655"}))
	res.ExpectStatus(t, http.StatusOK)

	var status, paymentStatus string
	var ref *string
	if err := env.DB.Pool.QueryRow(context.Background(), `
		SELECT status, payment_status, payment_ref FROM orders WHERE id = $1`, id).
		Scan(&status, &paymentStatus, &ref); err != nil {
		t.Fatalf("read order: %v", err)
	}
	if paymentStatus != "paid" {
		t.Errorf("payment_status = %q, want %q", paymentStatus, "paid")
	}
	if status != "queued" {
		t.Errorf("status = %q, want it unchanged at %q", status, "queued")
	}
	if ref == nil || *ref != "UPI-9988776655" {
		t.Errorf("payment_ref = %v, want the UPI reference", ref)
	}

	// The event records the payment without pretending the order moved.
	var from, to string
	var note *string
	if err := env.DB.Pool.QueryRow(context.Background(), `
		SELECT from_status, to_status, note FROM order_events WHERE order_id = $1`, id).
		Scan(&from, &to, &note); err != nil {
		t.Fatalf("read event: %v", err)
	}
	if from != "queued" || to != "queued" {
		t.Errorf("event = %q -> %q, want queued -> queued", from, to)
	}
	if note == nil || !containsAll(*note, "paid", "UPI-9988776655") {
		t.Errorf("event note = %v, want it to name the status and the reference", note)
	}
}

// TestPaymentUpdateKeepsAnEarlierReference pins the COALESCE in the UPDATE: a
// later change that carries no reference must not erase the one the owner
// already recorded.
func TestPaymentUpdateKeepsAnEarlierReference(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	id := seedOrderAt(t, env, "received")

	env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/orders/"+id+"/payment",
		map[string]any{"paymentStatus": "paid", "paymentRef": "UPI-FIRST"})).
		ExpectStatus(t, http.StatusOK)

	env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/orders/"+id+"/payment",
		map[string]any{"paymentStatus": "refunded"})).
		ExpectStatus(t, http.StatusOK)

	var paymentStatus string
	var ref *string
	if err := env.DB.Pool.QueryRow(context.Background(), `
		SELECT payment_status, payment_ref FROM orders WHERE id = $1`, id).
		Scan(&paymentStatus, &ref); err != nil {
		t.Fatalf("read order: %v", err)
	}
	if paymentStatus != "refunded" {
		t.Errorf("payment_status = %q, want %q", paymentStatus, "refunded")
	}
	if ref == nil || *ref != "UPI-FIRST" {
		t.Errorf("payment_ref = %v, want it kept as UPI-FIRST", ref)
	}
	if n := env.CountRows(t, "order_events", "order_id = $1", id); n != 2 {
		t.Errorf("order_events = %d, want 2 (one per payment change)", n)
	}
}

// TestPaymentRejectsAnUnknownStatus keeps the CHECK constraint from ever
// being the thing that refuses a request.
func TestPaymentRejectsAnUnknownStatus(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	id := seedOrderAt(t, env, "received")

	res := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/orders/"+id+"/payment",
		map[string]any{"paymentStatus": "half-paid", "paymentRef": "X"}))
	res.ExpectStatus(t, http.StatusUnprocessableEntity)
	res.ExpectCode(t, "VALIDATION_FAILED")

	if n := env.CountRows(t, "order_events", "order_id = $1", id); n != 0 {
		t.Errorf("order_events = %d, want 0", n)
	}
}

// TestAdminNoteIsNotAnEvent: a note is not a transition, so the timeline must
// stay readable and the note must round-trip, including being cleared.
func TestAdminNoteIsNotAnEvent(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	id := seedOrderAt(t, env, "received")

	set := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/orders/"+id+"/note",
		map[string]any{"note": "Customer wants it before Diwali"}))
	set.ExpectStatus(t, http.StatusOK)

	var note *string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT admin_note FROM orders WHERE id = $1`, id).Scan(&note); err != nil {
		t.Fatalf("read note: %v", err)
	}
	if note == nil || *note != "Customer wants it before Diwali" {
		t.Errorf("admin_note = %v, want the note that was posted", note)
	}
	if n := env.CountRows(t, "order_events", "order_id = $1", id); n != 0 {
		t.Errorf("order_events = %d, want 0: a note is not a transition", n)
	}

	// An empty note clears the column rather than storing "".
	cleared := env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/orders/"+id+"/note", map[string]any{"note": ""}))
	cleared.ExpectStatus(t, http.StatusOK)
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT admin_note FROM orders WHERE id = $1`, id).Scan(&note); err != nil {
		t.Fatalf("read note: %v", err)
	}
	if note != nil {
		t.Errorf("admin_note = %q, want null", *note)
	}

	// The internal note must never reach the public tracking page.
	env.Do(t, admin.AsAdmin(http.MethodPatch,
		"/api/v1/admin/orders/"+id+"/note", map[string]any{"note": "INTERNAL ONLY"})).
		ExpectStatus(t, http.StatusOK)
	var number string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT order_number FROM orders WHERE id = $1`, id).Scan(&number); err != nil {
		t.Fatalf("read order number: %v", err)
	}
	public := env.Do(t, testsupport.Request{
		Method: http.MethodGet, Path: trackPath(number, "9876543210")})
	public.ExpectStatus(t, http.StatusOK)
	if containsAll(string(public.Raw), "INTERNAL ONLY") {
		t.Errorf("the admin note reached the public tracking page: %s", public.Raw)
	}
}
