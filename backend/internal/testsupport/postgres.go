// Package testsupport builds a real PostgreSQL database for an integration
// test and tears it down afterwards.
//
// Why a scratch database per test rather than a shared one with truncation
// between cases: the order number and quote reference come from sequences, and
// several assertions in this suite are about exact stored integers and about
// unique indexes firing. A test that inherits another test's sequence position
// or another test's half-rolled-back transaction is a test that passes for the
// wrong reason. Creating a database costs a few hundred milliseconds; a
// flaky money assertion costs a lot more.
//
// Every helper here skips rather than fails when no server answers, so
// `go test ./...` stays green on a laptop with no Postgres running.
package testsupport

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Ash-0002/utsushi/backend/internal/db"
)

// defaultAdminURL is the maintenance connection used only to CREATE and DROP
// scratch databases. It deliberately points at `postgres` and deliberately
// does NOT fall back to DATABASE_URL: DATABASE_URL is the developer's own
// working database and this package must never write to it.
const defaultAdminURL = "postgres://utsushi@127.0.0.1:5433/postgres?sslmode=disable"

// adminURL is the maintenance connection string, overridable for CI.
func adminURL() string {
	if v := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")); v != "" {
		return v
	}
	return defaultAdminURL
}

var (
	probeOnce sync.Once
	probeErr  error

	// dbSeq keeps scratch database names unique inside one `go test` run.
	// Packages run in parallel, so the process id alone is not enough.
	dbSeq atomic.Int64
)

// Available reports whether a Postgres server is reachable. The result is
// cached: an unreachable server should cost one connection attempt per test
// binary, not one per test.
func Available() error {
	probeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		pool, err := pgxpool.New(ctx, adminURL())
		if err != nil {
			probeErr = err
			return
		}
		defer pool.Close()
		probeErr = pool.Ping(ctx)
	})
	return probeErr
}

// RequireDB skips the calling test when no test database is reachable.
func RequireDB(t *testing.T) {
	t.Helper()
	if err := Available(); err != nil {
		t.Skipf("skipping integration test: no test database at %s (%v)",
			redact(adminURL()), err)
	}
}

// NewDB creates a scratch database, applies every migration in order and
// returns a connected pool. The database is dropped when the test ends.
func NewDB(t *testing.T) *db.DB {
	t.Helper()
	RequireDB(t)

	name := fmt.Sprintf("utsushi_test_%d_%d", os.Getpid(), dbSeq.Add(1))

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	admin, err := pgx.Connect(ctx, adminURL())
	if err != nil {
		t.Fatalf("connect maintenance database: %v", err)
	}
	// Identifiers cannot be bind parameters, so the name is built here and
	// nowhere near user input: it is a literal prefix plus two integers.
	if _, err := admin.Exec(ctx, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`); err != nil {
		_ = admin.Close(ctx)
		t.Fatalf("drop stale scratch database: %v", err)
	}
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		_ = admin.Close(ctx)
		t.Fatalf("create scratch database: %v", err)
	}
	_ = admin.Close(ctx)

	database, err := db.Connect(ctx, scratchURL(name))
	if err != nil {
		dropDatabase(name)
		t.Fatalf("connect scratch database: %v", err)
	}

	if err := applyMigrations(ctx, database); err != nil {
		database.Close()
		dropDatabase(name)
		t.Fatalf("apply migrations: %v", err)
	}

	t.Cleanup(func() {
		database.Close()
		dropDatabase(name)
	})
	return database
}

// scratchURL rewrites the maintenance URL's database path to the scratch name
// while keeping host, user and query parameters.
func scratchURL(name string) string {
	raw := adminURL()
	// Split off any query string first so a "?sslmode=..." is preserved.
	base, query := raw, ""
	if i := strings.IndexByte(raw, '?'); i >= 0 {
		base, query = raw[:i], raw[i:]
	}
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[:i+1] + name
	}
	return base + query
}

func dropDatabase(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, adminURL())
	if err != nil {
		return
	}
	defer func() { _ = admin.Close(ctx) }()
	// FORCE terminates any connection the test left behind. Without it a
	// leaked pool would keep a scratch database alive for the whole run.
	_, _ = admin.Exec(ctx, `DROP DATABASE IF EXISTS `+name+` WITH (FORCE)`)
}

// migration mirrors the pairing cmd/migrate does: the leading integer is the
// version and files sort by it, so 0010 lands after 0009 rather than after
// 0001 as a plain lexical sort of the full name would give.
type migration struct {
	version int
	path    string
}

func applyMigrations(ctx context.Context, database *db.DB) error {
	dir, err := migrationsDir()
	if err != nil {
		return err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read %s: %w", dir, err)
	}

	var ups []migration
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".up.sql") {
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
		ups = append(ups, migration{version: version, path: filepath.Join(dir, name)})
	}
	if len(ups) == 0 {
		return fmt.Errorf("no .up.sql files in %s", dir)
	}
	sort.Slice(ups, func(i, j int) bool { return ups[i].version < ups[j].version })

	for _, m := range ups {
		sqlText, err := os.ReadFile(m.path)
		if err != nil {
			return err
		}
		// One transaction per file, exactly as cmd/migrate does, so a broken
		// migration leaves nothing half applied.
		err = database.InTx(ctx, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, string(sqlText))
			return err
		})
		if err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(m.path), err)
		}
	}
	return nil
}

// migrationsDir walks up from the test's working directory looking for the
// migrations folder. Tests run with the working directory set to their own
// package, so the depth differs between internal/integration and a test
// sitting beside the code it exercises.
func migrationsDir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for i := 0; i < 6; i++ {
		candidate := filepath.Join(dir, "migrations")
		if _, err := os.Stat(filepath.Join(candidate, "0001_extensions.up.sql")); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("could not find a migrations directory above %s", dir)
}

// redact removes anything between "//" and "@" so a skip message cannot print
// a password that happened to be in TEST_DATABASE_URL.
func redact(url string) string {
	start := strings.Index(url, "//")
	if start < 0 {
		return url
	}
	at := strings.Index(url[start:], "@")
	if at < 0 {
		return url
	}
	return url[:start+2] + "***@" + url[start+at+1:]
}
