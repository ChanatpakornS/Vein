package pdpa_test

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-67: DueOrgs lists an organisation with someone to anonymise, one with
// expired sign-ins to clear, and one with both, each once, and not one with
// neither. It looks a year and more ahead, so a person deactivated today
// has lapsed and a session expiring in an hour has expired a day before.
func TestAC67DueOrgsMergesLapsedAndExpiredOnce(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	start := time.Now()
	later := start.Add(400 * 24 * time.Hour)
	lapsed, expired, both, neither := newFixture(t, pool), newFixture(t, pool), newFixture(t, pool), newFixture(t, pool)
	lapsed.deactivate(t, lapsed.ann)
	both.deactivate(t, both.ann)
	expired.session(t, start.Add(time.Hour))
	both.session(t, start.Add(time.Hour))
	both.linkRequest(t, both.session(t, later.Add(time.Hour)), start.Add(time.Hour))
	neither.session(t, later.Add(time.Hour))

	orgs, err := pdpa.DueOrgs(ctx, pool, later)
	if err != nil {
		t.Fatal(err)
	}
	count := func(id string) int {
		n := 0
		for _, o := range orgs {
			if o == id {
				n++
			}
		}
		return n
	}
	t.Run("AC-67/DueOrgs lists the lapsed-only, expired-only and both organisations once each", func(t *testing.T) {
		for name, f := range map[string]fixture{"lapsed": lapsed, "expired": expired, "both": both} {
			if n := count(f.org.ID); n != 1 {
				t.Errorf("%s organisation listed %d times, want once", name, n)
			}
		}
	})
	t.Run("AC-67/DueOrgs leaves out an organisation with nothing due", func(t *testing.T) {
		if n := count(neither.org.ID); n != 0 {
			t.Errorf("organisation with nothing due listed %d times, want 0", n)
		}
	})
	t.Run("AC-67/DueOrgs has no duplicate at all", func(t *testing.T) {
		sorted := slices.Clone(orgs)
		slices.Sort(sorted)
		if len(slices.Compact(sorted)) != len(orgs) {
			t.Errorf("DueOrgs has duplicates: %d IDs, %d distinct", len(orgs), len(slices.Compact(sorted)))
		}
	})
	t.Run("AC-67/SignInOrgs lists the expired organisations, not the lapsed-only one", func(t *testing.T) {
		ids, err := pdpa.SignInOrgs(ctx, pool, later)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(ids, expired.org.ID) || !slices.Contains(ids, both.org.ID) || slices.Contains(ids, lapsed.org.ID) {
			t.Errorf("SignInOrgs: expired %v, both %v, lapsed %v; want true, true, false", slices.Contains(ids, expired.org.ID),
				slices.Contains(ids, both.org.ID), slices.Contains(ids, lapsed.org.ID))
		}
	})
}

// AC-67: the round clears each organisation in its own transaction. With
// a row of the second organisation locked elsewhere, the first one's
// deletions are committed and visible while the second waits; once the
// lock goes, the second is cleared too. An invalid organisation ID in the
// list fails alone and is logged.
func TestAC67EachOrganisationIsClearedInItsOwnTransaction(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	now := time.Now()
	first, second := newFixture(t, pool), newFixture(t, pool)
	firstGone := first.session(t, now.Add(-48*time.Hour))
	firstLive := first.session(t, now.Add(time.Hour))
	secondGone := second.session(t, now.Add(-48*time.Hour))

	lock, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback(ctx) }()
	if _, err := lock.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", second.org.ID); err != nil {
		t.Fatal(err)
	}
	var locked int
	if err := lock.QueryRow(ctx, "SELECT count(*) FROM (SELECT 1 FROM sessions WHERE id = $1 FOR UPDATE) s", secondGone).
		Scan(&locked); err != nil || locked != 1 {
		t.Fatalf("lock the second organisation's session: %d, %v", locked, err)
	}

	var logs syncBuffer
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	due := func(context.Context, time.Time) ([]string, error) {
		return []string{first.org.ID, "not-an-organisation", second.org.ID}, nil
	}
	wait := pdpa.StartAnonymiser(rctx, pool, time.Hour, func() time.Time { return now }, due,
		slog.New(slog.NewTextHandler(&logs, nil)))
	deadline := time.Now().Add(5 * time.Second)
	for first.kept(t, "sessions", firstGone) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	t.Run("AC-67/the first organisation's deletion is committed while the second still waits", func(t *testing.T) {
		if first.kept(t, "sessions", firstGone) {
			t.Error("the first organisation's expired session is still there while the second is locked")
		}
		if !second.kept(t, "sessions", secondGone) {
			t.Error("the second organisation's locked session is already gone")
		}
	})
	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	for !strings.Contains(logs.String(), "pdpa: clear expired sign-ins") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	for !strings.Contains(logs.String(), "pdpa: cleared expired sign-ins") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	wait()
	t.Run("AC-67/once the lock goes the second organisation is cleared", func(t *testing.T) {
		if second.kept(t, "sessions", secondGone) {
			t.Error("the second organisation's expired session is kept")
		}
		if !first.kept(t, "sessions", firstLive) {
			t.Error("the first organisation's live session is deleted")
		}
	})
	t.Run("AC-67/the invalid organisation fails alone, logged, and the others' two deletions are counted", func(t *testing.T) {
		out := logs.String()
		if !strings.Contains(out, `msg="pdpa: clear expired sign-ins"`) || !strings.Contains(out, "not-an-organisation") {
			t.Errorf("logs = %q, want the failure logged naming the organisation", out)
		}
		if !strings.Contains(out, `msg="pdpa: cleared expired sign-ins" count=2`) {
			t.Errorf("logs = %q, want count=2", out)
		}
	})
}
