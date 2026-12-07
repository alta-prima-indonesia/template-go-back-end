// Package password hashes and verifies passwords with Argon2id
// (golang.org/x/crypto/argon2), in the PHC string format:
//
//	$argon2id$v=19$m=65536,t=2,p=1$<salt>$<hash>   (salt and hash: unpadded standard base64)
//
// The format and defaults match Bun.password.hash in template-typescript-back-end,
// so a hash written by either service verifies in the other.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Params are the Argon2id cost parameters.
type Params struct {
	Memory  uint32 // KiB
	Time    uint32 // iterations
	Threads uint8  // parallelism
	SaltLen uint32 // bytes
	KeyLen  uint32 // bytes
}

// Default is Bun.password's argon2id default (64 MiB, 2 iterations, 1 lane),
// with Bun's 32-byte salt and 32-byte key. One hash takes ~50-150 ms.
func Default() Params {
	return Params{Memory: 64 * 1024, Time: 2, Threads: 1, SaltLen: 32, KeyLen: 32}
}

// Upper bounds for parameters read from a stored hash, so a corrupt or hostile
// value cannot make Verify allocate gigabytes or spin for minutes.
const (
	maxMemory  = 1024 * 1024 // 1 GiB
	maxTime    = 16
	maxThreads = 64
	maxKeyLen  = 128
)

// ErrMalformedHash is returned by Verify for a value that is not an Argon2id PHC string.
var ErrMalformedHash = errors.New("password: malformed argon2id hash")

// Hash hashes plain with the Default parameters and a fresh random salt.
func Hash(plain string) (string, error) {
	return HashWith(plain, Default())
}

// HashWith hashes plain with p and a fresh random salt.
func HashWith(plain string, p Params) (string, error) {
	salt := make([]byte, p.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("password: read salt: %w", err)
	}
	key := argon2.IDKey([]byte(plain), salt, p.Time, p.Memory, p.Threads, p.KeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.Memory, p.Time, p.Threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Verify reports whether plain matches encoded, comparing in constant time.
// A wrong password is (false, nil); only a malformed hash returns an error.
func Verify(plain, encoded string) (bool, error) {
	p, salt, key, err := decode(encoded)
	if err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(plain), salt, p.Time, p.Memory, p.Threads, p.KeyLen)
	return subtle.ConstantTimeCompare(got, key) == 1, nil
}

// NeedsRehash reports whether encoded was made with parameters other than p,
// so a caller can store a fresh Hash after a successful Verify.
func NeedsRehash(encoded string, p Params) bool {
	got, salt, _, err := decode(encoded)
	if err != nil {
		return true
	}
	return got.Memory != p.Memory || got.Time != p.Time || got.Threads != p.Threads ||
		got.KeyLen != p.KeyLen || uint32(len(salt)) != p.SaltLen //nolint:gosec // G115: salt length is bounded by the decoded string
}

func decode(encoded string) (Params, []byte, []byte, error) {
	// "", "argon2id", "v=19", "m=..,t=..,p=..", salt, key
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return Params{}, nil, nil, ErrMalformedHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return Params{}, nil, nil, ErrMalformedHash
	}
	var p Params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil {
		return Params{}, nil, nil, ErrMalformedHash
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return Params{}, nil, nil, ErrMalformedHash
	}
	key, err := b64.DecodeString(parts[5])
	if err != nil {
		return Params{}, nil, nil, ErrMalformedHash
	}
	p.SaltLen, p.KeyLen = uint32(len(salt)), uint32(len(key)) //nolint:gosec // G115: lengths of a short decoded string
	if !p.inBounds() {
		return Params{}, nil, nil, ErrMalformedHash
	}
	return p, salt, key, nil
}

// inBounds reports parameters Verify is willing to run.
func (p Params) inBounds() bool {
	return p.Memory > 0 && p.Memory <= maxMemory &&
		p.Time > 0 && p.Time <= maxTime &&
		p.Threads > 0 && p.Threads <= maxThreads &&
		p.SaltLen >= 8 && p.KeyLen >= 16 && p.KeyLen <= maxKeyLen
}
