// Package auth signs people in: the secrets they type, the one-time codes
// that invite them (AC-09), and the sessions that keep them signed in.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// Hasher hashes the secrets people type, passwords and one-time codes, with
// argon2id, and checks them. Its parameters go into every hash it makes, so
// Verify checks a hash made with other parameters too, and the parameters can
// be raised later without invalidating stored hashes.
type Hasher struct {
	Memory  uint32 // KiB
	Time    uint32 // passes
	Threads uint8
}

// DefaultHasher has the parameters OWASP's Password Storage Cheat Sheet gives
// for argon2id: 19 MiB of memory, two passes, one thread.
var DefaultHasher = Hasher{Memory: 19 * 1024, Time: 2, Threads: 1}

const (
	saltLen = 16
	keyLen  = 32

	// maxMemory and maxTime bound the parameters Verify reads from a stored
	// hash, and so the parameters Hash accepts.
	maxMemory = 1 << 20 // KiB
	maxTime   = 16
)

// errBadParameters reports a Hasher whose parameters argon2id cannot use.
var errBadParameters = errors.New("argon2id parameters out of range")

// errMalformedHash reports a stored hash Verify cannot read.
var errMalformedHash = errors.New("malformed argon2id hash")

var b64 = base64.RawStdEncoding

// Hash returns secret hashed with a new random salt, in the PHC string format
// $argon2id$v=19$m=<memory>,t=<time>,p=<threads>$<salt>$<key>.
func (h Hasher) Hash(secret string) (string, error) {
	if !h.valid() {
		return "", fmt.Errorf("hash: m=%d,t=%d,p=%d: %w", h.Memory, h.Time, h.Threads, errBadParameters)
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("hash: salt: %w", err)
	}
	return h.encode(secret, salt), nil
}

// encode hashes secret with salt and h's parameters, which must be valid, in
// the format Hash returns.
func (h Hasher) encode(secret string, salt []byte) string {
	key := argon2.IDKey([]byte(secret), salt, h.Time, h.Memory, h.Threads, keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, h.Memory, h.Time, h.Threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// Verify reports whether secret is the one encoded hashes, using the
// parameters encoded names. It compares in constant time. An encoded hash it
// cannot read returns an error, never true.
func (h Hasher) Verify(secret, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errMalformedHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errMalformedHash
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil ||
		!(Hasher{Memory: memory, Time: time, Threads: threads}).valid() {
		return false, errMalformedHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return false, errMalformedHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) < 16 {
		return false, errMalformedHash
	}
	got := argon2.IDKey([]byte(secret), salt, time, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// valid reports whether argon2id can use h's parameters and Verify will read
// them: one to maxTime passes, at least one thread, and from 8 KiB per thread
// to maxMemory of memory.
func (h Hasher) valid() bool {
	return h.Time > 0 && h.Time <= maxTime && h.Threads > 0 &&
		h.Memory >= 8*uint32(h.Threads) && h.Memory <= maxMemory
}

// Waste does the work of Verify with a wrong secret, for a sign-in whose
// staff ID names no one, so its answer comes no sooner than a wrong
// password's. It verifies secret against a fixed hash made once with h's
// parameters, or with DefaultHasher's if argon2id cannot use h's.
func (h Hasher) Waste(secret string) {
	_, _ = h.Verify(secret, wasteHash(h)) // the answer is thrown away; only the time matters
}

// wasteHashes holds the fixed hash Waste verifies against, one per parameter
// set, made the first time Waste runs with those parameters.
var wasteHashes sync.Map // Hasher -> string

// wasteHash returns the fixed hash Waste verifies against for h.
func wasteHash(h Hasher) string {
	if !h.valid() {
		h = DefaultHasher
	}
	if v, ok := wasteHashes.Load(h); ok {
		return v.(string)
	}
	// The salt need not be secret or random: no one's secret matches the hash.
	v, _ := wasteHashes.LoadOrStore(h, h.encode("no one's secret", make([]byte, saltLen)))
	return v.(string)
}
