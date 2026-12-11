package admin

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

// AuthHandler owns the five endpoints that make up the whole admin
// authentication surface. There is no registration route here, and there
// never will be: an account exists because someone ran cmd/admin on a machine
// that already has the database URL.
type AuthHandler struct {
	base
	svc *service.AuthService
	// secure makes the cookies Secure outside development. It is false
	// locally only because http://localhost would otherwise drop them.
	secure bool
}

func NewAuthHandler(s *service.AuthService, isProduction bool, l *slog.Logger) *AuthHandler {
	return &AuthHandler{base: base{log: l}, svc: s, secure: isProduction}
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Login verifies the pair and sets both cookies.
//
// Nothing in this function logs the email or the password. A failed login is
// logged as a failed login with its request id, which is enough to find the
// pattern in the log without putting a credential in it.
func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "We could not read that request.")
		return
	}

	session, err := h.svc.Login(c.Request.Context(), req.Email, req.Password,
		c.GetHeader("User-Agent"), middleware.ClientIP(c))
	if err != nil {
		h.log.Warn("admin login refused",
			"request_id", middleware.RequestIDOf(c),
			"ip", middleware.ClientIP(c),
		)
		h.fail(c, "login", err)
		return
	}

	h.setSessionCookies(c, session)
	response.OK(c, adminIdentity(session))
}

// Refresh rotates the refresh token. A revoked token arriving here is the
// reuse signal: the service has already revoked the whole family by the time
// this returns, so the cookies are cleared on the way out.
func (h *AuthHandler) Refresh(c *gin.Context) {
	raw, err := c.Cookie(middleware.RefreshCookie)
	if err != nil || raw == "" {
		response.Unauthenticated(c)
		return
	}

	session, err := h.svc.Refresh(c.Request.Context(), raw,
		c.GetHeader("User-Agent"), middleware.ClientIP(c))
	if err != nil {
		h.clearSessionCookies(c)
		h.fail(c, "refresh", err)
		return
	}

	h.setSessionCookies(c, session)
	response.OK(c, adminIdentity(session))
}

// Logout revokes every live token for the account and clears the cookies. It
// answers 200 even when there was nothing to revoke: the caller's intent is
// unambiguous and a 401 would leave a stale cookie in the browser.
func (h *AuthHandler) Logout(c *gin.Context) {
	if raw, err := c.Cookie(middleware.RefreshCookie); err == nil && raw != "" {
		if err := h.svc.Logout(c.Request.Context(), raw); err != nil {
			h.clearSessionCookies(c)
			h.fail(c, "logout", err)
			return
		}
	}
	h.clearSessionCookies(c)
	response.OK(c, gin.H{"signedOut": true})
}

// Me gates the admin shell on load.
func (h *AuthHandler) Me(c *gin.Context) {
	user := middleware.AdminUserOf(c)
	if user == nil {
		response.Unauthenticated(c)
		return
	}
	response.OK(c, gin.H{
		"id":    user.ID,
		"name":  user.Name,
		"email": user.Email,
		"role":  user.Role,
	})
}

type passwordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// Password changes the password and ends every other session. The caller is
// handed a fresh pair of cookies so they are not signed out by their own
// change.
func (h *AuthHandler) Password(c *gin.Context) {
	user := middleware.AdminUserOf(c)
	if user == nil {
		response.Unauthenticated(c)
		return
	}

	var req passwordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "We could not read that request.")
		return
	}

	session, err := h.svc.ChangePassword(c.Request.Context(), user.ID,
		req.CurrentPassword, req.NewPassword,
		c.GetHeader("User-Agent"), middleware.ClientIP(c))
	if err != nil {
		h.fail(c, "change password", err)
		return
	}

	h.setSessionCookies(c, session)
	response.OK(c, gin.H{"passwordChanged": true})
}

func adminIdentity(s *service.Session) gin.H {
	return gin.H{
		"id":    s.User.ID,
		"name":  s.User.Name,
		"email": s.User.Email,
		"role":  s.User.Role,
	}
}

// setSessionCookies writes the access and refresh cookies.
//
// httpOnly so XSS cannot read them, Secure in production so they never cross
// plain HTTP, SameSite=Lax rather than Strict because the admin is reached
// from bookmarks and links, path "/" so the refresh cookie is sent to every
// admin route and not only to /auth/refresh.
//
// Neither token is logged anywhere. The response body carries the identity,
// never the tokens: a token in a JSON body is a token in a browser's network
// tab and in any proxy's response log.
func (h *AuthHandler) setSessionCookies(c *gin.Context, s *service.Session) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(middleware.AccessCookie, s.AccessToken,
		secondsUntil(s.AccessExpiresAt), "/", "", h.secure, true)
	c.SetCookie(middleware.RefreshCookie, s.RefreshToken,
		secondsUntil(s.RefreshExpiresAt), "/", "", h.secure, true)
}

func (h *AuthHandler) clearSessionCookies(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(middleware.AccessCookie, "", -1, "/", "", h.secure, true)
	c.SetCookie(middleware.RefreshCookie, "", -1, "/", "", h.secure, true)
}
