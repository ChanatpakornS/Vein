package auth_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-09 and AC-05: sign-in matches a staff ID ignoring the case of A to Z
// only, counts failed attempts once per person whatever case they were
// typed in, and never reaches another organisation's person.
func TestAC09QASignInStaffIDCase(t *testing.T) {
	pool := testdb.New(t)

	t.Run("AC-09/wrong secrets typed under different cases share one lockout", func(t *testing.T) {
		f := newFixture(t, pool, "QaLock1")
		code := f.invite(t, t0)
		variants := []string{"QALOCK1", "qalock1", "QaLock1", "qAlOcK1"}
		for i := range auth.MaxFailedAttempts {
			g := f
			g.staffID = variants[i%len(variants)]
			if _, err := g.withCode(t, "00000-00000", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("wrong code %d as %s = %v, want ErrInvalidCredentials", i+1, g.staffID, err)
			}
		}
		for _, id := range variants {
			g := f
			g.staffID = id
			var locked *auth.LockedError
			if _, err := g.withCode(t, code, t0.Add(time.Minute)); !errors.As(err, &locked) || !locked.Until.Equal(t0.Add(auth.LockoutDuration)) {
				t.Errorf("the right code as %s after ten wrong ones under mixed cases = %v, want a LockedError until %v", id, err, t0.Add(auth.LockoutDuration))
			}
		}
		g := f
		g.staffID = "qalock1"
		if _, err := g.withCode(t, code, t0.Add(auth.LockoutDuration)); err != nil {
			t.Errorf("the right code as qalock1 once the lock ends = %v, want a session", err)
		}
	})

	t.Run("AC-09/nine wrong secrets under one case and one under another lock", func(t *testing.T) {
		f := newFixture(t, pool, "QL2")
		s, err := f.withCode(t, f.invite(t, t0), t0)
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.lookup(t, s.Token, t0)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.setPassword(t, p, "", "QL2-correct-password"); err != nil {
			t.Fatal(err)
		}
		upper, lower := f, f
		upper.staffID, lower.staffID = "QL2", "ql2"
		for i := range auth.MaxFailedAttempts - 1 {
			if _, err := upper.withPassword(t, "wrong-password", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("wrong password %d as QL2 = %v", i+1, err)
			}
		}
		if _, err := lower.withPassword(t, "wrong-password", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("tenth wrong password as ql2 = %v", err)
		}
		var locked *auth.LockedError
		if _, err := upper.withPassword(t, "QL2-correct-password", t0); !errors.As(err, &locked) {
			t.Errorf("the right password as QL2 after nine wrong as QL2 and one as ql2 = %v, want a LockedError", err)
		}
	})

	t.Run("AC-09/letters outside A to Z are matched exactly", func(t *testing.T) {
		f := newFixture(t, pool, "É1")
		code := f.invite(t, t0)
		other := f
		other.staffID = "é1"
		if _, err := other.withCode(t, code, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("sign in as é1 with É1's code = %v, want ErrInvalidCredentials", err)
		}
		if _, err := f.withCode(t, code, t0); err != nil {
			t.Errorf("sign in as É1 = %v, want a session", err)
		}
	})

	t.Run("AC-09/a Thai staff ID with Latin letters signs in under another case", func(t *testing.T) {
		f := newFixture(t, pool, "ครูABC")
		code := f.invite(t, t0)
		f.staffID = "ครูabc"
		s, err := f.withCode(t, code, t0)
		if err != nil {
			t.Fatalf("sign in as ครูabc with ครูABC's code = %v", err)
		}
		if p, err := f.lookup(t, s.Token, t0); err != nil || p.PersonID != f.person.ID {
			t.Errorf("Lookup = %+v, %v; want ครูABC", p, err)
		}
	})

	t.Run("AC-09/a case variant in another organisation is another person", func(t *testing.T) {
		x := newFixture(t, pool, "QX1")
		y := newFixture(t, pool, "qx1")
		yCode := y.invite(t, t0)
		x.invite(t, t0)
		// Ten wrong codes for X's QX1 do not lock Y's qx1.
		for i := range auth.MaxFailedAttempts {
			if _, err := x.withCode(t, "00000-00000", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("wrong code %d in X = %v", i+1, err)
			}
		}
		// Signing in to Y as QX1 reaches Y's qx1, never X's QX1.
		y.staffID = "QX1"
		s, err := y.withCode(t, yCode, t0)
		if err != nil {
			t.Fatalf("sign in to Y as QX1 with qx1's code = %v, want a session", err)
		}
		if p, err := y.lookup(t, s.Token, t0); err != nil || p.PersonID != y.person.ID {
			t.Errorf("Lookup = %+v, %v; want Y's person %s", p, err, y.person.ID)
		}
	})
}
