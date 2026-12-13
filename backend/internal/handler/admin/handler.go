// Package admin holds the authenticated admin HTTP handlers. Like the public
// package they bind and validate input, call a service and render the
// envelope: no SQL, no business rules, and the only place service sentinels
// become status codes.
package admin

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Ash-0002/utsushi/backend/internal/middleware"
	"github.com/Ash-0002/utsushi/backend/internal/response"
	"github.com/Ash-0002/utsushi/backend/internal/service"
)

// base carries what every admin handler needs. Embedding it keeps the error
// mapping in one function instead of one per handler.
type base struct {
	log *slog.Logger
}

// fail maps service errors to HTTP. Adding a sentinel means editing this
// function and nothing else.
func (b base) fail(c *gin.Context, op string, err error) {
	var fe *service.FieldError
	var le *service.LockedError

	switch {
	case errors.As(err, &fe):
		response.ValidationFailed(c, fe.Fields)
	case errors.As(err, &le):
		response.RateLimited(c, int(le.RetryAfter.Seconds())+1)
	case errors.Is(err, service.ErrInvalidCredentials):
		response.InvalidCredentials(c)
	case errors.Is(err, service.ErrNotPermitted):
		response.Forbidden(c)
	case errors.Is(err, service.ErrNotFound):
		response.NotFound(c, "We could not find that.")
	case errors.Is(err, service.ErrConflict):
		response.Conflict(c, conflictMessage(err))
	case errors.Is(err, service.ErrUnavailable):
		// Written for the owner, who is the only person who reaches here.
		response.Error(c, http.StatusServiceUnavailable, response.CodeUnavailable,
			"Image storage is not set up. Check the R2 values in backend/.env, then restart the API.")
	default:
		b.log.Error(op+" failed",
			"request_id", middleware.RequestIDOf(c),
			"error", err,
		)
		response.Internal(c)
	}
}

// conflictMessage lifts the sentence the service wrapped around ErrConflict.
// Services write these for a person, so they are safe to show.
func conflictMessage(err error) string {
	msg := err.Error()
	if i := strings.Index(msg, "conflict: "); i >= 0 && len(msg) > i+10 {
		detail := msg[i+10:]
		return strings.ToUpper(detail[:1]) + detail[1:] + "."
	}
	return "That conflicts with something that already exists."
}

// idParam reads and sanity-checks a :id path parameter. A malformed id is a
// 404 rather than a 400: a caller guessing ids learns nothing either way, and
// the database never sees the value.
func idParam(c *gin.Context) (string, bool) {
	id := strings.TrimSpace(c.Param("id"))
	if !isUUID(id) {
		response.NotFound(c, "We could not find that.")
		return "", false
	}
	return id, true
}

// isUUID checks the canonical 8-4-4-4-12 shape. pgx would reject anything
// else anyway; catching it here keeps a typo out of the error log.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			isHex := (r >= '0' && r <= '9') ||
				(r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
			if !isHex {
				return false
			}
		}
	}
	return true
}

func pageParams(c *gin.Context) (page, limit int) {
	if n, err := strconv.Atoi(c.Query("page")); err == nil {
		page = n
	}
	if n, err := strconv.Atoi(c.Query("limit")); err == nil {
		limit = n
	}
	return page, limit
}

// patchBody decodes a PATCH body twice: once into the typed struct and once
// into a map of raw values.
//
// The map is what makes a partial update honest. With only the struct there
// is no way to tell `{"heatLimitC": null}` ("clear it") from an absent key
// ("leave it alone"), and a nullable column cannot be cleared at all.
func patchBody(c *gin.Context, dst any) (map[string]json.RawMessage, bool) {
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	if err != nil {
		response.BadRequest(c, "We could not read that request.")
		return nil, false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		raw = []byte("{}")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		response.BadRequest(c, "We could not read that request.")
		return nil, false
	}
	keys := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &keys); err != nil {
		response.BadRequest(c, "We could not read that request.")
		return nil, false
	}
	return keys, true
}

// explicitNull reports that the caller sent the key with a null value, which
// is the request to clear it.
func explicitNull(keys map[string]json.RawMessage, key string) bool {
	v, ok := keys[key]
	return ok && string(v) == "null"
}

// secondsUntil converts an expiry to a cookie Max-Age. A token that has
// somehow already expired gets a one-second life rather than a negative
// Max-Age, which browsers treat as "delete this cookie".
func secondsUntil(t time.Time) int {
	seconds := int(time.Until(t).Seconds())
	if seconds < 1 {
		return 1
	}
	return seconds
}
