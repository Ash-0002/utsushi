package integration

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

type dashboardBody struct {
	OrdersByStatus       map[string]int `json:"ordersByStatus"`
	RevenueTodayPaise    int            `json:"revenueTodayPaise"`
	RevenueThisWeekPaise int            `json:"revenueThisWeekPaise"`
	NewQuoteCount        int            `json:"newQuoteCount"`
	OldestUnfulfilled    []struct {
		OrderNumber   string `json:"orderNumber"`
		CustomerName  string `json:"customerName"`
		PhoneLast4    string `json:"phoneLast4"`
		Status        string `json:"status"`
		PaymentStatus string `json:"paymentStatus"`
		TotalPaise    int    `json:"totalPaise"`
		ItemCount     int    `json:"itemCount"`
	} `json:"oldestUnfulfilled"`
	LowAvailability []struct {
		ProductName string `json:"productName"`
		ColourName  string `json:"colourName"`
	} `json:"lowAvailability"`
}

func fetchDashboard(t *testing.T, env *testsupport.Env, admin *testsupport.AdminSession) (*testsupport.Response, dashboardBody) {
	t.Helper()
	res := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/dashboard", nil))
	res.ExpectStatus(t, http.StatusOK)
	var body dashboardBody
	res.DecodeData(t, &body)
	return res, body
}

// TestDashboardOnAnEmptyDatabase is the NULL-versus-zero test.
//
// Revenue is a SUM ... FILTER aggregate. Over an empty set a SUM returns NULL,
// and a NULL scanned into a Go int is an error, not a zero. The COALESCE in
// the query is the only thing standing between a brand new shop and a 500 on
// the first admin page load, so it is tested with nothing in the database at
// all.
func TestDashboardOnAnEmptyDatabase(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	_, body := fetchDashboard(t, env, admin)

	if body.RevenueTodayPaise != 0 || body.RevenueThisWeekPaise != 0 {
		t.Errorf("revenue on an empty shop = (%d, %d), want (0, 0)",
			body.RevenueTodayPaise, body.RevenueThisWeekPaise)
	}
	if body.NewQuoteCount != 0 {
		t.Errorf("newQuoteCount = %d, want 0", body.NewQuoteCount)
	}
	// Every status must be present with a zero so the widget keeps its shape
	// as the shop empties.
	for _, status := range allStatuses {
		if _, ok := body.OrdersByStatus[status]; !ok {
			t.Errorf("ordersByStatus is missing %q", status)
		}
	}
	if len(body.OrdersByStatus) != len(allStatuses) {
		t.Errorf("ordersByStatus has %d keys, want %d: %v",
			len(body.OrdersByStatus), len(allStatuses), body.OrdersByStatus)
	}
	if body.OldestUnfulfilled == nil {
		t.Error("oldestUnfulfilled is null, want an empty array")
	}
	if body.LowAvailability == nil {
		t.Error("lowAvailability is null, want an empty array")
	}
}

// insertPaidOrder writes a paid order at an explicit created_at, which is the
// only way to test a day boundary without waiting for midnight.
func insertPaidOrder(t *testing.T, env *testsupport.Env, createdAtSQL string, totalPaise int) {
	t.Helper()
	// createdAtSQL is a SQL expression written by this test file, never by a
	// request. Amounts and statuses are still bind parameters.
	q := `
		INSERT INTO orders
		    (customer_name, phone, address_line1, city, state, pincode,
		     subtotal_paise, shipping_paise, total_paise,
		     payment_status, created_at)
		VALUES ('Paid Buyer','9876543210','1 Test Road','Noida','UP','201301',
		        $1, 0, $1, 'paid', ` + createdAtSQL + `)`
	if _, err := env.DB.Pool.Exec(context.Background(), q, totalPaise); err != nil {
		t.Fatalf("insert paid order at %s: %v", createdAtSQL, err)
	}
}

// istDayStart is an independent formulation of "midnight today in Asia/Kolkata,
// as an instant". The repository computes the same thing with
// date_trunc('day', now() AT TIME ZONE zone) AT TIME ZONE zone; this one goes
// through ::date instead, so the two agreeing is evidence rather than a
// tautology.
const istDayStart = `((timezone('Asia/Kolkata', now())::date)::timestamp AT TIME ZONE 'Asia/Kolkata')`

const istWeekStart = `((date_trunc('week', timezone('Asia/Kolkata', now()))::timestamp) AT TIME ZONE 'Asia/Kolkata')`

// TestDashboardRevenueUsesTheKolkataDayBoundary is the AT TIME ZONE test.
//
// The shop is in Noida, so "today's revenue" means today in Noida. IST is
// UTC+5:30, which means an order placed at 19:00 UTC belongs to tomorrow's
// takings. A query that truncated the day in UTC would put it in today's, and
// the owner would reconcile the till against the wrong number every evening.
func TestDashboardRevenueUsesTheKolkataDayBoundary(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	// One minute inside today (IST) and one minute before it.
	insertPaidOrder(t, env, istDayStart+` + interval '1 minute'`, 10000)
	insertPaidOrder(t, env, istDayStart+` - interval '1 minute'`, 70000)
	// Well inside today, to prove the sum adds rather than replaces.
	insertPaidOrder(t, env, istDayStart+` + interval '2 hours'`, 5000)
	// Before this IST week began: in neither window.
	insertPaidOrder(t, env, istWeekStart+` - interval '1 minute'`, 900000)
	// An unpaid order of a large amount, which must count for nothing.
	if _, err := env.DB.Pool.Exec(context.Background(), `
		INSERT INTO orders
		    (customer_name, phone, address_line1, city, state, pincode,
		     subtotal_paise, shipping_paise, total_paise, payment_status, created_at)
		VALUES ('Hopeful','9876543210','1 Test Road','Noida','UP','201301',
		        5000000, 0, 5000000, 'pending', `+istDayStart+` + interval '3 hours')`); err != nil {
		t.Fatalf("insert pending order: %v", err)
	}

	_, body := fetchDashboard(t, env, admin)

	wantToday := 15000 // 10000 + 5000
	if body.RevenueTodayPaise != wantToday {
		t.Errorf("revenueTodayPaise = %d, want %d: the day boundary is not Asia/Kolkata midnight, or an unpaid order was counted",
			body.RevenueTodayPaise, wantToday)
	}

	// The week figure has to include everything from this IST week, which is
	// today's two orders plus the one a minute before today began — unless
	// today happens to be the first day of the week, in which case that
	// order fell into last week. Ask the database which case this is rather
	// than guessing.
	var yesterdayIsSameWeek bool
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT `+istDayStart+` - interval '1 minute' >= `+istWeekStart).
		Scan(&yesterdayIsSameWeek); err != nil {
		t.Fatalf("compare week boundary: %v", err)
	}
	wantWeek := wantToday
	if yesterdayIsSameWeek {
		wantWeek += 70000
	}
	if body.RevenueThisWeekPaise != wantWeek {
		t.Errorf("revenueThisWeekPaise = %d, want %d (minute-before-today in this week: %v)",
			body.RevenueThisWeekPaise, wantWeek, yesterdayIsSameWeek)
	}
}

// TestDashboardRevenueIgnoresUnpaidOrdersEntirely: with paid rows present but
// none of them in today's window, the FILTER aggregate is again empty and must
// still render as zero.
func TestDashboardRevenueZeroWhenNothingIsRecent(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	insertPaidOrder(t, env, istWeekStart+` - interval '8 days'`, 250000)

	_, body := fetchDashboard(t, env, admin)
	if body.RevenueTodayPaise != 0 {
		t.Errorf("revenueTodayPaise = %d, want 0", body.RevenueTodayPaise)
	}
	if body.RevenueThisWeekPaise != 0 {
		t.Errorf("revenueThisWeekPaise = %d, want 0", body.RevenueThisWeekPaise)
	}
}

// TestDashboardQueueMasksThePhoneNumber checks right(o.phone, 4): the widget
// needs enough to match a customer and nothing more, and the full number must
// not be anywhere in the response bytes.
func TestDashboardQueueMasksThePhoneNumber(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	cases := []struct {
		phone     string
		wantLast4 string
	}{
		{"9876543210", "3210"},
		{"919876500007", "0007"},    // 12 digits, as a country code would give
		{"911234567890123", "0123"}, // 15 digits, the constraint's upper bound
	}

	for i, tc := range cases {
		if _, err := env.DB.Pool.Exec(context.Background(), `
			INSERT INTO orders
			    (customer_name, phone, address_line1, city, state, pincode,
			     subtotal_paise, shipping_paise, total_paise, status, created_at)
			VALUES ($1, $2, '1 Test Road','Noida','UP','201301',
			        10000, 0, 10000, 'received', now() - make_interval(mins => $3))`,
			"Queue Buyer", tc.phone, 60-i); err != nil {
			t.Fatalf("insert queued order: %v", err)
		}
	}

	res, body := fetchDashboard(t, env, admin)
	if len(body.OldestUnfulfilled) != len(cases) {
		t.Fatalf("oldestUnfulfilled = %d, want %d: %s",
			len(body.OldestUnfulfilled), len(cases), res.Raw)
	}

	// Oldest first: the loop above inserted the first case furthest in the past.
	for i, tc := range cases {
		got := body.OldestUnfulfilled[i].PhoneLast4
		if got != tc.wantLast4 {
			t.Errorf("phone %s: phoneLast4 = %q, want %q", tc.phone, got, tc.wantLast4)
		}
		if len(got) > 4 {
			t.Errorf("phone %s: phoneLast4 is %d characters, want at most 4", tc.phone, len(got))
		}
	}
	for _, tc := range cases {
		if bytes.Contains(res.Raw, []byte(tc.phone)) {
			t.Errorf("the dashboard carries the full phone number %s", tc.phone)
		}
	}
	// No address or email on this screen either.
	if bytes.Contains(res.Raw, []byte("1 Test Road")) {
		t.Error("the dashboard carries a delivery address")
	}
}

// TestDashboardQueueExcludesFinishedOrders and counts the items on each row,
// which is a correlated subquery rather than a join.
func TestDashboardQueueCountsAndFilters(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	// Two live products so the queued order has two item rows.
	a := env.SeedProduct(t, testsupport.ProductSpec{Slug: "queue-a", PricePaise: 10000})
	b := env.SeedProduct(t, testsupport.ProductSpec{Slug: "queue-b", PricePaise: 20000})

	created := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/orders",
		Body: testsupport.CheckoutBody(
			testsupport.Line(a.ID, a.Variants["Bone"], 1),
			testsupport.Line(b.ID, b.Variants["Bone"], 3)),
	})
	created.ExpectStatus(t, http.StatusCreated)

	// A delivered and a cancelled order: finished work, off the queue.
	for _, status := range []string{"delivered", "cancelled"} {
		seedOrderAt(t, env, status)
	}

	_, body := fetchDashboard(t, env, admin)

	if len(body.OldestUnfulfilled) != 1 {
		t.Fatalf("oldestUnfulfilled = %d, want 1 (delivered and cancelled are finished)",
			len(body.OldestUnfulfilled))
	}
	if got := body.OldestUnfulfilled[0].ItemCount; got != 2 {
		t.Errorf("itemCount = %d, want 2 (two lines, not four units)", got)
	}
	if body.OrdersByStatus["delivered"] != 1 || body.OrdersByStatus["cancelled"] != 1 {
		t.Errorf("ordersByStatus = %v, want one delivered and one cancelled", body.OrdersByStatus)
	}
	if body.OrdersByStatus["received"] != 1 {
		t.Errorf("ordersByStatus[received] = %d, want 1", body.OrdersByStatus["received"])
	}
}

// TestDashboardLowAvailabilityListsOnlyLiveProducts: the reorder-filament list
// must not name a colour on a draft or withdrawn product, because there is
// nothing to reorder it for.
func TestDashboardLowAvailabilityListsOnlyLiveProducts(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "live-cup", Name: "Live cup", Status: "active",
		Variants: []testsupport.VariantSpec{
			{ColourName: "Bone", IsAvailable: true},
			{ColourName: "Slate", IsAvailable: false},
		},
	})
	env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "draft-cup", Name: "Draft cup", Status: "draft",
		Variants: []testsupport.VariantSpec{
			{ColourName: "Cyan", IsAvailable: false},
		},
	})
	withdrawn := env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "gone-cup", Name: "Gone cup", Status: "active",
		Variants: []testsupport.VariantSpec{
			{ColourName: "Amber", IsAvailable: false},
		},
	})
	if _, err := env.DB.Pool.Exec(context.Background(),
		`UPDATE products SET deleted_at = now() WHERE id = $1`, withdrawn.ID); err != nil {
		t.Fatalf("withdraw product: %v", err)
	}

	_, body := fetchDashboard(t, env, admin)

	if len(body.LowAvailability) != 1 {
		t.Fatalf("lowAvailability = %d, want 1: %v", len(body.LowAvailability), body.LowAvailability)
	}
	if body.LowAvailability[0].ColourName != "Slate" {
		t.Errorf("lowAvailability colour = %q, want %q",
			body.LowAvailability[0].ColourName, "Slate")
	}
}

// TestDashboardCountsNewQuotes only, not quoted or declined ones.
func TestDashboardCountsNewQuotesOnly(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	for _, status := range []string{"new", "new", "quoted", "declined"} {
		if _, err := env.DB.Pool.Exec(context.Background(), `
			INSERT INTO quote_requests (name, phone, description, status)
			VALUES ('Quoter','9876543210','A bracket', $1)`, status); err != nil {
			t.Fatalf("insert quote: %v", err)
		}
	}

	_, body := fetchDashboard(t, env, admin)
	if body.NewQuoteCount != 2 {
		t.Errorf("newQuoteCount = %d, want 2", body.NewQuoteCount)
	}
}

// TestDashboardRequiresAuthentication keeps the admin home screen private.
func TestDashboardRequiresAuthentication(t *testing.T) {
	env := testsupport.NewEnv(t)
	res := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/admin/dashboard"})
	res.ExpectStatus(t, http.StatusUnauthorized)
}
