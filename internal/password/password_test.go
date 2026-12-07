package password_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/password"
)

// fast keeps the tests quick; production uses password.Default().
func fast() password.Params {
	return password.Params{Memory: 1024, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}
}

func TestHashAndVerify(t *testing.T) {
	t.Parallel()
	h, err := password.HashWith("s3cret pässword", fast())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=1024,t=1,p=1$") {
		t.Errorf("unexpected PHC prefix: %s", h)
	}
	if ok, err := password.Verify("s3cret pässword", h); !ok || err != nil {
		t.Errorf("right password: got %v, %v", ok, err)
	}
	if ok, err := password.Verify("s3cret password", h); ok || err != nil {
		t.Errorf("wrong password: got %v, %v", ok, err)
	}
	h2, err := password.HashWith("s3cret pässword", fast())
	if err != nil {
		t.Fatal(err)
	}
	if h == h2 {
		t.Error("two hashes of one password must differ (random salt)")
	}
}

func TestDefaultMatchesBun(t *testing.T) {
	t.Parallel()
	h, err := password.Hash("x")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=2,p=1$") {
		t.Errorf("default must match Bun.password.hash: %s", h)
	}
	if password.NeedsRehash(h, password.Default()) {
		t.Error("a default hash must not need a rehash")
	}
	if !password.NeedsRehash(h, fast()) {
		t.Error("changed params must need a rehash")
	}
}

// Output of `bun -e 'console.log(await Bun.password.hash("password"))'` (Bun's argon2id defaults,
// as template-typescript-back-end stores them): both services must verify each other's hashes.
func TestVerifiesReferenceHash(t *testing.T) {
	t.Parallel()
	const ref = "$argon2id$v=19$m=65536,t=2,p=1$n/E79kfEVdSP+o0yDOq60Ec6vvaIgLJtF7SCx9KOKYE$7dBaGMx8euEZ4X9pL+RieD6ZYcOwV0sigVqKyV1KySs"
	ok, err := password.Verify("password", ref)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Error("Bun's argon2id hash did not verify")
	}
	if password.NeedsRehash(ref, password.Default()) {
		t.Error("Default() must equal Bun's parameters")
	}
}

func TestMalformed(t *testing.T) {
	t.Parallel()
	for _, h := range []string{
		"",
		"plain-text",
		"$argon2i$v=19$m=1024,t=1,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=16$m=1024,t=1,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=99999999,t=1,p=1$c2FsdHNhbHQ$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=1024,t=1,p=1$!!!$aGFzaGhhc2hoYXNoaGFzaA",
	} {
		if _, err := password.Verify("x", h); !errors.Is(err, password.ErrMalformedHash) {
			t.Errorf("Verify(%q): want ErrMalformedHash, got %v", h, err)
		}
	}
}
