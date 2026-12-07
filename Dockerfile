# syntax=docker/dockerfile:1

# Keep in step with the `go` line in go.mod.
ARG GO_VERSION=1.27.4

# ───────────── builder ─────────────
FROM golang:${GO_VERSION} AS builder

WORKDIR /src

# Dependencies first, so source edits reuse this layer.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY cmd ./cmd
COPY internal ./internal

# Commit SHA of this build, set by CI (--build-arg APP_VERSION=<sha>); GET /v1/system/info reports it.
ARG APP_VERSION=dev

# CGO off: every dependency is pure Go, so the binary is fully static and runs on distroless/static.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${APP_VERSION}" -o /out/server ./cmd/server

# ───────────── runner ─────────────
# distroless/static: CA certificates, tzdata and a nonroot user; no shell or package manager.
FROM gcr.io/distroless/static-debian12:nonroot AS runner

WORKDIR /app

# Root-owned and read-only for the app user: the process cannot rewrite its own binary.
COPY --from=builder /out/server ./server

ENV APP_ENV=production
ENV PORT=8080

USER nonroot
EXPOSE 8080

# No shell or curl in the image, so the binary probes itself (GET /health, liveness only).
HEALTHCHECK --interval=10s --timeout=5s --start-period=10s --retries=3 CMD ["/app/server", "--healthcheck"]

ENTRYPOINT ["/app/server"]
