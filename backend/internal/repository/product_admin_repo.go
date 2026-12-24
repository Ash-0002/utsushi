package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Ash-0002/utsushi/backend/internal/models"
)

// Errors the admin catalogue writes can produce. The service maps them to
// ErrConflict; the handler maps that to 409. No layer below the handler knows
// what an HTTP status is.
var (
	// ErrSlugTaken means a live (not soft-deleted) product already owns the
	// slug. A soft-deleted product frees its slug, by the partial unique
	// index in migration 0003.
	ErrSlugTaken = errors.New("slug taken by a live product")
	// ErrDuplicateVariant means two variants in one payload share a colour
	// name, or an SKU is already in use elsewhere.
	ErrDuplicateVariant = errors.New("duplicate variant")
)

// AdminList shows the catalogue as the owner sees it: drafts and archived
// products included, soft-deleted ones excluded (those are reachable only by
// id, so a withdrawn product cannot reappear in a list by accident).
func (r *ProductRepo) AdminList(ctx context.Context, f models.AdminProductFilter) ([]models.Product, int, error) {
	where := []string{"p.deleted_at IS NULL"}
	var args []any

	if f.Status != "" {
		args = append(args, f.Status)
		where = append(where, fmt.Sprintf("p.status = $%d", len(args)))
	}
	if f.Query != "" {
		args = append(args, f.Query)
		where = append(where, fmt.Sprintf(
			`(p.name ILIKE '%%' || $%d::TEXT || '%%'
			  OR p.slug::TEXT ILIKE '%%' || $%d::TEXT || '%%')`,
			len(args), len(args)))
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := r.db.Pool.QueryRow(ctx, `
		SELECT count(*) FROM products p WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []models.Product{}, 0, nil
	}

	args = append(args, f.Limit)
	limitIdx := len(args)
	args = append(args, f.Offset())

	rows, err := r.db.Pool.Query(ctx, fmt.Sprintf(`
		SELECT %s
		  FROM products p
		  LEFT JOIN categories c ON c.id = p.category_id
		 WHERE %s
		 ORDER BY p.position, p.created_at DESC
		 LIMIT $%d OFFSET $%d`,
		productColumns, whereSQL, limitIdx, limitIdx+1), args...)
	if err != nil {
		return nil, 0, err
	}
	products, err := scanProducts(rows)
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	if err := r.attachVariantsAndMedia(ctx, products); err != nil {
		return nil, 0, err
	}
	return products, total, nil
}

// FindByID returns the full record including a soft-deleted one, so the admin
// can look at what was withdrawn and restore it.
func (r *ProductRepo) FindByID(ctx context.Context, id string) (*models.Product, error) {
	rows, err := r.db.Pool.Query(ctx, fmt.Sprintf(`
		SELECT %s
		  FROM products p
		  LEFT JOIN categories c ON c.id = p.category_id
		 WHERE p.id = $1`, productColumns), id)
	if err != nil {
		return nil, err
	}
	products, err := scanProducts(rows)
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(products) == 0 {
		return nil, nil
	}
	if err := r.attachVariantsAndMedia(ctx, products); err != nil {
		return nil, err
	}
	return &products[0], nil
}

// Create writes the product, its variants and its media in one transaction.
// A product with half its colours is not a product, so either all of it
// lands or none of it does.
func (r *ProductRepo) Create(ctx context.Context, in models.ProductInput) (string, error) {
	var id string
	err := r.db.InTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO products
			    (slug, category_id, name, description, material,
			     layer_height_mm, weight_g, print_time_minutes, dimensions_mm,
			     heat_limit_c, price_paise, compare_at_paise, lead_time_days,
			     is_made_to_order, status, position,
			     extra_cost_paise, filament_price_per_kg_paise)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
			RETURNING id`,
			in.Slug, in.CategoryID, in.Name, deref(in.Description, ""),
			in.Material, in.LayerHeightMm, in.WeightG, in.PrintTimeMinutes,
			deref(in.DimensionsMm, ""), in.HeatLimitC, in.PricePaise,
			in.CompareAtPaise, deref(in.LeadTimeDays, 5),
			deref(in.IsMadeToOrder, true), deref(in.Status, "draft"),
			deref(in.Position, 0), deref(in.ExtraCostPaise, 0),
			in.FilamentPricePerKgPaise,
		).Scan(&id)
		if err != nil {
			return classifyWriteError(err)
		}

		if err := replaceVariants(ctx, tx, id, in.Variants); err != nil {
			return err
		}
		return replaceMedia(ctx, tx, id, in.Media)
	})
	return id, err
}

// Update applies a partial change. Variants and media are replaced wholesale
// when supplied and left untouched when nil, per API_FLOW.md — the admin form
// always posts the complete list it is showing, so a diff would be a
// reconciliation bug waiting to happen.
//
// The CASE WHEN pairs exist so a nullable column can be cleared. COALESCE
// alone cannot tell "do not touch" from "set to null".
func (r *ProductRepo) Update(ctx context.Context, id string, in models.ProductInput) (bool, error) {
	var found bool
	err := r.db.InTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE products SET
			    slug               = COALESCE($2::CITEXT, slug),
			    category_id        = CASE WHEN $3::BOOLEAN THEN $4::UUID
			                              ELSE category_id END,
			    name               = COALESCE($5::TEXT,    name),
			    description        = COALESCE($6::TEXT,    description),
			    material           = COALESCE($7::TEXT,    material),
			    layer_height_mm    = COALESCE($8::NUMERIC, layer_height_mm),
			    weight_g           = COALESCE($9::INTEGER, weight_g),
			    print_time_minutes = COALESCE($10::INTEGER, print_time_minutes),
			    dimensions_mm      = COALESCE($11::TEXT,   dimensions_mm),
			    heat_limit_c       = CASE WHEN $12::BOOLEAN THEN $13::INTEGER
			                              ELSE heat_limit_c END,
			    price_paise        = COALESCE($14::INTEGER, price_paise),
			    compare_at_paise   = CASE WHEN $15::BOOLEAN THEN $16::INTEGER
			                              ELSE compare_at_paise END,
			    lead_time_days     = COALESCE($17::INTEGER, lead_time_days),
			    is_made_to_order   = COALESCE($18::BOOLEAN, is_made_to_order),
			    status             = COALESCE($19::TEXT,    status),
			    position           = COALESCE($20::INTEGER, position),
			    extra_cost_paise   = COALESCE($21::INTEGER, extra_cost_paise),
			    filament_price_per_kg_paise =
			        CASE WHEN $22::BOOLEAN THEN $23::INTEGER
			             ELSE filament_price_per_kg_paise END
			 WHERE id = $1`,
			id,
			in.Slug,
			in.CategoryID != nil || in.ClearCategory, in.CategoryID,
			in.Name, in.Description, in.Material, in.LayerHeightMm,
			in.WeightG, in.PrintTimeMinutes, in.DimensionsMm,
			in.HeatLimitC != nil || in.ClearHeatLimit, in.HeatLimitC,
			in.PricePaise,
			in.CompareAtPaise != nil || in.ClearCompareAt, in.CompareAtPaise,
			in.LeadTimeDays, in.IsMadeToOrder, in.Status, in.Position,
			in.ExtraCostPaise,
			in.FilamentPricePerKgPaise != nil || in.ClearFilamentPricePerKg,
			in.FilamentPricePerKgPaise,
		)
		if err != nil {
			return classifyWriteError(err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		found = true

		if in.Variants != nil {
			if err := replaceVariants(ctx, tx, id, in.Variants); err != nil {
				return err
			}
		}
		if in.Media != nil {
			if err := replaceMedia(ctx, tx, id, in.Media); err != nil {
				return err
			}
		}
		return nil
	})
	return found, err
}

// SoftDelete withdraws a product. Rows referenced by orders are never
// removed: last month's invoice still has to render.
func (r *ProductRepo) SoftDelete(ctx context.Context, id string) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx,
		`UPDATE products SET deleted_at = now()
		  WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// Restore clears deleted_at. If another product took the slug while this one
// was away the partial unique index refuses, and that surfaces as a 409.
func (r *ProductRepo) Restore(ctx context.Context, id string) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx,
		`UPDATE products SET deleted_at = NULL
		  WHERE id = $1 AND deleted_at IS NOT NULL`, id)
	if err != nil {
		return false, classifyWriteError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// CountLiveInCategory tells the category delete whether to refuse.
func (r *ProductRepo) CountLiveInCategory(ctx context.Context, categoryID string) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx, `
		SELECT count(*) FROM products
		 WHERE category_id = $1 AND deleted_at IS NULL`, categoryID).Scan(&n)
	return n, err
}

// replaceVariants and replaceMedia are the wholesale replacement. They run
// inside the caller's transaction, so a failed insert on the third colour
// leaves the first two uncommitted rather than the product half-edited.
func replaceVariants(ctx context.Context, tx pgx.Tx, productID string, in []models.VariantInput) error {
	if _, err := tx.Exec(ctx,
		`DELETE FROM product_variants WHERE product_id = $1`, productID); err != nil {
		return err
	}
	for i, v := range in {
		var sku *string
		if s := strings.TrimSpace(v.SKU); s != "" {
			sku = &s
		}
		position := v.Position
		if position == 0 {
			position = i
		}
		var image *string
		if u := strings.TrimSpace(v.ImageURL); u != "" {
			image = &u
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO product_variants
			    (product_id, colour_name, colour_hex, sku, price_delta_paise,
			     is_available, position, image_url, filament_price_per_kg_paise)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			productID, v.ColourName, v.ColourHex, sku, v.PriceDeltaPaise,
			v.IsAvailable, position, image, v.FilamentPricePerKgPaise)
		if err != nil {
			return classifyWriteError(err)
		}
	}
	return nil
}

func replaceMedia(ctx context.Context, tx pgx.Tx, productID string, in []models.MediaInput) error {
	if _, err := tx.Exec(ctx,
		`DELETE FROM product_media WHERE product_id = $1`, productID); err != nil {
		return err
	}
	for i, m := range in {
		position := m.Position
		if position == 0 {
			position = i
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO product_media
			    (product_id, url, alt, kind, width, height, position)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			productID, m.URL, m.Alt, m.Kind, m.Width, m.Height, position)
		if err != nil {
			return classifyWriteError(err)
		}
	}
	return nil
}

// classifyWriteError turns a Postgres unique violation into one of this
// package's sentinels. Everything else passes through untouched so the
// handler logs it as an internal error with the request id.
func classifyWriteError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return err
	}
	switch pgErr.ConstraintName {
	case "products_slug_live_idx":
		return ErrSlugTaken
	case "variants_unique_colour", "product_variants_sku_key":
		return ErrDuplicateVariant
	case "categories_slug_key":
		return ErrSlugTaken
	default:
		return err
	}
}

func deref[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}
