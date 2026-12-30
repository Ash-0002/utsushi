// Package payu talks to PayU's Hosted Checkout.
//
// It is deliberately small and knows nothing about orders or the database:
// it builds the signed form a customer's browser posts to PayU, checks the
// signature on what PayU sends back, and asks PayU directly "what happened to
// this transaction?". Everything about WHAT to do with the answer lives in
// internal/service/payment_service.go.
//
// Money: PayU takes rupees as a decimal string ("499.00"). Everything else in
// this codebase is integer paise. FormatAmount and ParseAmount are the only
// two places the units change, so a hundred-fold mistake has one place to
// live and one test file to be caught in.
//
// The salt is the secret. It signs every request and every answer, it is
// never put in a form, a log line or an error, and it never leaves the server.
package payu

import (
	"context"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	testPaymentURL = "https://test.payu.in/_payment"
	livePaymentURL = "https://secure.payu.in/_payment"
	testVerifyURL  = "https://test.payu.in/merchant/postservice.php?form=2"
	liveVerifyURL  = "https://info.payu.in/merchant/postservice.php?form=2"

	// maxVerifyBody caps what is read back from PayU. A status answer is a
	// few hundred bytes; a megabyte is already far beyond honest.
	maxVerifyBody = 1 << 20
)

// Account is one PayU merchant account in one environment.
type Account struct {
	Key  string
	Salt string
	// Live selects PayU's production servers. False is their test servers,
	// where no real money moves.
	Live bool
	// PaymentURL and VerifyURL override the PayU addresses. They exist so a
	// test can point at an httptest server; real use leaves them empty.
	PaymentURL string
	VerifyURL  string
}

func (a Account) paymentURL() string {
	switch {
	case a.PaymentURL != "":
		return a.PaymentURL
	case a.Live:
		return livePaymentURL
	default:
		return testPaymentURL
	}
}

func (a Account) verifyURL() string {
	switch {
	case a.VerifyURL != "":
		return a.VerifyURL
	case a.Live:
		return liveVerifyURL
	default:
		return testVerifyURL
	}
}

// ---------------------------------------------------------------------------
// Money
// ---------------------------------------------------------------------------

// FormatAmount turns paise into PayU's rupee string: 49900 -> "499.00".
//
// The same string is hashed and sent, byte for byte. A form that says 499.00
// while the hash was computed over 499 is rejected by PayU, so the amount is
// formatted once and that one value is used for both.
func FormatAmount(paise int) string {
	if paise < 0 {
		paise = 0
	}
	return fmt.Sprintf("%d.%02d", paise/100, paise%100)
}

// ParseAmount turns PayU's rupee string back into paise: "499.00" -> 49900.
// It accepts "499", "499.5" and "499.50" and refuses anything that is not a
// plain non-negative decimal with at most two significant decimal places, so
// an odd amount from the network is a failed match and never a guess.
func ParseAmount(s string) (int, bool) {
	s = strings.TrimSpace(s)
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" || len(whole) > 9 || !allDigits(whole) {
		return 0, false
	}
	if hasDot {
		if frac == "" || !allDigits(frac) {
			return 0, false
		}
		// "499.000" is the same money as "499.00"; "499.001" is not money.
		if len(frac) > 2 {
			if strings.Trim(frac[2:], "0") != "" {
				return 0, false
			}
			frac = frac[:2]
		}
	}
	for len(frac) < 2 {
		frac += "0"
	}
	var rupees, paise int
	for _, r := range whole {
		rupees = rupees*10 + int(r-'0')
	}
	for _, r := range frac {
		paise = paise*10 + int(r-'0')
	}
	return rupees*100 + paise, true
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Signatures
// ---------------------------------------------------------------------------

func sha512Hex(parts ...string) string {
	sum := sha512.Sum512([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

// RequestHash signs a payment request:
//
//	sha512(key|txnid|amount|productinfo|firstname|email|udf1..udf5|||||salt)
//
// This integration sends no udf fields, so all ten udf slots are empty. The
// slots still have to be present: the formula is positional.
func RequestHash(key, salt, txnid, amount, productInfo, firstName, email string) string {
	return sha512Hex(key, txnid, amount, productInfo, firstName, email,
		"", "", "", "", "", // udf1-5
		"", "", "", "", "", // udf6-10, reserved by PayU
		salt)
}

// ResponseHash is the signature PayU puts on what it sends back, which is the
// request formula run in reverse and starting from the salt:
//
//	sha512(salt|status||||||udf5|udf4|udf3|udf2|udf1|email|firstname|productinfo|amount|txnid|key)
//
// When PayU adds a charge of its own, additionalCharges goes in front.
func ResponseHash(salt, status string, udf [5]string, email, firstName, productInfo,
	amount, txnid, key, additionalCharges string) string {

	parts := make([]string, 0, 20)
	if additionalCharges != "" {
		parts = append(parts, additionalCharges)
	}
	parts = append(parts, salt, status,
		"", "", "", "", "", // udf10-6
		udf[4], udf[3], udf[2], udf[1], udf[0],
		email, firstName, productInfo, amount, txnid, key)
	return sha512Hex(parts...)
}

// VerifyResponse reports whether a response carries a signature that only
// someone holding the salt could have made. get reads one named field.
//
// The comparison is constant time. It is the one place an attacker's guess is
// compared with a secret-derived value, and a comparison that stops at the
// first wrong byte tells them how many were right.
func VerifyResponse(salt string, get func(string) string) bool {
	given := strings.ToLower(strings.TrimSpace(get("hash")))
	if salt == "" || given == "" {
		return false
	}
	extra := get("additionalCharges")
	if extra == "" {
		extra = get("additional_charges")
	}
	want := ResponseHash(salt, get("status"),
		[5]string{get("udf1"), get("udf2"), get("udf3"), get("udf4"), get("udf5")},
		get("email"), get("firstname"), get("productinfo"),
		get("amount"), get("txnid"), get("key"), extra)
	return subtle.ConstantTimeCompare([]byte(given), []byte(want)) == 1
}

// commandHash signs a server-to-server command such as verify_payment:
// sha512(key|command|var1|salt).
func commandHash(key, command, var1, salt string) string {
	return sha512Hex(key, command, var1, salt)
}

// ---------------------------------------------------------------------------
// The checkout form
// ---------------------------------------------------------------------------

// Checkout is what one payment attempt needs. Every field comes from our own
// database, never from the browser.
type Checkout struct {
	TxnID       string
	AmountPaise int
	ProductInfo string
	FirstName   string
	Email       string
	Phone       string
	// ReturnURL is where PayU sends the customer's browser afterwards. One
	// address serves success, failure and cancel: what happened is decided by
	// the signed answer, not by which URL PayU chose.
	ReturnURL string
	// UPIOnly shows only UPI on PayU's page.
	UPIOnly bool
}

// Form is a ready-to-post PayU request: the address and the fields.
type Form struct {
	Action string            `json:"action"`
	Fields map[string]string `json:"fields"`
}

// CheckoutForm builds the signed form. The salt signs it and is not in it.
func (a Account) CheckoutForm(c Checkout) Form {
	amount := FormatAmount(c.AmountPaise)
	firstName := CleanFirstName(c.FirstName)
	productInfo := CleanProductInfo(c.ProductInfo)

	fields := map[string]string{
		"key":         a.Key,
		"txnid":       c.TxnID,
		"amount":      amount,
		"productinfo": productInfo,
		"firstname":   firstName,
		"email":       c.Email,
		"phone":       c.Phone,
		"surl":        c.ReturnURL,
		"furl":        c.ReturnURL,
		"curl":        c.ReturnURL,
		"hash":        RequestHash(a.Key, a.Salt, c.TxnID, amount, productInfo, firstName, c.Email),
	}
	if c.UPIOnly {
		// Not part of the signature: PayU signs only the fields above.
		fields["enforce_paymethod"] = "upi"
	}
	return Form{Action: a.paymentURL(), Fields: fields}
}

// CleanFirstName makes a customer's name safe for PayU, which is strict about
// what firstname may hold: the first word, plain A-Z letters only, 40
// characters at most, "Customer" if nothing is left. The name is only a label
// on PayU's side (the order keeps the real one), so losing an accent costs
// nothing and a rejected payment costs a sale.
func CleanFirstName(name string) string {
	first := ""
	if f := strings.Fields(name); len(f) > 0 {
		first = f[0]
	}
	var b strings.Builder
	n := 0
	for _, r := range first {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') {
			continue
		}
		b.WriteRune(r)
		if n++; n >= 40 {
			break
		}
	}
	if b.Len() == 0 {
		return "Customer"
	}
	return b.String()
}

// CleanProductInfo keeps plain letters, digits, spaces and hyphens, which is
// all an order number needs, and drops the rest.
func CleanProductInfo(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == ' ' || r == '-' {
			b.WriteRune(r)
		}
		if b.Len() >= 100 {
			break
		}
	}
	if b.Len() == 0 {
		return "Order"
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// What PayU says happened
// ---------------------------------------------------------------------------

// Outcome is PayU's answer reduced to the three things we act on.
type Outcome string

const (
	Success Outcome = "success"
	Failure Outcome = "failure"
	Pending Outcome = "pending"
)

// Classify maps PayU's status and unmappedstatus to an Outcome.
//
// Only "success" that PayU also reports as "captured" is money in hand. A
// success that is merely authorised, or any status this code does not know,
// is Pending: waiting is always safe, while shipping on a guess is not.
func Classify(status, unmapped string) Outcome {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "success":
		u := strings.ToLower(strings.TrimSpace(unmapped))
		if u == "" || u == "captured" {
			return Success
		}
		return Pending
	case "failure", "failed":
		return Failure
	default:
		return Pending
	}
}

// Txn is one transaction as PayU's verify_payment reports it.
type Txn struct {
	Outcome     Outcome
	PayUID      string // mihpayid
	BankRef     string
	Mode        string
	Message     string
	AmountPaise int
	// AmountKnown is false when PayU's answer carried no readable amount.
	AmountKnown bool
}

// ErrTxnNotFound means PayU has no record of the transaction id: the customer
// never reached PayU's page, or it is the wrong environment.
var ErrTxnNotFound = errors.New("payu: transaction not found")

// Client asks PayU about transactions.
type Client struct {
	Account Account
	HTTP    *http.Client
}

// NewClient builds a client with a deadline. A status check sits in the path
// of a customer's page load or an admin's click, so it must not hang.
func NewClient(a Account) *Client {
	return &Client{Account: a, HTTP: &http.Client{Timeout: 10 * time.Second}}
}

// Verify calls PayU's verify_payment for one transaction id. This is the one
// answer that does not depend on anything the customer's browser carried:
// the request is signed with our salt, goes server to server, and the reply
// comes straight back.
//
// Errors carry no response body and no request values: they end up in logs.
func (c *Client) Verify(ctx context.Context, txnid string) (*Txn, error) {
	form := url.Values{
		"key":     {c.Account.Key},
		"command": {"verify_payment"},
		"var1":    {txnid},
		"hash":    {commandHash(c.Account.Key, "verify_payment", txnid, c.Account.Salt)},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Account.verifyURL(),
		strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("payu verify: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	httpc := c.HTTP
	if httpc == nil {
		httpc = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := httpc.Do(req)
	if err != nil {
		// err can quote the URL, which holds no secret, but never the body.
		return nil, fmt.Errorf("payu verify: request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("payu verify: unexpected status %d", resp.StatusCode)
	}

	dec := json.NewDecoder(io.LimitReader(resp.Body, maxVerifyBody))
	dec.UseNumber()
	var parsed struct {
		Details map[string]map[string]any `json:"transaction_details"`
	}
	if err := dec.Decode(&parsed); err != nil {
		return nil, errors.New("payu verify: could not read the answer")
	}
	d, ok := parsed.Details[txnid]
	if !ok || d == nil {
		return nil, ErrTxnNotFound
	}
	status := text(d, "status")
	if strings.EqualFold(status, "not found") || strings.EqualFold(text(d, "mihpayid"), "not found") {
		return nil, ErrTxnNotFound
	}

	t := &Txn{
		Outcome: Classify(status, text(d, "unmappedstatus")),
		PayUID:  text(d, "mihpayid"),
		BankRef: text(d, "bank_ref_num"),
		Mode:    text(d, "mode"),
		Message: firstNonEmpty(text(d, "error_Message"), text(d, "field9")),
	}
	if t.Message == "NO ERROR" || t.Message == "No Error" {
		t.Message = ""
	}
	// "amt" is the amount we sent. "transaction_amount" is the same unless
	// PayU added a charge, so amt is the one that must match our order.
	if paise, ok := ParseAmount(firstNonEmpty(text(d, "amt"), text(d, "transaction_amount"))); ok {
		t.AmountPaise, t.AmountKnown = paise, true
	}
	return t, nil
}

// text reads one field of a decoded JSON object as a string, whatever JSON
// type PayU chose for it: the same field is a string in one answer and a
// number in the next.
func text(m map[string]any, key string) string {
	switch v := m[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case json.Number:
		return v.String()
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
