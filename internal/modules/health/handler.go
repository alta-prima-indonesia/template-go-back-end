// Package health serves the liveness and readiness probes.
package health

import (
	"context"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/httpx"
)

// readyTimeout bounds the database ping so a hung server fails the probe fast.
const readyTimeout = 2 * time.Second

// Pinger is the one database capability readiness needs (*pgxpool.Pool has it).
type Pinger interface {
	Ping(ctx context.Context) error
}

// Handler serves the probes.
type Handler struct {
	db Pinger
}

// NewHandler returns a Handler.
func NewHandler(db Pinger) *Handler { return &Handler{db: db} }

// Register mounts GET /health and GET /health/ready. They stay public so
// orchestrators can probe without the API key.
func (h *Handler) Register(e *echo.Echo) {
	e.GET("/health", h.Live)
	e.GET("/health/ready", h.Ready)
}

// Status is the probe payload.
type Status struct {
	Status string `json:"status"`
	DB     string `json:"db,omitempty"`
}

// Live reports that the process serves HTTP. It never touches the database:
// a database blip must not restart every instance.
func (h *Handler) Live(c *echo.Context) error {
	return httpx.OK(c, Status{Status: "ok"}, "Alive")
}

// Ready reports whether the database answers; 503 otherwise.
func (h *Handler) Ready(c *echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), readyTimeout)
	defer cancel()
	if err := h.db.Ping(ctx); err != nil {
		return httpx.ServiceUnavailable("Database unreachable").WithCause(err)
	}
	return httpx.OK(c, Status{Status: "ok", DB: "up"}, "Ready")
}
