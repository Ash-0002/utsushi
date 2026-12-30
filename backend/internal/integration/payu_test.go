package integration

// Online payment through PayU, driven through the real router.
//
// Nothing here can reach PayU. Its verify_payment endpoint is a stand-in
// this file owns, pointed at through config, and the signed responses PayU's
// browser redirect carries are built with the same hash formula the product
// uses (the formula itself is pinned against PayU's published sample in
// internal/payu).
//
// The questions these tests ask are about money and trust:
//
//   - does a genuine payment mark the order paid, once, whatever repeats?
//   - can a customer, or anyone, mark an order paid without paying?
//   - does a payment that needs a human decision reach the owner, and stay
//     off the page the customer reads?

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/config"
	"github.com/Ash-0002/utsushi/backend/internal/payu"
	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

const (
	payuTestKey  = "testkey"
	payuTestSalt = "test-salt-not-real"
	payuSiteURL  = "https://shop.test"
	payuPhone    = "9876543210"
)

// fakePayU answers verify_payment from a table the test fills in.
type fakePayU struct {
	server *httptest.Server
	mu     sync.Mutex
	answer map[string]map[string]any
	calls  int
}

func newFakePayU(t *testing.T) *fakePayU {
	t.Helper()
	f := &fakePayU{answer: map[string]map[string]any{}}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		txnid := r.PostForm.Get("var1")
		f.mu.Lock()
		f.calls++
		a := f.answer[txnid]
		f.mu.Unlock()

		details := map[string]any{}
		if a != nil {
			details[txnid] = a
		} else {
			details[txnid] = map[string]any{"status": "Not Found", "mihpayid": "Not Found"}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": 1, "transaction_details": details})
	}))
	t.Cleanup(f.server.Close)
	return f
}

// set records what PayU will say about one transaction.
func (f *fakePayU) set(txnid, status, unmapped, amount string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answer[txnid] = map[string]any{
		"status": status, "unmappedstatus": unmapped, "amt": amount,
		"mihpayid": "403993715", "bank_ref_num": "RRN4242", "mode": "UPI",
		"error_Message": "NO ERROR",
	}
}

func (f *fakePayU) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type payuRig struct {
	env      *testsupport.Env
	payu     *fakePayU
	mail     *mailProvider
	product  testsupport.SeededProduct
	adminTok *testsupport.AdminSession
}

// newPayURig builds a stack with PayU switched on and every outside call
// pointed at a stand-in.
func newPayURig(t *testing.T) *payuRig {
	t.Helper()
	testsupport.RequireDB(t)

	rig := &payuRig{payu: newFakePayU(t), mail: newMailProvider(t, http.StatusOK, nil)}
	rig.env = testsupport.NewEnvWithOptions(t, testsupport.EnvOptions{
		Config: func(cfg *config.Config) {
			cfg.OrderAlert.APIKey = alertTestAPIKey
			cfg.OrderAlert.To = "owner@utsushi.test"
			cfg.OrderAlert.From = "Utsushi <orders@utsushi.test>"
			cfg.OrderAlert.Endpoint = rig.mail.server.URL
			cfg.OrderAlert.Timeout = 2 * time.Second
			cfg.PayU = config.PayUConfig{
				Key: payuTestKey, Salt: payuTestSalt, UPIOnly: true,
				SiteURL: payuSiteURL, APIURL: payuSiteURL,
				VerifyURL: rig.payu.server.URL,
			}
		},
	})
	rig.product = seedAlertProduct(t, rig.env)
	return rig
}

func (r *payuRig) checkout(payment string, mutate func(map[string]any)) testsupport.Request {
	body := testsupport.CheckoutBody(
		testsupport.Line(r.product.ID, r.product.Variants["Bone"], 1))
	if payment != "" {
		body["paymentMethod"] = payment
	}
	if mutate != nil {
		mutate(body)
	}
	return testsupport.Request{Method: http.MethodPost, Path: "/api/v1/orders", Body: body}
}

// payuOrder places a PayU order and returns its number. Total is 55900:
// 49900 for the item and 6000 shipping.
func (r *payuRig) payuOrder(t *testing.T) string {
	t.Helper()
	res := r.env.Do(t, r.checkout("payu", nil))
	res.ExpectStatus(t, http.StatusCreated)
	var got createdOrder
	res.DecodeData(t, &got)
	if got.TotalPaise != 55900 {
		t.Fatalf("total = %d, want 55900", got.TotalPaise)
	}
	return got.OrderNumber
}

type startedPayment struct {
	Action string            `json:"action"`
	Fields map[string]string `json:"fields"`
}

func (r *payuRig) start(t *testing.T, number, phone string) (*testsupport.Response, startedPayment) {
	t.Helper()
	res := r.env.Do(t, testsupport.Request{
		Method: http.MethodPost, Path: "/api/v1/payments/payu/start",
		Body: map[string]string{"orderNumber": number, "phone": phone},
	})
	var form startedPayment
	if res.Status == http.StatusOK {
		res.DecodeData(t, &form)
	}
	return res, form
}

// signedResponse is what PayU's redirect carries for a transaction, signed
// the way PayU signs it.
func signedResponse(txnid, status, unmapped, amount string) url.Values {
	const (
		product = "Order X"
		first   = "Test"
		email   = "buyer@example.com"
	)
	v := url.Values{
		"key": {payuTestKey}, "txnid": {txnid}, "amount": {amount},
		"productinfo": {product}, "firstname": {first}, "email": {email},
		"status": {status}, "unmappedstatus": {unmapped},
		"mihpayid": {"403993715"}, "bank_ref_num": {"RRN4242"}, "mode": {"UPI"},
	}
	v.Set("hash", payu.ResponseHash(payuTestSalt, status, [5]string{},
		email, first, product, amount, txnid, payuTestKey, ""))
	return v
}

// postReturn sends what the customer's browser posts back from PayU.
func (r *payuRig) postReturn(t *testing.T, v url.Values) *testsupport.Response {
	t.Helper()
	return r.env.Do(t, testsupport.Request{
		Method:  http.MethodPost,
		Path:    "/api/v1/payments/payu/return",
		Body:    v.Encode(),
		Headers: map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
	})
}

func (r *payuRig) expectRedirect(t *testing.T, res *testsupport.Response, want string) {
	t.Helper()
	if res.Status != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303 (body=%s)", res.Status, res.Raw)
	}
	if got := res.Header.Get("Location"); got != want {
		t.Errorf("redirect = %q, want %q", got, want)
	}
}

// waitMail returns the next alert email body the stand-in provider received.
func (r *payuRig) waitMail(t *testing.T) string {
	t.Helper()
	select {
	case body := <-r.mail.requests:
		return body
	case <-time.After(5 * time.Second):
		t.Fatal("no alert email arrived")
		return ""
	}
}

// expectNoMail asserts that nothing is (or is about to be) sent.
func (r *payuRig) expectNoMail(t *testing.T) {
	t.Helper()
	time.Sleep(300 * time.Millisecond)
	if n := r.mail.calls.Load(); n != 0 {
		t.Errorf("%d alert email(s) sent, want none", n)
	}
}

func (r *payuRig) attemptCount(t *testing.T, number, status string) int {
	t.Helper()
	return r.env.CountRows(t, "payment_attempts",
		"order_id = (SELECT id FROM orders WHERE order_number = $1) AND status = $2", number, status)
}

// ---------------------------------------------------------------------------

// TestPayUIsOffUntilConfigured: with no keys the shop is exactly as before.
func TestPayUIsOffUntilConfigured(t *testing.T) {
	testsupport.RequireDB(t)
	env := testsupport.NewEnv(t)
	product := seedAlertProduct(t, env)

	body := testsupport.CheckoutBody(testsupport.Line(product.ID, product.Variants["Bone"], 1))
	body["paymentMethod"] = "payu"
	res := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/orders", Body: body})
	res.ExpectStatus(t, http.StatusUnprocessableEntity)
	if res.Error.Fields["paymentMethod"] == "" {
		t.Errorf("no paymentMethod message: %s", res.Raw)
	}
	if n := env.CountRows(t, "orders", ""); n != 0 {
		t.Errorf("%d orders stored, want 0", n)
	}

	start := env.Do(t, testsupport.Request{
		Method: http.MethodPost, Path: "/api/v1/payments/payu/start",
		Body: map[string]string{"orderNumber": "UT-0001", "phone": payuPhone},
	})
	start.ExpectStatus(t, http.StatusNotImplemented)

	// Webhook and return answer politely rather than erroring: PayU would
	// retry an error, and there is nothing to retry for.
	hook := env.Do(t, testsupport.Request{
		Method: http.MethodPost, Path: "/api/v1/payments/payu/webhook",
		Body: "txnid=x", Headers: map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
	})
	hook.ExpectStatus(t, http.StatusOK)

	cfg := env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/shop-config"})
	cfg.ExpectStatus(t, http.StatusOK)
	var shop map[string]any
	cfg.DecodeData(t, &shop)
	if shop["onlinePayment"] != false {
		t.Errorf("onlinePayment = %v, want false", shop["onlinePayment"])
	}

	// The manual flow is untouched.
	manual := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/orders",
		Body: testsupport.CheckoutBody(testsupport.Line(product.ID, product.Variants["Bone"], 1))})
	manual.ExpectStatus(t, http.StatusCreated)
}

func TestPayUIsAdvertisedWhenConfigured(t *testing.T) {
	rig := newPayURig(t)
	cfg := rig.env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/shop-config"})
	var shop map[string]any
	cfg.DecodeData(t, &shop)
	if shop["onlinePayment"] != true {
		t.Errorf("onlinePayment = %v, want true", shop["onlinePayment"])
	}
	for k := range shop {
		if strings.Contains(strings.ToLower(k), "salt") || strings.Contains(strings.ToLower(k), "payu") {
			t.Errorf("public config exposes %q", k)
		}
	}
}

func TestPayUOrderNeedsAUsableEmail(t *testing.T) {
	rig := newPayURig(t)

	for name, email := range map[string]string{
		"missing":  "",
		"too long": strings.Repeat("a", 45) + "@example.com",
	} {
		res := rig.env.Do(t, rig.checkout("payu", func(b map[string]any) {
			b["customer"].(map[string]any)["email"] = email
		}))
		res.ExpectStatus(t, http.StatusUnprocessableEntity)
		if res.Error.Fields["email"] == "" {
			t.Errorf("%s: no email message: %s", name, res.Raw)
		}
	}
	if n := rig.env.CountRows(t, "orders", ""); n != 0 {
		t.Errorf("%d orders stored for refused checkouts", n)
	}

	res := rig.env.Do(t, rig.checkout("bitcoin", nil))
	res.ExpectStatus(t, http.StatusUnprocessableEntity)
}

// TestPayUOrderIsNotAnnouncedUntilPaid: an unpaid online order is not an
// order yet, so the owner is not woken for it.
func TestPayUOrderIsNotAnnouncedUntilPaid(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)
	rig.expectNoMail(t)

	// A manual order still alerts straight away.
	res := rig.env.Do(t, rig.checkout("", nil))
	res.ExpectStatus(t, http.StatusCreated)
	if body := rig.waitMail(t); !strings.Contains(body, "New order") {
		t.Errorf("manual order alert = %s", body)
	}
	_ = number
}

func TestPayUStartBuildsASignedForm(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)

	res, form := rig.start(t, number, "+91 98765-43210")
	res.ExpectStatus(t, http.StatusOK)

	f := form.Fields
	if form.Action != "https://test.payu.in/_payment" {
		t.Errorf("action = %q", form.Action)
	}
	if f["amount"] != "559.00" || f["key"] != payuTestKey {
		t.Errorf("amount/key = %q/%q", f["amount"], f["key"])
	}
	if f["enforce_paymethod"] != "upi" {
		t.Errorf("enforce_paymethod = %q, want upi", f["enforce_paymethod"])
	}
	if want := payuSiteURL + "/api/v1/payments/payu/return"; f["surl"] != want || f["furl"] != want {
		t.Errorf("surl/furl = %q/%q, want %q", f["surl"], f["furl"], want)
	}
	if want := payu.RequestHash(payuTestKey, payuTestSalt, f["txnid"], f["amount"],
		f["productinfo"], f["firstname"], f["email"]); f["hash"] != want {
		t.Error("the form's hash does not match the request formula")
	}
	if strings.Contains(string(res.Raw), payuTestSalt) {
		t.Error("the salt is in the response")
	}
	if rig.attemptCount(t, number, "pending") != 1 {
		t.Error("no pending attempt was recorded")
	}

	// The amount is the order's, whatever the caller might add to the request.
	var stored int
	if err := rig.env.DB.Pool.QueryRow(t.Context(),
		`SELECT amount_paise FROM payment_attempts WHERE txnid = $1`, f["txnid"]).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != 55900 {
		t.Errorf("attempt amount = %d, want 55900", stored)
	}
}

func TestPayUStartRefusesTheWrongCaller(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)

	if res, _ := rig.start(t, number, "9000000000"); res.Status != http.StatusNotFound {
		t.Errorf("wrong phone: status %d, want 404", res.Status)
	}
	if res, _ := rig.start(t, "UT-NOPE", payuPhone); res.Status != http.StatusNotFound {
		t.Errorf("unknown order: status %d, want 404", res.Status)
	}
	if res, _ := rig.start(t, number, ""); res.Status != http.StatusNotFound {
		t.Errorf("no phone: status %d, want 404", res.Status)
	}

	// A manual order has nothing to pay online.
	manual := rig.env.Do(t, rig.checkout("", nil))
	var m createdOrder
	manual.DecodeData(t, &m)
	if res, _ := rig.start(t, m.OrderNumber, payuPhone); res.Status != http.StatusConflict {
		t.Errorf("manual order: status %d, want 409", res.Status)
	}
	if n := rig.env.CountRows(t, "payment_attempts", ""); n != 0 {
		t.Errorf("%d attempts recorded for refused starts, want 0", n)
	}
}

// TestPayUSuccessMarksPaidOnceAndQueues: the whole happy path, and then
// PayU repeats itself.
func TestPayUSuccessMarksPaidOnceAndQueues(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)
	_, form := rig.start(t, number, payuPhone)
	txnid := form.Fields["txnid"]

	res := rig.postReturn(t, signedResponse(txnid, "success", "captured", "559.00"))
	rig.expectRedirect(t, res, payuSiteURL+"/order/"+number+"?pay=success")

	stored := rig.env.OrderByNumber(t, number)
	if stored.PaymentStatus != "paid" || stored.Status != "queued" {
		t.Errorf("order = (%s, %s), want (paid, queued)", stored.PaymentStatus, stored.Status)
	}
	var ref string
	_ = rig.env.DB.Pool.QueryRow(t.Context(),
		`SELECT payment_ref FROM orders WHERE order_number = $1`, number).Scan(&ref)
	if ref != "RRN4242" {
		t.Errorf("payment_ref = %q, want the bank reference", ref)
	}
	if body := rig.waitMail(t); !strings.Contains(body, "Paid: order "+number) {
		t.Errorf("alert = %s", body)
	}
	events := rig.env.CountRows(t, "order_events", "order_id = $1", stored.ID)

	// The same answer again, from the browser and from the webhook.
	again := rig.postReturn(t, signedResponse(txnid, "success", "captured", "559.00"))
	rig.expectRedirect(t, again, payuSiteURL+"/order/"+number+"?pay=success")
	rig.env.Do(t, testsupport.Request{
		Method: http.MethodPost, Path: "/api/v1/payments/payu/webhook",
		Body: "txnid=" + txnid, Headers: map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
	}).ExpectStatus(t, http.StatusOK)

	if got := rig.env.CountRows(t, "order_events", "order_id = $1", stored.ID); got != events {
		t.Errorf("events went from %d to %d on a repeat", events, got)
	}
	time.Sleep(300 * time.Millisecond)
	if n := rig.mail.calls.Load(); n != 1 {
		t.Errorf("%d alert emails, want exactly 1", n)
	}
	if rig.attemptCount(t, number, "success") != 1 {
		t.Error("want exactly one successful attempt")
	}

	// The customer's tracking page shows the result and nothing of PayU.
	track := rig.env.Do(t, testsupport.Request{Method: http.MethodGet, Path: trackPath(number, payuPhone)})
	track.ExpectStatus(t, http.StatusOK)
	raw := string(track.Raw)
	for _, banned := range []string{txnid, "403993715", "payments", payuTestSalt, "403993715"} {
		if strings.Contains(raw, banned) {
			t.Errorf("tracking response contains %q", banned)
		}
	}
	if !strings.Contains(raw, `"paymentStatus":"paid"`) {
		t.Errorf("tracking does not show paid: %s", raw)
	}
}

func TestPayUFailureThenRetryThenSuccess(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)
	_, first := rig.start(t, number, payuPhone)

	res := rig.postReturn(t, signedResponse(first.Fields["txnid"], "failure", "failed", "559.00"))
	rig.expectRedirect(t, res, payuSiteURL+"/order/"+number+"?pay=failed")
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "failed" || got.Status != "received" {
		t.Errorf("after failure: (%s, %s), want (failed, received)", got.PaymentStatus, got.Status)
	}
	rig.expectNoMail(t)

	// A failed payment can be retried, with a new transaction id.
	retryRes, second := rig.start(t, number, payuPhone)
	retryRes.ExpectStatus(t, http.StatusOK)
	if second.Fields["txnid"] == first.Fields["txnid"] {
		t.Fatal("the retry reused the failed transaction id")
	}
	rig.postReturn(t, signedResponse(second.Fields["txnid"], "success", "captured", "559.00"))
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "paid" || got.Status != "queued" {
		t.Errorf("after retry: (%s, %s), want (paid, queued)", got.PaymentStatus, got.Status)
	}

	// A late failure for the first attempt must not undo the payment.
	rig.postReturn(t, signedResponse(first.Fields["txnid"], "failure", "failed", "559.00"))
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "paid" {
		t.Errorf("a late failure changed a paid order to %s", got.PaymentStatus)
	}

	// And a paid order cannot be sent to PayU again.
	if res, _ := rig.start(t, number, payuPhone); res.Status != http.StatusConflict {
		t.Errorf("start on a paid order: status %d, want 409", res.Status)
	}
}

// TestPayURetryInFlightIsNotShownAsFailed: after a failure the customer retries.
// While the second attempt is open the order reads "pending", and a late
// failure report for the FIRST attempt must not flip it back to "failed".
func TestPayURetryInFlightIsNotShownAsFailed(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)
	_, first := rig.start(t, number, payuPhone)
	rig.postReturn(t, signedResponse(first.Fields["txnid"], "failure", "failed", "559.00"))
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "failed" {
		t.Fatalf("after the failure: %s, want failed", got.PaymentStatus)
	}

	_, second := rig.start(t, number, payuPhone)
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "pending" {
		t.Fatalf("with a retry open: %s, want pending", got.PaymentStatus)
	}

	// PayU says the retry is still pending: the customer is told to wait.
	res := rig.postReturn(t, signedResponse(second.Fields["txnid"], "pending", "pending", "559.00"))
	rig.expectRedirect(t, res, payuSiteURL+"/order/"+number+"?pay=pending")

	// A repeat of the first attempt's failure arrives while the retry is open.
	rig.postReturn(t, signedResponse(first.Fields["txnid"], "failure", "failed", "559.00"))
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "pending" {
		t.Errorf("a stale failure changed the order to %s", got.PaymentStatus)
	}

	// The retry fails too: now it is failed.
	res = rig.postReturn(t, signedResponse(second.Fields["txnid"], "failure", "failed", "559.00"))
	rig.expectRedirect(t, res, payuSiteURL+"/order/"+number+"?pay=failed")
}

// TestPayUForgedSuccessChangesNothing is the one that matters most: a browser
// that says "success" without PayU's signature, for an order nobody paid.
func TestPayUForgedSuccessChangesNothing(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)
	_, form := rig.start(t, number, payuPhone)
	txnid := form.Fields["txnid"]

	forged := signedResponse(txnid, "success", "captured", "559.00")
	forged.Set("hash", strings.Repeat("a", 128))

	// PayU has no record of a payment: the forged result is worth nothing.
	res := rig.postReturn(t, forged)
	rig.expectRedirect(t, res, payuSiteURL+"/order/"+number+"?pay=pending")
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "pending" || got.Status != "received" {
		t.Fatalf("a forged success moved the order to (%s, %s)", got.PaymentStatus, got.Status)
	}
	if rig.payu.callCount() == 0 {
		t.Error("an unsigned result was believed without asking PayU")
	}

	// A valid signature over a different transaction's fields is no better.
	other := signedResponse(txnid, "success", "captured", "559.00")
	other.Set("amount", "1.00")
	rig.postReturn(t, other)
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "pending" {
		t.Errorf("a tampered amount moved the order to %s", got.PaymentStatus)
	}

	// A signature made with the wrong salt.
	wrong := signedResponse(txnid, "success", "captured", "559.00")
	wrong.Set("hash", payu.ResponseHash("another-salt", "success", [5]string{},
		"buyer@example.com", "Test", "Order X", "559.00", txnid, payuTestKey, ""))
	rig.postReturn(t, wrong)
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "pending" {
		t.Errorf("a wrong-salt signature moved the order to %s", got.PaymentStatus)
	}
	rig.expectNoMail(t)

	// Values in the query string are not read as signed fields.
	q := rig.env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/payments/payu/return?" + signedResponse(txnid, "success", "captured", "559.00").Encode(),
	})
	if q.Status != http.StatusSeeOther {
		t.Fatalf("status = %d", q.Status)
	}
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "pending" {
		t.Errorf("query-string fields moved the order to %s", got.PaymentStatus)
	}
}

// TestPayUBadSignatureFallsBackToPayU: if our hash check fails for a payment
// that PayU confirms (a format change on their side, say), the customer who
// paid is still recognised, because PayU's own server says so.
func TestPayUBadSignatureFallsBackToPayU(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)
	_, form := rig.start(t, number, payuPhone)
	txnid := form.Fields["txnid"]

	rig.payu.set(txnid, "success", "captured", "559.00")
	v := signedResponse(txnid, "success", "captured", "559.00")
	v.Set("hash", "not-a-valid-hash")

	res := rig.postReturn(t, v)
	rig.expectRedirect(t, res, payuSiteURL+"/order/"+number+"?pay=success")
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "paid" {
		t.Errorf("payment_status = %s, want paid", got.PaymentStatus)
	}
}

// TestPayUWrongAmountIsNotMarkedPaid: PayU says paid, for the wrong sum. The
// order stays unpaid, the owner is told, and the customer's page says nothing
// about it.
func TestPayUWrongAmountIsNotMarkedPaid(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)
	_, form := rig.start(t, number, payuPhone)
	txnid := form.Fields["txnid"]

	res := rig.postReturn(t, signedResponse(txnid, "success", "captured", "1.00"))
	rig.expectRedirect(t, res, payuSiteURL+"/order/"+number+"?pay=pending")
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "pending" {
		t.Fatalf("payment_status = %s, want pending", got.PaymentStatus)
	}
	if body := rig.waitMail(t); !strings.Contains(body, "Check payment") {
		t.Errorf("alert = %s", body)
	}

	// The note is on the attempt (admin only), not on the customer's timeline.
	var note string
	_ = rig.env.DB.Pool.QueryRow(t.Context(),
		`SELECT coalesce(error_message,'') FROM payment_attempts WHERE txnid = $1`, txnid).Scan(&note)
	if !strings.Contains(note, "does not match") {
		t.Errorf("attempt note = %q", note)
	}
	track := rig.env.Do(t, testsupport.Request{Method: http.MethodGet, Path: trackPath(number, payuPhone)})
	if strings.Contains(string(track.Raw), "does not match") {
		t.Error("the customer can read the owner's payment warning")
	}
}

// TestPayUPaidTwiceIsFlaggedNotDoubled: a second successful payment for a
// paid order leaves the order alone and tells the owner to refund.
func TestPayUPaidTwiceIsFlaggedNotDoubled(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)
	_, first := rig.start(t, number, payuPhone)
	rig.postReturn(t, signedResponse(first.Fields["txnid"], "success", "captured", "559.00"))
	rig.waitMail(t) // the "Paid" alert

	// The customer opened PayU a second time in another tab and paid there too.
	// The attempt is created directly: the API (rightly) will not start one.
	const secondTxn = "ut00000000000000000002"
	if _, err := rig.env.DB.Pool.Exec(t.Context(), `
		INSERT INTO payment_attempts (order_id, txnid, amount_paise)
		SELECT id, $2, total_paise FROM orders WHERE order_number = $1`, number, secondTxn); err != nil {
		t.Fatal(err)
	}
	rig.postReturn(t, signedResponse(secondTxn, "success", "captured", "559.00"))

	if body := rig.waitMail(t); !strings.Contains(body, "Check payment") {
		t.Errorf("alert = %s", body)
	}
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "paid" || got.Status != "queued" {
		t.Errorf("order = (%s, %s), want it untouched", got.PaymentStatus, got.Status)
	}
	track := rig.env.Do(t, testsupport.Request{Method: http.MethodGet, Path: trackPath(number, payuPhone)})
	if strings.Contains(string(track.Raw), "Refund") {
		t.Error("the customer can read the owner's refund note")
	}
}

func TestPayUUnknownTransactionGoesToTrack(t *testing.T) {
	rig := newPayURig(t)
	res := rig.postReturn(t, signedResponse("ut-never-issued", "success", "captured", "559.00"))
	rig.expectRedirect(t, res, payuSiteURL+"/track")

	empty := rig.postReturn(t, url.Values{})
	rig.expectRedirect(t, empty, payuSiteURL+"/track")

	get := rig.env.Do(t, testsupport.Request{Method: http.MethodGet, Path: "/api/v1/payments/payu/return"})
	rig.expectRedirect(t, get, payuSiteURL+"/track")
}

// TestPayUWebhookOnlyNudges: PayU's notification makes us ask PayU; it cannot
// itself mark anything paid.
func TestPayUWebhookOnlyNudges(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)
	_, form := rig.start(t, number, payuPhone)
	txnid := form.Fields["txnid"]

	hook := func(body, contentType string) {
		t.Helper()
		rig.env.Do(t, testsupport.Request{
			Method: http.MethodPost, Path: "/api/v1/payments/payu/webhook",
			Body: body, Headers: map[string]string{"Content-Type": contentType},
		}).ExpectStatus(t, http.StatusOK)
	}

	// A notification claiming success while PayU has no record changes nothing.
	hook("txnid="+txnid+"&status=success", "application/x-www-form-urlencoded")
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "pending" {
		t.Fatalf("a bare webhook moved the order to %s", got.PaymentStatus)
	}

	// Once PayU's own answer is success, the same nudge settles it.
	rig.payu.set(txnid, "success", "captured", "559.00")
	hook(`{"txnid":"`+txnid+`"}`, "application/json")
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "paid" {
		t.Errorf("payment_status = %s, want paid", got.PaymentStatus)
	}

	// Junk and unknown ids are acknowledged and ignored.
	calls := rig.payu.callCount()
	hook("txnid=unknown-id", "application/x-www-form-urlencoded")
	hook("{not json", "application/json")
	hook("", "application/x-www-form-urlencoded")
	if rig.payu.callCount() != calls {
		t.Error("a webhook for an unknown transaction caused a call to PayU")
	}
}

// TestPayUAdminRecheck is the owner's cure for a missed notification.
func TestPayUAdminRecheck(t *testing.T) {
	rig := newPayURig(t)
	number := rig.payuOrder(t)
	_, form := rig.start(t, number, payuPhone)
	txnid := form.Fields["txnid"]
	stored := rig.env.OrderByNumber(t, number)
	path := "/api/v1/admin/orders/" + stored.ID + "/payment/recheck"

	// Signed-out callers get nothing.
	rig.env.Do(t, testsupport.Request{Method: http.MethodPost, Path: path}).ExpectStatus(t, http.StatusUnauthorized)

	admin := rig.env.LoginAdmin(t, "owner@utsushi.test")

	// PayU knows nothing yet: nothing changes, and the call still succeeds.
	res := rig.env.Do(t, admin.AsAdmin(http.MethodPost, path, nil))
	res.ExpectStatus(t, http.StatusOK)
	if got := rig.env.OrderByNumber(t, number); got.PaymentStatus != "pending" {
		t.Fatalf("payment_status = %s, want pending", got.PaymentStatus)
	}

	// PayU now says paid.
	rig.payu.set(txnid, "success", "captured", "559.00")
	res = rig.env.Do(t, admin.AsAdmin(http.MethodPost, path, nil))
	res.ExpectStatus(t, http.StatusOK)

	var env struct {
		Order struct {
			PaymentStatus string `json:"paymentStatus"`
			Status        string `json:"status"`
			Payments      []struct {
				TxnID  string `json:"txnid"`
				Status string `json:"status"`
			} `json:"payments"`
		} `json:"order"`
	}
	res.DecodeData(t, &env)
	if env.Order.PaymentStatus != "paid" || env.Order.Status != "queued" {
		t.Errorf("order = (%s, %s), want (paid, queued)", env.Order.PaymentStatus, env.Order.Status)
	}
	if len(env.Order.Payments) != 1 || env.Order.Payments[0].Status != "success" {
		t.Errorf("payments = %+v, want one successful attempt", env.Order.Payments)
	}
	if strings.Contains(string(res.Raw), payuTestSalt) {
		t.Error("the salt is in the admin response")
	}

	// Now settled: nothing left to check.
	res = rig.env.Do(t, admin.AsAdmin(http.MethodPost, path, nil))
	res.ExpectStatus(t, http.StatusConflict)

	// A manual order has no online payment to check.
	manual := rig.env.Do(t, rig.checkout("", nil))
	var m createdOrder
	manual.DecodeData(t, &m)
	mid := rig.env.OrderByNumber(t, m.OrderNumber).ID
	rig.env.Do(t, admin.AsAdmin(http.MethodPost,
		"/api/v1/admin/orders/"+mid+"/payment/recheck", nil)).ExpectStatus(t, http.StatusConflict)
}
