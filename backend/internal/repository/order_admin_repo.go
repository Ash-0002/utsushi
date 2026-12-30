package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Ash-0002/utsushi/backend/internal/models"
)

// ErrTransitionRejected is returned when the caller's own state machine
// refuses the move it was asked to approve. The decision is made by the
// service inside this repository's transaction, which is the only way the
// check and the write can be atomic without putting the rule in SQL.
var ErrTransitionRejected = errors.New("transition rejected")

// ErrOrderCancelled is a checklist change on a cancelled order. Nothing is
// being printed for it, so there is nothing to tick off.
var ErrOrderCancelled = errors.New("order cancelled")

// ErrItemNotFound is a checklist change for an item that is not in that order.
var ErrItemNotFound = errors.New("order item not found")

// unfulfilledSQL is the work-queue definition, written once. A delivered or
// cancelled order is finished; everything else still needs a human.
const unfulfilledSQL = `(o.status NOT IN ('delivered','cancelled'))`

const adminOrderColumns = `
	o.id, o.order_number, o.customer_name, o.phone, o.email, o.address_line1,
	o.address_line2, o.city, o.state, o.pincode, o.subtotal_paise,
	o.shipping_paise, o.total_paise, o.status, o.payment_status,
	o.payment_method, o.channel, o.customer_note, o.dispatch_by,
	o.created_at, o.updated_at, o.discount_paise, o.promo_code,
	o.payment_ref, o.admin_note, o.source,
	(SELECT count(*) FROM order_items i WHERE i.order_id = o.id AND i.is_done),
	(SELECT count(*) FROM order_items i WHERE i.order_id = o.id)`

// AdminList is the order queue. Default sort is oldest unfulfilled first,
// because this screen is a to-do list and not a news feed: the order that has
// waited longest is the one that must be printed next.
//
// The search term is a bind parameter on both sides of the OR; there is no
// string concatenation of user input, per SECURITY.md.
func (r *OrderRepo) AdminList(ctx context.Context, f models.OrderFilter) ([]models.Order, int, error) {
	where := []string{"TRUE"}
	var args []any

	if f.Status != "" {
		args = append(args, f.Status)
		where = append(where, fmt.Sprintf("o.status = $%d", len(args)))
	}
	if f.PaymentStatus != "" {
		args = append(args, f.PaymentStatus)
		where = append(where, fmt.Sprintf("o.payment_status = $%d", len(args)))
	}
	if f.Source != "" {
		args = append(args, f.Source)
		where = append(where, fmt.Sprintf("o.source = $%d", len(args)))
	}
	if f.Query != "" {
		args = append(args, f.Query)
		where = append(where, fmt.Sprintf(
			`(o.order_number ILIKE '%%' || $%d::TEXT || '%%'
			  OR o.phone ILIKE '%%' || $%d::TEXT || '%%')`, len(args), len(args)))
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := r.db.Pool.QueryRow(ctx,
		`SELECT count(*) FROM orders o WHERE `+whereSQL, args...,
	).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []models.Order{}, 0, nil
	}

	args = append(args, f.Limit)
	limitIdx := len(args)
	args = append(args, f.Offset())

	rows, err := r.db.Pool.Query(ctx, fmt.Sprintf(`
		SELECT %s
		  FROM orders o
		 WHERE %s
		 ORDER BY %s DESC, o.created_at ASC
		 LIMIT $%d OFFSET $%d`,
		adminOrderColumns, whereSQL, unfulfilledSQL, limitIdx, limitIdx+1), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]models.Order, 0, f.Limit)
	for rows.Next() {
		o, err := scanAdminOrder(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *o)
	}
	return out, total, rows.Err()
}

// FindByID loads one order with its items and its event timeline, including
// the full delivery address — this is the pick-and-pack screen.
func (r *OrderRepo) FindByID(ctx context.Context, id string) (*models.Order, error) {
	rows, err := r.db.Pool.Query(ctx,
		`SELECT `+adminOrderColumns+` FROM orders o WHERE o.id = $1`, id)
	if err != nil {
		return nil, err
	}
	if !rows.Next() {
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	o, err := scanAdminOrder(rows)
	rows.Close()
	if err != nil {
		return nil, err
	}

	if o.Items, err = r.items(ctx, o.ID); err != nil {
		return nil, err
	}
	if o.Events, err = r.events(ctx, o.ID); err != nil {
		return nil, err
	}
	if err = r.loadLinks(ctx, o); err != nil {
		return nil, err
	}
	// Online payment attempts are admin-only, which is why they are loaded
	// here and not by FindByNumber, the public tracking read.
	if o.Payments, err = (&PaymentRepo{db: r.db}).ForOrder(ctx, o.ID); err != nil {
		return nil, err
	}
	return o, nil
}

// loadLinks fills in the return and replacement links in both directions: the
// order this one points at, and the orders that point at this one.
func (r *OrderRepo) loadLinks(ctx context.Context, o *models.Order) error {
	var link models.OrderLink
	err := r.db.Pool.QueryRow(ctx, `
		SELECT r.id, r.order_number, o.relation_kind
		  FROM orders o JOIN orders r ON r.id = o.related_order_id
		 WHERE o.id = $1`, o.ID).Scan(&link.ID, &link.OrderNumber, &link.Kind)
	switch {
	case err == nil:
		o.RelatedOrder = &link
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}

	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, order_number, relation_kind, status
		  FROM orders WHERE related_order_id = $1 ORDER BY created_at`, o.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var l models.OrderLink
		if err := rows.Scan(&l.ID, &l.OrderNumber, &l.Kind, &l.Status); err != nil {
			return err
		}
		o.LinkedOrders = append(o.LinkedOrders, l)
	}
	return rows.Err()
}

// SetItemDone ticks a line on or off the production checklist. It is not an
// order event: the timeline records status changes, not every plate.
//
// The order row is locked first so a cancel and a tick cannot cross. A nil
// order means the order does not exist; ErrItemNotFound means the item is not
// one of its lines.
func (r *OrderRepo) SetItemDone(ctx context.Context, orderID, itemID string, done bool) (*models.Order, error) {
	var found bool
	err := r.db.InTx(ctx, func(tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx,
			`SELECT status FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true

		if status == "cancelled" {
			return ErrOrderCancelled
		}
		tag, err := tx.Exec(ctx,
			`UPDATE order_items SET is_done = $3 WHERE id = $2 AND order_id = $1`,
			orderID, itemID, done)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrItemNotFound
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	return r.FindByID(ctx, orderID)
}

// Sources lists every source tag in use with its order count, most used
// first. It feeds the suggestions on the new-order form.
func (r *OrderRepo) Sources(ctx context.Context) ([]models.SourceCount, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT source, count(*) FROM orders
		 GROUP BY source ORDER BY count(*) DESC, source`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.SourceCount, 0, 8)
	for rows.Next() {
		var sc models.SourceCount
		if err := rows.Scan(&sc.Source, &sc.Count); err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

// UpdateStatus moves an order and records the move in order_events in the
// same transaction, so the audit log can never disagree with the order.
//
// allow is the state machine from ARCHITECTURE.md §6, supplied by the
// service. It is consulted after the row is locked, so two admins tapping
// "mark shipped" at once cannot both win.
func (r *OrderRepo) UpdateStatus(ctx context.Context, id, to string,
	note *string, by *string, allow func(from, to string) bool) (*models.Order, error) {

	var found bool
	err := r.db.InTx(ctx, func(tx pgx.Tx) error {
		var from string
		err := tx.QueryRow(ctx,
			`SELECT status FROM orders WHERE id = $1 FOR UPDATE`, id).Scan(&from)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true

		if !allow(from, to) {
			return ErrTransitionRejected
		}

		if _, err := tx.Exec(ctx,
			`UPDATE orders SET status = $2 WHERE id = $1`, id, to); err != nil {
			return err
		}
		// A cancelled order gives its promo use back: an unpaid order that
		// never ships must not use up a limited code or lock a phone number
		// out of it. The order keeps promo_code and discount_paise as the
		// record of what it was priced with.
		if to == "cancelled" {
			if err := releasePromoTx(ctx, tx, id); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO order_events (order_id, from_status, to_status, note, created_by)
			VALUES ($1, $2, $3, $4, $5)`, id, from, to, note, by)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	return r.FindByID(ctx, id)
}

// UpdatePayment is how a manual UPI transfer is marked paid. It writes an
// order_events row too: order_events is the only audit log we keep, so a
// payment change that left no trace would be invisible. The status does not
// move, so from_status and to_status are both the current status.
func (r *OrderRepo) UpdatePayment(ctx context.Context, id, paymentStatus string,
	paymentRef *string, note string, by *string) (*models.Order, error) {

	var found bool
	err := r.db.InTx(ctx, func(tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx,
			`SELECT status FROM orders WHERE id = $1 FOR UPDATE`, id).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true

		if _, err := tx.Exec(ctx, `
			UPDATE orders
			   SET payment_status = $2,
			       payment_ref    = COALESCE($3::TEXT, payment_ref)
			 WHERE id = $1`, id, paymentStatus, paymentRef); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO order_events (order_id, from_status, to_status, note, created_by)
			VALUES ($1, $2, $2, $3, $4)`, id, status, note, by)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	return r.FindByID(ctx, id)
}

// UpdateAdminNote sets the internal note. It is not an event: a note is not a
// transition and the timeline should stay readable.
func (r *OrderRepo) UpdateAdminNote(ctx context.Context, id string, note *string) (*models.Order, error) {
	tag, err := r.db.Pool.Exec(ctx,
		`UPDATE orders SET admin_note = $2 WHERE id = $1`, id, note)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, nil
	}
	return r.FindByID(ctx, id)
}

func scanAdminOrder(rows pgx.Rows) (*models.Order, error) {
	var o models.Order
	var done, total int
	if err := rows.Scan(
		&o.ID, &o.OrderNumber, &o.CustomerName, &o.Phone, &o.Email,
		&o.AddressLine1, &o.AddressLine2, &o.City, &o.State, &o.Pincode,
		&o.SubtotalPaise, &o.ShippingPaise, &o.TotalPaise, &o.Status,
		&o.PaymentStatus, &o.PaymentMethod, &o.Channel, &o.CustomerNote,
		&o.DispatchBy, &o.CreatedAt, &o.UpdatedAt, &o.DiscountPaise, &o.PromoCode,
		&o.PaymentRef, &o.AdminNote, &o.Source, &done, &total,
	); err != nil {
		return nil, err
	}
	o.ItemsDone, o.ItemsTotal = &done, &total
	return &o, nil
}
