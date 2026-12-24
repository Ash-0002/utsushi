package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/models"
)

type ProductRepo struct{ db *db.DB }

func NewProductRepo(d *db.DB) *ProductRepo { return &ProductRepo{db: d} }

const productColumns = `
	p.id, p.slug, p.category_id, c.slug, c.name, p.name, p.description,
	p.material, p.layer_height_mm, p.weight_g, p.print_time_minutes,
	p.dimensions_mm, p.heat_limit_c, p.price_paise, p.compare_at_paise,
	p.lead_time_days, p.is_made_to_order, p.status, p.position,
	p.created_at, p.updated_at, p.extra_cost_paise, p.filament_price_per_kg_paise`

// List applies the storefront filters. Every value is a bind parameter: there
// is no string interpolation of user input anywhere in this function.
func (r *ProductRepo) List(ctx context.Context, f models.ProductFilter) ([]models.Product, int, error) {
	var (
		where = []string{"p.deleted_at IS NULL", "p.status = 'active'"}
		args  []any
	)

	if len(f.IDs) > 0 {
		args = append(args, f.IDs)
		where = append(where, fmt.Sprintf("p.id = ANY($%d)", len(args)))
	}
	if len(f.CategorySlugs) > 0 {
		args = append(args, f.CategorySlugs)
		where = append(where, fmt.Sprintf("c.slug = ANY($%d)", len(args)))
	}
	if len(f.Materials) > 0 {
		args = append(args, f.Materials)
		where = append(where, fmt.Sprintf("p.material = ANY($%d)", len(args)))
	}
	if f.Colour != "" {
		args = append(args, f.Colour)
		where = append(where, fmt.Sprintf(
			`EXISTS (SELECT 1 FROM product_variants v
			          WHERE v.product_id = p.id AND v.colour_name ILIKE $%d)`, len(args)))
	}
	if f.MinPaise != nil {
		args = append(args, *f.MinPaise)
		where = append(where, fmt.Sprintf("p.price_paise >= $%d", len(args)))
	}
	if f.MaxPaise != nil {
		args = append(args, *f.MaxPaise)
		where = append(where, fmt.Sprintf("p.price_paise <= $%d", len(args)))
	}

	whereSQL := strings.Join(where, " AND ")

	countSQL := `SELECT count(*) FROM products p
	             LEFT JOIN categories c ON c.id = p.category_id
	             WHERE ` + whereSQL

	var total int
	if err := r.db.Pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []models.Product{}, 0, nil
	}

	// orderBy is chosen from a fixed set, never built from user input.
	orderBy := "p.created_at DESC"
	switch f.Sort {
	case "price_asc":
		orderBy = "p.price_paise ASC, p.created_at DESC"
	case "price_desc":
		orderBy = "p.price_paise DESC, p.created_at DESC"
	case "fastest":
		orderBy = "p.lead_time_days ASC, p.print_time_minutes ASC"
	}

	args = append(args, f.Limit)
	limitIdx := len(args)
	args = append(args, f.Offset())
	offsetIdx := len(args)

	listSQL := fmt.Sprintf(`
		SELECT %s
		  FROM products p
		  LEFT JOIN categories c ON c.id = p.category_id
		 WHERE %s
		 ORDER BY %s
		 LIMIT $%d OFFSET $%d`,
		productColumns, whereSQL, orderBy, limitIdx, offsetIdx)

	rows, err := r.db.Pool.Query(ctx, listSQL, args...)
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

// FindBySlug returns a live, active product with everything the product page
// renders. A draft, archived or soft-deleted product is reported as missing.
func (r *ProductRepo) FindBySlug(ctx context.Context, slug string) (*models.Product, error) {
	q := fmt.Sprintf(`
		SELECT %s
		  FROM products p
		  LEFT JOIN categories c ON c.id = p.category_id
		 WHERE p.slug = $1 AND p.status = 'active' AND p.deleted_at IS NULL`,
		productColumns)

	rows, err := r.db.Pool.Query(ctx, q, slug)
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

// Related returns up to limit other active products in the same category.
func (r *ProductRepo) Related(ctx context.Context, categoryID *string, excludeID string, limit int) ([]models.Product, error) {
	if categoryID == nil {
		return []models.Product{}, nil
	}
	q := fmt.Sprintf(`
		SELECT %s
		  FROM products p
		  LEFT JOIN categories c ON c.id = p.category_id
		 WHERE p.category_id = $1 AND p.id <> $2
		   AND p.status = 'active' AND p.deleted_at IS NULL
		 ORDER BY p.position, p.created_at DESC
		 LIMIT $3`, productColumns)

	rows, err := r.db.Pool.Query(ctx, q, *categoryID, excludeID, limit)
	if err != nil {
		return nil, err
	}
	products, err := scanProducts(rows)
	rows.Close()
	if err != nil {
		return nil, err
	}
	if err := r.attachVariantsAndMedia(ctx, products); err != nil {
		return nil, err
	}
	return products, nil
}

// attachVariantsAndMedia fills children with two queries total, never one per
// product. This is the N+1 guard and it is why List is a single round trip
// regardless of page size.
func (r *ProductRepo) attachVariantsAndMedia(ctx context.Context, products []models.Product) error {
	if len(products) == 0 {
		return nil
	}

	ids := make([]string, len(products))
	index := make(map[string]int, len(products))
	for i, p := range products {
		ids[i] = p.ID
		index[p.ID] = i
		products[i].Variants = []models.Variant{}
		products[i].Media = []models.Media{}
	}

	const variantSQL = `
		SELECT id, product_id, colour_name, colour_hex, sku,
		       price_delta_paise, is_available, position,
		       image_url, filament_price_per_kg_paise
		  FROM product_variants
		 WHERE product_id = ANY($1)
		 ORDER BY position, colour_name`

	vrows, err := r.db.Pool.Query(ctx, variantSQL, ids)
	if err != nil {
		return err
	}
	for vrows.Next() {
		var v models.Variant
		if err := vrows.Scan(&v.ID, &v.ProductID, &v.ColourName, &v.ColourHex,
			&v.SKU, &v.PriceDeltaPaise, &v.IsAvailable, &v.Position,
			&v.ImageURL, &v.FilamentPricePerKgPaise); err != nil {
			vrows.Close()
			return err
		}
		if i, ok := index[v.ProductID]; ok {
			products[i].Variants = append(products[i].Variants, v)
		}
	}
	vrows.Close()
	if err := vrows.Err(); err != nil {
		return err
	}

	const mediaSQL = `
		SELECT id, product_id, url, alt, kind, width, height, position
		  FROM product_media
		 WHERE product_id = ANY($1)
		 ORDER BY position`

	mrows, err := r.db.Pool.Query(ctx, mediaSQL, ids)
	if err != nil {
		return err
	}
	defer mrows.Close()
	for mrows.Next() {
		var m models.Media
		if err := mrows.Scan(&m.ID, &m.ProductID, &m.URL, &m.Alt, &m.Kind,
			&m.Width, &m.Height, &m.Position); err != nil {
			return err
		}
		if i, ok := index[m.ProductID]; ok {
			products[i].Media = append(products[i].Media, m)
		}
	}
	return mrows.Err()
}

func scanProducts(rows pgx.Rows) ([]models.Product, error) {
	out := make([]models.Product, 0, 12)
	for rows.Next() {
		var p models.Product
		if err := rows.Scan(
			&p.ID, &p.Slug, &p.CategoryID, &p.CategorySlug, &p.CategoryName,
			&p.Name, &p.Description, &p.Material, &p.LayerHeightMm, &p.WeightG,
			&p.PrintTimeMinutes, &p.DimensionsMm, &p.HeatLimitC, &p.PricePaise,
			&p.CompareAtPaise, &p.LeadTimeDays, &p.IsMadeToOrder, &p.Status,
			&p.Position, &p.CreatedAt, &p.UpdatedAt,
			&p.ExtraCostPaise, &p.FilamentPricePerKgPaise,
		); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
