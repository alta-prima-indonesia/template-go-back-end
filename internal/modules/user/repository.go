package user

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	. "github.com/go-jet/jet/v2/postgres" //nolint:staticcheck // ST1001: go-jet's documented DSL style: SELECT, WHERE, AND read like SQL.

	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/dbtype"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/jet/model"
	. "github.com/alta-prima-indonesia/template-go-back-end/internal/database/jet/table" //nolint:staticcheck // ST1001: tables read like SQL: FROM(User).
)

// Repository is the only place in the module that builds SQL, and the only
// file that imports go-jet: the service and handler see model structs and
// plain Go types (enforced by depguard).
type Repository struct {
	db *sql.DB
}

// NewRepository returns a Repository on db (the pgx-backed *sql.DB).
func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

// CredentialStatus is the part of a Credential that may leave the service.
// The password hash is not a field here and is never selected.
type CredentialStatus struct {
	SuspendedAt              *time.Time  `json:"suspendedAt"`
	SuspendReason            *string     `json:"suspendReason"`
	ID                       dbtype.UUID `json:"-"                        sql:"primary_key"`
	IsPasswordChangeRequired bool        `json:"isPasswordChangeRequired"`
}

// Detail is a user with its optional credential (LEFT JOIN, nested like
// Prisma's include). Credential is nil when the user cannot sign in.
type Detail struct {
	model.User

	Credential *CredentialStatus `alias:"Credential" json:"credential"`
}

// credentialStatusColumns lists the selectable credential columns explicitly,
// so a new sensitive column added by Prisma is never selected by accident.
func credentialStatusColumns() ColumnList {
	return ColumnList{Credential.ID, Credential.SuspendedAt, Credential.SuspendReason, Credential.IsPasswordChangeRequired}
}

// Create inserts u as given (id and timestamps set by the service).
func (r *Repository) Create(ctx context.Context, u model.User) (model.User, error) {
	stmt := User.INSERT(User.AllColumns).MODEL(u).RETURNING(User.AllColumns)

	var out model.User
	if err := stmt.QueryContext(ctx, r.db, &out); err != nil {
		return model.User{}, fmt.Errorf("insert user: %w", err)
	}
	return out, nil
}

// Get returns a user with its credential status.
func (r *Repository) Get(ctx context.Context, id dbtype.UUID) (Detail, error) {
	stmt := SELECT(User.AllColumns, credentialStatusColumns()).
		FROM(User.LEFT_JOIN(Credential, Credential.UserId.EQ(User.ID))).
		WHERE(User.ID.EQ(UUID(id)))

	var out Detail
	if err := stmt.QueryContext(ctx, r.db, &out); err != nil {
		return Detail{}, fmt.Errorf("get user: %w", err)
	}
	return out, nil
}

// Patch holds the fields to change; nil means unchanged.
type Patch struct {
	Name  *string
	Email *string
}

// Update applies patch and always sets updatedAt (Prisma's @updatedAt).
func (r *Repository) Update(ctx context.Context, id dbtype.UUID, patch Patch) (model.User, error) {
	sets := []any{User.UpdatedAt.SET(NOW())}
	if patch.Name != nil {
		sets = append(sets, User.Name.SET(String(*patch.Name)))
	}
	if patch.Email != nil {
		sets = append(sets, User.Email.SET(String(*patch.Email)))
	}

	stmt := User.UPDATE().
		SET(sets[0], sets[1:]...).
		WHERE(User.ID.EQ(UUID(id))).
		RETURNING(User.AllColumns)

	var out model.User
	if err := stmt.QueryContext(ctx, r.db, &out); err != nil {
		return model.User{}, fmt.Errorf("update user: %w", err)
	}
	return out, nil
}

// Filter is the dynamic part of List; zero values mean "any".
type Filter struct {
	// Suspended filters on the credential: true = suspended, false = not
	// suspended (including users without a credential).
	Suspended *bool
	Search    string
	// Sort is a sortKeys key, optionally prefixed with "-" for descending.
	Sort   string
	Limit  int64
	Offset int64
}

// sortKeys whitelists sortable columns: clients never send column names to SQL.
func sortKeys() map[string]Column {
	return map[string]Column{
		"name":      User.Name,
		"email":     User.Email,
		"createdAt": User.CreatedAt,
	}
}

// List returns one page of users matching f, and the total count.
func (r *Repository) List(ctx context.Context, f Filter) ([]model.User, int64, error) {
	where := listWhere(f)

	stmt := SELECT(User.AllColumns).
		FROM(User).
		WHERE(where).
		ORDER_BY(listOrder(f.Sort)...).
		LIMIT(f.Limit).
		OFFSET(f.Offset)

	var items []model.User
	if err := stmt.QueryContext(ctx, r.db, &items); err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}

	var total struct{ Count int64 }
	count := SELECT(COUNT(STAR).AS("count")).FROM(User).WHERE(where)
	if err := count.QueryContext(ctx, r.db, &total); err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}
	return items, total.Count, nil
}

// listWhere adds one condition per filter that is set.
func listWhere(f Filter) BoolExpression {
	where := Bool(true)
	if f.Search != "" {
		pattern := "%" + escapeLike(strings.ToLower(f.Search)) + "%"
		where = where.AND(LOWER(User.Name).LIKE(String(pattern)).OR(User.Email.LIKE(String(pattern))))
	}
	if f.Suspended != nil {
		suspended := EXISTS(
			SELECT(Credential.ID).
				FROM(Credential).
				WHERE(Credential.UserId.EQ(User.ID).AND(Credential.SuspendedAt.IS_NOT_NULL())),
		)
		if *f.Suspended {
			where = where.AND(suspended)
		} else {
			where = where.AND(NOT(suspended))
		}
	}
	return where
}

// listOrder maps a whitelisted sort key to ORDER BY, with id as a stable
// tie-breaker so pages never overlap. Unknown keys fall back to newest first.
func listOrder(sort string) []OrderByClause {
	key, desc := strings.CutPrefix(sort, "-")
	col, ok := sortKeys()[key]
	if !ok {
		return []OrderByClause{User.CreatedAt.DESC(), User.ID.DESC()}
	}
	if desc {
		return []OrderByClause{col.DESC(), User.ID.DESC()}
	}
	return []OrderByClause{col.ASC(), User.ID.ASC()}
}

// escapeLike makes %, _ and \ in user input match literally.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
