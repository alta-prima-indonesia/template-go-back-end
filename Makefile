# Loads .env (if present) and exports it, so the app sees it as OS environment.
-include .env
export

BINARY  := server
VERSION ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
# Prod flags: stamp version, strip symbols (-s -w), drop local paths.
LDFLAGS := -s -w -X main.version=$(VERSION)
IMAGE   ?= template-go-back-end
# Same version as the lint job in .github/workflows/ci.yaml: linters change
# between releases, so another version can pass here and fail in CI.
GOLANGCI_LINT_VERSION := v2.15.0
GOLANGCI_LINT := golangci-lint
# Analysis tools run with `go run module@version`: pinned, cached after the first
# build, and never added to go.mod. GOTOOLCHAIN makes them build with go.mod's Go;
# otherwise `go run` picks the tool's own minimum Go, which cannot load this module.
GOVULNCHECK_VERSION := v1.11.0
NILAWAY_VERSION     := v0.0.0-20261216182551-63d69da2df3d
GORUN_TOOL          := GOTOOLCHAIN=$$(go env GOVERSION) go run

.DEFAULT_GOAL := help
.PHONY: help dev run build start test test-race cover vet lint lint-version fix fmt vuln nilaway tidy-check hooks check tidy upgrade \
        jet db-up db-down db-reset db-logs db-psql db-schema docker-build clean

help: ## Show this help
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z_-]+:.*##/ {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

# ── Develop ──────────────────────────────────────────────────────────────────
dev: ## Hot-reload server (air)
	go tool air -c .air.toml

run: ## Run once without reload
	go run ./cmd/server

build: ## Production binary at ./bin/server
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o ./bin/$(BINARY) ./cmd/server

start: build ## Build, then run the binary in production mode
	APP_ENV=production ./bin/$(BINARY)

# ── Quality gate ─────────────────────────────────────────────────────────────
check: lint ## The gate: lint, which includes go vet (no tests: run `make test`). Must pass before every commit

test: ## Unit + DB tests (DB tests skip when TEST_DATABASE_URL is unset)
	go test ./...

test-race: ## Tests with the race detector
	go test -race ./...

cover: ## Tests with coverage report (coverage.html)
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

vet: ## Fast compile check with go vet, test files included (no binary)
	go vet ./...

lint: lint-version ## golangci-lint, zero-issues gate (read-only)
	$(GOLANGCI_LINT) run ./...

lint-version: ## Fail unless golangci-lint is the version CI pins
	@v=$$($(GOLANGCI_LINT) version --short 2>/dev/null); [ "v$$v" = "$(GOLANGCI_LINT_VERSION)" ] || { \
	  echo "golangci-lint $(GOLANGCI_LINT_VERSION) required (found: $${v:-none}). Build it with a Go >= go.mod's:"; \
	  echo "  go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)"; \
	  exit 1; }

fix: lint-version ## Auto-fix what lint can, then lint again
	$(GOLANGCI_LINT) run --fix ./...
	$(GOLANGCI_LINT) run ./...

fmt: lint-version ## Formatters only (gofumpt + gci import order)
	$(GOLANGCI_LINT) fmt ./...

vuln: ## Known vulnerabilities reachable from this code (stdlib + modules), as CI runs it
	$(GORUN_TOOL) golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

nilaway: ## Deep nil-dereference analysis (advisory, slow; not in CI or make check)
	$(GORUN_TOOL) go.uber.org/nilaway/cmd/nilaway@$(NILAWAY_VERSION) \
	  -include-pkgs=github.com/alta-prima-indonesia/template-go-back-end ./...

tidy-check: ## Fail if go.mod/go.sum differ from what `go mod tidy` writes, as CI runs it
	go mod tidy -diff

hooks: ## Use .githooks/ (pre-commit: lint changed code) in this clone
	git config core.hooksPath .githooks
	@echo "pre-commit hook enabled; skip once with: git commit --no-verify"

tidy: ## go mod tidy
	go mod tidy

upgrade: ## Bump every module and tool, then `make check` and `make test` before committing
	go get -u ./... && go get -u tool && go mod tidy

# ── Schema (owned by Prisma, see db/prisma/README.md) ────────────────────────
jet: ## Regenerate internal/database/jet from db/prisma/migration.sql (needs TEST_DATABASE_URL)
	go run ./tools/jetgen

# ── Database (compose.yaml) ──────────────────────────────────────────────────
db-up: ## Start PostgreSQL (databases app + app_test)
	docker compose up -d --wait db

db-down: ## Stop PostgreSQL (keeps data)
	docker compose down

db-reset: ## Delete the PostgreSQL volume and start fresh (ALL LOCAL DATA IS LOST)
	docker compose down -v
	docker compose up -d --wait db

db-logs: ## Tail PostgreSQL logs
	docker compose logs -f db

db-psql: ## psql shell into the dev database
	docker compose exec db psql -U app -d app

db-schema: ## Local dev only: build db/prisma/migration.sql into the empty dev database (elsewhere, Prisma migrates)
	docker compose exec -T db psql -v ON_ERROR_STOP=1 -U app -d app < db/prisma/migration.sql

# ── Release ──────────────────────────────────────────────────────────────────
docker-build: ## Build the production image
	docker build --build-arg APP_VERSION=$(VERSION) -t $(IMAGE):$(VERSION) .

clean: ## Remove build output
	go clean
	rm -rf bin tmp coverage.out coverage.html
