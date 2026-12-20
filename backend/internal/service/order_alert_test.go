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

const testAdminBaseURL = "https://admin.example.test/admin"

// alertTestOrder is an order as it looks straight after Create: ids and
// numbers filled in by the insert, money in paise, nothing formatted.
func alertTestOrder() *models.Order {
	bone, slate := "Bone", "Slate"
	email := "buyer@example.test"
	return &models.Order{
		ID:            "8f1c4c1e-0000-4000-8000-00000000abcd",
		OrderNumber:   "UTS-00041",
		CustomerName:  "Asha Menon",
		Phone:         "9876543210",
		Email:         &email,
		AddressLine1:  "12 Sector 62",
		City:          "Noida",
		State:         "Uttar Pradesh",
		Pincode:       "201301",
		SubtotalPaise: 104800,
		ShippingPaise: 6000,
		TotalPaise:    110800,
		Status:        "received",
		PaymentStatus: "pending",
		PaymentMethod: "upi_manual",
		Channel:       "web",
		Items: []models.OrderItem{
			{
				ProductNameSnapshot: "Desk tray",
				ColourSnapshot:      &bone,
				UnitPricePaise:      49900,
				Quantity:            2,
				LineTotalPaise:      99800,
			},
			{
				ProductNameSnapshot: "Pen pot",
				ColourSnapshot:      &slate,
				UnitPricePaise:      5000,
				Quantity:            1,
				LineTotalPaise:      5000,
			},
		},
	}
}

// TestOrderAlertContent checks the owner can act on the email without opening
// anything else: which order, who, how to reach them, what they bought, what
// it came to, whether it is paid, and where to go next.
func TestOrderAlertContent(t *testing.T) {
	o := alertTestOrder()

	subject := orderAlertSubject(o)
	// 110800 paise is Rs 1108, which is the only reading of that number a
	// subject line may ever show.
	if want := "New order UTS-00041 - Rs 1108"; subject != want {
		t.Errorf("subject = %q, want %q", subject, want)
	}

	body := orderAlertBody(o, testAdminBaseURL)
	for _, want := range []string{
		"UTS-00041",
		"Asha Menon",
		"9876543210",
		"2 x Desk tray (Bone) - Rs 998",
		"1 x Pen pot (Slate) - Rs 50",
		"Subtotal: Rs 1048",
		"Shipping: Rs 60",
		"Total: Rs 1108",
		"Payment: pending (upi_manual)",
		"https://admin.example.test/admin/orders/8f1c4c1e-0000-4000-8000-00000000abcd",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body is missing %q\n---\n%s", want, body)
		}
	}

	// Nothing secret, and no more of the customer than the owner needs to
	// phone them. The address lives in the admin panel behind a login.
	for _, unwanted := range []string{
		"upi://", "@okhdfcbank", "re_", "Bearer", "12 Sector 62", "201301",
	} {
		if strings.Contains(body, unwanted) {
			t.Errorf("body contains %q, which must not be in an email\n---\n%s", unwanted, body)
		}
	}
}

// TestOrderAlertMoneyIsFormattedFromPaise: the alert is the one place these
// integers are read by a person, and it formats them with the same helper the
// WhatsApp message uses rather than a second one that rounds differently.
func TestOrderAlertMoneyIsFormattedFromPaise(t *testing.T) {
	cases := []struct {
		paise int
		want  string
	}{
		{0, "Rs 0"},
		{5, "Rs 0.05"},
		{6000, "Rs 60"},
		{55900, "Rs 559"},
		{49999, "Rs 499.99"},
		{15000000, "Rs 150000"},
	}
	for _, tc := range cases {
		o := alertTestOrder()
		o.TotalPaise = tc.paise
		if got, want := orderAlertSubject(o), "New order UTS-00041 - "+tc.want; got != want {
			t.Errorf("subject for %d paise = %q, want %q", tc.paise, got, want)
		}
	}
}

// TestOrderAlertLinkIsOmittedWithoutAnAdminURL: a relative link renders as
// text in a mail client, so an unconfigured base produces no link line at all
// rather than a broken one.
func TestOrderAlertLinkIsOmittedWithoutAnAdminURL(t *testing.T) {
	body := orderAlertBody(alertTestOrder(), "")
	if strings.Contains(body, "admin panel") {
		t.Errorf("body offers an admin link with no base URL configured\n---\n%s", body)
	}
	// Trailing slashes must not double up.
	body = orderAlertBody(alertTestOrder(), "https://admin.example.test/admin/")
	if !strings.Contains(body, "https://admin.example.test/admin/orders/") ||
		strings.Contains(body, "admin//orders") {
		t.Errorf("link built badly from a base with a trailing slash\n---\n%s", body)
	}
}

// TestOrderAlertSendSurvivesRequestContextCancellation is the test this
// feature exists to protect.
//
// The order is committed and the customer has been answered, which is exactly
// when net/http cancels the request context. An implementation that passed
// that context to the sender would have its HTTP call to the provider
// cancelled underneath it, and the owner's alert would quietly fail -- most of
// the time, and not always, which is worse. The sequence below reproduces that
// race deterministically: the send is held open, the request context is
// cancelled while it is in flight, and only then is the send allowed to look
// at its context.
func TestOrderAlertSendSurvivesRequestContextCancellation(t *testing.T) {
	sender := &fakeSender{
		enabled:  true,
		entered:  make(chan notify.Message, 1),
		release:  make(chan struct{}),
		finished: make(chan sendOutcome, 1),
	}
	svc := newAlertOnlyService(sender, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))

	requestCtx, cancelRequest := context.WithCancel(context.Background())
	svc.notifyOrderPlaced(requestCtx, alertTestOrder())

	// The send has started and is waiting on us.
	select {
	case <-sender.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the sender was never called")
	}

	// This is the moment the response is written and net/http tears the
	// request context down.
	cancelRequest()
	close(sender.release)

	select {
	case out := <-sender.finished:
		if out.ctxErr != nil {
			t.Fatalf("the send was handed a context that died with the request: %v\n"+
				"the request context must not be passed to the notifier", out.ctxErr)
		}
		if out.msg.Subject == "" || !strings.Contains(out.msg.Body, "UTS-00041") {
			t.Errorf("the message did not survive the hand-off: %+v", out.msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the send never finished")
	}
}

// TestOrderAlertHasItsOwnDeadline: dropping the request's cancellation must
// not mean dropping every deadline. A goroutine waiting on a dead socket for
// the life of the process is the other half of the same bug.
func TestOrderAlertHasItsOwnDeadline(t *testing.T) {
	sender := &fakeSender{
		enabled:  true,
		entered:  make(chan notify.Message, 1),
		release:  make(chan struct{}),
		finished: make(chan sendOutcome, 1),
	}
	svc := newAlertOnlyService(sender, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))

	svc.notifyOrderPlaced(context.Background(), alertTestOrder())
	select {
	case <-sender.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the sender was never called")
	}

	deadline, ok := sender.lastDeadline()
	if !ok {
		t.Fatal("the send context carries no deadline")
	}
	if remaining := time.Until(deadline); remaining <= 0 || remaining > alertSendTimeout {
		t.Errorf("deadline is %s away, want between 0 and %s", remaining, alertSendTimeout)
	}
	close(sender.release)
	<-sender.finished
}

// TestOrderAlertDoesNotBlockTheCaller: the customer's response must not wait
// for the provider, so the dispatch returns while the send is still running.
func TestOrderAlertDoesNotBlockTheCaller(t *testing.T) {
	sender := &fakeSender{
		enabled:  true,
		entered:  make(chan notify.Message, 1),
		release:  make(chan struct{}),
		finished: make(chan sendOutcome, 1),
	}
	svc := newAlertOnlyService(sender, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))

	returned := make(chan struct{})
	go func() {
		svc.notifyOrderPlaced(context.Background(), alertTestOrder())
		close(returned)
	}()

	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		t.Fatal("notifyOrderPlaced blocked on the email provider")
	}

	// Only now let the send finish, proving the return above happened while
	// the provider was still being waited on.
	<-sender.entered
	close(sender.release)
	<-sender.finished
}

// TestOrderAlertFailureIsLoggedHonestly: a failed send must leave the owner a
// trail -- which order, and what the provider said -- without copying the
// email or the customer's details into the log.
func TestOrderAlertFailureIsLoggedHonestly(t *testing.T) {
	logs := &lockedBuffer{}
	sender := &fakeSender{
		enabled:  true,
		finished: make(chan sendOutcome, 1),
		err:      &notify.ProviderError{Status: 500, Message: "Internal server error"},
	}
	svc := newAlertOnlyService(sender, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	})))

	svc.notifyOrderPlaced(context.Background(), alertTestOrder())
	select {
	case <-sender.finished:
	case <-time.After(2 * time.Second):
		t.Fatal("the send never finished")
	}

	line := waitForLog(t, logs, "order alert email failed")
	for _, want := range []string{
		"level=WARN",
		"order_number=UTS-00041",
		"provider_status=500",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("log line is missing %q\n---\n%s", want, line)
		}
	}
	// The whole request body -- name, phone, every line item -- stays out.
	for _, unwanted := range []string{"Asha Menon", "9876543210", "Desk tray"} {
		if strings.Contains(line, unwanted) {
			t.Errorf("log line leaks %q from the email\n---\n%s", unwanted, line)
		}
	}
}

// TestOrderAlertSuccessIsLogged gives the owner the other half of the trail:
// an alert that did go out.
func TestOrderAlertSuccessIsLogged(t *testing.T) {
	logs := &lockedBuffer{}
	sender := &fakeSender{enabled: true, finished: make(chan sendOutcome, 1)}
	svc := newAlertOnlyService(sender, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	})))

	svc.notifyOrderPlaced(context.Background(), alertTestOrder())
	<-sender.finished

	line := waitForLog(t, logs, "order alert email sent")
	if !strings.Contains(line, "order_number=UTS-00041") {
		t.Errorf("log line is missing the order number\n---\n%s", line)
	}
}

// TestOrderAlertDisabledSendsNothing covers the default state and the nil
// notifier: both must be as quiet as the shop was before this feature.
func TestOrderAlertDisabledSendsNothing(t *testing.T) {
	t.Run("sender reports itself disabled", func(t *testing.T) {
		logs := &lockedBuffer{}
		sender := &fakeSender{enabled: false}
		svc := newAlertOnlyService(sender, slog.New(slog.NewTextHandler(logs, nil)))

		svc.notifyOrderPlaced(context.Background(), alertTestOrder())
		time.Sleep(50 * time.Millisecond) // give a stray goroutine time to misbehave

		if n := sender.calls.Load(); n != 0 {
			t.Errorf("Send was called %d times with alerts disabled, want 0", n)
		}
		if s := logs.String(); s != "" {
			t.Errorf("a disabled notifier logged per order:\n%s", s)
		}
	})

	t.Run("no notifier at all", func(t *testing.T) {
		svc := newAlertOnlyService(nil, nil)
		// A nil sender and a nil logger: neither may panic, because the order
		// has already been taken and nothing here is allowed to matter.
		svc.notifyOrderPlaced(context.Background(), alertTestOrder())
		svc.notifyOrderPlaced(nil, alertTestOrder()) //nolint:staticcheck // a nil context must be survivable too
		svc.notifyOrderPlaced(context.Background(), nil)
		time.Sleep(20 * time.Millisecond)
	})
}

// newAlertOnlyService builds an order service with no repositories. Every
// test in this file exercises the alert path, which touches no database.
func newAlertOnlyService(sender notify.Sender, log *slog.Logger) *OrderService {
	return NewOrderService(nil, nil, nil, nil, "", sender, testAdminBaseURL, log)
}
