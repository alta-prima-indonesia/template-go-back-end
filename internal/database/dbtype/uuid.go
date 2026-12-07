// Package dbtype holds column types that go-jet needs and the standard library
// does not provide on its own.
package dbtype

import (
	"database/sql/driver"
	"fmt"
	"uuid"
)

// UUID is the standard library's uuid.UUID with the database/sql methods
// go-jet needs to read and write it (sql.Scanner, driver.Valuer). JSON, text
// and string forms are the canonical 8-4-4-4-12 lowercase form.
//
// Convert freely: uuid.UUID(id) and dbtype.UUID(u).
type UUID uuid.UUID //nolint:recvcheck // Scan/UnmarshalText must take a pointer; Value/String must not, so a non-pointer UUID still works as a query argument

// NewV7 returns a new time-ordered UUIDv7, the id Prisma's @default(uuid(7)) makes.
func NewV7() UUID { return UUID(uuid.NewV7()) }

// Parse parses the canonical text form.
func Parse(s string) (UUID, error) {
	u, err := uuid.Parse(s)
	if err != nil {
		return UUID{}, fmt.Errorf("parse uuid: %w", err)
	}
	return UUID(u), nil
}

// MustParse is Parse that panics; use it only on already-validated input or constants.
func MustParse(s string) UUID { return UUID(uuid.MustParse(s)) }

// Std returns the standard library value.
func (u UUID) Std() uuid.UUID { return uuid.UUID(u) }

// Version is the RFC 9562 version (the high nibble of octet 6).
func (u UUID) Version() int { return int(u[6] >> 4) }

// IsZero reports the nil UUID.
func (u UUID) IsZero() bool { return u == UUID{} }

func (u UUID) String() string { return uuid.UUID(u).String() }

// MarshalText implements encoding.TextMarshaler (and so JSON).
func (u UUID) MarshalText() ([]byte, error) {
	b, err := uuid.UUID(u).MarshalText()
	if err != nil {
		return nil, fmt.Errorf("marshal uuid: %w", err)
	}
	return b, nil
}

// UnmarshalText implements encoding.TextUnmarshaler (and so JSON).
func (u *UUID) UnmarshalText(b []byte) error {
	if err := (*uuid.UUID)(u).UnmarshalText(b); err != nil {
		return fmt.Errorf("unmarshal uuid: %w", err)
	}
	return nil
}

// Scan implements sql.Scanner. PostgreSQL UUIDs arrive as text through pgx's
// database/sql driver; 16 raw bytes are accepted too.
func (u *UUID) Scan(src any) error {
	switch v := src.(type) {
	case string:
		return u.UnmarshalText([]byte(v))
	case []byte:
		if len(v) == len(u) {
			copy(u[:], v)
			return nil
		}
		return u.UnmarshalText(v)
	case [16]byte:
		*u = UUID(v)
		return nil
	default:
		return fmt.Errorf("scan uuid: unsupported type %T", src)
	}
}

// Value implements driver.Valuer.
func (u UUID) Value() (driver.Value, error) { return u.String(), nil }
