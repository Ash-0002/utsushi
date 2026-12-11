package repository

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Ash-0002/utsushi/backend/internal/db"
)

type SettingsRepo struct{ db *db.DB }

func NewSettingsRepo(d *db.DB) *SettingsRepo { return &SettingsRepo{db: d} }

// All returns every setting as a map. There are fewer than a dozen rows, so
// one query beats a lookup per key.
func (r *SettingsRepo) All(ctx context.Context) (map[string]string, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]string, 8)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// IntSetting reads a numeric setting, falling back when the row is missing or
// malformed. A typo in the settings table must not take the shop down.
func IntSetting(m map[string]string, key string, fallback int) int {
	if raw, ok := m[key]; ok {
		if n, err := strconv.Atoi(raw); err == nil {
			return n
		}
	}
	return fallback
}

func BoolSetting(m map[string]string, key string, fallback bool) bool {
	if raw, ok := m[key]; ok {
		if b, err := strconv.ParseBool(raw); err == nil {
			return b
		}
	}
	return fallback
}

// Upsert writes a batch of settings in one transaction. The caller has
// already rejected unknown keys, so this layer does not second-guess them.
//
// Keys and values are both bind parameters: a setting key arrives from an
// HTTP body and must never be concatenated into SQL.
func (r *SettingsRepo) Upsert(ctx context.Context, values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	return r.db.InTx(ctx, func(tx pgx.Tx) error {
		for key, value := range values {
			if _, err := tx.Exec(ctx, `
				INSERT INTO settings (key, value) VALUES ($1, $2)
				ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`,
				key, value); err != nil {
				return err
			}
		}
		return nil
	})
}

// StringSetting reads a trimmed text setting.
func StringSetting(m map[string]string, key, fallback string) string {
	if raw, ok := m[key]; ok {
		if v := strings.TrimSpace(raw); v != "" {
			return v
		}
	}
	return fallback
}
