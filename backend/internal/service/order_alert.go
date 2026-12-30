package service

// The owner's "an order just came in" email.
//
// This file decides what the alert says and when it is sent; internal/notify
// decides how it gets there. Every amount here is paise and is formatted by
// rupees() in order_service.go, the one place in this package that turns an
// integer into money a person reads.

import (
	"context"
	"fmt"
	"github.com/Ash-0002/utsushi/backend/internal/background"
	"log/slog"
	"strings"
	"time"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/notify"
)

// alertSendTimeout is this send's own deadline, and a backstop: the notifier
// applies a shorter one of its own. It exists so that a sender which forgot
// to set a timeout cannot leave a goroutine waiting for a dead socket for the
// lifetime of the process.
const alertSendTimeout = 30 * time.Second

// notifyOrderPlaced emails the owner about an order that is already in the
// database, and returns immediately.
//
// Nothing about the order depends on the outcome. The row is committed, the
// customer's response is on its way, and a provider that is slow, broken or
// misconfigured must change neither of those things -- so this function never
// returns an error and the caller has nothing to check.
func (s *OrderService) notifyOrderPlaced(ctx context.Context, o *models.Order) {
	if o == nil {
		return
	}
	sendOwnerAlert(ctx, s.alerts, s.logger(), notify.Message{
		Subject: orderAlertSubject(o),
		Body:    orderAlertBody(o, s.adminBaseURL),
	}, o.OrderNumber)
}

// sendOwnerAlert emails the owner on a goroutine and returns at once. Both
// the order service ("new order") and the payment service ("order paid") use
// it, so the reasoning below lives in one place.
//
// A nil notifier, or one with no API key, leaves the shop exactly as it was
// before this feature existed. The "disabled" fact is logged once at startup
// by whoever built the service, not here, because here is once per alert.
func sendOwnerAlert(ctx context.Context, alerts notify.Sender, log *slog.Logger,
	msg notify.Message, number string) {

	if alerts == nil || !alerts.Enabled() {
		return
	}
	if log == nil {
		log = slog.Default()
	}

	/*
	 * Why the request context is thrown away here.
	 *
	 * ctx is the Gin request context, and net/http cancels it the instant the
	 * response is written. The send below outlives the request by design: the
	 * order is committed and the customer is already being answered. Handed
	 * the request context, the in-flight HTTP call to the provider would be
	 * cancelled underneath us and the alert would fail with "context
	 * canceled" -- and only sometimes, because a provider that answers in
	 * under a millisecond occasionally wins the race. An alert that arrives
	 * on a quiet afternoon and vanishes under load is the worst version of
	 * this bug, so the context is replaced rather than passed through.
	 *
	 * context.WithoutCancel keeps any request-scoped values (a request id put
	 * there by middleware still correlates in the logs) and drops only the
	 * cancellation. The deadline below is this send's own.
	 */
	if ctx == nil {
		ctx = context.Background()
	}
	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), alertSendTimeout)

	background.Go(func() {
		defer cancel()

		if err := alerts.Send(sendCtx, msg); err != nil {
			// The order number and the provider's status, so the owner can be
			// told why an alert never arrived. Not the message, not the
			// request body: that holds the customer's name and phone number
			// and has no business in a log file.
			log.Warn("order alert email failed",
				"order_number", number,
				"provider_status", notify.StatusOf(err),
				"error", err,
			)
			return
		}
		log.Info("order alert email sent", "order_number", number)
	})
}

// logger returns the service's logger, or the process default when the
// service was built without one. A missing logger must not panic on the one
// code path whose whole purpose is to report trouble.
func (s *OrderService) logger() *slog.Logger {
	if s.log == nil {
		return slog.Default()
	}
	return s.log
}

// orderAlertSubject puts the two things worth seeing on a phone's lock screen
// in the subject: which order, and how much.
func orderAlertSubject(o *models.Order) string {
	return fmt.Sprintf("New order %s - %s", o.OrderNumber, rupees(o.TotalPaise))
}

// orderAlertBody writes the plain-text alert.
//
// What is deliberately absent: the delivery address, the UPI VPA, and
// anything else secret or sensitive. The address is a customer's home and the
// admin panel already shows it to whoever is signed in; an alert exists to
// say "go and look", not to be the record.
func orderAlertBody(o *models.Order, adminBaseURL string) string {
	return orderAlertText(o, adminBaseURL, fmt.Sprintf("Order %s was just placed.", o.OrderNumber))
}

// orderPaidSubject and orderPaidBody are the alert for an order PayU has
// confirmed. For an online order this is the only alert: the order is not
// worth the owner's attention until the money is in.
func orderPaidSubject(o *models.Order) string {
	return fmt.Sprintf("Paid: order %s - %s", o.OrderNumber, rupees(o.TotalPaise))
}

func orderPaidBody(o *models.Order, adminBaseURL string) string {
	return orderAlertText(o, adminBaseURL,
		fmt.Sprintf("Order %s was just paid online and is queued.", o.OrderNumber))
}

// paymentProblemSubject and paymentProblemBody tell the owner about a payment
// that needs a decision (wrong amount, paid twice, paid after cancelling).
func paymentProblemSubject(o *models.Order) string {
	return fmt.Sprintf("Check payment: order %s", o.OrderNumber)
}

func paymentProblemBody(o *models.Order, adminBaseURL, problem string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Order %s (%s) has a payment that needs your attention.\n\n%s\n",
		o.OrderNumber, rupees(o.TotalPaise), problem)
	if link := orderAdminLink(adminBaseURL, o.ID); link != "" {
		fmt.Fprintf(&b, "\nOpen it in the admin panel:\n%s\n", link)
	}
	return b.String()
}

func orderAlertText(o *models.Order, adminBaseURL, headline string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "%s\n\n", headline)
	fmt.Fprintf(&b, "Customer: %s\nPhone: %s\n\n", o.CustomerName, o.Phone)

	b.WriteString("Items:\n")
	for _, it := range o.Items {
		colour := ""
		if it.ColourSnapshot != nil && *it.ColourSnapshot != "" {
			colour = " (" + *it.ColourSnapshot + ")"
		}
		fmt.Fprintf(&b, "  %d x %s%s - %s\n",
			it.Quantity, it.ProductNameSnapshot, colour, rupees(it.LineTotalPaise))
	}

	fmt.Fprintf(&b, "\nSubtotal: %s\n%sShipping: %s\nTotal: %s\n",
		rupees(o.SubtotalPaise), discountLine(o), rupees(o.ShippingPaise), rupees(o.TotalPaise))

	fmt.Fprintf(&b, "\nPayment: %s", valueOr(o.PaymentStatus, "unknown"))
	if o.PaymentMethod != "" {
		fmt.Fprintf(&b, " (%s)", o.PaymentMethod)
	}
	b.WriteString("\n")

	if link := orderAdminLink(adminBaseURL, o.ID); link != "" {
		fmt.Fprintf(&b, "\nOpen it in the admin panel:\n%s\n", link)
	}
	return b.String()
}

// orderAdminLink is the admin panel's own route for one order. An empty base
// yields an empty string and the alert simply has no link, the same contract
// an unconfigured shop number gives whatsappUrl.
func orderAdminLink(adminBaseURL, orderID string) string {
	base := strings.TrimRight(strings.TrimSpace(adminBaseURL), "/")
	if base == "" || orderID == "" {
		return ""
	}
	return base + "/orders/" + orderID
}

func valueOr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
