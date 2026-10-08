package auth_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
)

func TestCheckPassword(t *testing.T) {
	tests := []struct {
		name, password string
		want           error
	}{
		{"eight characters", "abcdefgh", nil},
		{"eight Thai characters", "รหัสผ่านดีๆ", nil},
		{"seven characters", "abcdefg", auth.ErrPasswordTooShort},
		{"128 characters", strings.Repeat("a", 128), nil},
		{"129 characters", strings.Repeat("a", 129), auth.ErrPasswordTooLong},
		{"the staff ID in another case", "n0001abc", auth.ErrPasswordIsStaffID},
		{"a NUL byte", "abcdefg\x00h", auth.ErrPasswordInvalid},
		{"invalid UTF-8", "abcdefg\xff", auth.ErrPasswordInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := auth.CheckPassword(tt.password, "N0001ABC"); !errors.Is(err, tt.want) {
				t.Errorf("CheckPassword = %v, want %v", err, tt.want)
			}
		})
	}
}

// AC-09: an invited person signs in the first time with a one-time code.
func TestAC09OneTimeCodes(t *testing.T) {
	t.Run("AC-09/a code is two groups of five symbols that are easy to read", func(t *testing.T) {
		seen := map[string]bool{}
		for range 200 {
			code, err := auth.NewCode()
			if err != nil {
				t.Fatal(err)
			}
			if !regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{5}-[0-9A-HJKMNP-TV-Z]{5}$`).MatchString(code) {
				t.Fatalf("NewCode = %q, want XXXXX-XXXXX in Crockford base 32", code)
			}
			if seen[code] {
				t.Fatalf("NewCode repeated %q", code)
			}
			seen[code] = true
		}
	})
	t.Run("AC-09/a code is read however it is typed", func(t *testing.T) {
		for _, typed := range []string{"7KQ2M-X9RTA", "7kq2mx9rta", " 7KQ2M X9RTA ", "7kq2m - x9rta"} {
			if got, ok := auth.NormalizeCode(typed); !ok || got != "7KQ2MX9RTA" {
				t.Errorf("NormalizeCode(%q) = %q, %v; want 7KQ2MX9RTA", typed, got, ok)
			}
		}
		if got, ok := auth.NormalizeCode("IL0O0-00000"); !ok || got != "1100000000" {
			t.Errorf("NormalizeCode reads I, L, O as %q, %v; want 1100000000", got, ok)
		}
	})
	t.Run("AC-09/anything else is not a code", func(t *testing.T) {
		for _, typed := range []string{"", "7KQ2M", "7KQ2M-X9RTAA", "7KQ2M-X9RTU", "๗KQ2M-X9RTA",
			"\u0131KQ2M-X9RTA", // dotless i, which upper-cases to I
			"7KQ2M-X9RT\u017f", // long s, which upper-cases to S
			"7\u212aQ2M-X9RTA", // Kelvin sign, which lower-cases to k
		} {
			if _, ok := auth.NormalizeCode(typed); ok {
				t.Errorf("NormalizeCode(%q) accepted it", typed)
			}
		}
	})
}

func TestTokens(t *testing.T) {
	token, hash, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 43 || len(hash) != 32 {
		t.Fatalf("NewToken = %d characters, %d-byte hash; want 43 and 32", len(token), len(hash))
	}
	got, ok := auth.TokenHash(token)
	if !ok || string(got) != string(hash) {
		t.Errorf("TokenHash(token) = %x, %v; want %x", got, ok, hash)
	}
	for _, junk := range []string{"", token[:42], token + "A", strings.Repeat("!", 43)} {
		if _, ok := auth.TokenHash(junk); ok {
			t.Errorf("TokenHash(%q) accepted it", junk)
		}
	}
}
