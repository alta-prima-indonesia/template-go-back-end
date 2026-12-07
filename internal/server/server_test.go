package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/config"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/httpx"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/middleware"
)

const apiKey = "0123456789abcdef0123456789abcdef"

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func newServer(t *testing.T, db fakeDB) http.Handler {
	t.Helper()
	return New(Deps{
		Config: config.Config{
			Env:     config.EnvTest,
			Version: "test-sha",
			APIKey:  apiKey,
			HTTP:    config.HTTP{BodyLimit: 1024, RequestTimeout: time.Second},
		},
		Logger:    slog.New(slog.DiscardHandler),
		Pinger:    db,
		StartedAt: time.Now(),
	})
}

func call(t *testing.T, h http.Handler, method, path string, body []byte, key string) (*httptest.ResponseRecorder, httpx.Envelope) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, bytes.NewReader(body))
	if key != "" {
		req.Header.Set(middleware.HeaderAPIKey, key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var env httpx.Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return rec, env
}

func TestHealth(t *testing.T) {
	t.Parallel()
	up := newServer(t, fakeDB{})
	down := newServer(t, fakeDB{err: errors.New("connection refused")})

	if rec, _ := call(t, up, http.MethodGet, "/health", nil, ""); rec.Code != http.StatusOK {
		t.Errorf("liveness: got %d", rec.Code)
	}
	if rec, _ := call(t, down, http.MethodGet, "/health", nil, ""); rec.Code != http.StatusOK {
		t.Errorf("liveness must ignore the database: got %d", rec.Code)
	}
	if rec, _ := call(t, up, http.MethodGet, "/health/ready", nil, ""); rec.Code != http.StatusOK {
		t.Errorf("readiness up: got %d", rec.Code)
	}
	rec, env := call(t, down, http.MethodGet, "/health/ready", nil, "")
	if rec.Code != http.StatusServiceUnavailable || env.Code == nil || *env.Code != httpx.CodeServiceUnavailable {
		t.Errorf("readiness down: got %d %s", rec.Code, rec.Body.String())
	}
}

func TestSystemInfoRequiresAPIKey(t *testing.T) {
	t.Parallel()
	h := newServer(t, fakeDB{})

	if rec, _ := call(t, h, http.MethodGet, "/v1/system/info", nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without key: got %d", rec.Code)
	}
	rec, env := call(t, h, http.MethodGet, "/v1/system/info", nil, apiKey)
	if rec.Code != http.StatusOK {
		t.Fatalf("with key: got %d %s", rec.Code, rec.Body.String())
	}
	data, ok := env.Data.(map[string]any)
	if !ok || data["version"] != "test-sha" || data["env"] != "test" {
		t.Fatalf("unexpected data: %#v", env.Data)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Error("missing X-Request-Id header")
	}
}

func TestBodyLimit(t *testing.T) {
	t.Parallel()
	h := newServer(t, fakeDB{})
	rec, env := call(t, h, http.MethodPost, "/v1/system/info", bytes.Repeat([]byte("a"), 4096), apiKey)
	if rec.Code != http.StatusRequestEntityTooLarge || *env.Code != httpx.CodePayloadTooLarge {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}
