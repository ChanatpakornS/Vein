package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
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

// AC-09: sign-in looks the staff ID up in the organisation the transaction
// is scoped to even where row-level security does not apply, as for the
// schema owner: another organisation's person with that staff ID is not
// reached.
func TestAC09SignInLooksUpOnlyTheScopedOrganisation(t *testing.T) {
	pool := testdb.New(t)
	other := newFixture(t, pool, "B0042")
	code := other.invite(t, t0)
	scoped := newFixture(t, pool, "A0001")

	ctx := context.Background()
	tx, err := testdb.Admin(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", scoped.org.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.SignInWithCode(ctx, tx, fastHasher, "b0042", code, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("sign in to %s as another organisation's b0042: error = %v, want ErrInvalidCredentials", scoped.org.Name, err)
	}
}
