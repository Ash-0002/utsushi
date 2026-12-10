// Command migrate applies the plain SQL files in ./migrations.
//
// Usage:
//
//	go run ./cmd/migrate up
//	go run ./cmd/migrate down     (one step, development only)
//	go run ./cmd/migrate status
//
// Each file runs inside a transaction, so a failing migration leaves nothing
// half applied. Applied versions are recorded in schema_migrations.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ash-0002/utsushi/backend/internal/config"
	"github.com/Ash-0002/utsushi/backend/internal/db"
)

const migrationsDir = "migrations"

type migration struct {
	version int
	name    string
	upPath  string
	dowPath string
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	command := "up"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	database, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()

	if err := ensureTable(ctx, database); err != nil {
		return err
	}

	all, err := discover()
	if err != nil {
		return err
	}
	applied, err := appliedVersions(ctx, database)
	if err != nil {
		return err
	}

	switch command {
	case "up":
		return up(ctx, database, all, applied)
	case "down":
		return down(ctx, database, all, applied)
	case "status":
		return status(all, applied)
	default:
		return fmt.Errorf("unknown command %q: use up, down or status", command)
	}
}

func ensureTable(ctx context.Context, d *db.DB) error {
	_, err := d.Pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version     INTEGER PRIMARY KEY,
			name        TEXT        NOT NULL,
			applied_at  TIMESTAMPTZ NOT NULL DEFAULT now()
		)`)
	return err
}

// discover reads the migrations directory and pairs up/down files by version.
func discover() ([]migration, error) {
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", migrationsDir, err)
	}

	byVersion := map[int]*migration{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		parts := strings.SplitN(name, "_", 2)
		if len(parts) != 2 {
			continue
		}
		version, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		m, ok := byVersion[version]
		if !ok {
			m = &migration{version: version, name: strings.TrimSuffix(parts[1], ".up.sql")}
			byVersion[version] = m
		}
		switch {
		case strings.HasSuffix(name, ".up.sql"):
			m.upPath = filepath.Join(migrationsDir, name)
			m.name = strings.TrimSuffix(parts[1], ".up.sql")
		case strings.HasSuffix(name, ".down.sql"):
			m.dowPath = filepath.Join(migrationsDir, name)
		}
	}

	out := make([]migration, 0, len(byVersion))
	for _, m := range byVersion {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	return out, nil
}

func appliedVersions(ctx context.Context, d *db.DB) (map[int]bool, error) {
	rows, err := d.Pool.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	applied := map[int]bool{}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		applied[v] = true
	}
	return applied, rows.Err()
}

func up(ctx context.Context, d *db.DB, all []migration, applied map[int]bool) error {
	ran := 0
	for _, m := range all {
		if applied[m.version] || m.upPath == "" {
			continue
		}
		sqlText, err := os.ReadFile(m.upPath)
		if err != nil {
			return err
		}
		err = d.InTx(ctx, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(sqlText)); err != nil {
				return fmt.Errorf("%s: %w", filepath.Base(m.upPath), err)
			}
			_, err := tx.Exec(ctx,
				`INSERT INTO schema_migrations (version, name) VALUES ($1, $2)`,
				m.version, m.name)
			return err
		})
		if err != nil {
			return err
		}
		fmt.Printf("applied  %04d_%s\n", m.version, m.name)
		ran++
	}
	if ran == 0 {
		fmt.Println("nothing to apply; database is up to date")
	}
	return nil
}

// down rolls back exactly one migration. Production uses a forward fix
// instead; this exists for local iteration.
func down(ctx context.Context, d *db.DB, all []migration, applied map[int]bool) error {
	for i := len(all) - 1; i >= 0; i-- {
		m := all[i]
		if !applied[m.version] {
			continue
		}
		if m.dowPath == "" {
			return fmt.Errorf("migration %04d has no down file", m.version)
		}
		sqlText, err := os.ReadFile(m.dowPath)
		if err != nil {
			return err
		}
		err = d.InTx(ctx, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, string(sqlText)); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `DELETE FROM schema_migrations WHERE version = $1`, m.version)
			return err
		})
		if err != nil {
			return err
		}
		fmt.Printf("reverted %04d_%s\n", m.version, m.name)
		return nil
	}
	fmt.Println("nothing to revert")
	return nil
}

func status(all []migration, applied map[int]bool) error {
	fmt.Printf("%-8s %-32s %s\n", "VERSION", "NAME", "STATE")
	for _, m := range all {
		state := "pending"
		if applied[m.version] {
			state = "applied"
		}
		fmt.Printf("%04d     %-32s %s\n", m.version, m.name, state)
	}
	return nil
}
