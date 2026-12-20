package integration

// The owner's quote alert, driven through the real router. Same rules as the
// order alert: nothing here reaches api.resend.com, and the customer's answer
// never depends on the mailer.

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

func quoteAlertBody() map[string]any {
	return map[string]any{
		"name":        "Quote Caller",
		"phone":       "+91 98765 43210",
		"description": "A bracket for a 25 mm pipe",
		"material":    "PETG",
		"finish":      "fine",
		"quantity":    3,
	}
}

func TestQuoteAlertIsSentWhenAQuoteArrives(t *testing.T) {
	testsupport.RequireDB(t)

	provider := newMailProvider(t, http.StatusOK, nil)
	logs := testsupport.NewLogRecorder()
	env := alertEnv(t, provider, logs)

	res := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/quotes", Body: quoteAlertBody()})
	res.ExpectStatus(t, http.StatusCreated)

	select {
	case body := <-provider.requests:
		if !containsAll(body, "Q-0001", "Quote Caller", "PETG", "owner@utsushi.test") {
			t.Errorf("alert does not describe the quote: %s", body)
		}
		if strings.Contains(body, "re_test_key") {
			t.Errorf("the API key leaked into the message body: %s", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the mail provider was never called")
	}
	logs.WaitForMessage(t, 5*time.Second, "quote alert email sent")
}

func TestQuoteSucceedsWithABrokenMailProvider(t *testing.T) {
	testsupport.RequireDB(t)

	provider := newMailProvider(t, http.StatusInternalServerError, nil)
	logs := testsupport.NewLogRecorder()
	env := alertEnv(t, provider, logs)

	res := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/quotes", Body: quoteAlertBody()})
	res.ExpectStatus(t, http.StatusCreated)

	line := logs.WaitForMessage(t, 5*time.Second, "quote alert email failed")
	if line.Attr("quote_reference") != "Q-0001" || line.Attr("provider_status") != "500" {
		t.Errorf("warning = reference %q, status %q", line.Attr("quote_reference"), line.Attr("provider_status"))
	}
}

func TestQuoteResponseDoesNotWaitForTheMailProvider(t *testing.T) {
	testsupport.RequireDB(t)

	release := make(chan struct{})
	provider := newMailProvider(t, http.StatusOK, release)
	env := alertEnv(t, provider, nil)

	done := make(chan int, 1)
	go func() {
		res := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/quotes", Body: quoteAlertBody()})
		done <- res.Status
	}()
	select {
	case status := <-done:
		if status != http.StatusCreated {
			t.Fatalf("status = %d, want 201", status)
		}
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("POST /quotes did not answer while the mail provider was hanging")
	}
	close(release)
}

func TestQuoteAlertDisabledMakesNoProviderCall(t *testing.T) {
	testsupport.RequireDB(t)

	provider := newMailProvider(t, http.StatusOK, nil) // started, never configured in
	env := alertEnv(t, nil, nil)

	res := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/quotes", Body: quoteAlertBody()})
	res.ExpectStatus(t, http.StatusCreated)
	time.Sleep(200 * time.Millisecond)
	if n := provider.calls.Load(); n != 0 {
		t.Errorf("provider called %d times with alerts off", n)
	}
}

// A rejected quote was never saved, so the owner must not hear about it.
func TestInvalidQuoteSendsNoAlert(t *testing.T) {
	testsupport.RequireDB(t)

	provider := newMailProvider(t, http.StatusOK, nil)
	env := alertEnv(t, provider, nil)

	bad := quoteAlertBody()
	bad["material"] = "unobtainium"
	res := env.Do(t, testsupport.Request{Method: http.MethodPost, Path: "/api/v1/quotes", Body: bad})
	if res.Status == http.StatusCreated {
		t.Fatalf("a bad quote was accepted")
	}
	time.Sleep(200 * time.Millisecond)
	if n := provider.calls.Load(); n != 0 {
		t.Errorf("provider called %d times for a rejected quote", n)
	}
}
