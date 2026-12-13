package integration

import (
	"context"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// loginAttempt counts against the login rate limiter, which is five calls per
// fifteen minutes per IP and lives for the lifetime of one engine. Every test
// below therefore builds its own env and spends its five attempts
// deliberately.

// TestLoginSucceedsAndSetsCookies walks the happy path and proves a refresh
// row was stored as a hash rather than as the token itself.
func TestLoginSucceedsAndSetsCookies(t *testing.T) {
	env := testsupport.NewEnv(t)
	userID := env.SeedAdmin(t, "owner@example.com", "Test Owner")

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/admin/auth/login",
		Body: map[string]string{
			"email":    "owner@example.com",
			"password": testsupport.TestAdminPassword,
		},
	})
	res.ExpectStatus(t, http.StatusOK)

	access := res.Cookie(middleware.AccessCookie)
	refresh := res.Cookie(middleware.RefreshCookie)
	if access == nil || access.Value == "" {
		t.Fatal("login set no access cookie")
	}
	if refresh == nil || refresh.Value == "" {
		t.Fatal("login set no refresh cookie")
	}
	if !access.HttpOnly || !refresh.HttpOnly {
		t.Error("session cookies must be HttpOnly")
	}

	// The body carries an identity and never a token.
	var identity map[string]any
	res.DecodeData(t, &identity)
	for _, forbidden := range []string{"accessToken", "refreshToken", "passwordHash", "password_hash"} {
		if _, ok := identity[forbidden]; ok {
			t.Errorf("login response carries %q", forbidden)
		}
	}

	// Exactly one live refresh row, and the raw token is nowhere in it.
	if n := env.CountRows(t, "refresh_tokens",
		"admin_user_id = $1 AND revoked_at IS NULL", userID); n != 1 {
		t.Errorf("live refresh rows = %d, want 1", n)
	}
	if n := env.CountRows(t, "refresh_tokens", "token_hash = $1", refresh.Value); n != 0 {
		t.Error("the raw refresh token is stored in token_hash: only the SHA-256 hash may be persisted")
	}

	// last_login_at is bookkeeping, but a null here means TouchLastLogin
	// silently failed and nobody would ever notice.
	var lastLogin *string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT last_login_at::TEXT FROM admin_users WHERE id = $1`, userID).
		Scan(&lastLogin); err != nil {
		t.Fatalf("read last_login_at: %v", err)
	}
	if lastLogin == nil {
		t.Error("last_login_at is still null after a successful login")
	}
}

// TestLoginFailuresAreIndistinguishable checks that a wrong password and an
// unknown address give the same code and the same sentence, which is the
// whole of the enumeration defence.
func TestLoginFailuresAreIndistinguishable(t *testing.T) {
	env := testsupport.NewEnv(t)
	env.SeedAdmin(t, "owner@example.com", "Test Owner")

	wrongPassword := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/admin/auth/login",
		Body: map[string]string{
			"email":    "owner@example.com",
			"password": "not-the-password",
		},
	})
	wrongPassword.ExpectStatus(t, http.StatusUnauthorized)
	wrongPassword.ExpectCode(t, "INVALID_CREDENTIALS")

	unknownEmail := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/admin/auth/login",
		Body: map[string]string{
			"email":    "nobody@example.com",
			"password": testsupport.TestAdminPassword,
		},
	})
	unknownEmail.ExpectStatus(t, http.StatusUnauthorized)
	unknownEmail.ExpectCode(t, "INVALID_CREDENTIALS")

	if wrongPassword.Error.Message != unknownEmail.Error.Message {
		t.Errorf("messages differ: %q vs %q", wrongPassword.Error.Message, unknownEmail.Error.Message)
	}
	if n := env.CountRows(t, "refresh_tokens", ""); n != 0 {
		t.Errorf("refresh_tokens = %d after two failed logins, want 0", n)
	}
}

// TestLoginRefusesInactiveAccount: SECURITY.md wants 403, not 401 — the owner
// has to be told the account is switched off rather than left retyping a
// password that is in fact correct.
func TestLoginRefusesInactiveAccount(t *testing.T) {
	env := testsupport.NewEnv(t)
	userID := env.SeedAdmin(t, "retired@example.com", "Retired Owner")
	if _, err := env.DB.Pool.Exec(context.Background(),
		`UPDATE admin_users SET is_active = FALSE WHERE id = $1`, userID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	res := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/admin/auth/login",
		Body: map[string]string{
			"email":    "retired@example.com",
			"password": testsupport.TestAdminPassword,
		},
	})
	res.ExpectStatus(t, http.StatusForbidden)
	res.ExpectCode(t, "FORBIDDEN")
}

// TestRefreshRotatesTheToken: one exchange must revoke the presented row and
// insert exactly one replacement, so an account never holds two live tokens.
func TestRefreshRotatesTheToken(t *testing.T) {
	env := testsupport.NewEnv(t)
	session := env.LoginAdmin(t, "owner@example.com")

	oldRefresh := cookieNamed(t, session.Cookies, middleware.RefreshCookie)

	res := env.Do(t, testsupport.Request{
		Method:  http.MethodPost,
		Path:    "/api/v1/admin/auth/refresh",
		Cookies: session.Cookies,
	})
	res.ExpectStatus(t, http.StatusOK)

	newRefresh := res.Cookie(middleware.RefreshCookie)
	if newRefresh == nil || newRefresh.Value == "" {
		t.Fatal("refresh set no new refresh cookie")
	}
	if newRefresh.Value == oldRefresh.Value {
		t.Fatal("refresh returned the same token: nothing rotated")
	}
	if res.Cookie(middleware.AccessCookie) == nil {
		t.Error("refresh set no new access cookie")
	}

	// Two rows for the account: the spent one and its replacement.
	if n := env.CountRows(t, "refresh_tokens", "admin_user_id = $1", session.UserID); n != 2 {
		t.Errorf("refresh rows = %d, want 2 (the spent one and its replacement)", n)
	}
	if n := env.CountRows(t, "refresh_tokens",
		"admin_user_id = $1 AND revoked_at IS NULL", session.UserID); n != 1 {
		t.Errorf("live refresh rows = %d, want exactly 1", n)
	}
}

// TestRefreshReuseRevokesTheWholeFamily is the big one.
//
// A refresh token that has already been spent arriving again is the signature
// of a stolen cookie being replayed. The service must revoke every live token
// for that account — including the replacement the legitimate owner is
// holding — so the thief's next call and the owner's next call both fail and
// the owner logs in again. This asserts against the stored rows, because an
// implementation that returned 401 without revoking anything would look
// identical from the outside.
func TestRefreshReuseRevokesTheWholeFamily(t *testing.T) {
	env := testsupport.NewEnv(t)
	session := env.LoginAdmin(t, "owner@example.com")
	stolen := session.Cookies

	// The owner refreshes once. The stolen cookie is now a spent token.
	rotated := env.Do(t, testsupport.Request{
		Method:  http.MethodPost,
		Path:    "/api/v1/admin/auth/refresh",
		Cookies: stolen,
	})
	rotated.ExpectStatus(t, http.StatusOK)
	live := rotated.Cookie(middleware.RefreshCookie)
	if live == nil {
		t.Fatal("rotation produced no refresh cookie")
	}

	if n := env.CountRows(t, "refresh_tokens",
		"admin_user_id = $1 AND revoked_at IS NULL", session.UserID); n != 1 {
		t.Fatalf("live rows before the replay = %d, want 1", n)
	}

	// The thief replays the spent token.
	replay := env.Do(t, testsupport.Request{
		Method:  http.MethodPost,
		Path:    "/api/v1/admin/auth/refresh",
		Cookies: stolen,
	})
	replay.ExpectStatus(t, http.StatusUnauthorized)
	replay.ExpectCode(t, "INVALID_CREDENTIALS")

	// Nothing for this account may still be live.
	if n := env.CountRows(t, "refresh_tokens",
		"admin_user_id = $1 AND revoked_at IS NULL", session.UserID); n != 0 {
		t.Errorf("live refresh rows after a replay = %d, want 0: the family was not revoked", n)
	}
	// And no new token was minted on the way out.
	if n := env.CountRows(t, "refresh_tokens", "admin_user_id = $1", session.UserID); n != 2 {
		t.Errorf("refresh rows = %d, want 2: the replay minted a token", n)
	}

	// The legitimate owner's freshly rotated token is now dead too. That is
	// the intended cost of the defence.
	after := env.Do(t, testsupport.Request{
		Method:  http.MethodPost,
		Path:    "/api/v1/admin/auth/refresh",
		Cookies: []*http.Cookie{{Name: middleware.RefreshCookie, Value: live.Value}},
	})
	after.ExpectStatus(t, http.StatusUnauthorized)

	// The replay response must also clear the cookies it was handed.
	if c := replay.Cookie(middleware.RefreshCookie); c == nil || c.Value != "" {
		t.Error("the replay response did not clear the refresh cookie")
	}
}

// TestRefreshRejectsUnknownAndExpiredTokens covers the two remaining shapes a
// refresh cookie can arrive in.
func TestRefreshRejectsUnknownAndExpiredTokens(t *testing.T) {
	env := testsupport.NewEnv(t)
	session := env.LoginAdmin(t, "owner@example.com")

	// A token that was never issued.
	unknown := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/admin/auth/refresh",
		Cookies: []*http.Cookie{
			{Name: middleware.RefreshCookie, Value: "not-a-token-that-was-ever-issued"},
		},
	})
	unknown.ExpectStatus(t, http.StatusUnauthorized)

	// An unknown token must not revoke anything: otherwise anyone could sign
	// an account out by guessing.
	if n := env.CountRows(t, "refresh_tokens",
		"admin_user_id = $1 AND revoked_at IS NULL", session.UserID); n != 1 {
		t.Errorf("live rows after an unknown token = %d, want 1", n)
	}

	// Expire the live row and present it. The service revokes it and refuses.
	if _, err := env.DB.Pool.Exec(context.Background(), `
		UPDATE refresh_tokens SET expires_at = now() - interval '1 day'
		 WHERE admin_user_id = $1 AND revoked_at IS NULL`, session.UserID); err != nil {
		t.Fatalf("expire token: %v", err)
	}
	expired := env.Do(t, testsupport.Request{
		Method:  http.MethodPost,
		Path:    "/api/v1/admin/auth/refresh",
		Cookies: session.Cookies,
	})
	expired.ExpectStatus(t, http.StatusUnauthorized)
	if n := env.CountRows(t, "refresh_tokens",
		"admin_user_id = $1 AND revoked_at IS NULL", session.UserID); n != 0 {
		t.Error("an expired token was left live; it could later be mistaken for a session")
	}
}

// TestLogoutRevokesEverySession: logout is the blunt one. Every live token for
// the account goes, not just the presented one.
func TestLogoutRevokesEverySession(t *testing.T) {
	env := testsupport.NewEnv(t)
	session := env.LoginAdmin(t, "owner@example.com")

	// A second device, inserted directly so it does not spend a login
	// attempt against the rate limiter.
	if _, err := env.DB.Pool.Exec(context.Background(), `
		INSERT INTO refresh_tokens (admin_user_id, token_hash, expires_at)
		VALUES ($1, 'other-device-hash', now() + interval '30 days')`,
		session.UserID); err != nil {
		t.Fatalf("seed second session: %v", err)
	}

	res := env.Do(t, testsupport.Request{
		Method:  http.MethodPost,
		Path:    "/api/v1/admin/auth/logout",
		Cookies: session.Cookies,
	})
	res.ExpectStatus(t, http.StatusOK)

	if n := env.CountRows(t, "refresh_tokens",
		"admin_user_id = $1 AND revoked_at IS NULL", session.UserID); n != 0 {
		t.Errorf("live refresh rows after logout = %d, want 0", n)
	}

	// Logout with no cookie at all is still a 200: the intent is unambiguous.
	none := env.Do(t, testsupport.Request{
		Method: http.MethodPost,
		Path:   "/api/v1/admin/auth/logout",
	})
	none.ExpectStatus(t, http.StatusOK)
}

// TestPasswordChangeEndsOtherSessions: changing a password is how an owner
// evicts whoever else was signed in, so every other token must die while the
// caller is handed a fresh pair.
func TestPasswordChangeEndsOtherSessions(t *testing.T) {
	env := testsupport.NewEnv(t)
	session := env.LoginAdmin(t, "owner@example.com")

	if _, err := env.DB.Pool.Exec(context.Background(), `
		INSERT INTO refresh_tokens (admin_user_id, token_hash, expires_at)
		VALUES ($1, 'intruder-device-hash', now() + interval '30 days')`,
		session.UserID); err != nil {
		t.Fatalf("seed second session: %v", err)
	}

	res := env.Do(t, session.AsAdmin(http.MethodPost, "/api/v1/admin/auth/password",
		map[string]string{
			"currentPassword": testsupport.TestAdminPassword,
			"newPassword":     "a-much-longer-replacement-passphrase",
		}))
	res.ExpectStatus(t, http.StatusOK)

	// Exactly one live token: the one just issued to the caller.
	if n := env.CountRows(t, "refresh_tokens",
		"admin_user_id = $1 AND revoked_at IS NULL", session.UserID); n != 1 {
		t.Errorf("live refresh rows = %d, want 1 (the caller's new session)", n)
	}
	if n := env.CountRows(t, "refresh_tokens",
		"token_hash = 'intruder-device-hash' AND revoked_at IS NOT NULL"); n != 1 {
		t.Error("the other device's token survived a password change")
	}

	// The stored hash actually changed, and it is bcrypt rather than the
	// plaintext that was posted.
	var hash string
	if err := env.DB.Pool.QueryRow(context.Background(),
		`SELECT password_hash FROM admin_users WHERE id = $1`, session.UserID).
		Scan(&hash); err != nil {
		t.Fatalf("read hash: %v", err)
	}
	if hash == "a-much-longer-replacement-passphrase" {
		t.Fatal("the new password was stored in plaintext")
	}
	if len(hash) < 50 || hash[0] != '$' {
		t.Errorf("password_hash does not look like bcrypt: %q", hash)
	}
}

// TestPasswordChangeRejectsAWrongCurrentPassword and a weak replacement.
func TestPasswordChangeRejectsBadInput(t *testing.T) {
	env := testsupport.NewEnv(t)
	session := env.LoginAdmin(t, "owner@example.com")

	wrongCurrent := env.Do(t, session.AsAdmin(http.MethodPost, "/api/v1/admin/auth/password",
		map[string]string{
			"currentPassword": "not-the-current-password",
			"newPassword":     "a-much-longer-replacement-passphrase",
		}))
	wrongCurrent.ExpectStatus(t, http.StatusUnauthorized)

	tooShort := env.Do(t, session.AsAdmin(http.MethodPost, "/api/v1/admin/auth/password",
		map[string]string{
			"currentPassword": testsupport.TestAdminPassword,
			"newPassword":     "short",
		}))
	tooShort.ExpectStatus(t, http.StatusUnprocessableEntity)
	tooShort.ExpectCode(t, "VALIDATION_FAILED")

	// Neither attempt may have ended the caller's session.
	if n := env.CountRows(t, "refresh_tokens",
		"admin_user_id = $1 AND revoked_at IS NULL", session.UserID); n != 1 {
		t.Errorf("live refresh rows = %d, want 1", n)
	}
}

func cookieNamed(t *testing.T, cookies []*http.Cookie, name string) *http.Cookie {
	t.Helper()
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no %q cookie in %v", name, cookies)
	return nil
}
