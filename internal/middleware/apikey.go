// Package middleware holds the app's own Echo middleware. Echo's built-in
// middleware (request ID, recover, body limit, ...) is wired in internal/server.
package middleware

import (
	"crypto/subtle"

	"github.com/labstack/echo/v5"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/httpx"
)

// HeaderAPIKey is the request header carrying the shared API key.
const HeaderAPIKey = "X-API-Key"

// APIKey rejects requests whose X-API-Key does not match key. The compare is
// constant-time so response timing does not reveal the key.
func APIKey(key string) echo.MiddlewareFunc {
	want := []byte(key)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			got := []byte(c.Request().Header.Get(HeaderAPIKey))
			if len(got) == 0 || subtle.ConstantTimeCompare(got, want) != 1 {
				return httpx.Unauthorized("Invalid or missing API key")
			}
			return next(c)
		}
	}
}
