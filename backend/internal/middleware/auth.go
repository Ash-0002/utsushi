package middleware

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/models"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

// Cookie names. Short and prefixed so they are obvious in a browser's
// storage inspector and cannot collide with the frontend's own cookies.
const (
	AccessCookie  = "uts_at"
	RefreshCookie = "uts_rt"
)

// AdminUserKey is where RequireAdmin leaves the loaded account.
const AdminUserKey = "admin_user"

// AdminAuthenticator is the slice of AuthService this middleware needs. The
// interface keeps middleware from depending on the whole service surface,
// and makes RequireAdmin testable without a database.
type AdminAuthenticator interface {
	Authenticate(ctx context.Context, token string) (*models.AdminUser, error)
}

// RequireAdmin guards every /admin route.
//
// It validates the JWT's signature and expiry, then reloads the account —
// which is what makes `is_active = false` take effect immediately instead of
// at the end of the access token's 15 minutes. An inactive account is a 403,
// never a 401: per SECURITY.md that must not hint that the password was
// right or wrong.
func RequireAdmin(auth AdminAuthenticator, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := accessTokenFrom(c)
		if token == "" {
			response.Unauthenticated(c)
			return
		}

		user, err := auth.Authenticate(c.Request.Context(), token)
		switch {
		case err == nil:
		case errors.Is(err, service.ErrNotPermitted):
			response.Forbidden(c)
			return
		case errors.Is(err, service.ErrInvalidCredentials):
			response.Unauthenticated(c)
			return
		default:
			log.Error("authenticate failed",
				"request_id", RequestIDOf(c),
				"error", err,
			)
			response.Internal(c)
			return
		}

		c.Set(AdminUserKey, user)
		c.Next()
	}
}

// AdminUserOf returns the account RequireAdmin loaded, or nil when the route
// is not behind it.
func AdminUserOf(c *gin.Context) *models.AdminUser {
	if v, ok := c.Get(AdminUserKey); ok {
		if u, ok := v.(*models.AdminUser); ok {
			return u
		}
	}
	return nil
}

// AdminIDOf is the convenience the handlers actually want: the id to stamp on
// an order_events row, or "" when there is no account.
func AdminIDOf(c *gin.Context) *string {
	if u := AdminUserOf(c); u != nil {
		id := u.ID
		return &id
	}
	return nil
}

// accessTokenFrom reads the access token from the cookie the login handler
// set. An `Authorization: Bearer` header is accepted as a fallback so the API
// stays usable from curl and from a future non-browser client; the cookie is
// preferred because it is the only form a browser can hold without exposing
// the token to JavaScript.
func accessTokenFrom(c *gin.Context) string {
	if cookie, err := c.Cookie(AccessCookie); err == nil {
		if v := strings.TrimSpace(cookie); v != "" {
			return v
		}
	}
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if len(header) > 7 && strings.EqualFold(header[:7], "bearer ") {
		return strings.TrimSpace(header[7:])
	}
	return ""
}
