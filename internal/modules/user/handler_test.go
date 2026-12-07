package user

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/dbtest"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/httpx"
)

// TestHandlerBindsAndNeverLeaksSecrets guards request binding end to end
// (path params + JSON body, query strings) and the response shape.
func TestHandlerBindsAndNeverLeaksSecrets(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenSQL(t)
	log := slog.New(slog.DiscardHandler)
	e := echo.NewWithConfig(echo.Config{Logger: log, HTTPErrorHandler: httpx.NewErrorHandler(log), Validator: httpx.NewValidator()})
	h := NewHandler(db)
	h.Register(e.Group("/v1"))

	u, err := h.svc.Create(t.Context(), "Dewi", "dewi@example.com")
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	addCredential(t, db, u.ID, false)

	call := func(method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	rec := call(http.MethodPatch, "/v1/users/"+u.ID.String(), `{"name":"Dewi Sartika"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"Dewi Sartika"`) {
		t.Fatalf("PATCH: %d %s", rec.Code, rec.Body.String())
	}
	rec = call(http.MethodGet, "/v1/users/"+u.ID.String(), "")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `"credential":{"suspendedAt":null`) {
		t.Fatalf("GET: %d %s", rec.Code, body)
	}
	if strings.Contains(body, "passwordHash") || strings.Contains(body, "secret-hash") {
		t.Fatalf("secret leaked: %s", body)
	}
	rec = call(http.MethodGet, "/v1/users?q=sartika&suspended=false", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("GET list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(http.MethodPost, "/v1/users", `{"email":"nope","name":""}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("POST invalid: %d %s", rec.Code, rec.Body.String())
	}
}
