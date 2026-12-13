package integration

// The owner's order alert, driven through the real router.
//
// No test here can reach api.resend.com, and none tries: the config carries
// an endpoint so every send lands on an httptest server this file owns. What
// these tests are about is the customer, not the email -- a mail provider that
// is broken, slow or switched off must leave checkout exactly as it was.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/config"
	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// alertTestAPIKey is not a key: it is the switch that turns the feature on in
// a test, and it never leaves the process.
const alertTestAPIKey = "re_test_key_not_a_real_resend_key"

// mailProvider is a stand-in for Resend that a test can break on purpose.
type mailProvider struct {
	server *httptest.Server
	// requests receives each body the backend posted.
	requests chan string
	// release, when non-nil, holds the handler until the test closes it.
	release chan struct{}
	calls   atomic.Int64
}

// newMailProvider starts a provider that answers with status and, when
// release is non-nil, not until the test says so.
func newMailProvider(t *testing.T, status int, release chan struct{}) *mailProvider {
	t.Helper()
	p := &mailProvider{requests: make(chan string, 8), release: release}
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.calls.Add(1)
		body, _ := io.ReadAll(r.Body)
		select {
		case p.requests <- string(body):
		default:
		}
		if p.release != nil {
			<-p.release
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"statusCode":` + itoa(status) + `,"message":"test provider"}`))
	}))
	t.Cleanup(p.server.Close)
	return p
}

// alertEnv wires a stack whose order alerts point at the given provider. A
// nil provider leaves the feature off, which is the default a deployment gets
// until the owner sets RESEND_API_KEY.
func alertEnv(t *testing.T, p *mailProvider, log *testsupport.LogRecorder) *testsupport.Env {
	t.Helper()
	opts := testsupport.EnvOptions{}
	if log != nil {
		opts.Log = log.Logger()
	}
	if p != nil {
		opts.Config = func(cfg *config.Config) {
			cfg.OrderAlert.APIKey = alertTestAPIKey
			cfg.OrderAlert.To = "owner@utsushi.test"
			cfg.OrderAlert.From = "Utsushi <orders@utsushi.test>"
			cfg.OrderAlert.Endpoint = p.server.URL
			// Short, so the "provider never answers" case does not keep a
			// goroutine alive for the rest of the package's run.
			cfg.OrderAlert.Timeout = 2 * time.Second
		}
	}
	return testsupport.NewEnvWithOptions(t, opts)
}

func seedAlertProduct(t *testing.T, env *testsupport.Env) testsupport.SeededProduct {
	t.Helper()
	env.SetSettings(t, map[string]string{
		"flat_shipping_paise":           "6000",
		"free_shipping_threshold_paise": "150000",
		"accepting_orders":              "true",
	})
	return env.SeedProduct(t, testsupport.ProductSpec{
		Slug: "alert-item", PricePaise: 49900,
		Variants: []testsupport.VariantSpec{{ColourName: "Bone", IsAvailable: true}},
	})
}

// TestOrderSucceedsWithABrokenMailProvider is the requirement in one test: the
// provider answers 500 to every alert and the customer never finds out.
func TestOrderSucceedsWithABrokenMailProvider(t *testing.T) {
	testsupport.RequireDB(t)

	provider := newMailProvider(t, http.StatusInternalServerError, nil)
	logs := testsupport.NewLogRecorder()
	env := alertEnv(t, provider, logs)
	product := seedAlertProduct(t, env)

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/orders",
		Body:   testsupport.CheckoutBody(testsupport.Line(product.ID, product.Variants["Bone"], 2)),
	})
	res.ExpectStatus(t, http.StatusCreated)

	var got createdOrder
	res.DecodeData(t, &got)
	if got.TotalPaise != 105800 {
		t.Errorf("total = %d paise, want 105800: a failing mailer changed the order",
			got.TotalPaise)
	}

	// The row is there, and it is the one the response described.
	stored := env.OrderByNumber(t, got.OrderNumber)
	if stored.TotalPaise != 105800 || stored.Status != "received" {
		t.Errorf("stored order = (total %d, status %q), want (105800, \"received\")",
			stored.TotalPaise, stored.Status)
	}

	// The alert was attempted, and the failure was reported honestly rather
	// than swallowed.
	select {
	case body := <-provider.requests:
		if !containsAll(body, got.OrderNumber, "Test Buyer", "9876543210") {
			t.Errorf("alert body does not describe the order: %s", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the mail provider was never called")
	}

	line := logs.WaitForMessage(t, 5*time.Second, "order alert email failed")
	if line.Attr("order_number") != got.OrderNumber {
		t.Errorf("warning names order %q, want %q", line.Attr("order_number"), got.OrderNumber)
	}
	if line.Attr("provider_status") != "500" {
		t.Errorf("warning reports provider_status %q, want 500", line.Attr("provider_status"))
	}
}

// TestOrderResponseDoesNotWaitForTheMailProvider: the provider is held open
// for the whole of the request, and the customer is answered anyway.
func TestOrderResponseDoesNotWaitForTheMailProvider(t *testing.T) {
	testsupport.RequireDB(t)

	release := make(chan struct{})
	provider := newMailProvider(t, http.StatusOK, release)
	env := alertEnv(t, provider, nil)
	product := seedAlertProduct(t, env)

	type result struct {
		status  int
		elapsed time.Duration
	}
	done := make(chan result, 1)
	go func() {
		start := time.Now()
		res := env.Do(t, testsupport.Request{
			Method: http.MethodPost,
			Path:   "/api/v1/orders",
			Body: testsupport.CheckoutBody(
				testsupport.Line(product.ID, product.Variants["Bone"], 1)),
		})
		done <- result{status: res.Status, elapsed: time.Since(start)}
	}()

	select {
	case r := <-done:
		if r.status != http.StatusCreated {
			t.Fatalf("status = %d, want 201", r.status)
		}
	case <-time.After(5 * time.Second):
		// The checkout is waiting on an email. That is the bug this guards.
		close(release)
		t.Fatal("POST /orders did not answer while the mail provider was hanging")
	}
	close(release)
}

// TestOrderAlertDisabledMakesNoProviderCall is the default state of a
// deployment that has not set RESEND_API_KEY: orders work, and not one byte
// goes to a mail provider.
func TestOrderAlertDisabledMakesNoProviderCall(t *testing.T) {
	testsupport.RequireDB(t)

	// The provider is started but never configured into the stack, so any
	// call to it would have to come from a sender that ignored being off.
	provider := newMailProvider(t, http.StatusOK, nil)
	logs := testsupport.NewLogRecorder()
	env := alertEnv(t, nil, logs)
	product := seedAlertProduct(t, env)

	for i := 0; i < 3; i++ {
		env.Do(t, testsupport.Request{
			Method: http.MethodPost,
			Path:   "/api/v1/orders",
			Body: testsupport.CheckoutBody(
				testsupport.Line(product.ID, product.Variants["Bone"], 1)),
		}).ExpectStatus(t, http.StatusCreated)
	}

	// Give a stray goroutine time to do the wrong thing before concluding.
	time.Sleep(200 * time.Millisecond)
	if n := provider.calls.Load(); n != 0 {
		t.Errorf("the mail provider was called %d times with alerts disabled, want 0", n)
	}

	// Said once, at startup, however many orders arrive afterwards.
	if n := logs.Count("order alert emails disabled"); n != 1 {
		t.Errorf("startup notice logged %d times, want exactly 1", n)
	}
	for _, msg := range []string{"order alert email sent", "order alert email failed"} {
		if _, found := logs.Find(msg); found {
			t.Errorf("a disabled notifier logged %q", msg)
		}
	}
	// Whatever is logged, the key is never in it.
	for _, line := range logs.Lines() {
		if containsAll(line.String(), alertTestAPIKey) {
			t.Errorf("the API key reached the log: %s", line)
		}
	}
}

// TestOrderAlertSurvivesTheRequestEnding drives the subtlety through the real
// router.
//
// A served request's context is cancelled the moment the response is written.
// The request below is cancelled while the alert is still in flight -- which is
// what net/http does in production -- and the alert must still arrive. An
// implementation that handed the request context to the sender fails here with
// "context canceled" instead.
func TestOrderAlertSurvivesTheRequestEnding(t *testing.T) {
	testsupport.RequireDB(t)

	release := make(chan struct{})
	provider := newMailProvider(t, http.StatusOK, release)
	logs := testsupport.NewLogRecorder()
	env := alertEnv(t, provider, logs)
	product := seedAlertProduct(t, env)

	body, err := json.Marshal(testsupport.CheckoutBody(
		testsupport.Line(product.ID, product.Variants["Bone"], 1)))
	if err != nil {
		t.Fatalf("encode checkout body: %v", err)
	}

	// Built by hand rather than through Env.Do, because the point of the test
	// is the request's context.
	requestCtx, cancelRequest := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders", bytes.NewReader(body)).
		WithContext(requestCtx)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	env.Engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body=%s)", rec.Code, rec.Body.String())
	}

	// The provider has the request in its hands; now end the request, exactly
	// as a real server does once the response has gone out.
	select {
	case <-provider.requests:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the mail provider was never called")
	}
	cancelRequest()
	close(release)

	line := logs.WaitForMessage(t, 5*time.Second, "order alert email sent")
	if line.Attr("order_number") == "" {
		t.Errorf("success line carries no order number: %s", line)
	}
	if _, failed := logs.Find("order alert email failed"); failed {
		t.Error("the alert failed after the request ended: the request context " +
			"was passed to the notifier")
	}
}
