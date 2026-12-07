// Package system serves build and runtime information.
package system

import (
	"runtime"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/httpx"
)

// Handler serves system info.
type Handler struct {
	startedAt time.Time
	now       func() time.Time
	version   string
	env       string
}

// NewHandler returns a Handler; startedAt is the process start time.
func NewHandler(version, env string, startedAt time.Time) *Handler {
	return &Handler{version: version, env: env, startedAt: startedAt, now: time.Now}
}

// Register mounts GET /system/info on g (the API-key-protected /v1 group).
func (h *Handler) Register(g *echo.Group) {
	g.GET("/system/info", h.Info)
}

// Info is the system info payload.
type Info struct {
	Time          time.Time `json:"time"`
	Version       string    `json:"version"`
	Env           string    `json:"env"`
	GoVersion     string    `json:"goVersion"`
	TimeZone      string    `json:"timeZone"`
	UptimeSeconds int64     `json:"uptimeSeconds"`
	NumCPU        int       `json:"numCpu"`
	NumGoroutine  int       `json:"numGoroutine"`
	HeapAllocMB   float64   `json:"heapAllocMb"`
}

// Info returns build identity and a runtime snapshot.
func (h *Handler) Info(c *echo.Context) error {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	now := h.now()
	return httpx.OK(c, Info{
		Time:          now.UTC(),
		Version:       h.version,
		Env:           h.env,
		GoVersion:     runtime.Version(),
		TimeZone:      now.Location().String(),
		UptimeSeconds: int64(now.Sub(h.startedAt).Seconds()),
		NumCPU:        runtime.NumCPU(),
		NumGoroutine:  runtime.NumGoroutine(),
		HeapAllocMB:   float64(m.HeapAlloc) / (1 << 20),
	}, "System info")
}
