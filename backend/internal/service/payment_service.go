package service

// Online payment through PayU.
//
// The shape of the trust here, which everything below follows:
//
//   - What an order costs is read from our database, never from the browser.
//   - A payment is only believed when PayU's own signature is on it, or when
//     we have asked PayU's server directly (verify_payment) and it said so.
//     A customer's browser carrying a "success" with no valid signature
//     changes nothing.
//   - The three ways a result can arrive (the customer returning, PayU's own
//     notification, the owner pressing "re-check") all end in the same
//     repository call, which takes turns under a row lock. Repeats are
//     harmless.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/Ash-0002/utsushi/backend/internal/notify"
	"github.com/Ash-0002/utsushi/backend/internal/payu"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/validator"
)

// PayUGateway is the one thing the service asks of PayU's servers. The real
// client satisfies it; tests supply a stand-in.
type PayUGateway interface {
	Verify(ctx context.Context, txnid string) (*payu.Txn, error)
}

// PaymentConfig is what the service needs from configuration.
type PaymentConfig struct {
	Account   payu.Account
	ReturnURL string // where PayU sends the customer's browser back to
	UPIOnly   bool   // limit PayU's page to UPI
}

type PaymentService struct {
	orders       *repository.OrderRepo
	payments     *repository.PaymentRepo
	cfg          PaymentConfig
	gateway      PayUGateway
	alerts       notify.Sender
	adminBaseURL string
	log          *slog.Logger
}

func NewPaymentService(o *repository.OrderRepo, p *repository.PaymentRepo, cfg PaymentConfig,
	gateway PayUGateway, alerts notify.Sender, adminBaseURL string, log *slog.Logger) *PaymentService {
	if log == nil {
		log = slog.Default()
	}
	return &PaymentService{
		orders: o, payments: p, cfg: cfg, gateway: gateway,
		alerts: alerts, adminBaseURL: adminBaseURL, log: log,
	}
}

// Results a customer can be shown when PayU sends them back.
const (
	ReturnSuccess    = "success"
	ReturnFailed     = "failed"
	ReturnPending    = "pending"
	ReturnUnverified = "unverified" // we could not confirm either way
)

// ReturnResult is where to send the customer after PayU. OrderNumber is empty
// for a transaction we never issued.
type ReturnResult struct {
	OrderNumber string
	Result      string
}

// newTxnID makes a transaction id PayU has not seen: 22 characters, inside
// PayU's 25 limit, and unguessable so that nobody can pre-register a
// transaction for someone else's order.
func newTxnID() (string, error) {
	var b [10]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "ut" + hex.EncodeToString(b[:]), nil
}

// Start prepares the form that sends a customer to PayU for one order.
//
// The order number plus the phone number is the customer's proof that the
// order is theirs, the same proof public tracking asks for, and a mismatch
// is "not found" for the same reason: the endpoint must not confirm that an
// order number exists.
func (s *PaymentService) Start(ctx context.Context, orderNumber, phone string) (*payu.Form, error) {
	normalised := validator.NormalisePhone(phone)
	if normalised == "" {
		return nil, ErrNotFound
	}
	order, err := s.orders.FindByNumber(ctx, strings.ToUpper(strings.TrimSpace(orderNumber)))
	if err != nil {
		return nil, fmt.Errorf("find order: %w", err)
	}
	if order == nil || order.Phone != normalised {
		return nil, ErrNotFound
	}

	switch {
	case order.PaymentMethod != PaymentPayU:
		return nil, fmt.Errorf("%w: this order is not set up for online payment", ErrConflict)
	case order.Status == "cancelled":
		return nil, fmt.Errorf("%w: this order was cancelled", ErrConflict)
	case order.PaymentStatus != "pending" && order.PaymentStatus != "failed":
		return nil, fmt.Errorf("%w: this order is already paid", ErrConflict)
	case order.TotalPaise <= 0:
		return nil, fmt.Errorf("%w: nothing to pay on this order", ErrConflict)
	case order.Email == nil || strings.TrimSpace(*order.Email) == "":
		return nil, NewFieldError(map[string]string{"email": "Enter your email to pay online."})
	}

	txnid, err := newTxnID()
	if err != nil {
		return nil, fmt.Errorf("transaction id: %w", err)
	}
	// The attempt is written BEFORE the customer leaves. If PayU answers
	// faster than a second write could, the answer still has a row to land on.
	if err := s.payments.CreateAttempt(ctx, order.ID, txnid, order.TotalPaise); err != nil {
		return nil, fmt.Errorf("record payment attempt: %w", err)
	}

	form := s.cfg.Account.CheckoutForm(payu.Checkout{
		TxnID:       txnid,
		AmountPaise: order.TotalPaise,
		ProductInfo: payu.CleanProductInfo("Order " + order.OrderNumber),
		FirstName:   payu.CleanFirstName(order.CustomerName),
		Email:       strings.TrimSpace(*order.Email),
		Phone:       order.Phone,
		ReturnURL:   s.cfg.ReturnURL,
		UPIOnly:     s.cfg.UPIOnly,
	})
	s.log.Info("payment started", "order_number", order.OrderNumber, "txnid", txnid)
	return &form, nil
}

// HandleReturn deals with the customer's browser coming back from PayU. get
// reads one posted field.
//
// The browser is not trusted to be honest, so a result that does not carry
// PayU's signature is not discarded but checked at the source: we ask PayU's
// server about that one transaction and believe only its answer.
func (s *PaymentService) HandleReturn(ctx context.Context, get func(string) string) ReturnResult {
	txnid := strings.TrimSpace(get("txnid"))
	if txnid == "" || len(txnid) > 40 {
		return ReturnResult{}
	}
	orderNumber, _, found, err := s.payments.Lookup(ctx, txnid)
	if err != nil {
		s.log.Error("payment return: lookup failed", "error", err)
		return ReturnResult{}
	}
	if !found {
		return ReturnResult{}
	}

	signed := get("key") == s.cfg.Account.Key && payu.VerifyResponse(s.cfg.Account.Salt, get)

	var res repository.PaymentResult
	if signed {
		amount, known := payu.ParseAmount(get("amount"))
		res = repository.PaymentResult{
			TxnID:       txnid,
			Outcome:     string(payu.Classify(get("status"), get("unmappedstatus"))),
			AmountPaise: amount,
			AmountKnown: known,
			PayUID:      get("mihpayid"),
			BankRef:     get("bank_ref_num"),
			Mode:        get("mode"),
			Message:     firstText(get("error_Message"), get("error_message"), get("field9")),
		}
	} else {
		// No valid signature: ask PayU directly. This is also the path a
		// forged "success" takes, and PayU's answer to it is "no".
		txn, err := s.gateway.Verify(ctx, txnid)
		switch {
		case errors.Is(err, payu.ErrTxnNotFound):
			return ReturnResult{OrderNumber: orderNumber, Result: ReturnPending}
		case err != nil:
			s.log.Warn("payment return: verify failed", "order_number", orderNumber, "error", err)
			return ReturnResult{OrderNumber: orderNumber, Result: ReturnUnverified}
		}
		res = resultFromTxn(txnid, txn)
	}

	return ReturnResult{OrderNumber: orderNumber, Result: s.apply(ctx, res)}
}

// HandleWebhook is PayU's own server-to-server notification.
//
// It is treated as a nudge, never as evidence: all it can do is make us ask
// PayU about that one transaction. A forged notification therefore cannot
// mark anything paid, because the answer comes from PayU and not from the
// request. The payload's exact shape is not relied on for the same reason:
// only the transaction id is read.
func (s *PaymentService) HandleWebhook(ctx context.Context, txnid string) {
	txnid = strings.TrimSpace(txnid)
	if txnid == "" || len(txnid) > 40 {
		return
	}
	_, status, found, err := s.payments.Lookup(ctx, txnid)
	if err != nil {
		s.log.Error("payment webhook: lookup failed", "error", err)
		return
	}
	if !found || status == "success" {
		return
	}
	txn, err := s.gateway.Verify(ctx, txnid)
	if err != nil {
		if !errors.Is(err, payu.ErrTxnNotFound) {
			s.log.Warn("payment webhook: verify failed", "error", err)
		}
		return
	}
	s.apply(ctx, resultFromTxn(txnid, txn))
}

// Recheck asks PayU about every attempt on an order that is not known to have
// succeeded. It is the owner's answer to "the customer says they paid and the
// order still says pending", and the cure for a missed notification.
func (s *PaymentService) Recheck(ctx context.Context, orderID string) error {
	ids, err := s.payments.Unsettled(ctx, orderID)
	if err != nil {
		return fmt.Errorf("list attempts: %w", err)
	}
	if len(ids) == 0 {
		return fmt.Errorf("%w: there is no online payment to check on this order", ErrConflict)
	}

	failed := 0
	for _, id := range ids {
		txn, err := s.gateway.Verify(ctx, id)
		switch {
		case errors.Is(err, payu.ErrTxnNotFound):
			continue // the customer never reached PayU with this one
		case err != nil:
			failed++
			s.log.Warn("payment recheck: verify failed", "error", err)
			continue
		}
		s.apply(ctx, resultFromTxn(id, txn))
	}
	if failed == len(ids) {
		return fmt.Errorf("%w: PayU could not be reached, try again in a minute", ErrUnavailable)
	}
	return nil
}

// apply records a result and tells the owner what the owner needs to hear. It
// returns the word the customer is shown.
func (s *PaymentService) apply(ctx context.Context, res repository.PaymentResult) string {
	applied, err := s.payments.Apply(ctx, res)
	if err != nil {
		if !errors.Is(err, repository.ErrUnknownTxn) {
			s.log.Error("payment apply failed", "error", err)
		}
		return ReturnUnverified
	}

	if applied.NewlyPaid || applied.Anomaly != "" {
		s.alertOwner(ctx, applied)
	}
	s.log.Info("payment result applied",
		"order_number", applied.OrderNumber,
		"outcome", res.Outcome,
		"payment_status", applied.PaymentStatus,
		"anomaly", applied.Anomaly != "",
	)

	switch applied.PaymentStatus {
	case "paid":
		return ReturnSuccess
	case "failed":
		return ReturnFailed
	default:
		return ReturnPending
	}
}

func (s *PaymentService) alertOwner(ctx context.Context, a *repository.PaymentApplied) {
	order, err := s.orders.FindByID(ctx, a.OrderID)
	if err != nil || order == nil {
		return
	}
	var msg notify.Message
	if a.Anomaly != "" {
		msg = notify.Message{
			Subject: paymentProblemSubject(order),
			Body:    paymentProblemBody(order, s.adminBaseURL, a.Anomaly),
		}
	} else {
		msg = notify.Message{
			Subject: orderPaidSubject(order),
			Body:    orderPaidBody(order, s.adminBaseURL),
		}
	}
	sendOwnerAlert(ctx, s.alerts, s.log, msg, order.OrderNumber)
}

// resultFromTxn turns PayU's verify_payment answer into the form Apply takes.
func resultFromTxn(txnid string, t *payu.Txn) repository.PaymentResult {
	return repository.PaymentResult{
		TxnID:       txnid,
		Outcome:     string(t.Outcome),
		AmountPaise: t.AmountPaise,
		AmountKnown: t.AmountKnown,
		PayUID:      t.PayUID,
		BankRef:     t.BankRef,
		Mode:        t.Mode,
		Message:     t.Message,
	}
}

func firstText(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
