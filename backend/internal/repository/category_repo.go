// Package repository holds every SQL statement in the codebase. Grepping for
// SELECT outside this package should return nothing.
package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/models"
)

type CategoryRepo struct{ db *db.DB }

func NewCategoryRepo(d *db.DB) *CategoryRepo { return &CategoryRepo{db: d} }

// ListActive returns categories for the storefront, each with a count of the
// live products inside it. The count is a lateral subquery rather than a join
// with GROUP BY so categories with zero products still appear.
func (r *CategoryRepo) ListActive(ctx context.Context) ([]models.Category, error) {
	const q = `
		SELECT c.id, c.slug, c.name, c.description, c.position, c.is_active,
		       c.created_at, c.updated_at,
		       (SELECT count(*) FROM products p
		         WHERE p.category_id = c.id
		           AND p.status = 'active'
		           AND p.deleted_at IS NULL) AS product_count
		  FROM categories c
		 WHERE c.is_active = TRUE
		 ORDER BY c.position, c.name`

	rows, err := r.db.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanCategories(rows)
}

// ListAll includes inactive categories. Admin only.
func (r *CategoryRepo) ListAll(ctx context.Context) ([]models.Category, error) {
	const q = `
		SELECT c.id, c.slug, c.name, c.description, c.position, c.is_active,
		       c.created_at, c.updated_at,
		       (SELECT count(*) FROM products p
		         WHERE p.category_id = c.id AND p.deleted_at IS NULL) AS product_count
		  FROM categories c
		 ORDER BY c.position, c.name`

	rows, err := r.db.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanCategories(rows)
}

func (r *CategoryRepo) FindBySlug(ctx context.Context, slug string) (*models.Category, error) {
	const q = `
		SELECT c.id, c.slug, c.name, c.description, c.position, c.is_active,
		       c.created_at, c.updated_at,
		       (SELECT count(*) FROM products p
		         WHERE p.category_id = c.id
		           AND p.status = 'active'
		           AND p.deleted_at IS NULL) AS product_count
		  FROM categories c
		 WHERE c.slug = $1`

	var c models.Category
	err := r.db.Pool.QueryRow(ctx, q, slug).Scan(
		&c.ID, &c.Slug, &c.Name, &c.Description, &c.Position, &c.IsActive,
		&c.CreatedAt, &c.UpdatedAt, &c.ProductCount,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func scanCategories(rows pgx.Rows) ([]models.Category, error) {
	out := make([]models.Category, 0, 8)
	for rows.Next() {
		var c models.Category
		if err := rows.Scan(
			&c.ID, &c.Slug, &c.Name, &c.Description, &c.Position, &c.IsActive,
			&c.CreatedAt, &c.UpdatedAt, &c.ProductCount,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
