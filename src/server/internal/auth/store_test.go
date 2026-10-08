package auth_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

var t0 = time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)

// fixture is one organisation with one person in it.
type fixture struct {
	pool    *db.AppPool
	org     org.Org
	person  people.Person
	staffID string
}

func newFixture(t *testing.T, pool *db.AppPool, staffID string) fixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Hospital", Slug: "auth-" + randomHex(t, 6)})
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o, staffID: staffID}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		tr, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		f.person, err = people.Create(ctx, tx, people.NewPerson{
			StaffID: staffID, Name: "Ann", TrackID: tr.ID, RankID: tr.Ranks[0].ID, HomeUnitID: o.RootUnitID,
		})
		return err
	})
	return f
}

// invite commits a new code for the fixture's person and returns it.
func (f fixture) invite(t *testing.T, now time.Time) string {
	t.Helper()
	var code string
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		code, _, err = auth.Invite(context.Background(), tx, fastHasher, f.person.ID, now)
		return err
	})
	return code
}

// attempt runs sign-in in a transaction it commits whatever the result, as
// the HTTP layer does, so failed attempts are counted.
func (f fixture) attempt(t *testing.T, signIn func(ctx context.Context, tx pgx.Tx) (auth.Session, error)) (auth.Session, error) {
	t.Helper()
	var s auth.Session
	var result error
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		s, result = signIn(context.Background(), tx)
		return nil
	})
	return s, result
}

func (f fixture) withCode(t *testing.T, code string, now time.Time) (auth.Session, error) {
	t.Helper()
	return f.attempt(t, func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
		return auth.SignInWithCode(ctx, tx, fastHasher, f.staffID, code, now)
	})
}

func (f fixture) withPassword(t *testing.T, password string, now time.Time) (auth.Session, error) {
	t.Helper()
	return f.attempt(t, func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
		return auth.SignIn(ctx, tx, fastHasher, f.staffID, password, now)
	})
}

func (f fixture) lookup(t *testing.T, token string, now time.Time) (auth.Principal, error) {
	t.Helper()
	var p auth.Principal
	err := testdb.InOrgRolledBack(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		p, err = auth.Lookup(context.Background(), tx, token, now)
		return err
	})
	return p, err
}

func (f fixture) setPassword(t *testing.T, p auth.Principal, current, password string) error {
	t.Helper()
	return f.setPasswordAt(t, p, current, password, t0)
}

// setPasswordAt runs SetPassword at now in a transaction it commits whatever
// the result, as the HTTP layer does, so a wrong current password is counted.
func (f fixture) setPasswordAt(t *testing.T, p auth.Principal, current, password string, now time.Time) error {
	t.Helper()
	var result error
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		result = auth.SetPassword(context.Background(), tx, fastHasher, p, current, password, now)
		return nil
	})
	return result
}

// AC-09: an invited person signs in with their staff ID and one-time code,
// then sets a password.
func TestAC09FirstSignIn(t *testing.T) {
	pool := testdb.New(t)

	t.Run("AC-09/the code signs the person in once, with no password yet", func(t *testing.T) {
		f := newFixture(t, pool, "N0001")
		code := f.invite(t, t0)
		s, err := f.withCode(t, code, t0.Add(time.Hour))
		if err != nil {
			t.Fatalf("SignInWithCode: %v", err)
		}
		p, err := f.lookup(t, s.Token, t0.Add(time.Hour))
		if err != nil || p.PersonID != f.person.ID || p.PasswordSet {
			t.Fatalf("Lookup = %+v, %v; want the person, with no password set", p, err)
		}
		if _, err := f.withCode(t, code, t0.Add(2*time.Hour)); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("second use of the code = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("AC-09/the code is typed in any case and grouping", func(t *testing.T) {
		f := newFixture(t, pool, "N0002")
		code := f.invite(t, t0)
		if _, err := f.withCode(t, " "+lower(code[:5])+" "+code[6:], t0); err != nil {
			t.Errorf("SignInWithCode with the code retyped = %v, want a session", err)
		}
	})

	t.Run("AC-09/the code no longer works after 72 hours", func(t *testing.T) {
		f := newFixture(t, pool, "N0003")
		code := f.invite(t, t0)
		if _, err := f.withCode(t, code, t0.Add(auth.CodeLifetime)); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("SignInWithCode at exactly 72 hours = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("AC-09/then the person sets a password and signs in with it", func(t *testing.T) {
		f := newFixture(t, pool, "N0004")
		s, err := f.withCode(t, f.invite(t, t0), t0)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := f.lookup(t, s.Token, t0)
		if err := f.setPassword(t, p, "", "short"); !errors.Is(err, auth.ErrPasswordTooShort) {
			t.Errorf("SetPassword(short) = %v, want ErrPasswordTooShort", err)
		}
		if err := f.setPassword(t, p, "", "N0004"+"xyz"); err != nil {
			t.Fatalf("SetPassword = %v", err)
		}
		if p, _ := f.lookup(t, s.Token, t0); !p.PasswordSet {
			t.Error("Lookup after SetPassword: PasswordSet = false")
		}
		if _, err := f.withPassword(t, "N0004xyz", t0); err != nil {
			t.Errorf("SignIn with the new password = %v", err)
		}
		if _, err := f.withPassword(t, "N0004xyZ", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("SignIn with a wrong password = %v, want ErrInvalidCredentials", err)
		}
		if err := f.setPassword(t, p, "wrong current", "another-password"); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("changing the password without the current one = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("AC-09/a new invite resets the password and ends every session", func(t *testing.T) {
		f := newFixture(t, pool, "N0005")
		s, _ := f.withCode(t, f.invite(t, t0), t0)
		p, _ := f.lookup(t, s.Token, t0)
		if err := f.setPassword(t, p, "", "first-password"); err != nil {
			t.Fatal(err)
		}
		if _, err := f.withCode(t, f.invite(t, t0), t0); err != nil {
			t.Fatal(err)
		}
		if _, err := f.lookup(t, s.Token, t0); !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("the old session after a new code = %v, want ErrNoSession", err)
		}
		if _, err := f.withPassword(t, "first-password", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("the old password after a new code = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("AC-09/ten wrong secrets lock sign-in for 15 minutes", func(t *testing.T) {
		f := newFixture(t, pool, "N0006")
		code := f.invite(t, t0)
		for i := range auth.MaxFailedAttempts {
			if _, err := f.withCode(t, "00000-00000", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("wrong code %d = %v, want ErrInvalidCredentials", i+1, err)
			}
		}
		_, err := f.withCode(t, code, t0.Add(time.Minute))
		var locked *auth.LockedError
		if !errors.As(err, &locked) || !locked.Until.Equal(t0.Add(auth.LockoutDuration)) {
			t.Fatalf("the right code while locked = %v, want a LockedError until %v", err, t0.Add(auth.LockoutDuration))
		}
		if _, err := f.withCode(t, code, t0.Add(auth.LockoutDuration)); err != nil {
			t.Errorf("the right code once the lock ends = %v, want a session", err)
		}
	})

	t.Run("AC-09/an unknown staff ID, an inactive person and no invite read alike", func(t *testing.T) {
		f := newFixture(t, pool, "N0007")
		code := f.invite(t, t0)
		unknown := f
		unknown.staffID = "N9999"
		if _, err := unknown.withCode(t, code, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("unknown staff ID = %v, want ErrInvalidCredentials", err)
		}
		uninvited := newFixture(t, pool, "N0008")
		if _, err := uninvited.withCode(t, code, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("a person never invited = %v, want ErrInvalidCredentials", err)
		}
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), "UPDATE persons SET active = false WHERE id = $1", f.person.ID)
			return err
		})
		if _, err := f.withCode(t, code, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("an inactive person = %v, want ErrInvalidCredentials", err)
		}
		var inviteErr error
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, _, inviteErr = auth.Invite(context.Background(), tx, fastHasher, f.person.ID, t0)
			return nil
		})
		if !errors.Is(inviteErr, auth.ErrInactive) {
			t.Errorf("inviting an inactive person = %v, want ErrInactive", inviteErr)
		}
	})

	// A secret longer than any password can be in bytes is never hashed, and
	// reads, and counts, exactly as a wrong password does.
	t.Run("AC-09/a secret too long to be a password reads and counts as a wrong one", func(t *testing.T) {
		f := newFixture(t, pool, "N0009")
		s, err := f.withCode(t, f.invite(t, t0), t0)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := f.lookup(t, s.Token, t0)
		if err := f.setPassword(t, p, "", "N0009-password"); err != nil {
			t.Fatal(err)
		}
		long := "N0009-password" + strings.Repeat("x", auth.MaxPasswordLength*4)
		for i := range auth.MaxFailedAttempts {
			if _, err := f.withPassword(t, long, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("over-long password %d = %v, want ErrInvalidCredentials", i+1, err)
			}
		}
		var locked *auth.LockedError
		if _, err := f.withPassword(t, "N0009-password", t0); !errors.As(err, &locked) {
			t.Errorf("the right password after ten over-long ones = %v, want a LockedError", err)
		}
		unknown := f
		unknown.staffID = "N9999"
		if _, err := unknown.withPassword(t, long, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("over-long password for an unknown staff ID = %v, want ErrInvalidCredentials", err)
		}
		if _, err := unknown.withCode(t, long, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("over-long code for an unknown staff ID = %v, want ErrInvalidCredentials", err)
		}
	})

	t.Run("AC-09/the longest password in bytes still signs in", func(t *testing.T) {
		f := newFixture(t, pool, "N0010")
		s, err := f.withCode(t, f.invite(t, t0), t0)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := f.lookup(t, s.Token, t0)
		longest := strings.Repeat("\U0001D11E", auth.MaxPasswordLength) // four bytes each
		if err := f.setPassword(t, p, "", longest); err != nil {
			t.Fatalf("SetPassword(%d bytes) = %v", len(longest), err)
		}
		if _, err := f.withPassword(t, longest, t0); err != nil {
			t.Errorf("SignIn with a %d-byte password = %v, want a session", len(longest), err)
		}
		if err := f.setPassword(t, p, longest+"x", "another-password"); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("SetPassword with an over-long current password = %v, want ErrInvalidCredentials", err)
		}
	})
}

func TestSessions(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool, "N0001")
	s, err := f.withCode(t, f.invite(t, t0), t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.lookup(t, s.Token, t0.Add(auth.SessionLifetime-time.Second)); err != nil {
		t.Errorf("Lookup just before the session ends = %v", err)
	}
	if _, err := f.lookup(t, s.Token, t0.Add(auth.SessionLifetime)); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup when the session ends = %v, want ErrNoSession", err)
	}
	if _, err := f.lookup(t, "not a token", t0); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup of junk = %v, want ErrNoSession", err)
	}
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return auth.SignOut(context.Background(), tx, s.ID)
	})
	if _, err := f.lookup(t, s.Token, t0); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("Lookup after sign-out = %v, want ErrNoSession", err)
	}
}

// AC-58: sessions and credentials belong to one organisation. The same staff
// ID in two organisations is two people, and a session of one is no session
// in the other.
func TestAC58SignInStaysInsideTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	a := newFixture(t, pool, "N0001")
	b := newFixture(t, pool, "N0001")
	codeA, codeB := a.invite(t, t0), b.invite(t, t0)

	t.Run("AC-58/one organisation's code does not sign in the other's person", func(t *testing.T) {
		crossed := b
		if _, err := crossed.withCode(t, codeA, t0); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("A's code in B = %v, want ErrInvalidCredentials", err)
		}
	})
	sA, err := a.withCode(t, codeA, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.withCode(t, codeB, t0); err != nil {
		t.Fatal(err)
	}
	t.Run("AC-58/a session of one organisation is no session in the other", func(t *testing.T) {
		if _, err := b.lookup(t, sA.Token, t0); !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("A's session token looked up in B = %v, want ErrNoSession", err)
		}
	})
	t.Run("AC-58/inviting another organisation's person is not found", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, b.org.ID, func(tx pgx.Tx) error {
			_, _, err := auth.Invite(context.Background(), tx, fastHasher, a.person.ID, t0)
			return err
		})
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Invite of A's person in B = %v, want ErrNotFound", err)
		}
	})
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
