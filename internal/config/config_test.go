package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

const validKey = "0123456789abcdef0123456789abcdef"

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://app:app@localhost:5432/app")
	t.Setenv("API_KEY", validKey)
}

func TestLoadDefaults(t *testing.T) {
	setRequired(t)
	for _, k := range []string{"APP_ENV", "PORT", "LOG_LEVEL", "DB_MAX_CONNS", "HTTP_REQUEST_TIMEOUT", "SHUTDOWN_TIMEOUT"} {
		t.Setenv(k, "")
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Env != EnvDevelopment || cfg.Port != 8080 || cfg.LogLevel != slog.LevelDebug {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
	if cfg.DB.MaxConns != 10 {
		t.Errorf("unexpected DB defaults: %+v", cfg.DB)
	}
	if cfg.HTTP.RequestTimeout != 10*time.Second || cfg.Shutdown != 15*time.Second {
		t.Errorf("unexpected timeouts: %+v", cfg)
	}
}

func TestLoadRejectsInvalid(t *testing.T) {
	tests := []struct {
		name, key, value, want string
	}{
		{"missing database url", "DATABASE_URL", "", "DATABASE_URL is required"},
		{"short api key", "API_KEY", "short", "API_KEY must be at least"},
		{"bad env", "APP_ENV", "staging", "APP_ENV must be"},
		{"bad port", "PORT", "70000", "PORT must be an integer"},
		{"bad level", "LOG_LEVEL", "loud", "LOG_LEVEL must be"},
		{"bad duration", "HTTP_REQUEST_TIMEOUT", "-1s", "HTTP_REQUEST_TIMEOUT must be"},
		{"shutdown too short", "SHUTDOWN_TIMEOUT", "5s", "SHUTDOWN_TIMEOUT must exceed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(tt.key, tt.value)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("want error containing %q, got %v", tt.want, err)
			}
		})
	}
}

func TestProductionLogLevelDefaultsToInfo(t *testing.T) {
	setRequired(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("LOG_LEVEL", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.IsProduction() || cfg.LogLevel != slog.LevelInfo {
		t.Errorf("want production at info, got %s at %s", cfg.Env, cfg.LogLevel)
	}
}
