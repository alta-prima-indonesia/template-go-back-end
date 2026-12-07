package dbtype_test

import (
	"encoding/json"
	"testing"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/dbtype"
)

func TestUUIDRoundTrip(t *testing.T) {
	t.Parallel()
	a, b := dbtype.NewV7(), dbtype.NewV7()
	if a.Version() != 7 || a == b || a.IsZero() {
		t.Fatalf("want two distinct UUIDv7, got %s %s", a, b)
	}
	if a.String() >= b.String() {
		t.Errorf("UUIDv7 must sort by creation time: %s >= %s", a, b)
	}

	js, err := json.Marshal(map[string]dbtype.UUID{"id": a})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"` + a.String() + `"}`; string(js) != want {
		t.Errorf("json: got %s want %s", js, want)
	}
	var back struct {
		ID dbtype.UUID `json:"id"`
	}
	if err := json.Unmarshal(js, &back); err != nil || back.ID != a {
		t.Errorf("json round trip: got %s, %v", back.ID, err)
	}

	v, err := a.Value()
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []any{v, []byte(a.String()), a[:], [16]byte(a)} {
		var s dbtype.UUID
		if err := s.Scan(src); err != nil || s != a {
			t.Errorf("Scan(%T): got %s, %v", src, s, err)
		}
	}
}

func TestUUIDRejectsBadInput(t *testing.T) {
	t.Parallel()
	if _, err := dbtype.Parse("not-a-uuid"); err == nil {
		t.Error("Parse accepted garbage")
	}
	var u dbtype.UUID
	for _, src := range []any{nil, 42, "zzz"} {
		if err := u.Scan(src); err == nil {
			t.Errorf("Scan(%#v) accepted", src)
		}
	}
}
