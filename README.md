# template-go-back-end

Blank back-end API template in Go: **Echo v5**, **PostgreSQL** (pgx v5 + **go-jet**), **golangci-lint v2** and **Docker**. It holds the core infrastructure only, plus one example module. It is the Go counterpart of `template-typescript-back-end`, and it follows the `gometa` conventions (lint gate, dependency allow-list, graceful shutdown).

**Prisma owns the database.** The schema and its migrations live in the Prisma repository. This service never creates or migrates tables: it follows `db/prisma/migration.sql` (a copy of Prisma's `0_init/migration.sql`) and generates type-safe go-jet code from it. See [`db/prisma/README.md`](db/prisma/README.md).

What is included:

- Echo v5 with request ID, structured request logging (`log/slog`), panic recovery, secure headers, a body limit and a per-request timeout.
- One response envelope `{ code, data, error, message, meta, statusCode }` for every success and error, the same shape as the TypeScript template. A central error handler maps typed `httpx.Error` values to it and never leaks internals on a 5xx.
- Request binding and validation (`httpx.Bind[T]`, go-playground/validator) with per-field error details, and pagination helpers (`?page=&pageSize=`).
- A PostgreSQL pool (`pgxpool`) that pings at boot, shared with `database/sql` for go-jet.
- go-jet code generated from the Prisma schema (`make jet`): model structs, type-safe table and enum builders, dynamic filters and nested results. go-jet is only allowed in each module's `repository.go`, and `depguard` enforces this.
- The same Prisma schema as `template-typescript-back-end` (`User`, `Credential`, `Session`, `RefreshToken`), and an example module on it (`internal/modules/user`): create, get with the nested credential status (never the password hash), partial update, and a list with optional filters (search, `EXISTS` on the credential), whitelisted sort and pagination.
- `GET /health` (liveness), `GET /health/ready` (database readiness), and `GET /v1/system/info` behind the shared `X-API-Key` guard.
- Typed config from environment variables, validated at startup. All problems are reported at once.
- Graceful shutdown on SIGINT/SIGTERM.
- Tests with stdlib `testing`. DB tests build the Prisma schema in their own throwaway schema on a real PostgreSQL, so they can run in parallel.
- A static binary in a distroless, non-root image with a built-in healthcheck; `compose.yaml` for local PostgreSQL; GitHub Actions CI (lint, generated-code sync, tests on the `go.mod` Go and the latest stable Go, image build).

## Stack

| Layer | Technology |
| :--- | :--- |
| Language | Go 1.27 (patch pinned in `go.mod` and the `Dockerfile`) |
| HTTP | Echo v5 (`github.com/labstack/echo/v5`) |
| Database | PostgreSQL 18 via `pgx/v5` (`pgxpool`, pure Go, no CGo) |
| Schema | Owned by Prisma (separate repository); `db/prisma/migration.sql` is a copy |
| Data access | go-jet v2: code generated from the schema, type-safe SQL builder (`repository.go` only) |
| Types | standard library `uuid` (UUIDv7 ids) via `dbtype.UUID`; `shopspring/decimal` once the schema has `DECIMAL` columns |
| Passwords | Argon2id via `golang.org/x/crypto/argon2` (`internal/password`, PHC format, same as `Bun.password`) |
| Validation | go-playground/validator v10 |
| Logging | `log/slog` (text in development, JSON in production) |
| Lint | golangci-lint v2, zero-issues gate, `depguard` dependency allow-list |
| Hot reload | air (via `go tool air`, pinned in `go.mod`) |

## Prerequisites

- Go 1.27+
- golangci-lint v2.15.0, the version CI pins (`make lint` checks it): `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0`, built with a Go at least as new as `go.mod`'s (an older build refuses to load this module)
- Docker (for local PostgreSQL), or any PostgreSQL 14+ that `DATABASE_URL` can reach

## Quick Start

```bash
cp .env.template .env
```

Set `API_KEY` in `.env` (`openssl rand -hex 32`), then:

```bash
make db-up
```

```bash
make db-schema
```

```bash
make check && make test
```

```bash
make dev
```

```bash
curl -H "X-API-Key: $(grep ^API_KEY .env | cut -d= -f2)" localhost:8080/v1/system/info
```

`make db-schema` builds the Prisma schema into the empty local dev database. Everywhere else, Prisma runs the migrations. `make` loads `.env` into the environment. The binary itself reads the OS environment only, so containers and CI inject real variables. If port 5432 is taken, run `DB_PORT=55432 make db-up` and change the port in `DATABASE_URL` and `TEST_DATABASE_URL`.

## Commands

Run `make` (or `make help`) for the full list.

| Command | Use |
| :--- | :--- |
| `make dev` | Hot-reload server (air) |
| `make run` | Run once with `go run` |
| `make check` | **The gate**: lint (includes `go vet`). Must pass before every commit. Does not run tests |
| `make vet` | Fast compile check with `go vet`, test files included |
| `make test` / `make test-race` / `make cover` | Tests, with the race detector, with a coverage report |
| `make lint` / `make fix` / `make fmt` | Lint (read-only), auto-fix, format only |
| `make vuln` / `make tidy-check` | govulncheck and the `go mod tidy` check, as CI runs them (on `staging` and `main`) |
| `make nilaway` | Deep nil-dereference analysis (advisory, slow) |
| `make hooks` | Enable the pre-commit hook (lints the code you changed) in this clone |
| `make build` / `make start` | Static binary at `./bin/server`, then run it in production mode |
| `make jet` | Regenerate `internal/database/jet` from `db/prisma/migration.sql` (needs `TEST_DATABASE_URL`) |
| `make db-up` / `db-down` / `db-reset` / `db-psql` | Local PostgreSQL (compose) |
| `make db-schema` | Local only: build `db/prisma/migration.sql` into the empty dev database |
| `make docker-build` | Production image |
| `make upgrade` | Bump every module and tool, then run `make check` and `make test` |

## Project Structure

```text
cmd/server/              entry point: config → logger → DB pool → serve → graceful shutdown (never migrates)
db/prisma/               migration.sql: the schema, a verbatim copy of Prisma's 0_init/migration.sql
tools/jetgen/            `make jet`: builds migration.sql in a throwaway schema and generates go-jet code
internal/
  config/                typed, validated environment config
  database/              pgxpool setup, PostgreSQL error helpers (unique / foreign key / no rows)
    jet/                 GENERATED by `make jet`: model/, table/, enum/ (never edit)
    dbtest/              test helper: the Prisma schema in an isolated schema per test
    prismaschema/        builds migration.sql in a throwaway schema (tests + jetgen only)
  httpx/                 HTTP contract: envelope, typed errors, error handler, Bind[T], pagination
  logger/                slog setup
  middleware/            app middleware (API key, request logger)
  server/                Echo wiring: middleware order + route registration (no logic)
  modules/<feature>/     one package per feature: handler → service → repository
    health/              liveness + readiness
    system/              build/runtime info
    user/                EXAMPLE module on the User model: replace or extend it
deploy/postgres/         compose init script (creates app_test)
```

`internal/` keeps everything private to this module. A feature lives in one package under `internal/modules/` and owns its routes, handlers, business rules and SQL. See [`AGENTS.md`](AGENTS.md) for the layering rules and the recipe for a new module.

## Configuration

Every variable is documented in [`.env.template`](.env.template). Required: `DATABASE_URL` and `API_KEY` (32+ characters). Everything else has a default.

## API Conventions

Success:

```json
{ "code": null, "data": { "status": "ok" }, "error": null, "message": "Alive", "meta": null, "statusCode": 200 }
```

Error (`code` is stable, so clients branch on it; `error` lists the details):

```json
{ "code": "VALIDATION_ERROR", "data": null, "error": [{ "name": "email", "errors": ["must be a valid email"] }], "message": "Validation failed", "meta": null, "statusCode": 400 }
```

Routes under `/v1` require the `X-API-Key` header. `/health*` stays public for orchestrator probes.

## Docs

[`AGENTS.md`](AGENTS.md): golden rules, where things go, recipes, how to verify a change.
