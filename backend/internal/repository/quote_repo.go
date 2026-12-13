package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/models"
)

type QuoteRepo struct{ db *db.DB }

func NewQuoteRepo(d *db.DB) *QuoteRepo { return &QuoteRepo{db: d} }

const quoteColumns = `
	id, reference, name, phone, email, description, material, colour_name,
	finish, quantity, needed_by, file_url, file_name, file_size_bytes,
	reference_image_urls, status, quoted_price_paise, admin_note,
	created_at, updated_at`

// Create inserts a quote request and lets the database allocate the
// reference, so two simultaneous submissions cannot both be Q-0007.
func (r *QuoteRepo) Create(ctx context.Context, q *models.Quote) error {
	const stmt = `
		INSERT INTO quote_requests
		    (name, phone, email, description, material, colour_name, finish,
		     quantity, needed_by, file_url, file_name, file_size_bytes,
		     reference_image_urls)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING id, reference, status, created_at, updated_at`

	return r.db.Pool.QueryRow(ctx, stmt,
		q.Name, q.Phone, q.Email, q.Description, q.Material, q.ColourName,
		q.Finish, q.Quantity, q.NeededBy, q.FileURL, q.FileName,
		q.FileSizeBytes, q.ReferenceImageURLs,
	).Scan(&q.ID, &q.Reference, &q.Status, &q.CreatedAt, &q.UpdatedAt)
}

// List serves the admin queue: newest first, optionally filtered by status.
func (r *QuoteRepo) List(ctx context.Context, f models.QuoteFilter) ([]models.Quote, int, error) {
	where := []string{"TRUE"}
	var args []any

	if f.Status != "" {
		args = append(args, f.Status)
		where = append(where, fmt.Sprintf("status = $%d::TEXT", len(args)))
	}
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := r.db.Pool.QueryRow(ctx,
		`SELECT count(*) FROM quote_requests WHERE `+whereSQL, args...,
	).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []models.Quote{}, 0, nil
	}

	args = append(args, f.Limit)
	limitIdx := len(args)
	args = append(args, f.Offset())

	rows, err := r.db.Pool.Query(ctx, fmt.Sprintf(`
		SELECT %s FROM quote_requests
		 WHERE %s
		 ORDER BY created_at DESC
		 LIMIT $%d OFFSET $%d`,
		quoteColumns, whereSQL, limitIdx, limitIdx+1), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]models.Quote, 0, f.Limit)
	for rows.Next() {
		q, err := scanQuote(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *q)
	}
	return out, total, rows.Err()
}

func (r *QuoteRepo) FindByID(ctx context.Context, id string) (*models.Quote, error) {
	rows, err := r.db.Pool.Query(ctx,
		`SELECT `+quoteColumns+` FROM quote_requests WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return scanQuote(rows)
}

// Update applies the admin patch. Every value is a bind parameter and the
// COALESCE pattern keeps it to one statement without building SQL from the
// request body.
func (r *QuoteRepo) Update(ctx context.Context, id string, p models.QuotePatch) (*models.Quote, error) {
	const stmt = `
		UPDATE quote_requests
		   SET status             = COALESCE($2::TEXT, status),
		       quoted_price_paise = CASE WHEN $3::BOOLEAN
		                                 THEN $4::INTEGER
		                                 ELSE quoted_price_paise END,
		       admin_note         = CASE WHEN $5::BOOLEAN
		                                 THEN $6::TEXT
		                                 ELSE admin_note END
		 WHERE id = $1
		 RETURNING ` + quoteColumns

	rows, err := r.db.Pool.Query(ctx, stmt, id, p.Status,
		p.QuotedPricePaise != nil, p.QuotedPricePaise,
		p.AdminNote != nil, p.AdminNote)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return scanQuote(rows)
}

// CountNew backs the dashboard widget.
func (r *QuoteRepo) CountNew(ctx context.Context) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx,
		`SELECT count(*) FROM quote_requests WHERE status = 'new'`).Scan(&n)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	return n, nil
}

func scanQuote(rows pgx.Rows) (*models.Quote, error) {
	var q models.Quote
	if err := rows.Scan(
		&q.ID, &q.Reference, &q.Name, &q.Phone, &q.Email, &q.Description,
		&q.Material, &q.ColourName, &q.Finish, &q.Quantity, &q.NeededBy,
		&q.FileURL, &q.FileName, &q.FileSizeBytes, &q.ReferenceImageURLs,
		&q.Status, &q.QuotedPricePaise, &q.AdminNote, &q.CreatedAt,
		&q.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if q.ReferenceImageURLs == nil {
		q.ReferenceImageURLs = []string{}
	}
	q.ReferenceImageCount = len(q.ReferenceImageURLs)
	return &q, nil
}
