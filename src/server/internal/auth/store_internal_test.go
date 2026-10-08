package auth

import (
	"strings"
	"testing"
)

func TestHashableRefusesOnlySecretsLongerThanAnyPassword(t *testing.T) {
	longest := strings.Repeat("\U0001D11E", MaxPasswordLength) // four bytes each
	if got, ok := hashable(longest); !ok || got != longest {
		t.Errorf("hashable(%d bytes) = %d bytes, %v; want the secret, true", len(longest), len(got), ok)
	}
	if got, ok := hashable(longest + "x"); ok || got != "" {
		t.Errorf("hashable(%d bytes) = %d bytes, %v; want \"\", false", len(longest)+1, len(got), ok)
	}
	if got, ok := hashable(""); !ok || got != "" {
		t.Errorf("hashable(\"\") = %q, %v; want \"\", true", got, ok)
	}
}
