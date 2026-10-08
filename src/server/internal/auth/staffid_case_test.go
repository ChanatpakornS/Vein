package auth_test

import (
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-09: a person signs in with their staff ID typed in any case of A to Z,
// with their one-time code and then their password.
func TestAC09SignInIgnoresTheCaseOfTheStaffID(t *testing.T) {
	f := newFixture(t, testdb.New(t), "A0001")
	f.staffID = "a0001"
	s, err := f.withCode(t, f.invite(t, t0), t0)
	if err != nil {
		t.Fatalf("sign in as a0001 with A0001's code: %v", err)
	}
	p, err := f.lookup(t, s.Token, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.setPassword(t, p, "", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	f.staffID = "A0001"
	if _, err := f.withPassword(t, "correct horse battery", t0); err != nil {
		t.Errorf("sign in as A0001 with the password: %v", err)
	}
}
