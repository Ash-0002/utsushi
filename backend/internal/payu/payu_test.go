package payu

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// The pipe counts below are written with strings.Repeat on purpose. PayU's
// formulas are positional, a miscounted run of "|" is the commonest way to
// get "hash mismatch" from them, and a hand-typed row of pipes is exactly the
// thing a reader cannot check by eye.
func pipes(n int) string { return strings.Repeat("|", n) }

// sha512Of hashes a literal exactly as written, so a test can state the
// formula as a plain string instead of going through the code under test.
func sha512Of(s string) string {
	sum := sha512.Sum512([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestFormatAndParseAmount(t *testing.T) {
	format := []struct {
		paise int
		want  string
	}{
		{49900, "499.00"},
		{5, "0.05"},
		{100, "1.00"},
		{0, "0.00"},
		{-300, "0.00"},
		{123456789, "1234567.89"},
	}
	for _, tc := range format {
		if got := FormatAmount(tc.paise); got != tc.want {
			t.Errorf("FormatAmount(%d) = %q, want %q", tc.paise, got, tc.want)
		}
	}

	parse := []struct {
		in    string
		paise int
		ok    bool
	}{
		{"499.00", 49900, true},
		{"499", 49900, true},
		{"499.5", 49950, true},
		{" 499.50 ", 49950, true},
		{"499.000", 49900, true},
		{"0.05", 5, true},
		{"", 0, false},
		{".5", 0, false},
		{"499.", 0, false},
		{"499.001", 0, false},
		{"-1.00", 0, false},
		{"1e3", 0, false},
		{"1,499.00", 0, false},
		{"12345678901", 0, false},
		{"abc", 0, false},
	}
	for _, tc := range parse {
		got, ok := ParseAmount(tc.in)
		if ok != tc.ok || (ok && got != tc.paise) {
			t.Errorf("ParseAmount(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.paise, tc.ok)
		}
	}

	// What goes out must read back as the same money.
	for _, p := range []int{1, 99, 100, 49900, 149700, 9999999} {
		if got, ok := ParseAmount(FormatAmount(p)); !ok || got != p {
			t.Errorf("round trip of %d paise gave (%d, %v)", p, got, ok)
		}
	}
}

func TestRequestHashFormula(t *testing.T) {
	got := RequestHash("KEY", "SALT", "tx1", "499.00", "UTS-1", "Asha", "a@b.co")

	literal := "KEY|tx1|499.00|UTS-1|Asha|a@b.co" + pipes(11) + "SALT"
	if got != sha512Of(literal) {
		t.Errorf("request hash is not sha512 of %q", literal)
	}
	// 6 named fields, 10 empty udf slots, the salt: 16 separators in all.
	if n := strings.Count(literal, "|"); n != 16 {
		t.Fatalf("test literal has %d separators, the formula has 16", n)
	}
}

func TestResponseHashMirrorsTheRequest(t *testing.T) {
	got := ResponseHash("SALT", "success", [5]string{}, "a@b.co", "Asha", "UTS-1", "499.00", "tx1", "KEY", "")
	literal := "SALT|success" + pipes(11) + "a@b.co|Asha|UTS-1|499.00|tx1|KEY"
	if got != sha512Of(literal) {
		t.Errorf("response hash is not sha512 of %q", literal)
	}

	withCharges := ResponseHash("SALT", "success", [5]string{}, "a@b.co", "Asha", "UTS-1", "499.00", "tx1", "KEY", "3.50")
	literal = "3.50|SALT|success" + pipes(11) + "a@b.co|Asha|UTS-1|499.00|tx1|KEY"
	if withCharges != sha512Of(literal) {
		t.Errorf("response hash with additional charges is not sha512 of %q", literal)
	}

	// udf values appear in reverse order, udf5 first.
	udf := ResponseHash("SALT", "success", [5]string{"u1", "u2", "u3", "u4", "u5"},
		"a@b.co", "Asha", "UTS-1", "499.00", "tx1", "KEY", "")
	literal = "SALT|success" + pipes(6) + "u5|u4|u3|u2|u1|a@b.co|Asha|UTS-1|499.00|tx1|KEY"
	if udf != sha512Of(literal) {
		t.Errorf("udf order is wrong: not sha512 of %q", literal)
	}
}

// PayU published this exact pair in its own FAQ for the verify_payment
// command. It is the one real-world check that sha512 over the pipe-joined
// text, lower-case hex, is what PayU computes.
func TestCommandHashMatchesPayUsPublishedExample(t *testing.T) {
	const want = "e43ede14c88c70e27f47001b4207aefda114e665fe054e1eeeaa" +
		"7d2c1cda41449d04dae1b63074b13d48098d404dae4b31216214a55" +
		"7d39265d55a45249dba2e"
	if got := commandHash("0MQaQP", "verify_payment", "123455666677", "13p0PXZk"); got != want {
		t.Errorf("verify_payment hash = %s, want PayU's published %s", got, want)
	}
}

func signedResponse(salt string) map[string]string {
	form := map[string]string{
		"key": "KEY", "txnid": "tx1", "amount": "499.00", "productinfo": "UTS-1",
		"firstname": "Asha", "email": "a@b.co", "status": "success",
		"mihpayid": "403993715", "mode": "UPI",
	}
	form["hash"] = ResponseHash(salt, form["status"], [5]string{}, form["email"],
		form["firstname"], form["productinfo"], form["amount"], form["txnid"], form["key"], "")
	return form
}

func getter(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestVerifyResponse(t *testing.T) {
	good := signedResponse("SALT")
	if !VerifyResponse("SALT", getter(good)) {
		t.Fatal("a response signed with the salt was rejected")
	}

	// Upper-case hex is the same hash.
	upper := signedResponse("SALT")
	upper["hash"] = strings.ToUpper(upper["hash"])
	if !VerifyResponse("SALT", getter(upper)) {
		t.Error("an upper-case hash was rejected")
	}

	// Every field the signature covers must break it when changed. This is the
	// attack: take a genuine failure and edit it into a success, or lower the
	// amount on a genuine success.
	for _, field := range []string{"status", "amount", "txnid", "key", "email", "firstname", "productinfo"} {
		tampered := signedResponse("SALT")
		tampered[field] += "x"
		if VerifyResponse("SALT", getter(tampered)) {
			t.Errorf("changing %q did not invalidate the signature", field)
		}
	}

	if VerifyResponse("OTHER", getter(good)) {
		t.Error("a response was accepted under the wrong salt")
	}
	if VerifyResponse("", getter(good)) {
		t.Error("an empty salt verified something")
	}
	noHash := signedResponse("SALT")
	delete(noHash, "hash")
	if VerifyResponse("SALT", getter(noHash)) {
		t.Error("a response with no hash was accepted")
	}
}

func TestVerifyResponseWithAdditionalCharges(t *testing.T) {
	form := signedResponse("SALT")
	form["additionalCharges"] = "3.50"
	form["hash"] = ResponseHash("SALT", form["status"], [5]string{}, form["email"],
		form["firstname"], form["productinfo"], form["amount"], form["txnid"], form["key"], "3.50")
	if !VerifyResponse("SALT", getter(form)) {
		t.Error("a response signed with additionalCharges was rejected")
	}
	// Dropping the charge from the form must not leave a valid signature.
	delete(form, "additionalCharges")
	if VerifyResponse("SALT", getter(form)) {
		t.Error("removing additionalCharges still verified")
	}
}

func TestCheckoutFormIsSignedAndLeaksNoSalt(t *testing.T) {
	acct := Account{Key: "KEY", Salt: "TOP-SECRET-SALT"}
	form := acct.CheckoutForm(Checkout{
		TxnID: "tx1", AmountPaise: 49900, ProductInfo: "UTS-1",
		FirstName: "Asha Rao", Email: "a@b.co", Phone: "9876543210",
		ReturnURL: "https://shop.example/api/v1/payments/payu/return", UPIOnly: true,
	})

	if form.Action != "https://test.payu.in/_payment" {
		t.Errorf("test account posts to %q", form.Action)
	}
	if live := (Account{Key: "K", Salt: "S", Live: true}).CheckoutForm(Checkout{}); live.Action != "https://secure.payu.in/_payment" {
		t.Errorf("live account posts to %q", live.Action)
	}

	f := form.Fields
	if f["amount"] != "499.00" || f["firstname"] != "Asha" || f["txnid"] != "tx1" {
		t.Errorf("unexpected fields: %v", f)
	}
	for _, k := range []string{"surl", "furl", "curl"} {
		if f[k] != "https://shop.example/api/v1/payments/payu/return" {
			t.Errorf("%s = %q", k, f[k])
		}
	}
	if f["enforce_paymethod"] != "upi" {
		t.Errorf("enforce_paymethod = %q, want upi", f["enforce_paymethod"])
	}
	if want := RequestHash("KEY", "TOP-SECRET-SALT", "tx1", "499.00", "UTS-1", "Asha", "a@b.co"); f["hash"] != want {
		t.Error("the form is not signed over the values it carries")
	}
	for k, v := range f {
		if strings.Contains(v, "TOP-SECRET-SALT") {
			t.Errorf("the salt appears in field %q", k)
		}
	}

	all := acct.CheckoutForm(Checkout{TxnID: "tx2", AmountPaise: 100, ReturnURL: "https://x", UPIOnly: false})
	if _, present := all.Fields["enforce_paymethod"]; present {
		t.Error("enforce_paymethod is set when UPI-only is off")
	}
}

func TestCleanNames(t *testing.T) {
	names := map[string]string{
		"Asha Rao":              "Asha",
		"  Asha  ":              "Asha",
		"O'Neil":                "ONeil",
		"Zoë":                   "Zo",
		"प्रिया शर्मा":          "Customer",
		"":                      "Customer",
		"12345":                 "Customer",
		strings.Repeat("a", 90): strings.Repeat("a", 40),
	}
	for in, want := range names {
		if got := CleanFirstName(in); got != want {
			t.Errorf("CleanFirstName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := CleanProductInfo("UTS-00041 <script>"); got != "UTS-00041 script" {
		t.Errorf("CleanProductInfo kept markup: %q", got)
	}
	if got := CleanProductInfo("   "); got != "Order" {
		t.Errorf("CleanProductInfo(blank) = %q", got)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		status, unmapped string
		want             Outcome
	}{
		{"success", "captured", Success},
		{"SUCCESS", "", Success},
		{"success", "auth", Pending}, // authorised is not paid
		{"success", "pending", Pending},
		{"failure", "failed", Failure},
		{"failure", "userCancelled", Failure},
		{"failed", "", Failure},
		{"pending", "pending", Pending},
		{"", "", Pending},
		{"something new", "", Pending},
	}
	for _, tc := range cases {
		if got := Classify(tc.status, tc.unmapped); got != tc.want {
			t.Errorf("Classify(%q, %q) = %s, want %s", tc.status, tc.unmapped, got, tc.want)
		}
	}
}

// fakePayU serves verify_payment from a canned body and records what it was
// asked.
func fakePayU(t *testing.T, status int, body string, seen *url.Values) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if seen != nil {
			*seen, _ = url.ParseQuery(string(raw))
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
}

func TestVerifyReadsASuccessfulPayment(t *testing.T) {
	var seen url.Values
	srv := fakePayU(t, 200, `{"status":1,"msg":"1 out of 1 Transactions Fetched Successfully",
	  "transaction_details":{"tx1":{"mihpayid":21564143078,"bank_ref_num":"431998369241",
	  "amt":"499.00","transaction_amount":"502.50","mode":"UPI","status":"success",
	  "unmappedstatus":"captured","error_Message":"NO ERROR","net_amount_debit":502.5}}}`, &seen)
	defer srv.Close()

	c := NewClient(Account{Key: "KEY", Salt: "SALT", VerifyURL: srv.URL})
	got, err := c.Verify(context.Background(), "tx1")
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got.Outcome != Success || got.PayUID != "21564143078" || got.BankRef != "431998369241" || got.Mode != "UPI" {
		t.Errorf("unexpected result: %+v", got)
	}
	// The amount that must match our order is amt, not the figure with PayU's
	// own charge added on top.
	if !got.AmountKnown || got.AmountPaise != 49900 {
		t.Errorf("amount = %d (known %v), want 49900", got.AmountPaise, got.AmountKnown)
	}
	if got.Message != "" {
		t.Errorf("NO ERROR leaked through as a message: %q", got.Message)
	}

	if seen.Get("command") != "verify_payment" || seen.Get("var1") != "tx1" || seen.Get("key") != "KEY" {
		t.Errorf("request was %v", seen)
	}
	if seen.Get("hash") != commandHash("KEY", "verify_payment", "tx1", "SALT") {
		t.Error("verify request is not signed correctly")
	}
	for k, v := range seen {
		if strings.Contains(strings.Join(v, ""), "SALT") {
			t.Errorf("the salt was sent in %q", k)
		}
	}
}

func TestVerifyReadsAFailure(t *testing.T) {
	srv := fakePayU(t, 200, `{"status":1,"transaction_details":{"tx1":{"mihpayid":"1",
	  "amt":"499.00","status":"failure","unmappedstatus":"failed","error_Message":"Insufficient funds"}}}`, nil)
	defer srv.Close()

	got, err := NewClient(Account{Key: "K", Salt: "S", VerifyURL: srv.URL}).Verify(context.Background(), "tx1")
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got.Outcome != Failure || got.Message != "Insufficient funds" {
		t.Errorf("unexpected result: %+v", got)
	}
}

func TestVerifyNotFound(t *testing.T) {
	for name, body := range map[string]string{
		"payu's own marker": `{"status":0,"msg":"0 out of 1 Transactions Fetched Successfully","transaction_details":{"tx1":{"mihpayid":"Not Found","status":"Not Found"}}}`,
		"txnid missing":     `{"status":0,"transaction_details":{}}`,
	} {
		srv := fakePayU(t, 200, body, nil)
		_, err := NewClient(Account{Key: "K", Salt: "S", VerifyURL: srv.URL}).Verify(context.Background(), "tx1")
		srv.Close()
		if !errors.Is(err, ErrTxnNotFound) {
			t.Errorf("%s: err = %v, want ErrTxnNotFound", name, err)
		}
	}
}

func TestVerifyErrorsNeverQuoteTheBody(t *testing.T) {
	const marker = "SENSITIVE-BODY-MARKER"

	srv := fakePayU(t, 500, marker, nil)
	_, err := NewClient(Account{Key: "K", Salt: "S", VerifyURL: srv.URL}).Verify(context.Background(), "tx1")
	srv.Close()
	if err == nil || strings.Contains(err.Error(), marker) {
		t.Errorf("a 500 should be an error that does not echo the body, got %v", err)
	}

	srv = fakePayU(t, 200, marker+" is not json", nil)
	_, err = NewClient(Account{Key: "K", Salt: "S", VerifyURL: srv.URL}).Verify(context.Background(), "tx1")
	srv.Close()
	if err == nil || strings.Contains(err.Error(), marker) {
		t.Errorf("a garbled answer should be an error that does not echo the body, got %v", err)
	}
}
