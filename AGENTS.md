# AGENTS.md

Operating guide for AI agents and humans working in this repository. Read it fully before you change code.

## 1. What This Is

- A blank back-end API template: Go + Echo v5 + PostgreSQL (pgx v5, go-jet), linted by golangci-lint v2 and shipped as a distroless Docker image. It holds core infrastructure only (config, errors, validation, logging, health) plus one example module (`internal/modules/user`) on the same Prisma schema as `template-typescript-back-end`.
- **Prisma owns the database.** The schema and migrations live in the Prisma repository. `db/prisma/migration.sql` is a verbatim copy of its `prisma/migrations/0_init/migration.sql`. This service never creates, alters or migrates tables. It generates go-jet code from that file (`make jet`) and reads and writes data only. Read [`db/prisma/README.md`](db/prisma/README.md).
- Every response uses one envelope, `{ code, data, error, message, meta, statusCode }`, the same as `template-typescript-back-end`.
- Routes under `/v1` require `X-API-Key`. `/health` and `/health/ready` are public. There is no CORS: the API is meant to be called server-to-server (for example from a BFF).

## 2. Setup (Fresh Clone)

1. Go 1.27+ and golangci-lint v2 installed.
2. `cp .env.template .env` and set `API_KEY` (`openssl rand -hex 32`). Startup fails if a required value is missing or invalid.
3. `make db-up` starts PostgreSQL with the databases `app` and `app_test`, then `make db-schema` builds the Prisma schema into `app` (local only). Any other PostgreSQL works if `.env` points to it.
4. `make check` and `make test` must be green. DB tests build the schema themselves in throwaway schemas of `app_test`.
5. `make dev`, then `curl localhost:8080/health`.
6. Optional: `make hooks` lints the code you changed on every commit.

## 3. Golden Rules

1. `make check` (lint, which includes `go vet`) passes with **zero lint issues**, and `make test` passes, before you finish. Do not add `//nolint` without a specific linter and a reason (`nolintlint` enforces both).
2. Pass `context.Context` as the first parameter of every function that does I/O, and propagate the request context (`c.Request().Context()`). Never store a context in a struct.
3. Return errors and never panic. Wrap with `fmt.Errorf("doing x: %w", err)`. Only `cmd/server/main.go` may call `os.Exit`. `log.Fatal` is banned (forbidigo), because it skips graceful shutdown.
4. Expected failures are `*httpx.Error` values (`httpx.NotFound`, `httpx.Conflict`, ...). Anything else becomes a logged 500 with a generic message. Never put internal detail in an error message: use `.WithCause(err)` instead.
5. Handlers only bind, call the service and write the envelope (`httpx.OK`, `httpx.Created`, `httpx.OKPage`). Business rules live in the service. SQL lives in the repository.
6. SQL is built with go-jet in the module's `repository.go`, and nowhere else (`depguard` blocks go-jet's builder, `jet/table` and `jet/enum` elsewhere). Generated `jet/model` structs may be used in any layer. User input reaches SQL only as go-jet parameters; sort columns come from a whitelist. Compare enum columns with values from `jet/enum`, not `String(...)`: a text parameter does not compare with a PostgreSQL enum. Select sensitive tables (such as `Credential`) column by column, never with `AllColumns`.
7. Do in Go what Prisma Client does outside the database: `dbtype.NewV7()` (standard library `uuid` underneath) for every `@default(uuid(7))` id, and set `updatedAt` on every insert and update (`@updatedAt`). Money is `decimal.Decimal`, never `float64`. Passwords go through `internal/password` (Argon2id), never stored or logged in plain text.
8. Never edit `internal/database/jet/` or `db/prisma/migration.sql` by hand. Copy the new file from the Prisma repo, then run `make jet`.
9. No package-level mutable state (`gochecknoglobals`) and no `init()`. Dependencies are passed explicitly from `main` → `server.Deps` → module constructors.
10. New Go modules need review: add them to `depguard` in `.golangci.yaml` and to the Stack table in `README.md` in the same change. Prefer the standard library.
11. Log with `log/slog`, key-value pairs, snake_case keys, constant lowercase messages (`sloglint`). Never log secrets, tokens or full request bodies.
12. Tests use stdlib `testing` (no testify). Mark helpers with `t.Helper()`, use `t.Context()` and `t.Setenv()`, and call `t.Parallel()` where you can.

## 4. Where Things Go

| What | Where |
| :--- | :--- |
| New feature (routes, handlers, rules, SQL) | `internal/modules/<feature>/` |
| Route mounting | `<feature>.Handler.Register(...)`, called from `internal/server/server.go` `registerRoutes` |
| Shared resource for modules (pool, client) | field on `server.Deps`, opened in `cmd/server/main.go` |
| Response envelope, errors, binding, pagination | `internal/httpx/` |
| Cross-cutting middleware | `internal/middleware/` |
| New env variable | `internal/config/config.go` + `.env.template` + a case in `config_test.go` |
| Database schema (source of truth) | `db/prisma/migration.sql`: a verbatim copy of the Prisma repo's `prisma/migrations/0_init/migration.sql`. Never edit it by hand: change the Prisma schema, then copy the regenerated file here |
| Schema change | in the Prisma repo; then copy `migration.sql` here and run `make jet` |
| Generated go-jet code | `internal/database/jet/` (output of `make jet`, committed, never edited) |
| PostgreSQL error mapping | `database.UniqueViolation`, `database.ForeignKeyViolation`, `database.IsNotFound` |
| DB-backed test | `dbtest.OpenSQL(t)` (go-jet) or `dbtest.Open(t)` (pgx pool) from `internal/database/dbtest` |

Suggested module layout (add the files you need, no more):

```text
internal/modules/user/
  handler.go      Handler struct, Register(g *echo.Group), HTTP methods; request/response DTOs
  service.go      Service struct with business rules; depends on a small consumer-owned interface
  repository.go   Repository struct holding *sql.DB; go-jet SQL only, returns jet/model structs
  *_test.go       service tests with a hand-written fake; repository/service tests with dbtest.OpenSQL
```

The service declares the interface it needs (for example `type userStore interface { ByID(ctx, id) (model.User, error) }`) and the repository satisfies it. That keeps the service testable without a database, and keeps go-jet replaceable: leaving it means rewriting repositories only. `internal/modules/user` is the worked example of every pattern here.

## 5. Recipes

**New endpoint in a new module**

1. Change the schema in the Prisma repo, copy its `0_init/migration.sql` over `db/prisma/migration.sql`, and run `make jet` then `go mod tidy`.
2. Create `internal/modules/<feature>/` with repository → service → handler, following `internal/modules/user`.
3. Bind and validate input with `req, err := httpx.Bind[CreateUserRequest](c)`, using `json`/`query`/`param` tags and `validate` rules.
4. Map database errors in the service: `database.UniqueViolation` → `httpx.Conflict`, `database.ForeignKeyViolation` → `httpx.ReferenceNotFound`, `database.IsNotFound` → `httpx.NotFound`.
5. Register it in `registerRoutes` on the `v1` group.
6. Add tests and run `make check` and `make test`.

**Paginated list with filters**: embed `httpx.PageQuery` in the request struct and call `req.Normalize()`. In the repository, start from `Bool(true)` and `.AND(...)` one condition per filter that is set. Map `sort` through a whitelist, and add the id as a tie-breaker. Run the page query and a `COUNT(STAR)` with the same `WHERE`, then return `httpx.OKPage`. See `List` in `internal/modules/user`.

**Nested results (Prisma `include`)**: select both tables' `AllColumns` with a `JOIN`, and scan into a struct that embeds the parent model and holds the child as a field (one-to-one) or a slice (one-to-many). For a struct of your own (for example a safe subset of columns), tag the field with `alias:"<Table>"`. See `Detail` and `CredentialStatus` in `internal/modules/user`.

**Transaction**: `tx, err := db.BeginTx(ctx, nil)`, run each statement with `stmt.QueryContext(ctx, tx, &dest)`, then `tx.Commit()`, and `defer tx.Rollback()`.

**New config value**: add the field and parsing to `config.Load` (use the `getInt`/`getDuration` helpers), document it in `.env.template`, and add a test case.

## 6. Stop and Ask the User First

- Adding a Go module dependency.
- Changing the response envelope, an existing error `code`, or the `X-API-Key` contract.
- Any change to `db/prisma/migration.sql` that does not come from the Prisma repo. The fix belongs in Prisma.
- Changing `.golangci.yaml` to disable a linter or loosen a threshold.

## 7. Never

- Commit `.env` or any real secret.
- Use `fmt.Sprintf` or `RawStatement` to build SQL with user input.
- Run DDL (`CREATE`/`ALTER`/`DROP TABLE`) from this service against a real database.
- Use `context.Background()` inside a request path (use the request context).
- Ignore an error (`_ = ...`) without a comment that says why.

## 8. Sensitive Areas

| Path | Why |
| :--- | :--- |
| `internal/middleware/apikey.go` | Authentication of every `/v1` call |
| `internal/httpx/` | API contract: envelope shape and stable error codes clients rely on |
| `internal/config/`, `.env.template` | Config validation and secret handling |
| `db/prisma/migration.sql`, `internal/database/jet/` | Owned by the Prisma repo and generated from it; a hand edit diverges from the real database |
| `tools/jetgen/` | Rewrites generated tables to drop the schema qualifier; tests rely on it |
| `Dockerfile`, `.github/workflows/` | Image build and CI (the `ci` workflow is currently disabled, see section 10) |

## 9. How to Verify a Change

1. `make check`: lint with zero issues. Then `make test` (DB tests need `TEST_DATABASE_URL`, which `.env` provides after `make db-up`).
2. After a schema copy: `make jet`, then `make check` and `make test`. Commit the regenerated `internal/database/jet` with the schema copy: with CI disabled, nothing else catches a mismatch.
3. `make test-race` when you touch concurrency.
4. After bumping a module or Go: `make vuln` and `make tidy-check` (nothing runs them for you while CI is disabled). A govulncheck finding in the standard library is fixed by raising the `go` line in `go.mod` and `GO_VERSION` in the `Dockerfile` to the patched release.
5. A change to the HTTP surface: `make dev` and `curl` the routes you touched, including the error paths.
6. A change to the `Dockerfile`: `make docker-build`, run the image, and check that `docker inspect` shows it as healthy.

## 10. Branches

Changes flow `working branch → development → staging → main`. Branch from `development` and open the pull request against `development`. Changes reach `staging` and then `main` only through promotion pull requests, never through direct pushes.

**CI is disabled on purpose.** The `ci` workflow (`.github/workflows/ci.yaml`) is turned off in the repository's GitHub Actions settings, and the `staging` and `main` rulesets require no status check. A pull request can therefore be merged without any automated check, so run these locally first:

- Before you open or merge a pull request into `development`: `make check` and `make test`.
- Before a promotion pull request into `staging` or `main`: `make check`, `make test-race` with `TEST_DATABASE_URL` set (otherwise the DB tests are skipped), `make vuln`, `make tidy-check` and `make docker-build`.

If CI is enabled again, it runs on pull requests into `staging` and `main` and on pushes to them. Its `validate` job passes only when every other job passed: make it a required check in both rulesets, keep its name, and update this section.
