// Package logger builds the process-wide slog logger.
package logger

import (
	"io"
	"log/slog"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/config"
)

// New returns a JSON logger in production and a text logger elsewhere.
// The test env logs warnings and above only, to keep test output readable.
func New(w io.Writer, cfg config.Config) *slog.Logger {
	level := cfg.LogLevel
	if cfg.Env == config.EnvTest && level < slog.LevelWarn {
		level = slog.LevelWarn
	}
	opts := &slog.HandlerOptions{Level: level}
	if cfg.IsProduction() {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}
