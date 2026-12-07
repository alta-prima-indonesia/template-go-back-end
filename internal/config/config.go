// Package config loads and validates process configuration from the
// environment. It is read once at startup; invalid values stop the process
// before anything else is opened.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Env is the runtime mode.
type Env string

// Supported runtime modes.
const (
	EnvDevelopment Env = "development"
	EnvProduction  Env = "production"
	EnvTest        Env = "test"
)

// minAPIKeyLen rejects weak keys and the .env.template placeholder.
const minAPIKeyLen = 32

// Config holds every setting the process needs.
type Config struct {
	Env      Env
	Port     int
	LogLevel slog.Level
	// Version identifies the build (commit SHA in images); see GET /v1/system/info.
	Version string
	// APIKey is the shared secret every caller sends as X-API-Key.
	APIKey string

	DB       DB
	HTTP     HTTP
	Shutdown time.Duration
}

// DB holds PostgreSQL settings.
type DB struct {
	// URL is a postgres:// connection string (sslmode belongs in it).
	URL string
	// MaxConns caps the pool; replicas x MaxConns must stay below max_connections.
	MaxConns int32
}

// HTTP holds server limits.
type HTTP struct {
	BodyLimit      int64
	RequestTimeout time.Duration
}

// IsProduction reports production mode.
func (c Config) IsProduction() bool { return c.Env == EnvProduction }

// Load reads the environment. All problems are reported at once.
func Load() (Config, error) {
	var errs []error
	collect := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}

	env, err := parseEnv(get("APP_ENV", string(EnvDevelopment)))
	collect(err)
	port, err := getInt("PORT", 8080, 1, 65535)
	collect(err)
	level, err := parseLevel(get("LOG_LEVEL", defaultLevel(env)))
	collect(err)
	maxConns, err := getInt("DB_MAX_CONNS", 10, 1, 1000)
	collect(err)
	bodyLimitKB, err := getInt("HTTP_BODY_LIMIT_KB", 1024, 1, 1<<20)
	collect(err)
	reqTimeout, err := getDuration("HTTP_REQUEST_TIMEOUT", 10*time.Second)
	collect(err)
	shutdown, err := getDuration("SHUTDOWN_TIMEOUT", 15*time.Second)
	collect(err)

	cfg := Config{
		Env:      env,
		Port:     port,
		LogLevel: level,
		Version:  get("APP_VERSION", "dev"),
		APIKey:   os.Getenv("API_KEY"),
		DB: DB{
			URL:      os.Getenv("DATABASE_URL"),
			MaxConns: int32(maxConns), //nolint:gosec // Bounded to 1..1000 above.
		},
		HTTP: HTTP{
			BodyLimit:      int64(bodyLimitKB) * 1024,
			RequestTimeout: reqTimeout,
		},
		Shutdown: shutdown,
	}

	if cfg.DB.URL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if len(cfg.APIKey) < minAPIKeyLen {
		errs = append(errs, fmt.Errorf("API_KEY must be at least %d characters (openssl rand -hex 32)", minAPIKeyLen))
	}
	if cfg.Shutdown <= cfg.HTTP.RequestTimeout {
		errs = append(errs, errors.New("SHUTDOWN_TIMEOUT must exceed HTTP_REQUEST_TIMEOUT so in-flight requests drain"))
	}

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("invalid environment: %w", errors.Join(errs...))
	}
	return cfg, nil
}

func parseEnv(v string) (Env, error) {
	switch e := Env(v); e {
	case EnvDevelopment, EnvProduction, EnvTest:
		return e, nil
	default:
		return "", fmt.Errorf("APP_ENV must be development, production or test, got %q", v)
	}
}

func defaultLevel(env Env) string {
	if env == EnvDevelopment {
		return "debug"
	}
	return "info"
}

func parseLevel(v string) (slog.Level, error) {
	var l slog.Level
	if err := l.UnmarshalText([]byte(v)); err != nil {
		return 0, fmt.Errorf("LOG_LEVEL must be debug, info, warn or error, got %q", v)
	}
	return l, nil
}

func get(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getInt(key string, def, minV, maxV int) (int, error) {
	v := get(key, "")
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < minV || n > maxV {
		return 0, fmt.Errorf("%s must be an integer in [%d, %d], got %q", key, minV, maxV, v)
	}
	return n, nil
}

func getDuration(key string, def time.Duration) (time.Duration, error) {
	v := get(key, "")
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration such as 10s, got %q", key, v)
	}
	return d, nil
}
