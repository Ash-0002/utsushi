package service

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/notify"
)

func alertTestQuote() *models.Quote {
	email, colour, file := "asha@example.test", "Slate", "quote/2026/12/0123456789abcdef0123456789abcdef.stl"
	name := "bracket.stl"
	needed := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	return &models.Quote{
		Reference: "Q-0007", Name: "Asha Menon", Phone: "9876543210", Email: &email,
		Description: "A bracket for a 25 mm pipe", Material: "PETG", ColourName: &colour,
		Finish: "fine", Quantity: 3, NeededBy: &needed, FileURL: &file, FileName: &name,
		ReferenceImageURLs: []string{"quote/2026/12/fedcba9876543210fedcba9876543210.jpg"},
	}
}

func newQuoteAlertService(s notify.Sender, log *slog.Logger) *QuoteService {
	return NewQuoteService(nil, nil, s, testAdminBaseURL, log)
}

func TestQuoteAlertContent(t *testing.T) {
	q := alertTestQuote()
	if got, want := quoteAlertSubject(q), "New quote request Q-0007 - 3 x PETG"; got != want {
		t.Errorf("subject = %q, want %q", got, want)
	}
	body := quoteAlertBody(q, testAdminBaseURL)
	for _, want := range []string{
		"Q-0007", "Asha Menon", "9876543210", "asha@example.test",
		"Quantity: 3", "Material: PETG", "Finish: fine", "Colour: Slate",
		"Needed by: 24 Dec 2026", "Attached: bracket.stl", "Photos: 1",
		"A bracket for a 25 mm pipe", "https://admin.example.test/admin/quotes",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body is missing %q\n---\n%s", want, body)
		}
	}
	// Private storage keys must never be in an email.
	for _, unwanted := range []string{"quote/2026", "0123456789abcdef", ".jpg", "Bearer", "re_"} {
		if strings.Contains(body, unwanted) {
			t.Errorf("body contains %q\n---\n%s", unwanted, body)
		}
	}
}

// The subject is a header line: customer-typed text, including newlines, must
// not be able to reach it.
func TestQuoteAlertSubjectCarriesNoCustomerText(t *testing.T) {
	q := alertTestQuote()
	q.Name = "Evil\r\nBcc: someone@example.test"
	q.Description = "x\r\nSubject: spoof"
	if s := quoteAlertSubject(q); strings.ContainsAny(s, "\r\n") || strings.Contains(s, "Evil") {
		t.Errorf("subject = %q", s)
	}
}

func TestQuoteAlertTrimsALongDescriptionByCharacters(t *testing.T) {
	q := alertTestQuote()
	q.Description = strings.Repeat("ऐ", 900) // multi-byte on purpose
	body := quoteAlertBody(q, "")
	if !strings.Contains(body, "...") || strings.Contains(body, strings.Repeat("ऐ", 301)) {
		t.Errorf("description was not cut to 300 characters")
	}
	if strings.Contains(body, "admin panel") {
		t.Errorf("a link was offered with no admin base URL")
	}
}

func TestQuoteAlertSendSurvivesRequestContextCancellation(t *testing.T) {
	sender := &fakeSender{
		enabled: true, entered: make(chan notify.Message, 1),
		release: make(chan struct{}), finished: make(chan sendOutcome, 1),
	}
	svc := newQuoteAlertService(sender, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))

	reqCtx, cancel := context.WithCancel(context.Background())
	svc.notifyQuoteReceived(reqCtx, alertTestQuote())
	select {
	case <-sender.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the sender was never called")
	}
	cancel()
	close(sender.release)

	select {
	case out := <-sender.finished:
		if out.ctxErr != nil {
			t.Fatalf("send was handed the request context, which died with the request: %v", out.ctxErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the send never finished")
	}
	if _, ok := sender.lastDeadline(); !ok {
		t.Error("the send has no deadline of its own")
	}
}

func TestQuoteAlertLogsHonestlyWithoutLeakingTheCustomer(t *testing.T) {
	logs := &lockedBuffer{}
	sender := &fakeSender{enabled: true, finished: make(chan sendOutcome, 1),
		err: &notify.ProviderError{Status: 403, Message: "domain not verified"}}
	svc := newQuoteAlertService(sender, slog.New(slog.NewTextHandler(logs, nil)))

	svc.notifyQuoteReceived(context.Background(), alertTestQuote())
	<-sender.finished
	line := waitForLog(t, logs, "quote alert email failed")
	for _, want := range []string{"level=WARN", "quote_reference=Q-0007", "provider_status=403"} {
		if !strings.Contains(line, want) {
			t.Errorf("log line is missing %q\n%s", want, line)
		}
	}
	for _, unwanted := range []string{"Asha", "9876543210", "bracket"} {
		if strings.Contains(line, unwanted) {
			t.Errorf("log line leaks %q\n%s", unwanted, line)
		}
	}
}

func TestQuoteAlertDisabledSendsNothing(t *testing.T) {
	sender := &fakeSender{enabled: false}
	svc := newQuoteAlertService(sender, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	svc.notifyQuoteReceived(context.Background(), alertTestQuote())
	time.Sleep(50 * time.Millisecond)
	if sender.calls.Load() != 0 {
		t.Error("a disabled notifier was called")
	}
	// Neither a nil sender, a nil logger, a nil quote nor a nil context may panic.
	nilSvc := newQuoteAlertService(nil, nil)
	nilSvc.notifyQuoteReceived(context.Background(), alertTestQuote())
	svc.notifyQuoteReceived(context.Background(), nil)
}
