package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/models"
)

// PaymentRepo stores PayU attempts and applies PayU's answers to orders.
type PaymentRepo struct{ db *db.DB }

func NewPaymentRepo(d *db.DB) *PaymentRepo { return &PaymentRepo{db: d} }

// ErrUnknownTxn means no attempt has this transaction id. PayU can send
// anything to a public address, so this is an expected answer, not a fault.
var ErrUnknownTxn = errors.New("unknown payment transaction")

// CreateAttempt records that a customer is about to be sent to PayU.
//
// The amount is the order's total at this moment, copied. PayU's answer is
// later compared with this number and with nothing the browser carried.
//
// An order whose last attempt failed goes back to "pending" here: a new
// attempt is in flight, and showing the old failure while the customer is
// mid-payment would invite them to pay a second time.
func (r *PaymentRepo) CreateAttempt(ctx context.Context, orderID, txnid string, amountPaise int) error {
	return r.db.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO payment_attempts (order_id, txnid, amount_paise)
			VALUES ($1, $2, $3)`, orderID, txnid, amountPaise); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE orders SET payment_status = 'pending'
			 WHERE id = $1 AND payment_status = 'failed'`, orderID)
		return err
	})
}

// ForOrder lists an order's attempts, newest first, for the admin screen.
func (r *PaymentRepo) ForOrder(ctx context.Context, orderID string) ([]models.PaymentAttempt, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, txnid, status, amount_paise, mode, provider_ref, bank_ref,
		       error_message, created_at, updated_at
		  FROM payment_attempts
		 WHERE order_id = $1
		 ORDER BY created_at DESC`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.PaymentAttempt
	for rows.Next() {
		var a models.PaymentAttempt
		if err := rows.Scan(&a.ID, &a.TxnID, &a.Status, &a.AmountPaise, &a.Mode,
			&a.ProviderRef, &a.BankRef, &a.ErrorMessage, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Unsettled returns the transaction ids of an order's attempts that are not
// known to have succeeded, newest first and capped. These are the ones worth
// asking PayU about.
func (r *PaymentRepo) Unsettled(ctx context.Context, orderID string) ([]string, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT txnid FROM payment_attempts
		 WHERE order_id = $1 AND status <> 'success'
		 ORDER BY created_at DESC
		 LIMIT 5`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Lookup finds the order behind a transaction id. found is false for an id we
// never issued.
func (r *PaymentRepo) Lookup(ctx context.Context, txnid string) (orderNumber, attemptStatus string, found bool, err error) {
	err = r.db.Pool.QueryRow(ctx, `
		SELECT o.order_number, a.status
		  FROM payment_attempts a
		  JOIN orders o ON o.id = a.order_id
		 WHERE a.txnid = $1`, txnid).Scan(&orderNumber, &attemptStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return orderNumber, attemptStatus, true, nil
}

// PaymentResult is PayU's verdict on one attempt, from whichever route it
// arrived by. Outcome is "success", "failure" or "pending".
type PaymentResult struct {
	TxnID       string
	Outcome     string
	AmountPaise int
	// AmountKnown is false when the answer carried no readable amount. A
	// success with no amount to compare is not accepted.
	AmountKnown bool
	PayUID      string
	BankRef     string
	Mode        string
	Message     string
}

// PaymentApplied says what applying a result did.
type PaymentApplied struct {
	OrderID     string
	OrderNumber string
	// PaymentStatus is the order's payment status AFTER this call. It, and not
	// the result that arrived, decides what the customer is told: a late
	// "failure" for an attempt after another one succeeded must not make a
	// paid order look unpaid.
	PaymentStatus string
	// NewlyPaid is true only for the call that moved the order to paid, so
	// the owner is alerted once however many times PayU repeats itself.
	NewlyPaid bool
	// Anomaly is set when something needs the owner's eyes: a payment of the
	// wrong amount, a second payment for a paid order, money that arrived
	// after cancellation. It is written to the attempt row, which only the
	// admin sees, and never to the order timeline, which the customer reads.
	Anomaly string
}

const maxPaymentMessage = 200

// cleanMessage keeps a bank's failure text short and printable: it is stored,
// shown on the admin screen and written into the order's timeline.
func cleanMessage(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
		if b.Len() >= maxPaymentMessage {
			break
		}
	}
	return b.String()
}

// Apply records PayU's verdict and moves the order accordingly, all in one
// transaction with the attempt and the order rows locked.
//
// The three routes that report a payment (the customer's browser coming back,
// PayU's server notification, the owner's "re-check" button) can all arrive
// at once for the same attempt. The lock makes them take turns, and the first
// one in does the work; the rest see an attempt that is already settled and
// change nothing. That is what makes it safe for PayU to repeat itself.
func (r *PaymentRepo) Apply(ctx context.Context, res PaymentResult) (*PaymentApplied, error) {
	var out *PaymentApplied

	err := r.db.InTx(ctx, func(tx pgx.Tx) error {
		var attemptID, orderID, attemptStatus string
		var attemptAmount int
		err := tx.QueryRow(ctx, `
			SELECT id, order_id, status, amount_paise
			  FROM payment_attempts WHERE txnid = $1 FOR UPDATE`, res.TxnID).
			Scan(&attemptID, &orderID, &attemptStatus, &attemptAmount)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnknownTxn
		}
		if err != nil {
			return err
		}

		var number, orderStatus, payStatus string
		if err := tx.QueryRow(ctx, `
			SELECT order_number, status, payment_status
			  FROM orders WHERE id = $1 FOR UPDATE`, orderID).
			Scan(&number, &orderStatus, &payStatus); err != nil {
			return err
		}

		out = &PaymentApplied{OrderID: orderID, OrderNumber: number, PaymentStatus: payStatus}

		// event writes to the order's timeline. A payment change that left no
		// trace would be invisible, and this is the only audit log.
		event := func(from, to, note string) error {
			_, err := tx.Exec(ctx, `
				INSERT INTO order_events (order_id, from_status, to_status, note)
				VALUES ($1, $2, $3, $4)`, orderID, from, to, note)
			return err
		}

		switch res.Outcome {
		case "success":
			// The amount PayU took must be the amount we asked for. A mismatch
			// is not marked paid however confident the rest of the answer
			// looks: it goes to the owner as a note to look at.
			if !res.AmountKnown || res.AmountPaise != attemptAmount {
				if attemptStatus == "success" {
					return nil
				}
				out.Anomaly = "PayU reported a payment whose amount does not match this order. " +
					"It was not marked paid. Check the PayU dashboard."
				return setAttemptNote(ctx, tx, attemptID, out.Anomaly)
			}
			if attemptStatus == "success" {
				return nil // a repeat of what is already recorded
			}

			if _, err := tx.Exec(ctx, `
				UPDATE payment_attempts
				   SET status = 'success', provider_ref = NULLIF($2, ''),
				       bank_ref = NULLIF($3, ''), mode = NULLIF($4, ''),
				       error_message = NULL
				 WHERE id = $1`, attemptID, res.PayUID, res.BankRef, res.Mode); err != nil {
				return err
			}

			if payStatus == "paid" || payStatus == "refunded" {
				// A second payment for an order that is already settled: the
				// customer paid twice. The order is untouched; the owner is told.
				out.Anomaly = "A second online payment arrived for an order that was already paid. " +
					"Refund this one from the PayU dashboard."
				return setAttemptNote(ctx, tx, attemptID, out.Anomaly)
			}

			ref := res.BankRef
			if ref == "" {
				ref = res.PayUID
			}
			if _, err := tx.Exec(ctx, `
				UPDATE orders
				   SET payment_status = 'paid',
				       payment_ref = COALESCE(NULLIF($2, ''), payment_ref)
				 WHERE id = $1`, orderID, ref); err != nil {
				return err
			}
			out.PaymentStatus, out.NewlyPaid = "paid", true

			if err := event(orderStatus, orderStatus, "Paid online."); err != nil {
				return err
			}
			switch orderStatus {
			case "received":
				// Paid is what "queued" means: the money is in and the order
				// is waiting its turn on the printer.
				if _, err := tx.Exec(ctx,
					`UPDATE orders SET status = 'queued' WHERE id = $1`, orderID); err != nil {
					return err
				}
				return event("received", "queued", "Payment received, so this order is queued.")
			case "cancelled":
				out.Anomaly = "This payment arrived after the order was cancelled. " +
					"Refund it from the PayU dashboard, or reopen the order."
				return setAttemptNote(ctx, tx, attemptID, out.Anomaly)
			}
			return nil

		case "failure":
			// A failure never undoes a success, and a repeat changes nothing.
			if attemptStatus != "pending" {
				return nil
			}
			msg := cleanMessage(res.Message)
			if _, err := tx.Exec(ctx, `
				UPDATE payment_attempts
				   SET status = 'failure', error_message = NULLIF($2, ''),
				       mode = COALESCE(NULLIF($3, ''), mode)
				 WHERE id = $1`, attemptID, msg, res.Mode); err != nil {
				return err
			}
			// Another attempt still in flight means the order is not failed:
			// an old attempt's late "failure" must not hide a payment that
			// may be about to succeed.
			var inFlight int
			if err := tx.QueryRow(ctx, `
				SELECT count(*) FROM payment_attempts
				 WHERE order_id = $1 AND status = 'pending' AND id <> $2`,
				orderID, attemptID).Scan(&inFlight); err != nil {
				return err
			}
			if payStatus == "pending" && inFlight == 0 {
				if _, err := tx.Exec(ctx,
					`UPDATE orders SET payment_status = 'failed' WHERE id = $1`, orderID); err != nil {
					return err
				}
				out.PaymentStatus = "failed"
				// The bank's own wording stays on the attempt row, which only
				// the admin reads; the customer's timeline gets a plain line.
				return event(orderStatus, orderStatus, "The online payment did not go through.")
			}
			return nil

		default:
			// Pending, or something not understood. Waiting is always safe.
			return nil
		}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// setAttemptNote records an owner-facing remark on an attempt.
func setAttemptNote(ctx context.Context, tx pgx.Tx, attemptID, note string) error {
	_, err := tx.Exec(ctx,
		`UPDATE payment_attempts SET error_message = $2 WHERE id = $1`, attemptID, cleanMessage(note))
	return err
}
