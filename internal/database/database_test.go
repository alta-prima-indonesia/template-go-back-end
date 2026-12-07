package database_test

import (
	"testing"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/dbtest"
)

func TestPrismaSchemaIsBuiltPerTest(t *testing.T) {
	t.Parallel()
	pool := dbtest.Open(t)

	var tables int
	err := pool.QueryRow(t.Context(),
		"SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema()").Scan(&tables)
	if err != nil {
		t.Fatalf("count tables: %v", err)
	}
	if tables == 0 {
		t.Fatal("want the tables of db/prisma/migration.sql in the test schema, found none")
	}
}
