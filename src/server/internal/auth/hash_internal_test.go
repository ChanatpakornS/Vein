package auth

import (
	"fmt"
	"strings"
	"testing"
)

func TestWasteVerifiesAgainstAFixedHashWithTheHashersParameters(t *testing.T) {
	h := Hasher{Memory: 72, Time: 1, Threads: 1}
	first := wasteHash(h)
	want := fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$", h.Memory, h.Time, h.Threads)
	if !strings.HasPrefix(first, want) {
		t.Fatalf("wasteHash = %q, want a hash made with %s", first, want)
	}
	if again := wasteHash(h); again != first {
		t.Errorf("wasteHash made a new hash (%q, then %q); want one made once", first, again)
	}
	other := Hasher{Memory: 80, Time: 1, Threads: 1}
	if got := wasteHash(other); !strings.Contains(got, "m=80,") {
		t.Errorf("wasteHash(%+v) = %q; want a hash of its own parameters", other, got)
	}
}
