// Package service holds business rules. It knows nothing about HTTP: it
// returns typed sentinel errors that the handler layer maps to status codes.
package service

import (
	"errors"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	// ErrOrdersClosed is checkout refused because the shop is paused.
	// A distinct sentinel, not a flavour of ErrConflict, because the
	// customer-facing answer is different: wait for us to reopen, not
	// retry now.
	ErrOrdersClosed = errors.New("orders closed")
	ErrValidation   = errors.New("validation failed")
	ErrUnavailable  = errors.New("service unavailable")
	ErrNotPermitted = errors.New("not permitted")

	// ErrInvalidCredentials is the only answer login ever gives to a bad
	// email or a bad password. One sentinel for both is deliberate: the
	// handler cannot accidentally render a different message for each.
	ErrInvalidCredentials = errors.New("invalid credentials")

	// ErrLocked means too many failed attempts for one account. Carried by
	// *LockedError, which also says for how long.
	ErrLocked = errors.New("temporarily locked")
)

// LockedError reports an account lockout and how long is left on it, so the
// handler can set Retry-After without recomputing the window.
type LockedError struct {
	RetryAfter time.Duration
}

func (e *LockedError) Error() string { return "account temporarily locked" }
func (e *LockedError) Unwrap() error { return ErrLocked }

// FieldError carries per-field messages up to the handler, which renders them
// in the response envelope.
type FieldError struct {
	Fields map[string]string
}

func (e *FieldError) Error() string { return "validation failed" }
func (e *FieldError) Unwrap() error { return ErrValidation }

func NewFieldError(fields map[string]string) *FieldError {
	return &FieldError{Fields: fields}
}
