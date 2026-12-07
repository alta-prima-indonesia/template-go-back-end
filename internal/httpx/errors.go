package httpx

import (
	"fmt"
	"net/http"
)

// Stable error codes. Clients branch on them, so never rename one.
const (
	CodeBadRequest         = "BAD_REQUEST"
	CodeValidation         = "VALIDATION_ERROR"
	CodeUnauthorized       = "UNAUTHORIZED"
	CodeForbidden          = "FORBIDDEN"
	CodeNotFound           = "NOT_FOUND"
	CodeReferenceNotFound  = "REFERENCE_NOT_FOUND"
	CodeMethodNotAllowed   = "METHOD_NOT_ALLOWED"
	CodeConflict           = "DUPLICATE_VALUE"
	CodePayloadTooLarge    = "PAYLOAD_TOO_LARGE"
	CodeTooManyRequests    = "TOO_MANY_REQUESTS"
	CodeInternal           = "INTERNAL_ERROR"
	CodeServiceUnavailable = "SERVICE_UNAVAILABLE"
	CodeTimeout            = "TIMEOUT"
)

// Error is an expected failure with an HTTP status. Services and handlers
// return it; ErrorHandler turns it into the envelope. Any other error is an
// unexpected 500.
type Error struct {
	// Cause is the underlying error: logged for 5xx, never sent to clients.
	Cause error
	// Details becomes the envelope's error field; defaults to [Message].
	Details any
	Code    string
	Message string
	Status  int
}

// Error implements error.
func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%d %s: %s: %v", e.Status, e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message)
}

// Unwrap exposes Cause to errors.Is/As.
func (e *Error) Unwrap() error { return e.Cause }

// StatusCode lets Echo middleware (e.g. the request logger) read the status.
func (e *Error) StatusCode() int { return e.Status }

// WithCause returns a copy of e that wraps cause.
func (e *Error) WithCause(cause error) *Error {
	cp := *e
	cp.Cause = cause
	return &cp
}

// WithDetails returns a copy of e with explicit details.
func (e *Error) WithDetails(details any) *Error {
	cp := *e
	cp.Details = details
	return &cp
}

// NewError builds an Error.
func NewError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// BadRequest is a 400 for malformed input.
func BadRequest(message string) *Error {
	return NewError(http.StatusBadRequest, CodeBadRequest, message)
}

// Unauthorized is a 401.
func Unauthorized(message string) *Error {
	return NewError(http.StatusUnauthorized, CodeUnauthorized, message)
}

// Forbidden is a 403.
func Forbidden(message string) *Error {
	return NewError(http.StatusForbidden, CodeForbidden, message)
}

// NotFound is a 404.
func NotFound(message string) *Error {
	return NewError(http.StatusNotFound, CodeNotFound, message)
}

// Conflict is a 409, e.g. a unique constraint violation.
func Conflict(message string) *Error {
	return NewError(http.StatusConflict, CodeConflict, message)
}

// ServiceUnavailable is a 503, e.g. an unreachable dependency.
func ServiceUnavailable(message string) *Error {
	return NewError(http.StatusServiceUnavailable, CodeServiceUnavailable, message)
}

// ValidationFailed is a 400 VALIDATION_ERROR for rules checked outside the
// validator (e.g. in a service), in the same shape Bind produces.
func ValidationFailed(fields ...FieldError) *Error {
	return NewError(http.StatusBadRequest, CodeValidation, "Validation failed").WithDetails(fields)
}

// ReferenceNotFound is a 400 for a foreign key that points to nothing.
func ReferenceNotFound(field string) *Error {
	return NewError(http.StatusBadRequest, CodeReferenceNotFound, "Referenced record not found").
		WithDetails([]FieldError{{Name: field, Errors: []string{"does not exist"}}})
}
