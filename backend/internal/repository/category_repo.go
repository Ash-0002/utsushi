// Package repository holds every SQL statement in the codebase. Grepping for
// SELECT outside this package should return nothing.
package repository

import (
	"context"
	"errors"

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

// FindByID backs the admin category screens, which address rows by id rather
// than by slug: the slug is editable and an id is not.
func (r *CategoryRepo) FindByID(ctx context.Context, id string) (*models.Category, error) {
	const q = `
		SELECT c.id, c.slug, c.name, c.description, c.position, c.is_active,
		       c.created_at, c.updated_at,
		       (SELECT count(*) FROM products p
		         WHERE p.category_id = c.id AND p.deleted_at IS NULL) AS product_count
		  FROM categories c
		 WHERE c.id = $1`

	var cat models.Category
	err := r.db.Pool.QueryRow(ctx, q, id).Scan(
		&cat.ID, &cat.Slug, &cat.Name, &cat.Description, &cat.Position,
		&cat.IsActive, &cat.CreatedAt, &cat.UpdatedAt, &cat.ProductCount,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &cat, nil
}

// Create inserts a category. A duplicate slug surfaces as ErrSlugTaken, the
// same sentinel the product writes use, so the handler maps one thing.
func (r *CategoryRepo) Create(ctx context.Context, in models.CategoryInput) (string, error) {
	const q = `
		INSERT INTO categories (slug, name, description, position, is_active)
		VALUES ($1, $2, COALESCE($3::TEXT, ''), COALESCE($4::INTEGER, 0),
		        COALESCE($5::BOOLEAN, TRUE))
		RETURNING id`

	var id string
	err := r.db.Pool.QueryRow(ctx, q,
		in.Slug, in.Name, in.Description, in.Position, in.IsActive).Scan(&id)
	if err != nil {
		return "", classifyWriteError(err)
	}
	return id, nil
}

// Update is partial: a nil field is left alone.
func (r *CategoryRepo) Update(ctx context.Context, id string, in models.CategoryInput) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE categories SET
		    slug        = COALESCE($2::CITEXT,  slug),
		    name        = COALESCE($3::TEXT,    name),
		    description = COALESCE($4::TEXT,    description),
		    position    = COALESCE($5::INTEGER, position),
		    is_active   = COALESCE($6::BOOLEAN, is_active)
		 WHERE id = $1`,
		id, in.Slug, in.Name, in.Description, in.Position, in.IsActive)
	if err != nil {
		return false, classifyWriteError(err)
	}
	return tag.RowsAffected() > 0, nil
}

// Delete removes a category outright. The caller refuses first while live
// products still point at it: products.category_id is ON DELETE SET NULL, so
// a careless delete would silently orphan the catalogue instead of failing.
func (r *CategoryRepo) Delete(ctx context.Context, id string) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM categories WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
