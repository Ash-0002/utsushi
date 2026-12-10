// Package service holds business rules. It knows nothing about HTTP: it
// returns typed sentinel errors that the handler layer maps to status codes.
package service

import "errors"

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrValidation   = errors.New("validation failed")
	ErrUnavailable  = errors.New("service unavailable")
	ErrNotPermitted = errors.New("not permitted")
)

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
