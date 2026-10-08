package auth_test

import (
	"crypto/sha256"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
)

// AC-09 acceptance: the secrets behind invite and first sign-in.
func TestAC09Secrets(t *testing.T) {
	t.Run("AC-09/the default hasher uses OWASP's argon2id parameters", func(t *testing.T) {
		if auth.DefaultHasher != (auth.Hasher{Memory: 19 * 1024, Time: 2, Threads: 1}) {
			t.Fatalf("DefaultHasher = %+v, want m=19456 KiB, t=2, p=1", auth.DefaultHasher)
		}
		encoded, err := auth.DefaultHasher.Hash("correct horse battery")
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`^\$argon2id\$v=19\$m=19456,t=2,p=1\$[A-Za-z0-9+/]{22}\$[A-Za-z0-9+/]{43}$`).MatchString(encoded) {
			t.Errorf("DefaultHasher.Hash = %q, want PHC argon2id with m=19456,t=2,p=1", encoded)
		}
		if ok, err := auth.DefaultHasher.Verify("correct horse battery", encoded); !ok || err != nil {
			t.Errorf("Verify(right) = %v, %v; want true", ok, err)
		}
		if ok, err := auth.DefaultHasher.Verify("correct horse batterY", encoded); ok || err != nil {
			t.Errorf("Verify(wrong) = %v, %v; want false, nil", ok, err)
		}
	})

	t.Run("AC-09/a hash with out-of-range parameters is refused, not run", func(t *testing.T) {
		encoded, _ := fastHasher.Hash("secret")
		for _, bad := range []string{
			strings.Replace(encoded, "p=1", "p=0", 1),
			strings.Replace(encoded, "p=1", "p=256", 1),
			strings.Replace(encoded, "t=1", "t=0", 1),
			strings.Replace(encoded, "m=64", "m=2097152", 1),
			encoded + "$extra",
		} {
			if ok, err := fastHasher.Verify("secret", bad); ok || err == nil {
				t.Errorf("Verify(%q) = %v, %v; want false and an error", bad, ok, err)
			}
		}
	})

	t.Run("AC-09/password length is counted in characters at both limits", func(t *testing.T) {
		for _, tt := range []struct {
			name, password string
			want           error
		}{
			{"7 Thai characters", strings.Repeat("ก", 7), auth.ErrPasswordTooShort},
			{"8 Thai characters", strings.Repeat("ก", 8), nil},
			{"128 Thai characters (384 bytes)", strings.Repeat("ก", 128), nil},
			{"129 Thai characters", strings.Repeat("ก", 129), auth.ErrPasswordTooLong},
			{"empty", "", auth.ErrPasswordTooShort},
			{"8 spaces, no composition rule", "        ", nil},
			{"the staff ID exactly", "N0001ABC", auth.ErrPasswordIsStaffID},
			{"the staff ID plus a character", "N0001ABCx", nil},
		} {
			if err := auth.CheckPassword(tt.password, "N0001ABC"); !errors.Is(err, tt.want) {
				t.Errorf("%s: CheckPassword = %v, want %v", tt.name, err, tt.want)
			}
		}
	})

	t.Run("AC-09/password errors never quote the password", func(t *testing.T) {
		for _, pw := range []string{"Qx7#pw", strings.Repeat("z", 129), "N0001ABC"} {
			if err := auth.CheckPassword(pw, "N0001ABC"); err == nil || strings.Contains(err.Error(), pw) {
				t.Errorf("CheckPassword(%q) = %v; want an error not quoting it", pw, err)
			}
		}
	})

	t.Run("AC-09/an issued code, hashed, verifies however the person types it", func(t *testing.T) {
		code, err := auth.NewCode()
		if err != nil {
			t.Fatal(err)
		}
		stored, ok := auth.NormalizeCode(code)
		if !ok || len(stored) != auth.CodeLength || stored != strings.ReplaceAll(code, "-", "") {
			t.Fatalf("NormalizeCode(NewCode() %q) = %q, %v", code, stored, ok)
		}
		encoded, err := fastHasher.Hash(stored)
		if err != nil {
			t.Fatal(err)
		}
		for _, typed := range []string{code, strings.ToLower(code), strings.ReplaceAll(code, "-", ""), " " + strings.ReplaceAll(strings.ToLower(code), "-", " ") + " "} {
			n, ok := auth.NormalizeCode(typed)
			if !ok {
				t.Errorf("NormalizeCode(%q) refused an issued code", typed)
				continue
			}
			if ok, err := fastHasher.Verify(n, encoded); !ok || err != nil {
				t.Errorf("Verify(normalized %q) = %v, %v; want true", typed, ok, err)
			}
		}
		other, _ := auth.NewCode()
		n, _ := auth.NormalizeCode(other)
		if n != stored {
			if ok, _ := fastHasher.Verify(n, encoded); ok {
				t.Error("another code verified against this code's hash")
			}
		}
	})

	t.Run("AC-09/issued codes never contain I, L, O or U", func(t *testing.T) {
		for range 500 {
			code, err := auth.NewCode()
			if err != nil {
				t.Fatal(err)
			}
			if strings.ContainsAny(code, "ILOUilou") {
				t.Fatalf("NewCode = %q contains a confusable symbol", code)
			}
		}
	})

	t.Run("AC-09/unknown staff ID costs about as much as a wrong password", func(t *testing.T) {
		encoded, err := auth.DefaultHasher.Hash("the real password")
		if err != nil {
			t.Fatal(err)
		}
		const runs = 5
		minOf := func(f func()) time.Duration {
			best := time.Duration(1<<63 - 1)
			for range runs {
				start := time.Now()
				f()
				if d := time.Since(start); d < best {
					best = d
				}
			}
			return best
		}
		verify := minOf(func() { _, _ = auth.DefaultHasher.Verify("a wrong password", encoded) })
		waste := minOf(func() { auth.DefaultHasher.Waste("a wrong password") })
		// Waste runs the same argon2id work as Verify; allow generous noise but
		// catch a Waste that skips the work (orders of magnitude faster).
		if waste < verify/2 {
			t.Errorf("Waste took %v, Verify %v; want Waste at least half of Verify", waste, verify)
		}
	})

	t.Run("AC-09/session tokens are 256-bit random and stored only as SHA-256", func(t *testing.T) {
		seen := map[string]bool{}
		for range 100 {
			token, hash, err := auth.NewToken()
			if err != nil {
				t.Fatal(err)
			}
			if seen[token] {
				t.Fatalf("NewToken repeated %q", token)
			}
			seen[token] = true
			if !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(token) {
				t.Fatalf("NewToken = %q, want 43 base64url characters", token)
			}
			sum := sha256.Sum256([]byte(token))
			if string(hash) != string(sum[:]) {
				t.Fatalf("NewToken hash is not SHA-256 of the token")
			}
			if strings.Contains(string(hash), token) {
				t.Fatal("the stored hash contains the token")
			}
		}
	})
}
