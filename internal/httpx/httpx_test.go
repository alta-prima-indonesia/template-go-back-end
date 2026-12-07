package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

func newEcho() *echo.Echo {
	log := slog.New(slog.DiscardHandler)
	return echo.NewWithConfig(echo.Config{
		Logger:           log,
		HTTPErrorHandler: NewErrorHandler(log),
		Validator:        NewValidator(),
	})
}

func do(t *testing.T, e *echo.Echo, method, target, body string) (*httptest.ResponseRecorder, Envelope) {
	t.Helper()
	var r io.Reader = http.NoBody
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, target, r)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var env Envelope
	if method != http.MethodHead {
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode envelope %q: %v", rec.Body.String(), err)
		}
	}
	return rec, env
}

func TestEnvelopeSuccessShape(t *testing.T) {
	t.Parallel()
	e := newEcho()
	e.GET("/x", func(c *echo.Context) error { return OK(c, map[string]int{"n": 1}, "fine") })

	rec, _ := do(t, e, http.MethodGet, "/x", "")
	want := `{"code":null,"data":{"n":1},"error":null,"message":"fine","meta":null,"statusCode":200}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("body\n got %s\nwant %s", got, want)
	}
}

func TestOKPageEmptyListIsArray(t *testing.T) {
	t.Parallel()
	e := newEcho()
	e.GET("/list", func(c *echo.Context) error {
		q := PageQuery{}
		q.Normalize()
		return OKPage[string](c, nil, NewPageMeta(q, 0), "list")
	})
	rec, env := do(t, e, http.MethodGet, "/list", "")
	if !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Fatalf("want data [], got %s", rec.Body.String())
	}
	meta, ok := env.Meta.(map[string]any)
	if !ok || meta["pageSize"] != float64(20) || meta["totalPages"] != float64(0) {
		t.Fatalf("unexpected meta: %#v", env.Meta)
	}
}

func TestErrorHandlerMapping(t *testing.T) {
	t.Parallel()
	e := newEcho()
	e.GET("/app", func(*echo.Context) error { return NotFound("User not found") })
	e.GET("/boom", func(*echo.Context) error { return errors.New("db password leaked") })
	e.GET("/unavailable", func(*echo.Context) error {
		return ServiceUnavailable("Database unreachable").WithCause(errors.New("dial tcp"))
	})

	tests := []struct {
		method, path, code, message string
		status                      int
	}{
		{http.MethodGet, "/app", CodeNotFound, "User not found", 404},
		{http.MethodGet, "/boom", CodeInternal, "Internal server error", 500},
		{http.MethodGet, "/unavailable", CodeServiceUnavailable, "Database unreachable", 503},
		{http.MethodGet, "/missing", CodeNotFound, "Route not found", 404},
		{http.MethodPost, "/app", CodeMethodNotAllowed, "Method not allowed", 405},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			t.Parallel()
			rec, env := do(t, e, tt.method, tt.path, "")
			if rec.Code != tt.status || env.StatusCode != tt.status {
				t.Fatalf("status: got %d/%d want %d", rec.Code, env.StatusCode, tt.status)
			}
			if env.Code == nil || *env.Code != tt.code || env.Message != tt.message {
				t.Fatalf("got code=%v message=%q", env.Code, env.Message)
			}
			if strings.Contains(rec.Body.String(), "leaked") || strings.Contains(rec.Body.String(), "dial tcp") {
				t.Fatalf("internal error leaked: %s", rec.Body.String())
			}
		})
	}
}

type createReq struct {
	Email string `json:"email" validate:"required,email"`
	Name  string `json:"name"  validate:"required,min=2"`
}

type listReq struct {
	PageQuery
}

func TestBind(t *testing.T) {
	t.Parallel()
	e := newEcho()
	e.POST("/items", func(c *echo.Context) error {
		req, err := Bind[createReq](c)
		if err != nil {
			return err
		}
		return Created(c, req.Email, "created")
	})

	t.Run("valid", func(t *testing.T) {
		t.Parallel()
		rec, env := do(t, e, http.MethodPost, "/items", `{"email":"a@b.co","name":"Al"}`)
		if rec.Code != http.StatusCreated || env.Data != "a@b.co" {
			t.Fatalf("got %d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("malformed json", func(t *testing.T) {
		t.Parallel()
		rec, env := do(t, e, http.MethodPost, "/items", `{"email":`)
		if rec.Code != http.StatusBadRequest || *env.Code != CodeBadRequest {
			t.Fatalf("got %d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("rule failures", func(t *testing.T) {
		t.Parallel()
		rec, env := do(t, e, http.MethodPost, "/items", `{"email":"nope"}`)
		if rec.Code != http.StatusBadRequest || *env.Code != CodeValidation {
			t.Fatalf("got %d %s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		for _, want := range []string{`"name":"email"`, `"must be a valid email"`, `"name":"name"`, `"is required"`} {
			if !strings.Contains(body, want) {
				t.Errorf("missing %s in %s", want, body)
			}
		}
	})
}

func TestBindPageQuery(t *testing.T) {
	t.Parallel()
	e := newEcho()
	e.GET("/list", func(c *echo.Context) error {
		req, err := Bind[listReq](c)
		if err != nil {
			return err
		}
		req.Normalize()
		return OKPage(c, []int{}, NewPageMeta(req.PageQuery, 0), "list")
	})

	rec, env := do(t, e, http.MethodGet, "/list?page=2", "")
	meta, ok := env.Meta.(map[string]any)
	if rec.Code != http.StatusOK || !ok || meta["page"] != float64(2) || meta["pageSize"] != float64(20) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	rec, _ = do(t, e, http.MethodGet, "/list?pageSize=7", "")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"name":"pageSize"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestPageQuery(t *testing.T) {
	t.Parallel()
	q := PageQuery{Page: 3, PageSize: 50}
	if q.Offset() != 100 {
		t.Fatalf("offset: got %d", q.Offset())
	}
	if m := NewPageMeta(q, 101); m.TotalPages != 3 {
		t.Fatalf("total pages: got %d", m.TotalPages)
	}
}
