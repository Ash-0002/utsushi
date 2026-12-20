package integration

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

type promoFixture struct {
	env     *testsupport.Env
	admin   *testsupport.AdminSession
	product testsupport.SeededProduct
}

func newPromoFixture(t *testing.T, price int) *promoFixture {
	t.Helper()
	env := testsupport.NewEnv(t)
	env.SetSettings(t, map[string]string{
		"flat_shipping_paise":           "6000",
		"free_shipping_threshold_paise": "100000",
		"accepting_orders":              "true",
		"whatsapp_number":               "919999999999",
	})
	return &promoFixture{
		env:   env,
		admin: env.LoginAdmin(t, "owner@example.com"),
		product: env.SeedProduct(t, testsupport.ProductSpec{
			Slug: "promo-item", PricePaise: price,
		}),
	}
}

func (f *promoFixture) createPromo(t *testing.T, body map[string]any) string {
	t.Helper()
	res := f.env.Do(t, f.admin.AsAdmin(http.MethodPost, "/api/v1/admin/promos", body))
	res.ExpectStatus(t, http.StatusCreated)
	var p struct {
		ID string `json:"id"`
	}
	res.DecodeData(t, &p)
	return p.ID
}

func (f *promoFixture) order(t *testing.T, phone, code string, qty int) *testsupport.Response {
	t.Helper()
	body := testsupport.CheckoutBody(testsupport.Line(f.product.ID, f.product.Variants["Bone"], qty))
	body["customer"].(map[string]any)["phone"] = phone
	if code != "" {
		body["promoCode"] = code
	}
	return f.env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/orders", Body: body})
}

type promoOrderOut struct {
	OrderNumber   string  `json:"orderNumber"`
	SubtotalPaise int     `json:"subtotalPaise"`
	DiscountPaise int     `json:"discountPaise"`
	ShippingPaise int     `json:"shippingPaise"`
	TotalPaise    int     `json:"totalPaise"`
	PromoCode     *string `json:"promoCode"`
	WhatsAppURL   string  `json:"whatsappUrl"`
}

func usedCount(t *testing.T, env *testsupport.Env, code string) int {
	t.Helper()
	var n int
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT used_count FROM promo_codes WHERE code = $1`, code).Scan(&n); err != nil {
		t.Fatalf("read used_count: %v", err)
	}
	return n
}

// The happy path, with every number worked out by hand and read back from the
// table rather than from the response.
func TestPromoDiscountIsAppliedAndStored(t *testing.T) {
	f := newPromoFixture(t, 50000) // Rs 500 each
	f.createPromo(t, map[string]any{"code": "welcome10", "kind": "percent", "value": 10})

	res := f.order(t, "9876543210", " welcome10 ", 1) // typed lower case with spaces
	res.ExpectStatus(t, http.StatusCreated)
	var o promoOrderOut
	res.DecodeData(t, &o)

	// 10% of 50000 = 5000. Subtotal 50000 - 5000 = 45000 < 100000, so shipping 6000.
	if o.SubtotalPaise != 50000 || o.DiscountPaise != 5000 || o.ShippingPaise != 6000 || o.TotalPaise != 51000 {
		t.Fatalf("response amounts = %+v", o)
	}
	if o.PromoCode == nil || *o.PromoCode != "WELCOME10" {
		t.Fatalf("promoCode = %v", o.PromoCode)
	}

	var sub, disc, ship, total int
	var code *string
	if err := f.env.DB.Pool.QueryRow(context.Background(), `
		SELECT subtotal_paise, discount_paise, shipping_paise, total_paise, promo_code
		  FROM orders WHERE order_number = $1`, o.OrderNumber).Scan(&sub, &disc, &ship, &total, &code); err != nil {
		t.Fatal(err)
	}
	if sub != 50000 || disc != 5000 || ship != 6000 || total != 51000 || code == nil || *code != "WELCOME10" {
		t.Fatalf("stored = %d %d %d %d %v", sub, disc, ship, total, code)
	}
	if usedCount(t, f.env, "WELCOME10") != 1 {
		t.Fatal("used_count should be 1")
	}
	if f.env.CountRows(t, "promo_redemptions", "") != 1 {
		t.Fatal("expected one redemption row")
	}
	// The WhatsApp hand-off must show the discount the customer was promised.
	if !containsAll(o.WhatsAppURL, urlQueryEscape("Discount (WELCOME10): -Rs 50")) {
		t.Fatalf("whatsapp text has no discount line: %s", o.WhatsAppURL)
	}
}

// The browser can claim any discount it likes; the order must not read it.
func TestOrderIgnoresClientSuppliedDiscount(t *testing.T) {
	f := newPromoFixture(t, 50000)
	body := testsupport.CheckoutBody(testsupport.Line(f.product.ID, f.product.Variants["Bone"], 1))
	body["discountPaise"] = 49999
	body["totalPaise"] = 1
	res := f.env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/orders", Body: body})
	res.ExpectStatus(t, http.StatusCreated)
	var o promoOrderOut
	res.DecodeData(t, &o)
	if o.DiscountPaise != 0 || o.TotalPaise != 56000 {
		t.Fatalf("a client-supplied discount was honoured: %+v", o)
	}
}

// Free shipping is judged on what is left after the discount.
func TestFreeShippingIsJudgedAfterDiscount(t *testing.T) {
	f := newPromoFixture(t, 100000) // exactly on the Rs 1,000 bar
	f.createPromo(t, map[string]any{"code": "SAVE200", "kind": "flat", "value": 20000})

	plain := f.order(t, "9000000001", "", 1)
	plain.ExpectStatus(t, http.StatusCreated)
	var a promoOrderOut
	plain.DecodeData(t, &a)
	if a.ShippingPaise != 0 || a.TotalPaise != 100000 {
		t.Fatalf("without a code: %+v", a)
	}

	res := f.order(t, "9000000002", "SAVE200", 1)
	res.ExpectStatus(t, http.StatusCreated)
	var b promoOrderOut
	res.DecodeData(t, &b)
	// 100000 - 20000 = 80000, below the bar, so Rs 60 shipping: total 86000.
	if b.DiscountPaise != 20000 || b.ShippingPaise != 6000 || b.TotalPaise != 86000 {
		t.Fatalf("with a code: %+v", b)
	}
}

func TestPromoRulesAndMessages(t *testing.T) {
	f := newPromoFixture(t, 50000)
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	f.createPromo(t, map[string]any{"code": "EXPIRED", "kind": "flat", "value": 1000,
		"startsAt": time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339), "expiresAt": past})
	f.createPromo(t, map[string]any{"code": "SOON", "kind": "flat", "value": 1000, "startsAt": future})
	f.createPromo(t, map[string]any{"code": "OFF", "kind": "flat", "value": 1000, "isActive": false})
	f.createPromo(t, map[string]any{"code": "BIG", "kind": "flat", "value": 1000, "minSubtotalPaise": 200000})

	preview := func(code string, subtotal int) *testsupport.Response {
		return f.env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/promo/preview",
			Body: map[string]any{"code": code, "subtotalPaise": subtotal}})
	}

	cases := []struct {
		code     string
		subtotal int
		want     string
	}{
		{"EXPIRED", 50000, "That code has expired."},
		{"SOON", 50000, "That code isn't valid."}, // not started: same answer as unknown
		{"OFF", 50000, "That code isn't valid."},  // switched off: same answer as unknown
		{"NOSUCH", 50000, "That code isn't valid."},
		{"a b", 50000, "That code isn't valid."},
		// Rs 50 basket against a Rs 2,000 minimum: Rs 1,950 short.
		{"BIG", 5000, "Add ₹1950 more to use this code."},
	}
	for _, c := range cases {
		res := preview(c.code, c.subtotal)
		res.ExpectStatus(t, http.StatusUnprocessableEntity)
		if got := res.Error.Fields["promoCode"]; got != c.want {
			t.Errorf("%s: message = %q, want %q", c.code, got, c.want)
		}
	}

	// An unusable code must also stop a real order, and must write nothing.
	for _, code := range []string{"EXPIRED", "SOON", "OFF", "NOSUCH"} {
		res := f.order(t, "9111111111", code, 1)
		res.ExpectStatus(t, http.StatusUnprocessableEntity)
		if res.Error.Fields["promoCode"] == "" {
			t.Errorf("%s: order refusal did not name promoCode: %s", code, res.Raw)
		}
	}
	if n := f.env.CountRows(t, "orders", ""); n != 0 {
		t.Fatalf("refused promo orders left %d order rows", n)
	}
}

func TestPromoPreviewMatchesTheOrder(t *testing.T) {
	f := newPromoFixture(t, 129900)
	f.createPromo(t, map[string]any{"code": "CAPPED", "kind": "percent", "value": 20, "maxDiscountPaise": 10000})

	res := f.env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/promo/preview",
		Body: map[string]any{"code": "capped", "subtotalPaise": 129900}})
	res.ExpectStatus(t, http.StatusOK)
	var pv struct {
		Code          string `json:"code"`
		DiscountPaise int    `json:"discountPaise"`
	}
	res.DecodeData(t, &pv)

	ord := f.order(t, "9222222222", "CAPPED", 1)
	ord.ExpectStatus(t, http.StatusCreated)
	var o promoOrderOut
	ord.DecodeData(t, &o)

	// 20% of 129900 = 25980, capped at 10000.
	if pv.DiscountPaise != 10000 || o.DiscountPaise != pv.DiscountPaise {
		t.Fatalf("preview %d vs order %d, want both 10000", pv.DiscountPaise, o.DiscountPaise)
	}
}

func TestPromoOnePerPhone(t *testing.T) {
	f := newPromoFixture(t, 50000)
	f.createPromo(t, map[string]any{"code": "ONCE", "kind": "flat", "value": 5000})

	f.order(t, "9333333333", "ONCE", 1).ExpectStatus(t, http.StatusCreated)

	again := f.order(t, "9333333333", "ONCE", 1)
	again.ExpectStatus(t, http.StatusUnprocessableEntity)
	if again.Error.Fields["promoCode"] == "" {
		t.Fatalf("second use did not name promoCode: %s", again.Raw)
	}
	if usedCount(t, f.env, "ONCE") != 1 {
		t.Fatal("a refused second order still used up the code")
	}

	// The preview knows too, once the phone is supplied.
	pv := f.env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/promo/preview",
		Body: map[string]any{"code": "ONCE", "subtotalPaise": 50000, "phone": "+91 93333 33333"}})
	pv.ExpectStatus(t, http.StatusUnprocessableEntity)

	// A different phone is fine.
	f.order(t, "9444444444", "ONCE", 1).ExpectStatus(t, http.StatusCreated)
}

// Twenty customers race for a code with five uses. Exactly five must win.
func TestPromoMaxUsesHoldsUnderConcurrency(t *testing.T) {
	f := newPromoFixture(t, 50000)
	f.createPromo(t, map[string]any{"code": "FIVE", "kind": "flat", "value": 5000, "maxUses": 5})

	const n = 20
	var wg sync.WaitGroup
	statuses := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			phone := "98" + itoa(10000000+i)
			statuses[i] = f.order(t, phone, "FIVE", 1).Status
		}(i)
	}
	wg.Wait()

	won := 0
	for _, s := range statuses {
		switch s {
		case http.StatusCreated:
			won++
		case http.StatusUnprocessableEntity:
		default:
			t.Errorf("unexpected status %d", s)
		}
	}
	if won != 5 {
		t.Fatalf("%d orders won a code with 5 uses (statuses %v)", won, statuses)
	}
	if got := usedCount(t, f.env, "FIVE"); got != 5 {
		t.Fatalf("used_count = %d, want 5", got)
	}
	if got := f.env.CountRows(t, "orders", "promo_code = 'FIVE'"); got != 5 {
		t.Fatalf("%d orders carry the code, want 5", got)
	}
	if got := f.env.CountRows(t, "orders", ""); got != 5 {
		t.Fatalf("%d orders exist: a losing order must not be written", got)
	}
}

// Two parallel orders from one phone for a one-per-phone code: one wins.
func TestPromoOnePerPhoneHoldsUnderConcurrency(t *testing.T) {
	f := newPromoFixture(t, 50000)
	f.createPromo(t, map[string]any{"code": "SOLO", "kind": "flat", "value": 5000})

	const n = 8
	var wg sync.WaitGroup
	statuses := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			statuses[i] = f.order(t, "9555555555", "SOLO", 1).Status
		}(i)
	}
	wg.Wait()
	won := 0
	for _, s := range statuses {
		if s == http.StatusCreated {
			won++
		}
	}
	if won != 1 || usedCount(t, f.env, "SOLO") != 1 || f.env.CountRows(t, "orders", "") != 1 {
		t.Fatalf("won=%d used=%d orders=%d statuses=%v", won, usedCount(t, f.env, "SOLO"),
			f.env.CountRows(t, "orders", ""), statuses)
	}
}

// Cancelling an order gives its use back, but the order keeps its record.
func TestCancellingAnOrderReleasesThePromo(t *testing.T) {
	f := newPromoFixture(t, 50000)
	f.createPromo(t, map[string]any{"code": "LIMITED", "kind": "flat", "value": 5000, "maxUses": 1})

	res := f.order(t, "9666666666", "LIMITED", 1)
	res.ExpectStatus(t, http.StatusCreated)
	var o promoOrderOut
	res.DecodeData(t, &o)

	// Used up: someone else is refused.
	f.order(t, "9777777777", "LIMITED", 1).ExpectStatus(t, http.StatusUnprocessableEntity)

	row := f.env.OrderByNumber(t, o.OrderNumber)
	f.env.Do(t, f.admin.AsAdmin(http.MethodPatch, "/api/v1/admin/orders/"+row.ID+"/status",
		map[string]any{"to": "cancelled", "note": "customer changed their mind"})).
		ExpectStatus(t, http.StatusOK)

	if got := usedCount(t, f.env, "LIMITED"); got != 0 {
		t.Fatalf("used_count after cancel = %d, want 0", got)
	}
	if got := f.env.CountRows(t, "promo_redemptions", ""); got != 0 {
		t.Fatalf("redemption rows after cancel = %d, want 0", got)
	}
	var disc int
	var code *string
	if err := f.env.DB.Pool.QueryRow(context.Background(),
		`SELECT discount_paise, promo_code FROM orders WHERE id = $1`, row.ID).Scan(&disc, &code); err != nil {
		t.Fatal(err)
	}
	if disc != 5000 || code == nil || *code != "LIMITED" {
		t.Fatalf("the cancelled order lost its record: %d %v", disc, code)
	}

	// And the code can be used again, by the same phone too.
	f.order(t, "9666666666", "LIMITED", 1).ExpectStatus(t, http.StatusCreated)
}

// The database itself refuses an order whose money does not add up.
func TestDatabaseRefusesInconsistentDiscountTotals(t *testing.T) {
	f := newPromoFixture(t, 50000)
	insert := func(sub, disc, ship, total int) error {
		_, err := f.env.DB.Pool.Exec(context.Background(), `
			INSERT INTO orders (customer_name, phone, address_line1, city, state, pincode,
			                    subtotal_paise, discount_paise, shipping_paise, total_paise)
			VALUES ('X','9876543210','1 Road','Noida','UP','201301',$1,$2,$3,$4)`, sub, disc, ship, total)
		return err
	}
	if err := insert(50000, 5000, 6000, 51000); err != nil {
		t.Fatalf("a consistent order was refused: %v", err)
	}
	if err := insert(50000, 5000, 6000, 56000); err == nil {
		t.Error("total ignoring the discount should be refused")
	}
	if err := insert(50000, 60000, 6000, -4000); err == nil {
		t.Error("a discount above the subtotal should be refused")
	}
}

func TestAdminPromoCrudAndValidation(t *testing.T) {
	f := newPromoFixture(t, 50000)

	bad := f.env.Do(t, f.admin.AsAdmin(http.MethodPost, "/api/v1/admin/promos",
		map[string]any{"code": "x", "kind": "percent", "value": 150}))
	bad.ExpectStatus(t, http.StatusUnprocessableEntity)
	if bad.Error.Fields["code"] == "" || bad.Error.Fields["value"] == "" {
		t.Fatalf("fields = %v", bad.Error.Fields)
	}

	id := f.createPromo(t, map[string]any{"code": "dup1", "kind": "percent", "value": 5, "maxUses": 3})
	dup := f.env.Do(t, f.admin.AsAdmin(http.MethodPost, "/api/v1/admin/promos",
		map[string]any{"code": "DUP1", "kind": "percent", "value": 5}))
	dup.ExpectStatus(t, http.StatusUnprocessableEntity)

	// null clears the limit; absent leaves it alone.
	f.env.Do(t, f.admin.AsAdmin(http.MethodPatch, "/api/v1/admin/promos/"+id,
		map[string]any{"isActive": false})).ExpectStatus(t, http.StatusOK)
	var maxUses *int
	f.env.DB.Pool.QueryRow(context.Background(), `SELECT max_uses FROM promo_codes WHERE id=$1`, id).Scan(&maxUses)
	if maxUses == nil || *maxUses != 3 {
		t.Fatalf("an absent key changed max_uses: %v", maxUses)
	}
	f.env.Do(t, f.admin.AsAdmin(http.MethodPatch, "/api/v1/admin/promos/"+id,
		`{"maxUses": null}`)).ExpectStatus(t, http.StatusOK)
	f.env.DB.Pool.QueryRow(context.Background(), `SELECT max_uses FROM promo_codes WHERE id=$1`, id).Scan(&maxUses)
	if maxUses != nil {
		t.Fatalf("null did not clear max_uses: %v", *maxUses)
	}

	// A code that orders have used cannot be deleted, only switched off.
	used := f.createPromo(t, map[string]any{"code": "USED", "kind": "flat", "value": 5000})
	f.order(t, "9888888888", "USED", 1).ExpectStatus(t, http.StatusCreated)
	f.env.Do(t, f.admin.AsAdmin(http.MethodDelete, "/api/v1/admin/promos/"+used, nil)).
		ExpectStatus(t, http.StatusConflict)
	f.env.Do(t, f.admin.AsAdmin(http.MethodDelete, "/api/v1/admin/promos/"+id, nil)).
		ExpectStatus(t, http.StatusOK)

	// Max uses cannot drop below what has been used: 1 use, so 1 is fine
	// and the check is exercised by making a second use first.
	f.env.Do(t, f.admin.AsAdmin(http.MethodPatch, "/api/v1/admin/promos/"+used,
		map[string]any{"onePerPhone": false})).ExpectStatus(t, http.StatusOK)
	f.order(t, "9888888899", "USED", 1).ExpectStatus(t, http.StatusCreated) // 2 uses now
	low := f.env.Do(t, f.admin.AsAdmin(http.MethodPatch, "/api/v1/admin/promos/"+used,
		map[string]any{"maxUses": 1}))
	low.ExpectStatus(t, http.StatusUnprocessableEntity)
	if low.Error.Fields["maxUses"] == "" {
		t.Fatalf("fields = %v", low.Error.Fields)
	}
}

func TestPromoAndInstagramAdminRoutesNeedLogin(t *testing.T) {
	env := testsupport.NewEnv(t)
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/admin/promos"},
		{http.MethodPost, "/api/v1/admin/promos"},
		{http.MethodPatch, "/api/v1/admin/promos/00000000-0000-0000-0000-000000000000"},
		{http.MethodDelete, "/api/v1/admin/promos/00000000-0000-0000-0000-000000000000"},
		{http.MethodGet, "/api/v1/admin/instagram"},
		{http.MethodPost, "/api/v1/admin/instagram"},
		{http.MethodPatch, "/api/v1/admin/instagram/00000000-0000-0000-0000-000000000000"},
		{http.MethodDelete, "/api/v1/admin/instagram/00000000-0000-0000-0000-000000000000"},
	} {
		env.Do(t, testsupport.Request{Method: r.method, Path: r.path, Body: map[string]any{}}).
			ExpectStatus(t, http.StatusUnauthorized)
	}
}

func TestInstagramStripAdminAndPublic(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")

	add := func(img, link string, extra map[string]any) *testsupport.Response {
		body := map[string]any{"imageUrl": img, "linkUrl": link}
		for k, v := range extra {
			body[k] = v
		}
		return env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/instagram", body))
	}

	// Hostile or malformed links never get stored.
	for _, link := range []string{"javascript:alert(1)", "https://evil.example/x", "http://www.instagram.com/p/x"} {
		r := add("/reels/a.webp", link, nil)
		r.ExpectStatus(t, http.StatusUnprocessableEntity)
		if r.Error.Fields["linkUrl"] == "" {
			t.Errorf("%q: no linkUrl message", link)
		}
	}
	if n := env.CountRows(t, "instagram_posts", ""); n != 0 {
		t.Fatalf("%d rows stored from refused requests", n)
	}

	first := add("/reels/a.webp", "https://www.instagram.com/reel/AAA/", map[string]any{"caption": "First"})
	first.ExpectStatus(t, http.StatusCreated)
	var p1 struct {
		ID string `json:"id"`
	}
	first.DecodeData(t, &p1)
	add("https://pub.r2.dev/social/2026/12/b.webp", "https://www.instagram.com/p/BBB/", nil).ExpectStatus(t, http.StatusCreated)
	hidden := add("/reels/c.webp", "https://www.instagram.com/p/CCC/", map[string]any{"isActive": false})
	hidden.ExpectStatus(t, http.StatusCreated)

	// Public: active only, in order, nothing internal.
	pub := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/instagram"})
	pub.ExpectStatus(t, http.StatusOK)
	var posts []map[string]any
	pub.DecodeData(t, &posts)
	if len(posts) != 2 {
		t.Fatalf("public strip has %d posts, want 2 (the hidden one must not leak)", len(posts))
	}
	if posts[0]["caption"] != "First" {
		t.Errorf("order wrong: %v", posts[0])
	}
	for _, k := range []string{"isActive", "createdAt", "position"} {
		if _, leaked := posts[0][k]; leaked {
			t.Errorf("public post exposes %q", k)
		}
	}

	// Admin sees all three; reorder by position; delete.
	all := env.Do(t, admin.AsAdmin(http.MethodGet, "/api/v1/admin/instagram", nil))
	var list []map[string]any
	all.DecodeData(t, &list)
	if len(list) != 3 {
		t.Fatalf("admin list has %d, want 3", len(list))
	}
	env.Do(t, admin.AsAdmin(http.MethodPatch, "/api/v1/admin/instagram/"+p1.ID,
		map[string]any{"position": 50})).ExpectStatus(t, http.StatusOK)
	pub = env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/instagram"})
	pub.DecodeData(t, &posts)
	if posts[len(posts)-1]["caption"] != "First" {
		t.Errorf("moving a post to position 50 did not move it last: %v", posts)
	}
	env.Do(t, admin.AsAdmin(http.MethodDelete, "/api/v1/admin/instagram/"+p1.ID, nil)).ExpectStatus(t, http.StatusOK)
	env.Do(t, admin.AsAdmin(http.MethodDelete, "/api/v1/admin/instagram/"+p1.ID, nil)).ExpectStatus(t, http.StatusNotFound)
}

func TestInstagramStripHoldsTwelve(t *testing.T) {
	env := testsupport.NewEnv(t)
	admin := env.LoginAdmin(t, "owner@example.com")
	for i := 0; i < 12; i++ {
		env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/instagram", map[string]any{
			"imageUrl": "/reels/a.webp", "linkUrl": "https://www.instagram.com/p/X" + itoa(i) + "/",
		})).ExpectStatus(t, http.StatusCreated)
	}
	env.Do(t, admin.AsAdmin(http.MethodPost, "/api/v1/admin/instagram", map[string]any{
		"imageUrl": "/reels/a.webp", "linkUrl": "https://www.instagram.com/p/Y/",
	})).ExpectStatus(t, http.StatusConflict)
}
