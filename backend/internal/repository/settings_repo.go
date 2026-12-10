package repository

import (
	"context"
	"strconv"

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
