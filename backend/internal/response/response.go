// Package response defines the single JSON envelope every endpoint uses and
// the error codes the frontend switches on. Handlers never write ad-hoc JSON.
package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Code string

const (
	CodeBadRequest       Code = "BAD_REQUEST"
	CodeUnauthenticated  Code = "UNAUTHENTICATED"
	CodeForbidden        Code = "FORBIDDEN"
	CodeNotFound         Code = "NOT_FOUND"
	CodeConflict         Code = "CONFLICT"
	CodeValidationFailed Code = "VALIDATION_FAILED"
	CodeRateLimited      Code = "RATE_LIMITED"
	CodeNotImplemented   Code = "NOT_IMPLEMENTED"
	CodeUnavailable      Code = "SERVICE_UNAVAILABLE"
	CodeInternal         Code = "INTERNAL"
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
