package auth_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
)

// fastHasher keeps the tests quick; the parameters travel in each hash.
var fastHasher = auth.Hasher{Memory: 64, Time: 1, Threads: 1}

func TestHasherHashesAndVerifies(t *testing.T) {
	encoded, err := fastHasher.Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^\$argon2id\$v=19\$m=64,t=1,p=1\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`).MatchString(encoded) {
		t.Errorf("Hash = %q, want a PHC argon2id string", encoded)
	}
	if strings.Contains(encoded, "correct horse") {
		t.Error("the hash contains the secret")
	}
	again, _ := fastHasher.Hash("correct horse")
	if again == encoded {
		t.Error("two hashes of one secret are equal; want a new salt each time")
	}
	for _, tt := range []struct {
		secret string
		want   bool
	}{{"correct horse", true}, {"correct horse ", false}, {"Correct horse", false}, {"", false}} {
		ok, err := auth.DefaultHasher.Verify(tt.secret, encoded) // the hash's own parameters apply
		if err != nil || ok != tt.want {
			t.Errorf("Verify(%q) = %v, %v; want %v", tt.secret, ok, err, tt.want)
		}
	}
}

func TestVerifyRefusesAHashItCannotRead(t *testing.T) {
	encoded, _ := fastHasher.Hash("secret")
	for _, bad := range []string{
		"",
		"plain",
		strings.Replace(encoded, "argon2id", "argon2i", 1),
		strings.Replace(encoded, "v=19", "v=16", 1),
		strings.Replace(encoded, "m=64", "m=0", 1),
		strings.Replace(encoded, "t=1", "t=99", 1),
		encoded[:strings.LastIndex(encoded, "$")] + "$!!",
	} {
		if ok, err := fastHasher.Verify("secret", bad); ok || err == nil {
			t.Errorf("Verify(%q) = %v, %v; want false and an error", bad, ok, err)
		}
	}
}

func TestHashRefusesParametersArgon2idCannotUse(t *testing.T) {
	for _, tt := range []struct {
		name string
		h    auth.Hasher
	}{
		{"zero time", auth.Hasher{Memory: 64, Time: 0, Threads: 1}},
		{"zero threads", auth.Hasher{Memory: 64, Time: 1, Threads: 0}},
		{"memory below eight KiB per thread", auth.Hasher{Memory: 15, Time: 1, Threads: 2}},
		{"zero value", auth.Hasher{}},
		{"more passes than Verify reads", auth.Hasher{Memory: 64, Time: 17, Threads: 1}},
		{"more memory than Verify reads", auth.Hasher{Memory: 1<<20 + 1, Time: 1, Threads: 1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if encoded, err := tt.h.Hash("secret"); err == nil {
				t.Errorf("Hash = %q, nil; want an error", encoded)
			}
			tt.h.Waste("secret") // must not panic
		})
	}
}

func TestWasteCostsAWrongPasswordsVerify(t *testing.T) {
	// A hasher heavier than fastHasher, so argon2id dominates the timing.
	h := auth.Hasher{Memory: 4 * 1024, Time: 2, Threads: 1}
	encoded, err := h.Hash("right password")
	if err != nil {
		t.Fatal(err)
	}
	h.Waste("warm up") // the first call may make the fixed hash
	minOf := func(f func()) time.Duration {
		best := time.Duration(1<<63 - 1)
		for range 5 {
			start := time.Now()
			f()
			if d := time.Since(start); d < best {
				best = d
			}
		}
		return best
	}
	verify := minOf(func() { _, _ = h.Verify("wrong password", encoded) })
	waste := minOf(func() { h.Waste("wrong password") })
	if waste < verify/2 || waste > verify*2 {
		t.Errorf("Waste took %v, Verify of a wrong password %v; want about the same", waste, verify)
	}
}
