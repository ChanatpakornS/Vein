package line_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

var t0 = time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)

// signedIn is an organisation with two people, each signed in.
type signedIn struct {
	org        org.Org
	ann, bee   people.Person
	annS, beeS auth.Session
}

func newSignedIn(t *testing.T, pool *db.AppPool) signedIn {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	s := signedIn{org: o}
	h := auth.Hasher{Memory: 64, Time: 1, Threads: 1}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		tr, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		for _, p := range []struct {
			to      *people.Person
			session *auth.Session
			staffID string
		}{{&s.ann, &s.annS, "N1"}, {&s.bee, &s.beeS, "N2"}} {
			if *p.to, err = people.Create(ctx, tx, people.NewPerson{StaffID: p.staffID, Name: p.staffID,
				TrackID: tr.ID, RankID: tr.Ranks[0].ID, HomeUnitID: o.RootUnitID}); err != nil {
				return err
			}
			code, _, err := auth.Invite(ctx, tx, h, p.to.ID, t0)
			if err != nil {
				return err
			}
			if *p.session, err = auth.SignInWithCode(ctx, tx, h, p.staffID, code, t0); err != nil {
				return err
			}
		}
		return nil
	})
	return s
}

func TestAC09ALinkNeedsConsentFromTheSameSession(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newSignedIn(t, pool)

	var state string
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		state, err = line.Begin(ctx, tx, s.ann.ID, s.annS.ID, t0)
		return err
	})

	claim := func(sessionID, state string, at time.Time) (line.Request, error) {
		var r line.Request
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			var err error
			r, err = line.Claim(ctx, tx, sessionID, state, at)
			return err
		})
		return r, err
	}
	t.Run("AC-09/the request records when the person consented", func(t *testing.T) {
		r, err := claim(s.annS.ID, state, t0.Add(time.Minute))
		if err != nil || r.PersonID != s.ann.ID || !r.ConsentedAt.Equal(t0) {
			t.Errorf("Claim = %+v, %v; want Ann, consented at %v", r, err, t0)
		}
	})
	for _, tc := range []struct {
		name      string
		sessionID string
		state     string
		at        time.Time
	}{
		{"AC-09/another session cannot use the state", s.beeS.ID, state, t0.Add(time.Minute)},
		{"AC-09/the state is good for ten minutes", s.annS.ID, state, t0.Add(line.RequestLifetime)},
		{"AC-09/an unknown state links nothing", s.annS.ID, "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", t0},
		{"AC-09/a malformed state links nothing", s.annS.ID, "not a state", t0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := claim(tc.sessionID, tc.state, tc.at); !errors.Is(err, line.ErrUnknownState) {
				t.Errorf("Claim = %v, want ErrUnknownState", err)
			}
		})
	}
	t.Run("AC-09/a state works once", func(t *testing.T) {
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := line.Claim(ctx, tx, s.annS.ID, state, t0.Add(time.Minute))
			return err
		})
		if _, err := claim(s.annS.ID, state, t0.Add(time.Minute)); !errors.Is(err, line.ErrUnknownState) {
			t.Errorf("second Claim = %v, want ErrUnknownState", err)
		}
	})
}

func TestAC09LinksAndUnlinks(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newSignedIn(t, pool)
	const annLINE = "U00000000000000000000000000000001"

	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		_, err := line.Link(ctx, tx, s.ann.ID, annLINE, t0, t0.Add(time.Minute))
		return err
	})
	t.Run("AC-09/the person is linked", func(t *testing.T) {
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			linked, err := line.Linked(ctx, tx, s.ann.ID)
			if err != nil || !linked {
				t.Errorf("Linked = %v, %v; want true", linked, err)
			}
			return nil
		})
	})
	t.Run("AC-09/one LINE account links one person of an organisation", func(t *testing.T) {
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := line.Link(ctx, tx, s.bee.ID, annLINE, t0, t0)
			return err
		})
		if !errors.Is(err, line.ErrAlreadyLinked) {
			t.Errorf("Link Bee to Ann's account = %v, want ErrAlreadyLinked", err)
		}
		testdb.NoDatabaseError(t, err)
	})
	t.Run("AC-58/another organisation may link the same LINE account to its own person", func(t *testing.T) {
		other := newSignedIn(t, pool)
		testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
			_, err := line.Link(ctx, tx, other.ann.ID, annLINE, t0, t0)
			return err
		})
	})
	t.Run("AC-58/linking another organisation's person is not found", func(t *testing.T) {
		other := newSignedIn(t, pool)
		err := testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := line.Link(ctx, tx, other.bee.ID, "U00000000000000000000000000000002", t0, t0)
			return err
		})
		if !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Link = %v, want ErrNotFound", err)
		}
	})
	t.Run("AC-09/unlinking removes the link once", func(t *testing.T) {
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			for i, want := range []bool{true, false} {
				removed, err := line.Unlink(ctx, tx, s.ann.ID)
				if err != nil || removed != want {
					t.Errorf("Unlink #%d = %v, %v; want %v", i+1, removed, err, want)
				}
			}
			return nil
		})
	})
}

// AC-09: a new start replaces the session's earlier request, so only the
// latest state is live.
func TestAC09OnlyTheLatestStateOfASessionIsLive(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newSignedIn(t, pool)

	var first, second, bees string
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if bees, err = line.Begin(ctx, tx, s.bee.ID, s.beeS.ID, t0); err != nil {
			return err
		}
		if first, err = line.Begin(ctx, tx, s.ann.ID, s.annS.ID, t0); err != nil {
			return err
		}
		second, err = line.Begin(ctx, tx, s.ann.ID, s.annS.ID, t0.Add(time.Minute))
		return err
	})
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM line_link_requests WHERE session_id = $1", s.annS.ID).Scan(&n); err != nil {
			return err
		}
		if n != 1 {
			t.Errorf("Ann's session has %d requests, want 1", n)
		}
		return nil
	})
	claim := func(sessionID, state string) error {
		return testdb.InOrgRolledBack(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, err := line.Claim(ctx, tx, sessionID, state, t0.Add(2*time.Minute))
			return err
		})
	}
	t.Run("AC-09/the earlier state is dead", func(t *testing.T) {
		if err := claim(s.annS.ID, first); !errors.Is(err, line.ErrUnknownState) {
			t.Errorf("Claim the first state = %v, want ErrUnknownState", err)
		}
	})
	t.Run("AC-09/the latest state works", func(t *testing.T) {
		if err := claim(s.annS.ID, second); err != nil {
			t.Errorf("Claim the latest state = %v", err)
		}
	})
	t.Run("AC-09/another session's request is untouched", func(t *testing.T) {
		if err := claim(s.beeS.ID, bees); err != nil {
			t.Errorf("Claim Bee's state = %v", err)
		}
	})
}

// AC-50: relinking reports the consent of the link it replaced, so the
// audit event can say a link was replaced.
func TestAC50LinkReportsTheConsentItReplaces(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newSignedIn(t, pool)
	link := func(userID string, consentedAt time.Time) time.Time {
		t.Helper()
		var prev time.Time
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			var err error
			prev, err = line.Link(ctx, tx, s.ann.ID, userID, consentedAt, consentedAt.Add(time.Minute))
			return err
		})
		return prev
	}
	t.Run("AC-50/a first link replaces nothing", func(t *testing.T) {
		if prev := link("U00000000000000000000000000000001", t0); !prev.IsZero() {
			t.Errorf("first Link replaced a consent of %v", prev)
		}
	})
	t.Run("AC-50/a relink reports the consent it replaced", func(t *testing.T) {
		if prev := link("U00000000000000000000000000000002", t0.Add(time.Hour)); !prev.Equal(t0) {
			t.Errorf("relink replaced a consent of %v, want %v", prev, t0)
		}
	})
}
