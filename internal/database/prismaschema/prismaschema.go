// Package prismaschema builds the Prisma-owned schema (db/prisma/migration.sql)
// in a throwaway PostgreSQL schema, for tests and the go-jet generator. The
// server never imports it: production schema changes are Prisma's job.
package prismaschema

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/alta-prima-indonesia/template-go-back-end/db/prisma"
)

// Create makes the PostgreSQL schema name, points conn's search_path at it
// and builds db/prisma/migration.sql inside it.
func Create(ctx context.Context, conn *pgx.Conn, name string) error {
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+ident); err != nil {
		return fmt.Errorf("prismaschema: create schema: %w", err)
	}
	if _, err := conn.Exec(ctx, "SET search_path TO "+ident); err != nil {
		return fmt.Errorf("prismaschema: set search_path: %w", err)
	}
	// Without arguments pgx uses the simple protocol, which runs every
	// statement of the file in one round trip (and one implicit transaction).
	if _, err := conn.Exec(ctx, prisma.MigrationSQL); err != nil {
		return fmt.Errorf("prismaschema: apply db/prisma/migration.sql: %w", err)
	}
	return nil
}

// Drop drops a throwaway schema and everything in it.
func Drop(ctx context.Context, conn *pgx.Conn, name string) error {
	if _, err := conn.Exec(ctx, "DROP SCHEMA IF EXISTS "+pgx.Identifier{name}.Sanitize()+" CASCADE"); err != nil {
		return fmt.Errorf("prismaschema: drop schema: %w", err)
	}
	return nil
}
