package auth_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-09 under concurrency: attempts on separate connections at once are
// counted one after another, so a one-time code signs in once and the lock is
// reached however the attempts interleave.

// signInResult is what one concurrent attempt returned.
type signInResult struct {
	s   auth.Session
	err error
}

// sessionsOf counts the sessions of person personID, as the owner sees them.
func sessionsOf(t *testing.T, personID string) int {
	t.Helper()
	var n int
	if err := testdb.Admin(t).QueryRow(context.Background(),
		"SELECT count(*) FROM sessions WHERE person_id = $1", personID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// credentialsOf returns failed_attempts and locked_until of person personID.
func credentialsOf(t *testing.T, personID string) (int, *time.Time) {
	t.Helper()
	var failed int
	var until *time.Time
	if err := testdb.Admin(t).QueryRow(context.Background(),
		"SELECT failed_attempts, locked_until FROM credentials WHERE person_id = $1", personID).Scan(&failed, &until); err != nil {
		t.Fatal(err)
	}
	return failed, until
}

// interleaved runs first in a transaction it leaves open, then second in
// another transaction on another connection, waits until second blocks on
// first's lock, commits first, and returns both results once second has
// returned and been committed, as the HTTP layer commits after a refusal.
func interleaved(t *testing.T, f fixture, first, second func(ctx context.Context, tx pgx.Tx) (auth.Session, error)) (signInResult, signInResult) {
	t.Helper()
	ctx := context.Background()
	tx1 := testdb.BeginInOrg(t, f.pool, f.org.ID, "")
	tx2 := testdb.BeginInOrg(t, f.pool, f.org.ID, "")
	pid1, pid2 := testdb.BackendPID(t, tx1), testdb.BackendPID(t, tx2)
	if pid1 == pid2 {
		t.Fatal("both transactions run on one connection")
	}
	var r1, r2 signInResult
	r1.s, r1.err = first(ctx, tx1)
	done := make(chan error, 1)
	go func() {
		s, err := second(ctx, tx2)
		r2 = signInResult{s, err}
		done <- err
	}()
	testdb.WaitUntilBlockedBy(t, f.pool, pid2, pid1, done)
	if err := tx1.Commit(ctx); err != nil {
		t.Fatalf("commit the first attempt: %v", err)
	}
	<-done
	if err := tx2.Commit(ctx); err != nil {
		t.Fatalf("commit the second attempt: %v", err)
	}
	return r1, r2
}

// atOnce starts n attempts together, each in its own transaction committed
// whatever the result, and returns their results.
func atOnce(t *testing.T, f fixture, n int, attempt func(ctx context.Context, tx pgx.Tx) (auth.Session, error)) []signInResult {
	t.Helper()
	ctx := context.Background()
	txs := make([]pgx.Tx, n)
	for i := range txs {
		txs[i] = testdb.BeginInOrg(t, f.pool, f.org.ID, "")
	}
	results := make([]signInResult, n)
	commitErrs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range txs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			s, err := attempt(ctx, txs[i])
			results[i] = signInResult{s, err}
			commitErrs[i] = txs[i].Commit(ctx)
		}()
	}
	close(start)
	wg.Wait()
	for i, err := range commitErrs {
		if err != nil {
			t.Fatalf("commit attempt %d: %v", i+1, err)
		}
	}
	return results
}

func TestAC09ConcurrentSignIn(t *testing.T) {
	pool := testdb.New(t)

	t.Run("AC-09/two sign-ins with one code at once on separate connections make exactly one session", func(t *testing.T) {
		f := newFixture(t, pool, "C0001")
		code := f.invite(t, t0)
		withCode := func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
			return auth.SignInWithCode(ctx, tx, fastHasher, f.staffID, code, t0.Add(time.Minute))
		}
		r1, r2 := interleaved(t, f, withCode, withCode)
		if r1.err != nil {
			t.Fatalf("the first sign-in with the code = %v, want a session", r1.err)
		}
		if !errors.Is(r2.err, auth.ErrInvalidCredentials) {
			t.Errorf("the second sign-in with the same code, waiting on the first = %v, want ErrInvalidCredentials", r2.err)
		}
		if n := sessionsOf(t, f.person.ID); n != 1 {
			t.Errorf("sessions after two sign-ins with one code = %d, want 1", n)
		}
		if _, err := f.lookup(t, r1.s.Token, t0.Add(time.Minute)); err != nil {
			t.Errorf("the winning session = %v, want it live", err)
		}
	})

	t.Run("AC-09/racing sign-ins with one code make exactly one session", func(t *testing.T) {
		for round := range 5 {
			f := newFixture(t, pool, "C01"+string(rune('0'+round))+"0")
			code := f.invite(t, t0)
			results := atOnce(t, f, 4, func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
				return auth.SignInWithCode(ctx, tx, fastHasher, f.staffID, code, t0.Add(time.Minute))
			})
			won := 0
			for i, r := range results {
				switch {
				case r.err == nil:
					won++
				case !errors.Is(r.err, auth.ErrInvalidCredentials):
					t.Errorf("round %d attempt %d = %v, want a session or ErrInvalidCredentials", round, i+1, r.err)
				}
			}
			if won != 1 {
				t.Errorf("round %d: %d of 4 racing sign-ins with one code succeeded, want exactly 1", round, won)
			}
			if n := sessionsOf(t, f.person.ID); n != 1 {
				t.Errorf("round %d: sessions = %d, want 1", round, n)
			}
		}
	})

	// passwordFixture is a person who set a password and then got
	// failedBefore wrong passwords, each committed.
	passwordFixture := func(t *testing.T, staffID string, failedBefore int) fixture {
		t.Helper()
		f := newFixture(t, pool, staffID)
		s, err := f.withCode(t, f.invite(t, t0), t0)
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.lookup(t, s.Token, t0)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.setPassword(t, p, "", staffID+"-right"); err != nil {
			t.Fatal(err)
		}
		for i := range failedBefore {
			if _, err := f.withPassword(t, "wrong-password", t0); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("setup wrong password %d = %v", i+1, err)
			}
		}
		if failed, until := credentialsOf(t, f.person.ID); failed != failedBefore || until != nil {
			t.Fatalf("setup: failed_attempts = %d, locked_until = %v; want %d, none", failed, until, failedBefore)
		}
		return f
	}
	wrong := func(f fixture) func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
		return func(ctx context.Context, tx pgx.Tx) (auth.Session, error) {
			return auth.SignIn(ctx, tx, fastHasher, f.staffID, "wrong-password", t0)
		}
	}
	assertLocked := func(t *testing.T, f fixture) {
		t.Helper()
		_, until := credentialsOf(t, f.person.ID)
		if until == nil || !until.Equal(t0.Add(auth.LockoutDuration)) {
			t.Errorf("locked_until = %v, want %v", until, t0.Add(auth.LockoutDuration))
		}
		var locked *auth.LockedError
		if _, err := f.withPassword(t, f.staffID+"-right", t0.Add(time.Minute)); !errors.As(err, &locked) {
			t.Errorf("the right password a minute later = %v, want a LockedError", err)
		}
	}

	t.Run("AC-09/two wrong passwords at once at nine failures reach the lock", func(t *testing.T) {
		f := passwordFixture(t, "C0002", auth.MaxFailedAttempts-1)
		r1, r2 := interleaved(t, f, wrong(f), wrong(f))
		if !errors.Is(r1.err, auth.ErrInvalidCredentials) {
			t.Errorf("the tenth wrong password = %v, want ErrInvalidCredentials", r1.err)
		}
		var locked *auth.LockedError
		if !errors.As(r2.err, &locked) || !locked.Until.Equal(t0.Add(auth.LockoutDuration)) {
			t.Errorf("the wrong password waiting on the tenth = %v, want a LockedError until %v", r2.err, t0.Add(auth.LockoutDuration))
		}
		assertLocked(t, f)
	})

	t.Run("AC-09/racing wrong passwords at nine failures reach the lock", func(t *testing.T) {
		f := passwordFixture(t, "C0003", auth.MaxFailedAttempts-1)
		results := atOnce(t, f, 2, wrong(f))
		for i, r := range results {
			var locked *auth.LockedError
			if !errors.Is(r.err, auth.ErrInvalidCredentials) && !errors.As(r.err, &locked) {
				t.Errorf("attempt %d = %v, want ErrInvalidCredentials or a LockedError", i+1, r.err)
			}
		}
		assertLocked(t, f)
	})

	// At eight failures, two wrong passwords counted one after the other
	// make ten; a lost update would leave nine and no lock.
	t.Run("AC-09/two wrong passwords at once at eight failures are both counted", func(t *testing.T) {
		f := passwordFixture(t, "C0004", auth.MaxFailedAttempts-2)
		r1, r2 := interleaved(t, f, wrong(f), wrong(f))
		if !errors.Is(r1.err, auth.ErrInvalidCredentials) || !errors.Is(r2.err, auth.ErrInvalidCredentials) {
			t.Errorf("the ninth and tenth wrong passwords = %v, %v; want ErrInvalidCredentials twice", r1.err, r2.err)
		}
		assertLocked(t, f)
	})
}

// AC-58: the same session token stored in two organisations finds each
// organisation's own person only, and signing out with another
// organisation's session ID ends nothing.
func TestAC58SessionsStayInsideTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	a := newFixture(t, pool, "S0001")
	b := newFixture(t, pool, "S0001")
	sA, err := a.withCode(t, a.invite(t, t0), t0)
	if err != nil {
		t.Fatal(err)
	}
	sB, err := b.withCode(t, b.invite(t, t0), t0)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("AC-58/a token stored in both organisations finds only the scoped one's person", func(t *testing.T) {
		hash, ok := auth.TokenHash(sA.Token)
		if !ok {
			t.Fatal("TokenHash of a new token failed")
		}
		// B gets a second session carrying A's token hash, as the owner.
		if _, err := testdb.Admin(t).Exec(context.Background(),
			"INSERT INTO sessions (org_id, person_id, token_hash, created_at, expires_at) VALUES ($1, $2, $3, $4, $5)",
			b.org.ID, b.person.ID, hash, t0, t0.Add(auth.SessionLifetime)); err != nil {
			t.Fatal(err)
		}
		pA, err := a.lookup(t, sA.Token, t0)
		if err != nil || pA.PersonID != a.person.ID {
			t.Errorf("Lookup in A = %+v, %v; want A's person", pA, err)
		}
		pB, err := b.lookup(t, sA.Token, t0)
		if err != nil || pB.PersonID != b.person.ID {
			t.Errorf("Lookup in B = %+v, %v; want B's person", pB, err)
		}
	})

	t.Run("AC-58/signing out with another organisation's session ID ends nothing", func(t *testing.T) {
		testdb.InOrg(t, pool, b.org.ID, func(tx pgx.Tx) error {
			return auth.SignOut(context.Background(), tx, sA.ID)
		})
		if _, err := a.lookup(t, sA.Token, t0); err != nil {
			t.Errorf("A's session after B signed out its ID = %v, want it live", err)
		}
		if _, err := b.lookup(t, sB.Token, t0); err != nil {
			t.Errorf("B's own session = %v, want it live", err)
		}
	})

	t.Run("AC-58/setting a password for another organisation's person changes nothing", func(t *testing.T) {
		pA, err := a.lookup(t, sA.Token, t0)
		if err != nil {
			t.Fatal(err)
		}
		err = testdb.InOrgRolledBack(t, pool, b.org.ID, func(tx pgx.Tx) error {
			return auth.SetPassword(context.Background(), tx, fastHasher, pA, "", "S0001-password", t0)
		})
		if !errors.Is(err, auth.ErrNoSession) {
			t.Errorf("SetPassword of A's principal in B = %v, want ErrNoSession", err)
		}
	})
}
