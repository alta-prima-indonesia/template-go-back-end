package database

import (
	"errors"

	"github.com/go-jet/jet/v2/qrm"
	"github.com/jackc/pgx/v5/pgconn"
)

// PostgreSQL error codes this app maps to client errors.
// https://www.postgresql.org/docs/current/errcodes-appendix.html
const (
	codeUniqueViolation     = "23505"
	codeForeignKeyViolation = "23503"
)

// IsNotFound reports a query that expected a row and found none.
func IsNotFound(err error) bool {
	return errors.Is(err, qrm.ErrNoRows)
}

// UniqueViolation reports a unique constraint violation and the constraint
// name (Prisma names them <Model>_<field>_key, e.g. User_email_key).
func UniqueViolation(err error) (string, bool) {
	return violation(err, codeUniqueViolation)
}

// ForeignKeyViolation reports a foreign key violation and the constraint name
// (Prisma names them <Model>_<field>_fkey, e.g. Credential_userId_fkey).
func ForeignKeyViolation(err error) (string, bool) {
	return violation(err, codeForeignKeyViolation)
}

func violation(err error, code string) (string, bool) {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == code {
		return pgErr.ConstraintName, true
	}
	return "", false
}
