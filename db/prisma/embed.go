// Package prisma embeds the database schema owned by the Prisma repository.
// See README.md in this directory: migration.sql is a verbatim copy, never edited here.
package prisma

import _ "embed" // Required by the go:embed directive below.

// MigrationSQL is the whole schema (Prisma's 0_init/migration.sql). Tests and
// `make jet` apply it to a throwaway schema; the server never runs it.
//
//go:embed migration.sql
var MigrationSQL string
