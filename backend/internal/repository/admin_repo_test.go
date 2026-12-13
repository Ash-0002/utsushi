// Package repository_test covers the repository methods that no HTTP route
// reaches, so the integration suite in internal/integration cannot see them.
//
// It is an external test package because testsupport builds the whole router,
// which imports this package; `package repository` would be an import cycle.
package repository_test

import (
	"context"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// TestUpsertByEmailIsTheOnlyWayAnAccountExists covers the statement behind
// `cmd/admin create` and `cmd/admin reset-password`, which has no HTTP route
// and so is invisible to the rest of this suite. There is no registration
// endpoint and there never will be, which makes this the single path by which
// an admin account comes into existence.
//
// The pattern under test is the one worth distrusting: ON CONFLICT DO NOTHING
// combined with RETURNING. On a conflict the statement returns NO ROWS rather
// than the existing id, so the caller sees pgx.ErrNoRows and has to read that
// as "it already existed" rather than as an error. If Postgres ever returned
// the conflicting row instead, cmd/admin would report a fresh account where
// it had created nothing.
func TestUpsertByEmailIsTheOnlyWayAnAccountExists(t *testing.T) {
	env := testsupport.NewEnv(t)
	repo := repository.NewAdminRepo(env.DB)
	ctx := context.Background()

	id, created, err := repo.UpsertByEmail(ctx, "owner@example.com", "First Owner", "hash-one")
	if err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	if !created {
		t.Error("created = false on the first insert, want true")
	}
	if id == "" {
		t.Error("the first insert returned no id")
	}

	// The same address again: no row, no error, and nothing overwritten.
	secondID, secondCreated, err := repo.UpsertByEmail(ctx,
		"owner@example.com", "Impostor", "hash-two")
	if err != nil {
		t.Fatalf("second upsert returned an error, want a quiet no-op: %v", err)
	}
	if secondCreated {
		t.Error("created = true on a conflict: cmd/admin would report a new account")
	}
	if secondID != "" {
		t.Errorf("id = %q on a conflict, want empty", secondID)
	}

	user, err := repo.FindByEmail(ctx, "owner@example.com")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if user == nil {
		t.Fatal("the account vanished")
	}
	if user.Name != "First Owner" || user.PasswordHash != "hash-one" {
		t.Errorf("the conflicting upsert overwrote the row: name=%q hash=%q",
			user.Name, user.PasswordHash)
	}
	if env.CountRows(t, "admin_users", "") != 1 {
		t.Error("the conflict created a second row")
	}

	// email is CITEXT, so a different casing is the same account.
	casedID, casedCreated, err := repo.UpsertByEmail(ctx,
		"Owner@Example.COM", "Cased Owner", "hash-three")
	if err != nil {
		t.Fatalf("cased upsert: %v", err)
	}
	if casedCreated || casedID != "" {
		t.Error("a differently cased address created a second account: email is not case-insensitive")
	}

	// FindByEmail is likewise case-insensitive, which is what lets login
	// lower-case the input before looking it up.
	cased, err := repo.FindByEmail(ctx, "OWNER@EXAMPLE.COM")
	if err != nil {
		t.Fatalf("cased find: %v", err)
	}
	if cased == nil || cased.ID != id {
		t.Error("FindByEmail missed the account when the address was upper-cased")
	}
}

// TestSetPasswordByEmailReportsWhetherItFoundAnything, which is how
// `cmd/admin reset-password` knows to print "no such account" rather than
// claiming success.
func TestSetPasswordByEmailReportsWhetherItFoundAnything(t *testing.T) {
	env := testsupport.NewEnv(t)
	repo := repository.NewAdminRepo(env.DB)
	ctx := context.Background()

	if _, _, err := repo.UpsertByEmail(ctx, "owner@example.com", "Owner", "hash-one"); err != nil {
		t.Fatalf("seed: %v", err)
	}

	changed, err := repo.SetPasswordByEmail(ctx, "owner@example.com", "hash-replacement")
	if err != nil {
		t.Fatalf("set password: %v", err)
	}
	if !changed {
		t.Error("changed = false for an account that exists")
	}

	user, err := repo.FindByEmail(ctx, "owner@example.com")
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if user.PasswordHash != "hash-replacement" {
		t.Errorf("password_hash = %q, want the replacement", user.PasswordHash)
	}

	missing, err := repo.SetPasswordByEmail(ctx, "nobody@example.com", "hash-x")
	if err != nil {
		t.Fatalf("set password for an unknown address: %v", err)
	}
	if missing {
		t.Error("changed = true for an address with no account")
	}
}

// TestUpdatePasswordOnAMissingRowIsAnError, unlike SetPasswordByEmail which
// reports it as a boolean. The difference is deliberate: UpdatePassword is
// called with an id that came from a loaded row, so no row means something is
// wrong rather than something is absent.
func TestUpdatePasswordOnAMissingRowIsAnError(t *testing.T) {
	env := testsupport.NewEnv(t)
	repo := repository.NewAdminRepo(env.DB)

	err := repo.UpdatePassword(context.Background(),
		"11111111-1111-1111-1111-111111111111", "hash")
	if err == nil {
		t.Error("UpdatePassword on a missing id returned nil, want an error")
	}
}

// TestFindByEmailAndIDReportAbsenceWithoutAnError is the contract the auth
// service depends on: a nil user and a nil error, so login can run bcrypt
// against its dummy hash and take the same time as a wrong password.
func TestFindByEmailAndIDReportAbsenceWithoutAnError(t *testing.T) {
	env := testsupport.NewEnv(t)
	repo := repository.NewAdminRepo(env.DB)
	ctx := context.Background()

	user, err := repo.FindByEmail(ctx, "nobody@example.com")
	if err != nil {
		t.Errorf("FindByEmail for an unknown address returned %v, want a nil error", err)
	}
	if user != nil {
		t.Error("FindByEmail invented an account")
	}

	byID, err := repo.FindByID(ctx, "11111111-1111-1111-1111-111111111111")
	if err != nil {
		t.Errorf("FindByID for an unknown id returned %v, want a nil error", err)
	}
	if byID != nil {
		t.Error("FindByID invented an account")
	}
}
