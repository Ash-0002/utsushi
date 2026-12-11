// Package response defines the single JSON envelope every endpoint uses and
// the error codes the frontend switches on. Handlers never write ad-hoc JSON.
package response

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type Code string

const (
	CodeBadRequest      Code = "BAD_REQUEST"
	CodeUnauthenticated Code = "UNAUTHENTICATED"
	// CodeInvalidCredentials is the login-specific 401 named in API_FLOW.md.
	// It is one code for a wrong email and a wrong password: the frontend
	// renders one sentence and learns nothing it could leak.
	CodeInvalidCredentials Code = "INVALID_CREDENTIALS"
	CodeForbidden          Code = "FORBIDDEN"
	CodeNotFound           Code = "NOT_FOUND"
	CodeConflict           Code = "CONFLICT"
	// CodeOrdersClosed is the 409 for checkout while the shop is paused.
	// Distinct from CodeConflict so the storefront can tell "we are not
	// taking orders today" (come back tomorrow) apart from "something
	// about this order clashed" (try again now). API_FLOW.md and the
	// admin settings hint both promise this exact code.
	CodeOrdersClosed Code = "ORDERS_CLOSED"
	// CodeInvalidTransition is the 409 for an illegal order status move.
	CodeInvalidTransition Code = "INVALID_TRANSITION"
	CodeValidationFailed  Code = "VALIDATION_FAILED"
	CodeRateLimited       Code = "RATE_LIMITED"
	CodeNotImplemented    Code = "NOT_IMPLEMENTED"
	CodeUnavailable       Code = "SERVICE_UNAVAILABLE"
	CodeInternal          Code = "INTERNAL"
)

type Meta struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}

type envelope struct {
	Data any   `json:"data"`
	Meta *Meta `json:"meta,omitempty"`
}

type errorBody struct {
	Code    Code              `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, envelope{Data: data})
}

func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, envelope{Data: data})
}

func Paginated(c *gin.Context, data any, meta Meta) {
	if meta.Limit > 0 {
		meta.TotalPages = (meta.Total + meta.Limit - 1) / meta.Limit
	}
	c.JSON(http.StatusOK, envelope{Data: data, Meta: &meta})
}

// Error writes the envelope and aborts the chain so no later handler runs.
func Error(c *gin.Context, status int, code Code, message string) {
	c.AbortWithStatusJSON(status, errorEnvelope{errorBody{Code: code, Message: message}})
}

// ValidationFailed reports per-field messages. The frontend renders them
// beside the inputs, so the messages are written for a buyer, not a developer.
func ValidationFailed(c *gin.Context, fields map[string]string) {
	c.AbortWithStatusJSON(http.StatusUnprocessableEntity, errorEnvelope{errorBody{
		Code:    CodeValidationFailed,
		Message: "Some fields need attention.",
		Fields:  fields,
	}})
}

func BadRequest(c *gin.Context, msg string) {
	Error(c, http.StatusBadRequest, CodeBadRequest, msg)
}

func NotFound(c *gin.Context, msg string) {
	Error(c, http.StatusNotFound, CodeNotFound, msg)
}

func Conflict(c *gin.Context, msg string) {
	Error(c, http.StatusConflict, CodeConflict, msg)
}

// ConflictCode is Conflict with a more specific code, for the cases
// API_FLOW.md names explicitly.
func ConflictCode(c *gin.Context, code Code, msg string) {
	Error(c, http.StatusConflict, code, msg)
}

// InvalidCredentials is the only answer login gives to a bad pair. The
// message is identical for an unknown email and a wrong password.
func InvalidCredentials(c *gin.Context) {
	Error(c, http.StatusUnauthorized, CodeInvalidCredentials,
		"That email and password do not match.")
}

// RateLimited sets Retry-After alongside the envelope.
func RateLimited(c *gin.Context, retryAfterSeconds int) {
	if retryAfterSeconds < 1 {
		retryAfterSeconds = 1
	}
	c.Header("Retry-After", strconv.Itoa(retryAfterSeconds))
	Error(c, http.StatusTooManyRequests, CodeRateLimited,
		"Too many attempts. Please wait and try again.")
}

func Unauthenticated(c *gin.Context) {
	Error(c, http.StatusUnauthorized, CodeUnauthenticated, "Sign in to continue.")
}

func Forbidden(c *gin.Context) {
	Error(c, http.StatusForbidden, CodeForbidden, "This account cannot do that.")
}

// Internal never leaks err to the client. The caller logs it with the request
// id; the client gets a sentence and that id in a header.
func Internal(c *gin.Context) {
	Error(c, http.StatusInternalServerError, CodeInternal,
		"Something went wrong on our side. Please try again.")
}

func NotImplemented(c *gin.Context, msg string) {
	Error(c, http.StatusNotImplemented, CodeNotImplemented, msg)
}
