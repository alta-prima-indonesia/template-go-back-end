// Package server builds the Echo instance: middleware stack, error handler,
// validator and every module's routes. It holds no business logic.
package server

import (
	"database/sql"
	"log/slog"
	"time"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/config"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/httpx"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/middleware"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/modules/health"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/modules/system"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/modules/user"
)

// Deps are the dependencies main opens and hands to the server. Add a field
// here when a module needs a new shared resource (cache, queue, client).
type Deps struct {
	StartedAt time.Time
	Logger    *slog.Logger
	// Pinger checks database readiness (*pgxpool.Pool).
	Pinger health.Pinger
	// DB is the database/sql handle go-jet repositories run on.
	DB     *sql.DB
	Config config.Config
}

// New returns a fully wired Echo instance.
func New(d Deps) *echo.Echo {
	e := echo.NewWithConfig(echo.Config{
		Logger:           d.Logger,
		HTTPErrorHandler: httpx.NewErrorHandler(d.Logger),
		Validator:        httpx.NewValidator(),
	})

	// Order matters: the request ID exists before anything logs, Recover sits
	// inside the logger so a panic is logged as the 500 it becomes.
	e.Use(echomw.RequestID())
	e.Use(middleware.RequestLogger(d.Logger))
	e.Use(echomw.Recover())
	e.Use(echomw.Secure())
	e.Use(echomw.BodyLimit(d.Config.HTTP.BodyLimit))
	e.Use(echomw.ContextTimeout(d.Config.HTTP.RequestTimeout))

	registerRoutes(e, d)
	return e
}

// registerRoutes mounts every module. Public routes go on e; versioned API
// routes go on v1, which requires the API key.
func registerRoutes(e *echo.Echo, d Deps) {
	health.NewHandler(d.Pinger).Register(e)

	v1 := e.Group("/v1", middleware.APIKey(d.Config.APIKey))
	system.NewHandler(d.Config.Version, string(d.Config.Env), d.StartedAt).Register(v1)
	user.NewHandler(d.DB).Register(v1) // Example module on the User model.
}
