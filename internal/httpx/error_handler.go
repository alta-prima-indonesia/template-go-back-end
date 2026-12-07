package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
)

// NewErrorHandler returns the central Echo error handler. Client errors keep
// their message; server errors are logged with the request ID and replaced
// by a generic message, so internals never leak.
func NewErrorHandler(log *slog.Logger) echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		if resp, uerr := echo.UnwrapResponse(c.Response()); uerr == nil && resp.Committed {
			return
		}
		appErr := toError(err)
		if appErr.Status >= http.StatusInternalServerError {
			log.ErrorContext(c.Request().Context(), "request failed",
				"request_id", c.Response().Header().Get(echo.HeaderXRequestID),
				"method", c.Request().Method,
				"path", c.Request().URL.Path,
				"error", err,
			)
		}

		details := appErr.Details
		if details == nil {
			details = []string{appErr.Message}
		}
		code := appErr.Code
		body := Envelope{Code: &code, Error: details, Message: appErr.Message, StatusCode: appErr.Status}

		var werr error
		if c.Request().Method == http.MethodHead {
			werr = c.NoContent(appErr.Status)
		} else {
			werr = c.JSON(appErr.Status, body)
		}
		if werr != nil {
			log.WarnContext(c.Request().Context(), "write error response", "error", werr)
		}
	}
}

// toError maps any error to an *Error with a safe client message.
func toError(err error) *Error {
	if appErr, ok := errors.AsType[*Error](err); ok {
		if appErr.Status >= http.StatusInternalServerError && appErr.Status != http.StatusServiceUnavailable {
			return &Error{Status: appErr.Status, Code: CodeInternal, Message: "Internal server error", Cause: err}
		}
		return appErr
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{Status: http.StatusServiceUnavailable, Code: CodeTimeout, Message: "Request timed out", Cause: err}
	}

	status := echo.StatusCode(err)
	switch {
	case status == http.StatusNotFound:
		return NotFound("Route not found")
	case status == http.StatusMethodNotAllowed:
		return NewError(status, CodeMethodNotAllowed, "Method not allowed")
	case status == http.StatusRequestEntityTooLarge:
		return NewError(status, CodePayloadTooLarge, "Request body too large")
	case status == http.StatusUnauthorized:
		return Unauthorized("Unauthorized")
	case status == http.StatusTooManyRequests:
		return NewError(status, CodeTooManyRequests, "Too many requests")
	case status >= 400 && status < 500:
		return NewError(status, CodeBadRequest, clientMessage(err, status))
	default:
		return &Error{Status: http.StatusInternalServerError, Code: CodeInternal, Message: "Internal server error", Cause: err}
	}
}

// clientMessage keeps Echo's own 4xx message (e.g. bind errors) when present.
func clientMessage(err error, status int) string {
	var he *echo.HTTPError
	if errors.As(err, &he) && he.Message != "" {
		return he.Message
	}
	return http.StatusText(status)
}
