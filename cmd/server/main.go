// Command server is the API entry point: load config, open PostgreSQL, serve
// HTTP and shut down gracefully on SIGINT/SIGTERM. It never migrates: the
// schema is owned and migrated by the Prisma repository (see db/prisma).
//
// Run with --healthcheck to probe GET /health on the local port and exit 0/1;
// the distroless image has no shell or curl, so it uses this for HEALTHCHECK.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/labstack/echo/v5"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/config"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/database"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/logger"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/server"
)

// version is stamped at link time (-ldflags "-X main.version=<sha>").
// APP_VERSION overrides it at runtime.
var version = "dev"

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe GET /health on the local port and exit")
	flag.Parse()

	if *healthcheck {
		if err := probe(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	startedAt := time.Now()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if os.Getenv("APP_VERSION") == "" {
		cfg.Version = version
	}
	log := logger.New(os.Stdout, cfg)
	slog.SetDefault(log)

	pool, err := database.Open(ctx, cfg.DB)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer pool.Close()
	// go-jet runs on database/sql; this handle borrows connections from pool.
	db := stdlib.OpenDBFromPool(pool)
	defer func() {
		if err := db.Close(); err != nil {
			log.Warn("close sql handle", "error", err)
		}
	}()

	e := server.New(server.Deps{Config: cfg, Logger: log, Pinger: pool, DB: db, StartedAt: startedAt})

	log.Info("server starting", "port", cfg.Port, "env", cfg.Env, "version", cfg.Version)
	sc := echo.StartConfig{
		Address:         ":" + strconv.Itoa(cfg.Port),
		HideBanner:      true,
		HidePort:        true,
		GracefulTimeout: cfg.Shutdown,
		OnShutdownError: func(err error) { log.Error("graceful shutdown failed", "error", err) },
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = 5 * time.Second
			s.IdleTimeout = 2 * time.Minute
			return nil
		},
	}
	// Start blocks until ctx is canceled, then drains in-flight requests.
	if err := sc.Start(ctx, e); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	log.Info("server stopped")
	return nil
}

// probe requests GET /health on loopback at PORT (default 8080).
func probe() error {
	port := 8080
	if v := os.Getenv("PORT"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("healthcheck: PORT: %w", err)
		}
		port = n
	}
	url := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) + "/health"

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody) //nolint:gosec // G704: fixed loopback host, PORT parsed as an integer.
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	resp, err := http.DefaultClient.Do(req) //nolint:gosec // G704: fixed loopback host, PORT parsed as an integer.
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	status := resp.StatusCode
	if err := resp.Body.Close(); err != nil {
		return fmt.Errorf("healthcheck: close body: %w", err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("healthcheck: status %d", status)
	}
	return nil
}
