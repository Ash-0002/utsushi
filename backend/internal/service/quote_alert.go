package service

// The owner's "a custom-print request just came in" email. It follows the
// order alert's rules (see order_alert.go): it is sent after the quote is
// saved, on its own goroutine with its own deadline, and a failure can only
// be logged, never returned. A quote is a sales lead that goes cold in a day,
// which is why this exists at all.

import (
	"context"
	"fmt"
	"github.com/Ash-0002/utsushi/backend/internal/background"
	"log/slog"
	"strings"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/notify"
)

// quoteDescriptionPreview keeps the email glanceable. The full text, the
// model file and the photos are in the admin panel behind the login.
const quoteDescriptionPreview = 300

// notifyQuoteReceived emails the owner about a quote that is already stored,
// and returns immediately. It never returns an error: the customer's request
// is saved and their answer is on its way, so nothing here may change either.
func (s *QuoteService) notifyQuoteReceived(ctx context.Context, q *models.Quote) {
	if q == nil || s.alerts == nil || !s.alerts.Enabled() {
		return
	}

	msg := notify.Message{
		Subject: quoteAlertSubject(q),
		Body:    quoteAlertBody(q, s.adminBaseURL),
	}
	reference := q.Reference

	// The request context is cancelled the moment the response is written, and
	// this send outlives the response on purpose. WithoutCancel keeps request
	// values (the request id) and drops only the cancellation. Full reasoning
	// in notifyOrderPlaced.
	if ctx == nil {
		ctx = context.Background()
	}
	sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), alertSendTimeout)

	background.Go(func() {
		defer cancel()
		if err := s.alerts.Send(sendCtx, msg); err != nil {
			// Reference and provider status only: the message holds the
			// customer's name, phone and what they asked for.
			s.logger().Warn("quote alert email failed",
				"quote_reference", reference,
				"provider_status", notify.StatusOf(err),
				"error", err,
			)
			return
		}
		s.logger().Info("quote alert email sent", "quote_reference", reference)
	})
}

func (s *QuoteService) logger() *slog.Logger {
	if s.log == nil {
		return slog.Default()
	}
	return s.log
}

// quoteAlertSubject carries only the reference and the quantity. The
// customer's name is typed text and stays out of a header line.
func quoteAlertSubject(q *models.Quote) string {
	return fmt.Sprintf("New quote request %s - %d x %s", q.Reference, q.Quantity, q.Material)
}

func quoteAlertBody(q *models.Quote, adminBaseURL string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Quote request %s just came in.\n\n", q.Reference)
	fmt.Fprintf(&b, "Customer: %s\nPhone: %s\n", q.Name, q.Phone)
	if q.Email != nil && *q.Email != "" {
		fmt.Fprintf(&b, "Email: %s\n", *q.Email)
	}

	fmt.Fprintf(&b, "\nQuantity: %d\nMaterial: %s\nFinish: %s\n", q.Quantity, q.Material, q.Finish)
	if q.ColourName != nil && *q.ColourName != "" {
		fmt.Fprintf(&b, "Colour: %s\n", *q.ColourName)
	}
	if q.NeededBy != nil {
		fmt.Fprintf(&b, "Needed by: %s\n", q.NeededBy.Format("2 Jan 2006"))
	}

	// Say that files exist, never where they are: their keys are private.
	if q.FileURL != nil && *q.FileURL != "" {
		name := "a model file"
		if q.FileName != nil && *q.FileName != "" {
			name = *q.FileName
		}
		fmt.Fprintf(&b, "Attached: %s\n", name)
	}
	if n := len(q.ReferenceImageURLs); n > 0 {
		fmt.Fprintf(&b, "Photos: %d\n", n)
	}

	if d := strings.TrimSpace(q.Description); d != "" {
		fmt.Fprintf(&b, "\nWhat they asked for:\n%s\n", previewText(d, quoteDescriptionPreview))
	}

	if link := quoteAdminLink(adminBaseURL); link != "" {
		fmt.Fprintf(&b, "\nQuote it in the admin panel:\n%s\n", link)
	}
	return b.String()
}

// previewText cuts to n characters (not bytes, so a Devanagari or emoji
// description is never split mid-character) and marks the cut.
func previewText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimRight(string(r[:n]), " \n") + "..."
}

func quoteAdminLink(adminBaseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(adminBaseURL), "/")
	if base == "" {
		return ""
	}
	return base + "/quotes"
}
