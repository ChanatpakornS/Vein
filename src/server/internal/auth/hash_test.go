package auth_test

import (
	"regexp"
	"strings"
	"testing"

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
