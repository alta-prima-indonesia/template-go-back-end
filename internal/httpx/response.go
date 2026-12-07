// Package httpx holds the HTTP contract shared by every module: the response
// envelope, typed application errors, the central error handler, request
// binding with validation, and pagination.
package httpx

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// Envelope is the single response shape for every success and error:
//
//	{ "code": null, "data": ..., "error": null, "message": "...", "meta": null, "statusCode": 200 }
//
// It matches template-typescript-back-end so clients can share one parser.
type Envelope struct {
	// Code is null on success, a stable machine-readable error code otherwise.
	Code *string `json:"code"`
	// Data is the payload on success, null on error.
	Data any `json:"data"`
	// Error is null on success, a list of details on error.
	Error any `json:"error"`
	// Message is a human-readable summary.
	Message string `json:"message"`
	// Meta carries pagination for list endpoints, null elsewhere.
	Meta any `json:"meta"`
	// StatusCode repeats the HTTP status.
	StatusCode int `json:"statusCode"`
}

// OK writes a 200 envelope.
func OK(c *echo.Context, data any, message string) error {
	return c.JSON(http.StatusOK, Envelope{Data: data, Message: message, StatusCode: http.StatusOK})
}

// Created writes a 201 envelope.
func Created(c *echo.Context, data any, message string) error {
	return c.JSON(http.StatusCreated, Envelope{Data: data, Message: message, StatusCode: http.StatusCreated})
}

// OKPage writes a 200 envelope for a paginated list: the list goes to data,
// the pagination to meta.
func OKPage[T any](c *echo.Context, list []T, meta PageMeta, message string) error {
	if list == nil {
		list = []T{} // Serialize an empty page as [], never null.
	}
	return c.JSON(http.StatusOK, Envelope{Data: list, Meta: meta, Message: message, StatusCode: http.StatusOK})
}
