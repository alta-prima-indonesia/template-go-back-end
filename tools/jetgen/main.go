// Command jetgen regenerates the go-jet code in internal/database/jet from the
// Prisma schema. Run it from the repository root with `make jet`.
//
// It builds db/prisma/migration.sql in a throwaway schema of the database at
// JET_DATABASE_URL (default: TEST_DATABASE_URL), generates from that schema,
// then drops it. Generated tables carry no schema qualifier, so queries
// resolve through search_path (public in production, a per-test schema in tests).
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/go-jet/jet/v2/generator/metadata"
	jetpostgres "github.com/go-jet/jet/v2/generator/postgres"
	"github.com/go-jet/jet/v2/generator/template"
	"github.com/go-jet/jet/v2/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/dbtype"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/prismaschema"
)

// outDir is where the model, table and enum packages are written.
const outDir = "internal/database/jet"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "jetgen:", err)
		os.Exit(1)
	}
}

func run() error {
	if _, err := os.Stat("go.mod"); err != nil {
		return errors.New("run from the repository root (make jet)")
	}
	dsn := os.Getenv("JET_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("TEST_DATABASE_URL")
	}
	if dsn == "" {
		return errors.New("set JET_DATABASE_URL or TEST_DATABASE_URL (any PostgreSQL you may create schemas in)")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() {
		if err := conn.Close(context.WithoutCancel(ctx)); err != nil {
			fmt.Fprintln(os.Stderr, "jetgen: warning: close:", err)
		}
	}()

	name, err := schemaName()
	if err != nil {
		return err
	}
	defer func() {
		if err := prismaschema.Drop(context.WithoutCancel(ctx), conn, name); err != nil {
			fmt.Fprintln(os.Stderr, "jetgen: warning:", err)
		}
	}()
	if err := prismaschema.Create(ctx, conn, name); err != nil {
		return fmt.Errorf("build schema: %w", err)
	}
	return generate(conn.Config(), name)
}

func generate(cfg *pgx.ConnConfig, schema string) error {
	db := stdlib.OpenDB(*cfg)
	defer func() {
		if err := db.Close(); err != nil {
			fmt.Fprintln(os.Stderr, "jetgen: warning: close:", err)
		}
	}()

	if err := os.RemoveAll(outDir); err != nil {
		return fmt.Errorf("clean %s: %w", outDir, err)
	}
	if err := jetpostgres.GenerateDB(db, schema, outDir, genTemplate()); err != nil {
		return fmt.Errorf("generate: %w", err)
	}
	return unqualify(schema)
}

// genTemplate writes model/, table/ and enum/ straight under outDir and adds
// json tags equal to the column names (Prisma columns are already camelCase).
// Sensitive columns get json:"-", so a model returned by mistake cannot leak them.
// UUID columns become dbtype.UUID: the standard library's uuid.UUID plus the sql.Scanner/driver.Valuer go-jet needs (go-jet defaults to github.com/google/uuid).
func uuidType(nullable bool) template.Type {
	if nullable {
		return template.NewType(&dbtype.UUID{})
	}
	return template.NewType(dbtype.UUID{})
}

func genTemplate() template.Template {
	return template.Default(postgres.Dialect).UseSchema(func(s metadata.Schema) template.Schema {
		return template.DefaultSchema(s).UsePath("").UseModel(
			template.DefaultModel().UseTable(func(t metadata.Table) template.TableModel {
				return template.DefaultTableModel(t).UseField(func(c metadata.Column) template.TableModelField {
					f := template.DefaultTableModelField(c).UseTags(jsonTag(c.Name))
					if c.DataType.Name == "uuid" {
						f = f.UseType(uuidType(c.IsNullable))
					}
					return f
				})
			}),
		)
	})
}

// jsonTag hides a column whose last camelCase word marks a secret:
// passwordHash, tokenHash, apiSecret, password, refreshToken. Columns that
// only mention one (isPasswordChangeRequired, tokenExpiresAt) stay visible.
func jsonTag(column string) string {
	last := column
	for i := len(column) - 1; i > 0; i-- {
		if unicode.IsUpper(rune(column[i])) {
			last = column[i:]
			break
		}
	}
	switch strings.ToLower(last) {
	case "password", "hash", "secret", "token":
		return `json:"-"`
	default:
		return fmt.Sprintf("json:%q", column)
	}
}

// unqualify replaces the throwaway schema name in generated tables with "",
// so SQL names tables without a schema and resolves them via search_path.
func unqualify(schema string) error {
	quoted := `"` + schema + `"`
	files, err := filepath.Glob(filepath.Join(outDir, "*", "*.go"))
	if err != nil {
		return fmt.Errorf("unqualify: %w", err)
	}
	replaced := 0
	for _, path := range files {
		b, err := os.ReadFile(path) //nolint:gosec // G304: path is a file jetgen just generated.
		if err != nil {
			return fmt.Errorf("unqualify: read %s: %w", path, err)
		}
		s := string(b)
		if !strings.Contains(s, schema) {
			continue
		}
		s = strings.ReplaceAll(s, quoted, `""`)
		if strings.Contains(s, schema) {
			return fmt.Errorf("unqualify: %s: schema name left after rewrite; the go-jet template changed", path)
		}
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil { //nolint:gosec // G703: path is a file jetgen just generated.
			return fmt.Errorf("unqualify: write %s: %w", path, err)
		}
		replaced++
	}
	fmt.Printf("jetgen: generated %s (%d table files unqualified)\n", outDir, replaced)
	return nil
}

func schemaName() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random: %w", err)
	}
	return "jetgen_" + hex.EncodeToString(b), nil
}
