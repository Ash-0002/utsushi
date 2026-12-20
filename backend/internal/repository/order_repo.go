package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/models"
)

type OrderRepo struct{ db *db.DB }

func NewOrderRepo(d *db.DB) *OrderRepo { return &OrderRepo{db: d} }

// ErrDuplicateIdempotencyKey is returned when the unique index rejects a
// repeat submission. The service turns it into "return the existing order".
var ErrDuplicateIdempotencyKey = errors.New("duplicate idempotency key")

// Create writes the order, its items and the opening event in one
// transaction. The caller has already priced everything; this function does
// no arithmetic of its own.
func (r *OrderRepo) Create(ctx context.Context, o *models.Order, idempotencyKey string) error {
	return r.db.InTx(ctx, func(tx pgx.Tx) error {
		var key *string
		if idempotencyKey != "" {
			key = &idempotencyKey
		}

		err := tx.QueryRow(ctx, `
			INSERT INTO orders
			    (customer_name, phone, email, address_line1, address_line2,
			     city, state, pincode, subtotal_paise, shipping_paise,
			     total_paise, payment_method, channel, customer_note,
			     dispatch_by, idempotency_key, discount_paise, promo_code)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
			RETURNING id, order_number, status, payment_status, created_at, updated_at`,
			o.CustomerName, o.Phone, o.Email, o.AddressLine1, o.AddressLine2,
			o.City, o.State, o.Pincode, o.SubtotalPaise, o.ShippingPaise,
			o.TotalPaise, o.PaymentMethod, o.Channel, o.CustomerNote,
			o.DispatchBy, key, o.DiscountPaise, o.PromoCode,
		).Scan(&o.ID, &o.OrderNumber, &o.Status, &o.PaymentStatus,
			&o.CreatedAt, &o.UpdatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" &&
				pgErr.ConstraintName == "orders_idempotency_key_idx" {
				return ErrDuplicateIdempotencyKey
			}
			return err
		}

		for i := range o.Items {
			it := &o.Items[i]
			err := tx.QueryRow(ctx, `
				INSERT INTO order_items
				    (order_id, product_id, variant_id, product_name_snapshot,
				     colour_snapshot, material_snapshot, unit_price_paise,
				     quantity, line_total_paise)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
				RETURNING id`,
				o.ID, it.ProductID, it.VariantID, it.ProductNameSnapshot,
				it.ColourSnapshot, it.MaterialSnapshot, it.UnitPricePaise,
				it.Quantity, it.LineTotalPaise,
			).Scan(&it.ID)
			if err != nil {
				return err
			}
		}

		// The code is redeemed in the same transaction as the order, so the
		// order and the use of the code exist together or not at all.
		if o.Promo != nil {
			if err := redeemPromoTx(ctx, tx, o.Promo, o.ID, o.Phone); err != nil {
				return err
			}
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO order_events (order_id, from_status, to_status, note)
			VALUES ($1, NULL, $2, $3)`,
			o.ID, o.Status, "Order placed by the customer.")
		return err
	})
}

// FindByIdempotencyKey lets a repeated submission return the original order
// instead of creating a second one.
func (r *OrderRepo) FindByIdempotencyKey(ctx context.Context, key string) (*models.Order, error) {
	const q = `SELECT order_number FROM orders WHERE idempotency_key = $1`
	var number string
	if err := r.db.Pool.QueryRow(ctx, q, key).Scan(&number); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return r.FindByNumber(ctx, number)
}

// FindByNumber loads an order with its items and event timeline.
func (r *OrderRepo) FindByNumber(ctx context.Context, number string) (*models.Order, error) {
	const q = `
		SELECT id, order_number, customer_name, phone, email, address_line1,
		       address_line2, city, state, pincode, subtotal_paise,
		       shipping_paise, total_paise, status, payment_status,
		       payment_method, channel, customer_note, dispatch_by,
		       created_at, updated_at, discount_paise, promo_code
		  FROM orders WHERE order_number = $1`

	var o models.Order
	err := r.db.Pool.QueryRow(ctx, q, number).Scan(
		&o.ID, &o.OrderNumber, &o.CustomerName, &o.Phone, &o.Email,
		&o.AddressLine1, &o.AddressLine2, &o.City, &o.State, &o.Pincode,
		&o.SubtotalPaise, &o.ShippingPaise, &o.TotalPaise, &o.Status,
		&o.PaymentStatus, &o.PaymentMethod, &o.Channel, &o.CustomerNote,
		&o.DispatchBy, &o.CreatedAt, &o.UpdatedAt, &o.DiscountPaise, &o.PromoCode,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	if o.Items, err = r.items(ctx, o.ID); err != nil {
		return nil, err
	}
	if o.Events, err = r.events(ctx, o.ID); err != nil {
		return nil, err
	}
	return &o, nil
}

func (r *OrderRepo) items(ctx context.Context, orderID string) ([]models.OrderItem, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, product_id, variant_id, product_name_snapshot,
		       colour_snapshot, material_snapshot, unit_price_paise,
		       quantity, line_total_paise
		  FROM order_items WHERE order_id = $1 ORDER BY created_at`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.OrderItem, 0, 4)
	for rows.Next() {
		var it models.OrderItem
		if err := rows.Scan(&it.ID, &it.ProductID, &it.VariantID,
			&it.ProductNameSnapshot, &it.ColourSnapshot, &it.MaterialSnapshot,
			&it.UnitPricePaise, &it.Quantity, &it.LineTotalPaise); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (r *OrderRepo) events(ctx context.Context, orderID string) ([]models.OrderEvent, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT from_status, to_status, note, created_at
		  FROM order_events WHERE order_id = $1 ORDER BY created_at`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.OrderEvent, 0, 4)
	for rows.Next() {
		var e models.OrderEvent
		if err := rows.Scan(&e.FromStatus, &e.ToStatus, &e.Note, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
