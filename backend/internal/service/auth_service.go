package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/repository"
)

// BcryptCost is the work factor for every password this codebase hashes,
// including the ones cmd/admin writes. SECURITY.md fixes it at 12.
const BcryptCost = 12

const (
	// refreshTokenBytes is the raw entropy behind a refresh token. 32 bytes
	// is 256 bits, which is past the point where guessing is the attack.
	refreshTokenBytes = 32

	// lockoutThreshold failures within lockoutWindow lock an account for
	// lockoutDuration, per SECURITY.md.
	lockoutThreshold = 10
	lockoutWindow    = time.Hour
	lockoutDuration  = time.Hour

	// maxTrackedAccounts bounds the in-memory failure table. Login is
	// reachable by anyone, so an attacker spraying random addresses must not
	// be able to grow this map without limit.
	maxTrackedAccounts = 20_000
)

type AuthService struct {
	admins *repository.AdminRepo

	jwtSecret  []byte
	accessTTL  time.Duration
	refreshTTL time.Duration

	failures *failureTracker

	// dummyHash is a real bcrypt hash of a random string, generated once at
	// boot. On an unknown email the login path compares against it so the
	// request costs the same as a wrong password: without this, "no such
	// user" returns in microseconds and "wrong password" in ~250ms, which
	// enumerates the admin accounts for free.
	dummyHash []byte
}

func NewAuthService(admins *repository.AdminRepo, jwtSecret string,
	accessTTL, refreshTTL time.Duration) *AuthService {

	// The password here is never used for anything; only the cost matters,
	// because the cost is what the timing is made of.
	filler := make([]byte, 32)
	if _, err := rand.Read(filler); err != nil {
		// A failing CSPRNG is not survivable: refresh tokens come from the
		// same source.
		panic("auth: cannot read random bytes: " + err.Error())
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(filler)), BcryptCost)
	if err != nil {
		panic("auth: cannot build dummy hash: " + err.Error())
	}

	return &AuthService{
		admins:     admins,
		jwtSecret:  []byte(jwtSecret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		failures:   newFailureTracker(),
		dummyHash:  dummy,
	}
}

// Session is everything the handler needs to set two cookies. The raw refresh
// token appears here and nowhere else: it is never logged and never stored.
type Session struct {
	User             *models.AdminUser
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
}

// Login verifies a password and opens a session.
//
// Every failure path returns ErrInvalidCredentials with the same shape and
// roughly the same cost, except an inactive account, which SECURITY.md says
// must be a 403 — the owner needs to be told the account is switched off
// rather than be left guessing at the password.
func (s *AuthService) Login(ctx context.Context, email, password, userAgent, ip string) (*Session, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	fields := map[string]string{}
	if email == "" || !strings.Contains(email, "@") {
		fields["email"] = "Enter the email address for your account."
	}
	if password == "" {
		fields["password"] = "Enter your password."
	}
	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}

	if left, locked := s.failures.lockedFor(email); locked {
		return nil, &LockedError{RetryAfter: left}
	}

	user, err := s.admins.FindByEmail(ctx, email)
	if err != nil {
		return nil, fmt.Errorf("find admin: %w", err)
	}

	hash := s.dummyHash
	if user != nil {
		hash = []byte(user.PasswordHash)
	}
	compareErr := bcrypt.CompareHashAndPassword(hash, []byte(password))

	if user == nil || compareErr != nil {
		s.failures.record(email)
		return nil, ErrInvalidCredentials
	}

	// Checked after the hash comparison on purpose: answering "inactive"
	// before verifying the password would confirm the password was wrong
	// for an account the caller cannot use anyway.
	if !user.IsActive {
		return nil, ErrNotPermitted
	}

	s.failures.clear(email)

	session, err := s.issue(ctx, user, userAgent, ip)
	if err != nil {
		return nil, err
	}
	if err := s.admins.TouchLastLogin(ctx, user.ID); err != nil {
		// A failed bookkeeping write must not cost the owner the login.
		return session, nil
	}
	return session, nil
}

// Refresh rotates a refresh token.
//
// Reuse detection: a token that has already been spent is the signature of a
// stolen cookie being replayed, so every live token for that account is
// revoked and the caller is signed out. The legitimate owner logs in again;
// the thief gets nothing.
func (s *AuthService) Refresh(ctx context.Context, raw, userAgent, ip string) (*Session, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrInvalidCredentials
	}

	stored, err := s.admins.FindRefreshTokenByHash(ctx, hashToken(raw))
	if err != nil {
		return nil, fmt.Errorf("find refresh token: %w", err)
	}
	if stored == nil {
		return nil, ErrInvalidCredentials
	}

	if stored.Revoked() {
		if _, err := s.admins.RevokeAllForUser(ctx, stored.AdminUserID); err != nil {
			return nil, fmt.Errorf("revoke family: %w", err)
		}
		return nil, ErrInvalidCredentials
	}
	if stored.Expired(time.Now()) {
		// Tidy up so the row cannot later be mistaken for a live session.
		_ = s.admins.RevokeRefreshToken(ctx, stored.ID)
		return nil, ErrInvalidCredentials
	}

	user, err := s.admins.FindByID(ctx, stored.AdminUserID)
	if err != nil {
		return nil, fmt.Errorf("find admin: %w", err)
	}
	if user == nil {
		return nil, ErrInvalidCredentials
	}
	if !user.IsActive {
		return nil, ErrNotPermitted
	}

	rawNext, next, err := s.newRefreshToken(user.ID, userAgent, ip)
	if err != nil {
		return nil, err
	}
	if err := s.admins.RotateRefreshToken(ctx, stored.ID, next); err != nil {
		return nil, fmt.Errorf("rotate refresh token: %w", err)
	}

	access, accessExp, err := s.signAccessToken(user)
	if err != nil {
		return nil, err
	}
	return &Session{
		User:             user,
		AccessToken:      access,
		AccessExpiresAt:  accessExp,
		RefreshToken:     rawNext,
		RefreshExpiresAt: next.ExpiresAt,
	}, nil
}

// Logout revokes every live token for the account behind the presented
// refresh token. It is deliberately forgiving: an unknown or already-revoked
// token is still a successful logout, because the caller's intent is
// unambiguous and a 401 here would only leave a stale cookie in place.
func (s *AuthService) Logout(ctx context.Context, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	stored, err := s.admins.FindRefreshTokenByHash(ctx, hashToken(raw))
	if err != nil {
		return fmt.Errorf("find refresh token: %w", err)
	}
	if stored == nil {
		return nil
	}
	if _, err := s.admins.RevokeAllForUser(ctx, stored.AdminUserID); err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	return nil
}

// Authenticate validates an access token and reloads the account behind it.
// RequireAdmin calls this; nothing else should.
//
// The reload is the point: a JWT is valid until it expires, so without it a
// deactivated account would keep working for up to the access TTL.
func (s *AuthService) Authenticate(ctx context.Context, raw string) (*models.AdminUser, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrInvalidCredentials
	}

	subject, err := parseAccessToken(s.jwtSecret, raw)
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	user, err := s.admins.FindByID(ctx, subject)
	if err != nil {
		return nil, fmt.Errorf("find admin: %w", err)
	}
	if user == nil {
		return nil, ErrInvalidCredentials
	}
	if !user.IsActive {
		return nil, ErrNotPermitted
	}
	return user, nil
}

// ChangePassword requires the current password and ends every other session,
// which is the whole point of changing it: whoever else was signed in is now
// signed out. The caller gets a fresh session so they are not logged out by
// their own password change.
func (s *AuthService) ChangePassword(ctx context.Context, userID, current, next, userAgent, ip string) (*Session, error) {
	fields := map[string]string{}
	if current == "" {
		fields["currentPassword"] = "Enter your current password."
	}
	if err := ValidatePasswordStrength(next); err != nil {
		fields["newPassword"] = err.Error()
	}
	if len(fields) > 0 {
		return nil, NewFieldError(fields)
	}

	user, err := s.admins.FindByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("find admin: %w", err)
	}
	if user == nil {
		return nil, ErrNotFound
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(current)) != nil {
		return nil, ErrInvalidCredentials
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(next), BcryptCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}
	if err := s.admins.UpdatePassword(ctx, user.ID, string(hash)); err != nil {
		return nil, fmt.Errorf("update password: %w", err)
	}
	if _, err := s.admins.RevokeAllForUser(ctx, user.ID); err != nil {
		return nil, fmt.Errorf("revoke sessions: %w", err)
	}

	user.PasswordHash = string(hash)
	return s.issue(ctx, user, userAgent, ip)
}

// ValidatePasswordStrength is the one password rule in the codebase. It is
// deliberately a length floor and nothing else: composition rules push people
// towards Password1! and a long passphrase beats both.
func ValidatePasswordStrength(password string) error {
	switch {
	case len(password) < 12:
		return errors.New("Use at least 12 characters.")
	case len(password) > 200:
		return errors.New("That is longer than 200 characters.")
	default:
		return nil
	}
}

func (s *AuthService) issue(ctx context.Context, user *models.AdminUser, userAgent, ip string) (*Session, error) {
	access, accessExp, err := s.signAccessToken(user)
	if err != nil {
		return nil, err
	}
	raw, token, err := s.newRefreshToken(user.ID, userAgent, ip)
	if err != nil {
		return nil, err
	}
	if err := s.admins.InsertRefreshToken(ctx, token); err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}
	return &Session{
		User:             user,
		AccessToken:      access,
		AccessExpiresAt:  accessExp,
		RefreshToken:     raw,
		RefreshExpiresAt: token.ExpiresAt,
	}, nil
}
