package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-05: EndSessions ends every session of a person, as deactivating them
// does, so reactivating them later brings none back.
func TestAC05EndSessionsEndsAPersonsSessions(t *testing.T) {
	f := newFixture(t, testdb.New(t), "A0001")
	s, err := f.withCode(t, f.invite(t, t0), t0)
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return auth.EndSessions(context.Background(), tx, f.person.ID)
	})
	if _, err := f.lookup(t, s.Token, t0); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup after EndSessions = %v, want ErrNoSession", err)
	}
}

// AC-05: a sign-in that starts while a deactivation is in flight waits for
// it and is refused once it commits, so it cannot leave a session behind for
// a later reactivation to bring back. Both ways of signing in are checked.
func TestAC05ASignInWaitsForADeactivationAndIsRefused(t *testing.T) {
	const password = "correct horse 1"
	for _, c := range []struct {
		name   string
		signIn func(f fixture, code string) func(ctx context.Context, tx pgx.Tx) (auth.Session, error)
	}{
		{"with a one-time code", func(f fixture, code string) func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
			return func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
				return auth.SignInWithCode(ctx, tx, fastHasher, f.staffID, code, t0)
			}
		}},
		{"with a password", func(f fixture, _ string) func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
			return func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
				return auth.SignIn(ctx, tx, fastHasher, f.staffID, password, t0)
			}
		}},
	} {
		t.Run("AC-05/"+c.name, func(t *testing.T) {
			f := newFixture(t, testdb.New(t), "A0001")
			s, err := f.withCode(t, f.invite(t, t0), t0)
			if err != nil {
				t.Fatal(err)
			}
			p, err := f.lookup(t, s.Token, t0)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.setPassword(t, p, "", password); err != nil {
				t.Fatal(err)
			}
			code := f.invite(t, t0)
			deactivate := func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
				if _, err := people.SetActive(ctx, tx, f.person.ID, false); err != nil {
					return auth.Session{}, err
				}
				return auth.Session{}, auth.EndSessions(ctx, tx, f.person.ID)
			}
			first, second := interleaved(t, f, deactivate, c.signIn(f, code))
			if first.err != nil {
				t.Fatalf("deactivate = %v", first.err)
			}
			if !errors.Is(second.err, auth.ErrInvalidCredentials) {
				t.Errorf("sign-in after the deactivation = %+v, %v; want ErrInvalidCredentials", second.s, second.err)
			}
			if n := sessionsOf(t, f.person.ID); n != 0 {
				t.Errorf("sessions after the deactivation = %d, want 0", n)
			}
		})
	}
}
