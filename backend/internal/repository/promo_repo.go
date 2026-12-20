package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/models"
)

var (
	ErrPromoCodeTaken = errors.New("promo code already exists")
	// ErrPromoExhausted covers every way a code can stop being usable between
	// the moment it was checked and the moment the order is written: used up,
	// switched off, or expired.
	ErrPromoExhausted = errors.New("promo code is no longer available")
	ErrPromoPhoneUsed = errors.New("promo code already used by this phone number")
	ErrPromoInUse     = errors.New("promo code has been used")
	ErrPromoBelowUsed = errors.New("max uses below the number of times used")
)

type PromoRepo struct{ db *db.DB }

func NewPromoRepo(d *db.DB) *PromoRepo { return &PromoRepo{db: d} }

const promoColumns = `id, code, description, kind, value, max_discount_paise,
	min_subtotal_paise, starts_at, expires_at, max_uses, used_count,
	one_per_phone, is_active, created_at, updated_at`

func scanPromo(row pgx.Row) (*models.PromoCode, error) {
	var p models.PromoCode
	err := row.Scan(&p.ID, &p.Code, &p.Description, &p.Kind, &p.Value,
		&p.MaxDiscountPaise, &p.MinSubtotalPaise, &p.StartsAt, &p.ExpiresAt,
		&p.MaxUses, &p.UsedCount, &p.OnePerPhone, &p.IsActive, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// FindByCode returns nil when there is no such code. The caller upper-cases.
func (r *PromoRepo) FindByCode(ctx context.Context, code string) (*models.PromoCode, error) {
	return scanPromo(r.db.Pool.QueryRow(ctx,
		`SELECT `+promoColumns+` FROM promo_codes WHERE code = $1`, code))
}

func (r *PromoRepo) Get(ctx context.Context, id string) (*models.PromoCode, error) {
	return scanPromo(r.db.Pool.QueryRow(ctx,
		`SELECT `+promoColumns+` FROM promo_codes WHERE id = $1`, id))
}

func (r *PromoRepo) List(ctx context.Context) ([]models.PromoCode, error) {
	rows, err := r.db.Pool.Query(ctx,
		`SELECT `+promoColumns+` FROM promo_codes ORDER BY is_active DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.PromoCode{}
	for rows.Next() {
		p, err := scanPromo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// PhoneUsed reports whether this phone number holds a live redemption of the
// code. Cancelled orders have released theirs, so they do not count.
func (r *PromoRepo) PhoneUsed(ctx context.Context, promoID, phone string) (bool, error) {
	var used bool
	err := r.db.Pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM promo_redemptions
		                WHERE promo_id = $1 AND phone_key = $2)`,
		promoID, phone).Scan(&used)
	return used, err
}

func (r *PromoRepo) Create(ctx context.Context, p *models.PromoCode) error {
	err := r.db.Pool.QueryRow(ctx, `
		INSERT INTO promo_codes
		    (code, description, kind, value, max_discount_paise, min_subtotal_paise,
		     starts_at, expires_at, max_uses, one_per_phone, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id, used_count, created_at, updated_at`,
		p.Code, p.Description, p.Kind, p.Value, p.MaxDiscountPaise, p.MinSubtotalPaise,
		p.StartsAt, p.ExpiresAt, p.MaxUses, p.OnePerPhone, p.IsActive,
	).Scan(&p.ID, &p.UsedCount, &p.CreatedAt, &p.UpdatedAt)
	return mapPromoErr(err)
}

// Update writes every editable field. The service has already merged the
// patch into the stored row, so this is a plain overwrite.
func (r *PromoRepo) Update(ctx context.Context, p *models.PromoCode) error {
	err := r.db.Pool.QueryRow(ctx, `
		UPDATE promo_codes
		   SET description = $2, kind = $3, value = $4, max_discount_paise = $5,
		       min_subtotal_paise = $6, starts_at = $7, expires_at = $8,
		       max_uses = $9, one_per_phone = $10, is_active = $11
		 WHERE id = $1
		RETURNING updated_at`,
		p.ID, p.Description, p.Kind, p.Value, p.MaxDiscountPaise, p.MinSubtotalPaise,
		p.StartsAt, p.ExpiresAt, p.MaxUses, p.OnePerPhone, p.IsActive,
	).Scan(&p.UpdatedAt)
	return mapPromoErr(err)
}

// Delete refuses a code that any order has used; turn it off instead.
func (r *PromoRepo) Delete(ctx context.Context, id string) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM promo_codes WHERE id = $1`, id)
	if err != nil {
		return false, mapPromoErr(err)
	}
	return tag.RowsAffected() > 0, nil
}

func mapPromoErr(err error) error {
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return err
	}
	switch {
	case pg.Code == "23505" && pg.ConstraintName == "promo_codes_code_key":
		return ErrPromoCodeTaken
	case pg.Code == "23503":
		return ErrPromoInUse
	case pg.Code == "23514" && pg.ConstraintName == "promo_codes_used_check":
		return ErrPromoBelowUsed
	}
	return err
}

// redeemPromoTx records one use of a code inside the order's transaction.
//
// The UPDATE is the whole concurrency story. It re-checks "active, not
// expired, under its limit" in the same statement that takes the use, so two
// orders racing for the last use cannot both succeed: Postgres serialises the
// row update and the second one matches no row. The partial unique index
// settles the same race for one-use-per-phone.
func redeemPromoTx(ctx context.Context, tx pgx.Tx, a *models.PromoApplied, orderID, phone string) error {
	tag, err := tx.Exec(ctx, `
		UPDATE promo_codes
		   SET used_count = used_count + 1
		 WHERE id = $1
		   AND is_active
		   AND (max_uses IS NULL OR used_count < max_uses)
		   AND (expires_at IS NULL OR expires_at > now())`, a.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrPromoExhausted
	}

	var phoneKey *string
	if a.OnePerPhone {
		phoneKey = &phone
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO promo_redemptions (promo_id, order_id, phone_key, discount_paise)
		VALUES ($1, $2, $3, $4)`, a.ID, orderID, phoneKey, a.DiscountPaise)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" &&
		pg.ConstraintName == "promo_redemptions_one_per_phone_idx" {
		return ErrPromoPhoneUsed
	}
	return err
}

// releasePromoTx gives back the use an order was holding. A no-op for an
// order that used no code.
func releasePromoTx(ctx context.Context, tx pgx.Tx, orderID string) error {
	var promoID string
	err := tx.QueryRow(ctx,
		`DELETE FROM promo_redemptions WHERE order_id = $1 RETURNING promo_id`,
		orderID).Scan(&promoID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx,
		`UPDATE promo_codes SET used_count = GREATEST(used_count - 1, 0) WHERE id = $1`, promoID)
	return err
}
