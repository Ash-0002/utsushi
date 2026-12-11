package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/models"
)

type AdminRepo struct{ db *db.DB }

func NewAdminRepo(d *db.DB) *AdminRepo { return &AdminRepo{db: d} }

const adminColumns = `id, email, password_hash, name, role, is_active,
	last_login_at, created_at, updated_at`

// FindByEmail returns nil without an error when no such account exists. The
// caller must still run bcrypt against a dummy hash in that case, so login
// takes the same time whether the email is known or not.
func (r *AdminRepo) FindByEmail(ctx context.Context, email string) (*models.AdminUser, error) {
	const q = `SELECT ` + adminColumns + ` FROM admin_users WHERE email = $1`
	return r.scanOne(ctx, q, email)
}

// FindByID backs RequireAdmin: the token carries an id, and the middleware
// reloads the row so a deactivated account loses access without waiting for
// the access token to expire.
func (r *AdminRepo) FindByID(ctx context.Context, id string) (*models.AdminUser, error) {
	const q = `SELECT ` + adminColumns + ` FROM admin_users WHERE id = $1`
	return r.scanOne(ctx, q, id)
}

func (r *AdminRepo) scanOne(ctx context.Context, q string, arg any) (*models.AdminUser, error) {
	var u models.AdminUser
	err := r.db.Pool.QueryRow(ctx, q, arg).Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.Role, &u.IsActive,
		&u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &u, nil
}

func (r *AdminRepo) TouchLastLogin(ctx context.Context, id string) error {
	_, err := r.db.Pool.Exec(ctx,
		`UPDATE admin_users SET last_login_at = now() WHERE id = $1`, id)
	return err
}

// UpdatePassword stores a new bcrypt hash. The hash is computed by the
// service; this layer never sees a plaintext password.
func (r *AdminRepo) UpdatePassword(ctx context.Context, id, hash string) error {
	tag, err := r.db.Pool.Exec(ctx,
		`UPDATE admin_users SET password_hash = $2 WHERE id = $1`, id, hash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// InsertRefreshToken stores the SHA-256 hash of a token, never the token.
func (r *AdminRepo) InsertRefreshToken(ctx context.Context, t *models.RefreshToken) error {
	const q = `
		INSERT INTO refresh_tokens
		    (admin_user_id, token_hash, user_agent, ip, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, created_at`
	return r.db.Pool.QueryRow(ctx, q,
		t.AdminUserID, t.TokenHash, t.UserAgent, t.IP, t.ExpiresAt,
	).Scan(&t.ID, &t.CreatedAt)
}

// FindRefreshTokenByHash returns the row whatever its state — revoked and
// expired rows come back too, because reuse detection needs to see them.
func (r *AdminRepo) FindRefreshTokenByHash(ctx context.Context, hash string) (*models.RefreshToken, error) {
	const q = `
		SELECT id, admin_user_id, token_hash, user_agent, ip,
		       expires_at, revoked_at, created_at
		  FROM refresh_tokens WHERE token_hash = $1`

	var t models.RefreshToken
	err := r.db.Pool.QueryRow(ctx, q, hash).Scan(
		&t.ID, &t.AdminUserID, &t.TokenHash, &t.UserAgent, &t.IP,
		&t.ExpiresAt, &t.RevokedAt, &t.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

// RevokeRefreshToken marks one token spent. Already-revoked rows keep their
// original timestamp, so the audit trail is not rewritten by a replay.
func (r *AdminRepo) RevokeRefreshToken(ctx context.Context, id string) error {
	_, err := r.db.Pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		  WHERE id = $1 AND revoked_at IS NULL`, id)
	return err
}

// RevokeAllForUser is logout, reuse detection and password change. It returns
// the number of sessions it ended, which the handler logs but never returns.
func (r *AdminRepo) RevokeAllForUser(ctx context.Context, userID string) (int, error) {
	tag, err := r.db.Pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		  WHERE admin_user_id = $1 AND revoked_at IS NULL`, userID)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// RotateRefreshToken revokes the old token and inserts the new one in a
// single transaction, so a crash between the two cannot leave an account with
// two live tokens or none.
func (r *AdminRepo) RotateRefreshToken(ctx context.Context, oldID string, next *models.RefreshToken) error {
	return r.db.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`UPDATE refresh_tokens SET revoked_at = now()
			  WHERE id = $1 AND revoked_at IS NULL`, oldID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			INSERT INTO refresh_tokens
			    (admin_user_id, token_hash, user_agent, ip, expires_at)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, created_at`,
			next.AdminUserID, next.TokenHash, next.UserAgent, next.IP,
			next.ExpiresAt,
		).Scan(&next.ID, &next.CreatedAt)
	})
}

// UpsertByEmail backs cmd/admin. It is the only way an account comes into
// existence: there is no registration endpoint and there never will be.
func (r *AdminRepo) UpsertByEmail(ctx context.Context, email, name, hash string) (string, bool, error) {
	const q = `
		INSERT INTO admin_users (email, name, password_hash)
		VALUES ($1, $2, $3)
		ON CONFLICT (email) DO NOTHING
		RETURNING id`

	var id string
	err := r.db.Pool.QueryRow(ctx, q, email, name, hash).Scan(&id)
	switch {
	case err == nil:
		return id, true, nil
	case errors.Is(err, pgx.ErrNoRows):
		// The account already exists; the caller decides whether that is an
		// error (create) or the point (reset-password).
		return "", false, nil
	default:
		return "", false, err
	}
}

// SetPasswordByEmail backs `cmd/admin reset-password`.
func (r *AdminRepo) SetPasswordByEmail(ctx context.Context, email, hash string) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx,
		`UPDATE admin_users SET password_hash = $2 WHERE email = $1`, email, hash)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
