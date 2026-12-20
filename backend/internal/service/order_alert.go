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
	// A nil notifier, a notifier with no API key, or no order at all: in each
	// case the shop is exactly as it was before this feature existed. The
	// "disabled" fact is logged once at startup by whoever built the service,
	// not here, because here is once per order.
	if o == nil || s.alerts == nil || !s.alerts.Enabled() {
		return
	}

	// The message and the order number are built here, on this goroutine,
	// while the order is still ours alone. The goroutine below reads nothing
	// the caller may still be writing.
	msg := notify.Message{
		Subject: orderAlertSubject(o),
		Body:    orderAlertBody(o, s.adminBaseURL),
	}
	number := o.OrderNumber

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

	go func() {
		defer cancel()

		if err := s.alerts.Send(sendCtx, msg); err != nil {
			// The order number and the provider's status, so the owner can be
			// told why an alert never arrived. Not the message, not the
			// request body: that holds the customer's name and phone number
			// and has no business in a log file.
			s.logger().Warn("order alert email failed",
				"order_number", number,
				"provider_status", notify.StatusOf(err),
				"error", err,
			)
			return
		}
		s.logger().Info("order alert email sent", "order_number", number)
	}()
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
	var b strings.Builder

	fmt.Fprintf(&b, "Order %s was just placed.\n\n", o.OrderNumber)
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
