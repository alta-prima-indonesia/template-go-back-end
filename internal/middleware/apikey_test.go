package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/httpx"
)

func TestAPIKey(t *testing.T) {
	t.Parallel()
	const key = "0123456789abcdef0123456789abcdef"
	h := APIKey(key)(func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) })

	tests := []struct {
		name, header string
		ok           bool
	}{
		{"valid", key, true},
		{"missing", "", false},
		{"wrong", "0123456789abcdef0123456789abcdeX", false},
		{"prefix", key[:10], false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
			if tt.header != "" {
				req.Header.Set(HeaderAPIKey, tt.header)
			}
			c := echo.New().NewContext(req, httptest.NewRecorder())
			err := h(c)
			if tt.ok && err != nil {
				t.Fatalf("want pass, got %v", err)
			}
			var appErr *httpx.Error
			if !tt.ok && (!errors.As(err, &appErr) || appErr.Status != http.StatusUnauthorized) {
				t.Fatalf("want 401, got %v", err)
			}
		})
	}
}
