package integration

import (
	"context"
	"net/http"
	"testing"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/testsupport"
)

// TestAccessTokenIsRevalidatedAgainstTheRow proves RequireAdmin reloads the
// account rather than trusting the JWT: deactivating an owner takes effect at
// once instead of at the end of the access token's fifteen minutes.
func TestAccessTokenIsRevalidatedAgainstTheRow(t *testing.T) {
	env := testsupport.NewEnv(t)
	session := env.LoginAdmin(t, "owner@example.com")

	ok := env.Do(t, session.AsAdmin(http.MethodGet, "/api/v1/admin/auth/me", nil))
	ok.ExpectStatus(t, http.StatusOK)

	if _, err := env.DB.Pool.Exec(context.Background(),
		`UPDATE admin_users SET is_active = FALSE WHERE id = $1`, session.UserID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	// Same cookie, same unexpired token, different answer.
	after := env.Do(t, session.AsAdmin(http.MethodGet, "/api/v1/admin/auth/me", nil))
	after.ExpectStatus(t, http.StatusForbidden)
	after.ExpectCode(t, "FORBIDDEN")
}

// TestBearerHeaderIsAcceptedAsAFallback: the cookie is the preferred form
// because a browser can hold it without exposing the token to JavaScript, but
// the Authorization header has to work so the API stays usable from curl.
//
// This is the one place the access token is read from the response rather than
// handed around as a cookie, which is also how it proves the token is a real
// signed JWT and not an opaque cookie value.
func TestBearerHeaderIsAcceptedAsAFallback(t *testing.T) {
	env := testsupport.NewEnv(t)
	session := env.LoginAdmin(t, "owner@example.com")
	access := cookieNamed(t, session.Cookies, middleware.AccessCookie)

	ok := env.Do(t, testsupport.Request{
		Method:  http.MethodGet,
		Path:    "/api/v1/admin/auth/me",
		Headers: map[string]string{"Authorization": "Bearer " + access.Value},
	})
	ok.ExpectStatus(t, http.StatusOK)

	var identity struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	ok.DecodeData(t, &identity)
	if identity.ID != session.UserID {
		t.Errorf("me returned %q, want the signed-in admin %s", identity.ID, session.UserID)
	}

	// Case-insensitive scheme, per the middleware's EqualFold.
	lowercased := env.Do(t, testsupport.Request{
		Method:  http.MethodGet,
		Path:    "/api/v1/admin/auth/me",
		Headers: map[string]string{"Authorization": "bearer " + access.Value},
	})
	lowercased.ExpectStatus(t, http.StatusOK)

	// A tampered signature is a 401 and never a 500.
	for _, bad := range []string{
		access.Value + "x",
		"Bearer",
		"not-a-jwt",
		// A valid-looking JWT signed with nothing: alg=none must be refused,
		// because the library's default would otherwise accept it.
		"eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0." +
			"eyJzdWIiOiIxMTExMTExMS0xMTExLTExMTEtMTExMS0xMTExMTExMTExMTEiLCJleHAiOjk5OTk5OTk5OTl9.",
	} {
		res := env.Do(t, testsupport.Request{
			Method:  http.MethodGet,
			Path:    "/api/v1/admin/auth/me",
			Headers: map[string]string{"Authorization": "Bearer " + bad},
		})
		res.ExpectStatus(t, http.StatusUnauthorized)
		res.ExpectCode(t, "UNAUTHENTICATED")
	}
}
