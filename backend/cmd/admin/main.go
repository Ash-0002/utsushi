// Command admin creates admin accounts and resets their passwords.
//
// This is the only way an admin account comes into existence. There is no
// registration endpoint, no email password reset and no OAuth — SECURITY.md
// records that decision and this file is the whole of the consequence. A lost
// password is fixed by running this on a machine that already has the
// database URL, which is a credential in itself.
//
// Usage:
//
//	go run ./cmd/admin create -email pooja@example.com -name "Pooja"
//	go run ./cmd/admin reset-password -email pooja@example.com
//
// The password is prompted for, never passed as an argument: an argument
// shows up in the shell history, in `ps` output and in any audit log the
// machine keeps.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"

	"github.com/Ash-0002/utsushi/backend/internal/config"
	"github.com/Ash-0002/utsushi/backend/internal/db"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "admin: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 {
		return errors.New(usage)
	}

	command := os.Args[1]
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	email := fs.String("email", "", "email address of the account")
	name := fs.String("name", "", "display name shown in the admin header")
	if err := fs.Parse(os.Args[2:]); err != nil {
		return err
	}

	normalisedEmail := strings.ToLower(strings.TrimSpace(*email))
	if normalisedEmail == "" || !strings.Contains(normalisedEmail, "@") {
		return errors.New("-email is required and must be an email address")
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

	admins := repository.NewAdminRepo(database)

	switch command {
	case "create":
		return create(ctx, admins, normalisedEmail, strings.TrimSpace(*name))
	case "reset-password":
		return resetPassword(ctx, admins, normalisedEmail)
	default:
		return fmt.Errorf("unknown command %q\n%s", command, usage)
	}
}

const usage = `usage:
  admin create -email <address> -name <display name>
  admin reset-password -email <address>`

func create(ctx context.Context, admins *repository.AdminRepo, email, name string) error {
	if name == "" {
		return errors.New("-name is required for create")
	}

	// Checked before the password is asked for, so the operator does not type
	// a passphrase twice only to be told the account already exists.
	existing, err := admins.FindByEmail(ctx, email)
	if err != nil {
		return err
	}
	if existing != nil {
		return fmt.Errorf("an account already exists for %s: use reset-password", email)
	}

	hash, err := promptForNewPassword()
	if err != nil {
		return err
	}

	id, created, err := admins.UpsertByEmail(ctx, email, name, hash)
	if err != nil {
		return err
	}
	if !created {
		// Lost a race with another run of this command.
		return fmt.Errorf("an account already exists for %s: use reset-password", email)
	}

	fmt.Printf("created admin %s (%s)\n", email, id)
	return nil
}

func resetPassword(ctx context.Context, admins *repository.AdminRepo, email string) error {
	existing, err := admins.FindByEmail(ctx, email)
	if err != nil {
		return err
	}
	if existing == nil {
		return fmt.Errorf("no account for %s", email)
	}

	hash, err := promptForNewPassword()
	if err != nil {
		return err
	}

	updated, err := admins.SetPasswordByEmail(ctx, email, hash)
	if err != nil {
		return err
	}
	if !updated {
		return fmt.Errorf("no account for %s", email)
	}

	// Every live session is ended: the point of a reset is that whoever knew
	// the old password is now out.
	revoked, err := admins.RevokeAllForUser(ctx, existing.ID)
	if err != nil {
		return fmt.Errorf("password changed but sessions were not revoked: %w", err)
	}

	fmt.Printf("password reset for %s (%d session(s) revoked)\n", email, revoked)
	return nil
}

// promptForNewPassword reads a password twice and returns its bcrypt hash.
// The plaintext never leaves this function and is never printed, logged or
// returned.
func promptForNewPassword() (string, error) {
	first, err := readPassword("New password: ")
	if err != nil {
		return "", err
	}
	if err := service.ValidatePasswordStrength(first); err != nil {
		return "", errors.New(strings.ToLower(err.Error()))
	}

	second, err := readPassword("Repeat password: ")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("the two passwords do not match")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(first), service.BcryptCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

// readPassword turns off terminal echo so the password does not appear on
// screen or in a screen recording.
//
// When stdin is not a terminal — a pipe in a container, say — echo cannot be
// turned off, so the line is read plainly and the operator is told. Refusing
// outright would mean no way to bootstrap an account on a host without a tty.
// stdinReader is shared on purpose: a bufio.Reader reads ahead, so a fresh one
// per call would swallow the second line of a two-line pipe.
var stdinReader = bufio.NewReader(os.Stdin)

func readPassword(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		fmt.Fprintln(os.Stderr,
			"warning: stdin is not a terminal, so the password cannot be hidden")
		line, err := stdinReader.ReadString('\n')
		if err != nil && line == "" {
			return "", fmt.Errorf("read password: %w", err)
		}
		return strings.TrimRight(line, "\r\n"), nil
	}

	fmt.Print(prompt)
	raw, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	return string(raw), nil
}
