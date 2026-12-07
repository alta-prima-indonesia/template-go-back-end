// Package dbtest gives tests an isolated PostgreSQL schema built from the
// Prisma schema (db/prisma/migration.sql).
//
// Each Open call creates a throwaway schema in the database named by
// TEST_DATABASE_URL, builds migration.sql inside it, points the pool's
// search_path at it and drops it on cleanup. go-jet tables are generated
// without a schema qualifier, so queries resolve through search_path and
// tests may run in parallel. When TEST_DATABASE_URL is unset the test is skipped.
package dbtest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/database"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/prismaschema"
)

// EnvURL names the variable holding the test database connection string.
const EnvURL = "TEST_DATABASE_URL"

// Open returns a pool bound to a fresh schema holding the Prisma schema.
func Open(tb testing.TB) *pgxpool.Pool {
	tb.Helper()
	base := os.Getenv(EnvURL)
	if base == "" {
		tb.Skipf("%s not set; skipping PostgreSQL-backed test", EnvURL)
	}
	ctx := tb.Context()

	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		tb.Fatalf("dbtest: connect: %v", err)
	}
	name := "test_" + randomSuffix(tb)
	tb.Cleanup(func() {
		// tb.Context is already canceled during cleanup.
		cctx := context.WithoutCancel(ctx)
		if err := prismaschema.Drop(cctx, admin, name); err != nil {
			tb.Errorf("dbtest: %v", err)
		}
		if err := admin.Close(cctx); err != nil {
			tb.Errorf("dbtest: close admin: %v", err)
		}
	})
	if err := prismaschema.Create(ctx, admin, name); err != nil {
		tb.Fatalf("dbtest: %v", err)
	}

	pc, err := pgxpool.ParseConfig(base)
	if err != nil {
		tb.Fatalf("dbtest: parse %s: %v", EnvURL, err)
	}
	pc.ConnConfig.RuntimeParams["search_path"] = pgx.Identifier{name}.Sanitize()
	pool, err := database.OpenConfig(ctx, pc, 4)
	if err != nil {
		tb.Fatalf("dbtest: open: %v", err)
	}
	// Registered after the schema cleanup, so it runs first (LIFO): the
	// schema is dropped only once this pool has released its connections.
	tb.Cleanup(pool.Close)
	return pool
}

// OpenSQL is Open as a *sql.DB, the handle go-jet repositories take.
func OpenSQL(tb testing.TB) *sql.DB {
	tb.Helper()
	db := stdlib.OpenDBFromPool(Open(tb))
	tb.Cleanup(func() {
		if err := db.Close(); err != nil {
			tb.Errorf("dbtest: close sql: %v", err)
		}
	})
	return db
}

func randomSuffix(tb testing.TB) string {
	tb.Helper()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		tb.Fatalf("dbtest: random: %v", err)
	}
	return hex.EncodeToString(b)
}
