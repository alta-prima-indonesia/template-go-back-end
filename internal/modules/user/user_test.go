package user

import (
	"database/sql"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/dbtest"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/dbtype"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/jet/model"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/httpx"
)

// newService runs the real service and repository on an isolated schema.
func newService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	db := dbtest.OpenSQL(t)
	return NewService(NewRepository(db)), db
}

func wantStatus(t *testing.T, err error, status int) {
	t.Helper()
	appErr, ok := errors.AsType[*httpx.Error](err)
	if !ok || appErr.Status != status {
		t.Fatalf("want HTTP %d, got %v", status, err)
	}
}

func seed(t *testing.T, svc *Service) []model.User {
	t.Helper()
	users := make([]model.User, 0, 3)
	for _, u := range [][2]string{{"Budi Santoso", "budi@example.com"}, {"Ani_Lestari", "ANI@example.com"}, {"Citra", "citra@example.com"}} {
		out, err := svc.Create(t.Context(), u[0], u[1])
		if err != nil {
			t.Fatalf("create %s: %v", u[1], err)
		}
		users = append(users, out)
	}
	return users
}

// addCredential inserts a credential the way the auth flow would (this
// template has no credential endpoint).
func addCredential(t *testing.T, db *sql.DB, userID dbtype.UUID, suspended bool) {
	t.Helper()
	var suspendedAt *time.Time
	if suspended {
		now := time.Now()
		suspendedAt = &now
	}
	_, err := db.ExecContext(t.Context(),
		`INSERT INTO "Credential" ("id", "passwordHash", "suspendedAt", "updatedAt", "userId") VALUES ($1, $2, $3, now(), $4)`,
		dbtype.NewV7(), "argon2id$secret-hash", suspendedAt, userID)
	if err != nil {
		t.Fatalf("insert credential: %v", err)
	}
}

func TestCreateAppliesPrismaClientDefaults(t *testing.T) {
	t.Parallel()
	svc, _ := newService(t)
	users := seed(t, svc)

	u := users[1]
	if u.ID.Version() != 7 {
		t.Errorf("want UUIDv7 id, got version %d", u.ID.Version())
	}
	if u.Email != "ani@example.com" {
		t.Errorf("want lowercase email, got %s", u.Email)
	}
	if u.CreatedAt.IsZero() || !u.CreatedAt.Equal(u.UpdatedAt) {
		t.Errorf("want createdAt == updatedAt on create, got %v / %v", u.CreatedAt, u.UpdatedAt)
	}

	_, err := svc.Create(t.Context(), "Dup", "Budi@Example.com")
	wantStatus(t, err, http.StatusConflict)
}

func TestGetNestsCredentialWithoutSecrets(t *testing.T) {
	t.Parallel()
	svc, db := newService(t)
	users := seed(t, svc)
	addCredential(t, db, users[0].ID, true)

	withCred, err := svc.Get(t.Context(), users[0].ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if withCred.Email != "budi@example.com" || withCred.Credential == nil || withCred.Credential.SuspendedAt == nil {
		t.Fatalf("want user with suspended credential, got %+v", withCred)
	}
	if !withCred.Credential.IsPasswordChangeRequired {
		t.Error("want isPasswordChangeRequired from the DB default (true)")
	}

	without, err := svc.Get(t.Context(), users[2].ID)
	if err != nil || without.Credential != nil {
		t.Fatalf("want nil credential for a user without one, got %+v (err %v)", without.Credential, err)
	}

	_, err = svc.Get(t.Context(), dbtype.NewV7())
	wantStatus(t, err, http.StatusNotFound)
}

func TestListDynamicFilters(t *testing.T) {
	t.Parallel()
	svc, db := newService(t)
	users := seed(t, svc)
	addCredential(t, db, users[0].ID, true)  // Budi: suspended
	addCredential(t, db, users[1].ID, false) // Ani: active
	page := httpx.PageQuery{Page: 1, PageSize: 20}
	yes, no := true, false

	tests := []struct {
		name   string
		filter Filter
		want   []string // names in order
	}{
		{"no filter, newest first", Filter{}, []string{"Citra", "Ani_Lestari", "Budi Santoso"}},
		{"search name, case-insensitive", Filter{Search: "BUDI"}, []string{"Budi Santoso"}},
		{"search email", Filter{Search: "citra@"}, []string{"Citra"}},
		{"search escapes LIKE wildcards", Filter{Search: "i_l"}, []string{"Ani_Lestari"}},
		{"suspended via EXISTS", Filter{Suspended: &yes}, []string{"Budi Santoso"}},
		{"not suspended includes no credential", Filter{Suspended: &no, Sort: "name"}, []string{"Ani_Lestari", "Citra"}},
		{"sort by email desc", Filter{Sort: "-email"}, []string{"Citra", "Budi Santoso", "Ani_Lestari"}},
		{"unknown sort falls back", Filter{Sort: "id; DROP TABLE"}, []string{"Citra", "Ani_Lestari", "Budi Santoso"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			items, meta, err := svc.List(t.Context(), page, tt.filter)
			if err != nil {
				t.Fatalf("list: %v", err)
			}
			got := make([]string, 0, len(items))
			for _, u := range items {
				got = append(got, u.Name)
			}
			if len(got) != len(tt.want) || meta.Total != int64(len(tt.want)) {
				t.Fatalf("got %v (total %d), want %v", got, meta.Total, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}

	items, meta, err := svc.List(t.Context(), httpx.PageQuery{Page: 2, PageSize: 2}, Filter{Sort: "name"})
	if err != nil || len(items) != 1 || items[0].Name != "Citra" || meta.TotalPages != 2 {
		t.Fatalf("page 2: %v %+v %v", items, meta, err)
	}
}

func TestUpdatePatchesAndTouchesUpdatedAt(t *testing.T) {
	t.Parallel()
	svc, _ := newService(t)
	users := seed(t, svc)
	before := users[2]
	time.Sleep(5 * time.Millisecond) // updatedAt has millisecond precision.

	email := "Citra.New@Example.com"
	got, err := svc.Update(t.Context(), before.ID, Changes{Email: &email})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if got.Email != "citra.new@example.com" || got.Name != before.Name {
		t.Fatalf("patch applied wrongly: %+v", got)
	}
	if !got.UpdatedAt.After(before.UpdatedAt) {
		t.Fatalf("updatedAt not touched: %v -> %v", before.UpdatedAt, got.UpdatedAt)
	}

	taken := "budi@example.com"
	_, err = svc.Update(t.Context(), before.ID, Changes{Email: &taken})
	wantStatus(t, err, http.StatusConflict)

	name := "x"
	_, err = svc.Update(t.Context(), dbtype.NewV7(), Changes{Name: &name})
	wantStatus(t, err, http.StatusNotFound)
}
