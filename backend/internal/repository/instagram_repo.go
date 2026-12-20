package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/models"
)

type InstagramRepo struct{ db *db.DB }

func NewInstagramRepo(d *db.DB) *InstagramRepo { return &InstagramRepo{db: d} }

const instagramColumns = `id, image_url, link_url, caption, position, is_active, created_at, updated_at`

func scanPost(row pgx.Row) (*models.InstagramPost, error) {
	var p models.InstagramPost
	err := row.Scan(&p.ID, &p.ImageURL, &p.LinkURL, &p.Caption, &p.Position,
		&p.IsActive, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *InstagramRepo) list(ctx context.Context, onlyActive bool) ([]models.InstagramPost, error) {
	q := `SELECT ` + instagramColumns + ` FROM instagram_posts`
	if onlyActive {
		q += ` WHERE is_active`
	}
	q += ` ORDER BY position, created_at DESC`

	rows, err := r.db.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []models.InstagramPost{}
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *InstagramRepo) ListActive(ctx context.Context) ([]models.InstagramPost, error) {
	return r.list(ctx, true)
}

func (r *InstagramRepo) ListAll(ctx context.Context) ([]models.InstagramPost, error) {
	return r.list(ctx, false)
}

func (r *InstagramRepo) Get(ctx context.Context, id string) (*models.InstagramPost, error) {
	return scanPost(r.db.Pool.QueryRow(ctx,
		`SELECT `+instagramColumns+` FROM instagram_posts WHERE id = $1`, id))
}

func (r *InstagramRepo) Count(ctx context.Context) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx, `SELECT count(*) FROM instagram_posts`).Scan(&n)
	return n, err
}

func (r *InstagramRepo) Create(ctx context.Context, p *models.InstagramPost) error {
	return r.db.Pool.QueryRow(ctx, `
		INSERT INTO instagram_posts (image_url, link_url, caption, position, is_active)
		VALUES ($1,$2,$3,$4,$5)
		RETURNING id, created_at, updated_at`,
		p.ImageURL, p.LinkURL, p.Caption, p.Position, p.IsActive,
	).Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt)
}

func (r *InstagramRepo) Update(ctx context.Context, p *models.InstagramPost) error {
	return r.db.Pool.QueryRow(ctx, `
		UPDATE instagram_posts
		   SET image_url = $2, link_url = $3, caption = $4, position = $5, is_active = $6
		 WHERE id = $1
		RETURNING updated_at`,
		p.ID, p.ImageURL, p.LinkURL, p.Caption, p.Position, p.IsActive,
	).Scan(&p.UpdatedAt)
}

func (r *InstagramRepo) Delete(ctx context.Context, id string) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM instagram_posts WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
