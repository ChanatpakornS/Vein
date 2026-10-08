package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// signedInWithPassword is a person who set password and then signed in with
// it, and the principal of that session.
func signedInWithPassword(t *testing.T, f fixture, password string) auth.Principal {
	t.Helper()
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
	s, err = f.withPassword(t, password, t0)
	if err != nil {
		t.Fatal(err)
	}
	if p, err = f.lookup(t, s.Token, t0); err != nil {
		t.Fatal(err)
	}
	return p
}

// AC-09: a session cannot be used to guess the password without limit, a
// locked sign-in answers no sooner than a wrong one, and a password is set
// only from a session that is still live.
func TestAC09SetPasswordGuards(t *testing.T) {
	pool := testdb.New(t)

	t.Run("AC-09/wrong current passwords count toward the lock with wrong sign-ins", func(t *testing.T) {
		f := newFixture(t, pool, "G0001")
		p := signedInWithPassword(t, f, "G0001-right")
		half := auth.MaxFailedAttempts / 2
		for i := range half {
			if _, err := f.withPassword(t, "wrong-password", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("wrong password %d = %v, want ErrInvalidCredentials", i+1, err)
			}
		}
		for i := range auth.MaxFailedAttempts - half {
			if err := f.setPassword(t, p, "wrong-current", "G0001-next"); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("wrong current password %d = %v, want ErrInvalidCredentials", i+1, err)
			}
		}
		var locked *auth.LockedError
		if _, err := f.withPassword(t, "G0001-right", t0); !errors.As(err, &locked) || !locked.Until.Equal(t0.Add(auth.LockoutDuration)) {
			t.Errorf("the right password after ten wrong ones = %v, want a LockedError until %v", err, t0.Add(auth.LockoutDuration))
		}
	})

	t.Run("AC-09/setting a password is refused while sign-in is locked", func(t *testing.T) {
		f := newFixture(t, pool, "G0002")
		p := signedInWithPassword(t, f, "G0002-right")
		for i := range auth.MaxFailedAttempts {
			if err := f.setPassword(t, p, "wrong-current", "G0002-next"); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("wrong current password %d = %v, want ErrInvalidCredentials", i+1, err)
			}
		}
		var locked *auth.LockedError
		if err := f.setPasswordAt(t, p, "G0002-right", "G0002-next", t0.Add(time.Minute)); !errors.As(err, &locked) {
			t.Fatalf("the right current password while locked = %v, want a LockedError", err)
		}
		if _, err := f.withPassword(t, "G0002-next", t0.Add(auth.LockoutDuration)); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("the password a locked SetPassword was given = %v, want ErrInvalidCredentials", err)
		}
		if err := f.setPasswordAt(t, p, "G0002-right", "G0002-next", t0.Add(auth.LockoutDuration)); err != nil {
			t.Errorf("the right current password once the lock ends = %v, want nil", err)
		}
	})

	t.Run("AC-09/a locked sign-in spends a hash like a wrong one", func(t *testing.T) {
		f := newFixture(t, pool, "G0003")
		code := f.invite(t, t0)
		for i := range auth.MaxFailedAttempts {
			if _, err := f.withCode(t, "00000-00000", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("wrong code %d = %v, want ErrInvalidCredentials", i+1, err)
			}
		}
		// Parameters no other test uses; ForgetWaste clears any earlier run.
		probes := map[string]auth.Hasher{
			"SignInWithCode": {Memory: 96, Time: 1, Threads: 1},
			"SignIn":         {Memory: 104, Time: 1, Threads: 1},
		}
		attempts := map[string]func(ctx context.Context, tx pgx.Tx, h auth.Hasher) (auth.Session, error){
			"SignInWithCode": func(ctx context.Context, tx pgx.Tx, h auth.Hasher) (auth.Session, error) {
				return auth.SignInWithCode(ctx, tx, h, f.staffID, code, t0)
			},
			"SignIn": func(ctx context.Context, tx pgx.Tx, h auth.Hasher) (auth.Session, error) {
				return auth.SignIn(ctx, tx, h, f.staffID, "any-password", t0)
			},
		}
		for name, h := range probes {
			auth.ForgetWaste(h)
			_, err := f.attempt(t, func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
				return attempts[name](ctx, tx, h)
			})
			var locked *auth.LockedError
			if !errors.As(err, &locked) {
				t.Fatalf("%s while locked = %v, want a LockedError", name, err)
			}
			if !auth.WasteRan(h) {
				t.Errorf("%s while locked returned without spending a hash", name)
			}
		}
	})

	t.Run("AC-09/an expired session cannot set a password", func(t *testing.T) {
		f := newFixture(t, pool, "G0004")
		s, err := f.withCode(t, f.invite(t, t0), t0)
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.lookup(t, s.Token, t0)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.setPasswordAt(t, p, "", "G0004-password", t0.Add(auth.SessionLifetime)); !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("SetPassword when the session has ended = %v, want ErrNoSession", err)
		}
	})

	t.Run("AC-09/a sign-in with a new code wins over a password set from the old session", func(t *testing.T) {
		f := newFixture(t, pool, "G0005")
		s, err := f.withCode(t, f.invite(t, t0), t0)
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.lookup(t, s.Token, t0)
		if err != nil {
			t.Fatal(err)
		}
		code := f.invite(t, t0)
		r1, r2 := interleaved(t, f,
			func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
				return auth.SignInWithCode(ctx, tx, fastHasher, f.staffID, code, t0)
			},
			func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
				return auth.Session{}, auth.SetPassword(ctx, tx, fastHasher, p, "", "G0005-password", t0)
			})
		if r1.err != nil {
			t.Fatalf("the sign-in with the new code = %v, want a session", r1.err)
		}
		if !errors.Is(r2.err, auth.ErrNoSession) {
			t.Errorf("SetPassword from the session the new code ended = %v, want ErrNoSession", r2.err)
		}
		if q, err := f.lookup(t, r1.s.Token, t0); err != nil || q.PasswordSet {
			t.Errorf("the new session = %+v, %v; want it live, with no password set", q, err)
		}
	})
}
