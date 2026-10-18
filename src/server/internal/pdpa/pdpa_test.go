package pdpa_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fixture is Hospital → Ward 5A with Ann and Ben at home there. Ann holds
// Staff at the ward, has a password, LINE linked, a digest at 07:30, a
// morning shift on 12 November 2026 that she released with a reason, a
// notice about it, and an audit event she made. Ben is the Org Admin.
type fixture struct {
	pool     *db.AppPool
	org      org.Org
	ward     org.Unit
	ann, ben people.Person
	shift    string
	lineUser string
}

func newFixture(t *testing.T, pool *db.AppPool) fixture {
	t.Helper()
	ctx := context.Background()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	o, err := org.Create(ctx, pool, org.NewOrg{Name: "Hospital", Slug: fmt.Sprintf("pdpa-%x", b[:6])})
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o, lineUser: fmt.Sprintf("U%x", b)}
	now := time.Now()
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		if f.ward, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		add := func(staffID, name string) people.Person {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: staffID, Name: name,
				TrackID: nursing.ID, RankID: nursing.Ranks[0].ID, HomeUnitID: f.ward.ID})
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		f.ann, f.ben = add("N001", "Ann"), add("A001", "Ben")
		if _, err := rbac.Assign(ctx, tx, f.ann.ID, f.ward.ID, rbac.RoleRef{Builtin: rbac.Staff}); err != nil {
			return err
		}
		if _, err := rbac.Assign(ctx, tx, f.ben.ID, o.RootUnitID, rbac.RoleRef{Builtin: rbac.OrgAdmin}); err != nil {
			return err
		}
		if _, _, err := auth.Invite(ctx, tx, auth.Hasher{Memory: 64, Time: 1, Threads: 1}, f.ann.ID, now); err != nil {
			return err
		}
		if _, err := line.Link(ctx, tx, f.ann.ID, f.lineUser, now, now); err != nil {
			return err
		}
		if err := notice.Subscribe(ctx, tx, f.ann.ID, "07:30", now); err != nil {
			return err
		}
		st, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "Morning", Start: 7 * 60, Length: 8 * 60,
			Colour: "#ffd700", TrackID: nursing.ID})
		if err != nil {
			return err
		}
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		loc, err := roster.Location(o.TimeZone)
		if err != nil {
			return err
		}
		m := roster.Month{Year: 2026, Month: time.November}
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, m)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.ward.ID, Month: m, Loc: loc}, m.Date(12), st, f.ann, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		f.shift = added[0].ID
		if _, err := tx.Exec(ctx, "INSERT INTO listings (shift_id, kind, listed_by, reason, state) VALUES ($1, 'release', $2, $3, 'open')",
			f.shift, f.ann.ID, "my mother is in hospital"); err != nil {
			return err
		}
		if _, err := notice.About(ctx, tx, notice.KindTradeRequested, f.shift, []string{f.ann.ID}); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Person(f.ann.ID), audit.Event{Action: "listing.released", TargetType: "shift",
			TargetID: f.shift, TargetLabel: "Ward 5A 2026-11-12", ScopeUnitID: f.ward.ID})
	})
	return f
}

// deactivate commits Ann's deactivation.
func (f fixture) deactivate(t *testing.T, p people.Person) {
	t.Helper()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := people.SetActive(context.Background(), tx, p.ID, false)
		return err
	})
}

// count returns how many rows query, with Ann's ID, counts in the fixture's
// organisation.
func (f fixture) count(t *testing.T, query string) int {
	t.Helper()
	var n int
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), query, f.ann.ID).Scan(&n)
	})
	return n
}

// AC-61: a person's data is exported whole, without secrets.
func TestAC61APersonsDataIsExported(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	now := time.Now()
	var d pdpa.Data
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		d, err = pdpa.Export(context.Background(), tx, f.ann.ID, now)
		return err
	})
	p := d.Person
	if p.ID != f.ann.ID || p.StaffID != "N001" || p.Name != "Ann" || p.Track != "Nursing" || p.Rank != "RN" || !p.Active ||
		p.HasPassword || p.DeactivatedAt != nil || p.ErasedAt != nil {
		t.Errorf("person = %+v", p)
	}
	if len(d.Units) != 1 || d.Units[0] != (pdpa.UnitData{Name: "Ward 5A", Home: true}) {
		t.Errorf("units = %+v", d.Units)
	}
	if len(d.Roles) != 1 || d.Roles[0].Role != "staff" || d.Roles[0].Unit != "Ward 5A" {
		t.Errorf("roles = %+v", d.Roles)
	}
	if d.LINE == nil || d.LINE.UserID != f.lineUser {
		t.Errorf("LINE = %+v", d.LINE)
	}
	if d.Digest == nil || d.Digest.SendAt != "07:30" {
		t.Errorf("digest = %+v", d.Digest)
	}
	if len(d.Shifts) != 1 || d.Shifts[0].Date != "2026-11-12" || d.Shifts[0].Code != "ช" || !d.Shifts[0].Holds || !d.Shifts[0].Rostered {
		t.Errorf("shifts = %+v", d.Shifts)
	}
	if len(d.Listings) != 1 || d.Listings[0].Reason != "my mother is in hospital" || d.Listings[0].Kind != "release" {
		t.Errorf("listings = %+v", d.Listings)
	}
	if len(d.Requests) != 0 || len(d.Notices) != 1 || d.Notices[0].Kind != "trade.requested" {
		t.Errorf("requests = %+v, notices = %+v", d.Requests, d.Notices)
	}
	if len(d.Actions) != 1 || d.Actions[0].Action != "listing.released" {
		t.Errorf("actions = %+v", d.Actions)
	}
	t.Run("AC-61/a person of another organisation is not found", func(t *testing.T) {
		other := newFixture(t, pool)
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			if _, err := pdpa.Export(context.Background(), tx, other.ann.ID, now); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("err = %v, want not found", err)
			}
			return nil
		})
	})
}

// AC-61: an erasure deletes what is the person's alone and anonymises
// their row, keeping the names the audit log holds.
func TestAC61ErasingAPersonKeepsOnlyTheAuditLogsNames(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	t.Run("AC-61/an active person is not erased", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			if _, err := pdpa.Erase(ctx, tx, audit.Person(f.ben.ID), f.ann.ID); !errors.Is(err, pdpa.ErrStillActive) {
				t.Errorf("err = %v, want ErrStillActive", err)
			}
			return nil
		})
	})
	f.deactivate(t, f.ann)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		erased, err := pdpa.Erase(ctx, tx, audit.Person(f.ben.ID), f.ann.ID)
		if err != nil || !erased {
			t.Errorf("Erase = %v, %v; want true", erased, err)
		}
		return err
	})
	t.Run("AC-61/what was hers alone is gone", func(t *testing.T) {
		for _, table := range []string{"credentials", "sessions", "line_links", "line_link_requests", "digest_subscriptions",
			"role_assignments", "notifications"} {
			if n := f.count(t, "SELECT count(*) FROM "+table+" WHERE person_id = $1"); n != 0 {
				t.Errorf("%s has %d rows", table, n)
			}
		}
		// AC-65: her reason reads (erased), rather than going.
		if n := f.count(t, "SELECT count(*) FROM listings WHERE listed_by = $1 AND reason <> '"+pdpa.ErasedReason+"'"); n != 0 {
			t.Errorf("%d listings keep her reason", n)
		}
	})
	t.Run("AC-61/her row is anonymous and stays inactive", func(t *testing.T) {
		var p people.Person
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var err error
			p, err = people.Get(ctx, tx, f.ann.ID)
			return err
		})
		if p.Name != pdpa.ErasedName || p.StaffID == "N001" || p.Active || !p.Erased {
			t.Errorf("person = %+v", p)
		}
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			if _, err := people.SetActive(ctx, tx, f.ann.ID, true); !errors.Is(err, people.ErrErased) {
				t.Errorf("reactivating: err = %v, want ErrErased", err)
			}
			return nil
		})
		if n := f.count(t, "SELECT count(*) FROM shifts WHERE holder_id = $1"); n != 1 {
			t.Errorf("her shift has gone: %d", n)
		}
	})
	t.Run("AC-61/the audit log keeps her name, and records the erasure", func(t *testing.T) {
		if n := f.count(t, "SELECT count(*) FROM audit_events WHERE actor_person_id = $1 AND actor_name = 'Ann'"); n != 1 {
			t.Errorf("events naming Ann as actor = %d, want 1", n)
		}
		if n := f.count(t, "SELECT count(*) FROM audit_events WHERE action = 'person.erased' AND target_id = $1 AND target_label = 'Ann'"); n != 1 {
			t.Errorf("person.erased events = %d, want 1", n)
		}
	})
	t.Run("AC-61/erasing again changes nothing", func(t *testing.T) {
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			erased, err := pdpa.Erase(ctx, tx, audit.Person(f.ben.ID), f.ann.ID)
			if err != nil || erased {
				t.Errorf("Erase = %v, %v; want false", erased, err)
			}
			return err
		})
	})
}

// AC-61: Vein anonymises the staff deactivated a year ago, and no one
// sooner.
func TestAC61DeactivatedStaffAreAnonymisedAfterAYear(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	f.deactivate(t, f.ann)
	var at time.Time
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT deactivated_at FROM persons WHERE id = $1", f.ann.ID).Scan(&at)
	})
	if time.Since(at) > time.Minute {
		t.Fatalf("deactivated_at = %v, want about now", at)
	}
	for _, step := range []struct {
		name  string
		now   time.Time
		want  int
		lists bool
	}{
		{"AC-61/a day short of a year, no one", at.AddDate(1, 0, -1), 0, false},
		{"AC-61/a year on, Ann", at.AddDate(1, 0, 0), 1, true},
		{"AC-61/and once only", at.AddDate(1, 0, 1), 0, false},
	} {
		t.Run(step.name, func(t *testing.T) {
			orgs, err := pdpa.LapsedOrgs(ctx, pool, step.now)
			if err != nil {
				t.Fatal(err)
			}
			listed := false
			for _, id := range orgs {
				listed = listed || id == f.org.ID
			}
			if listed != step.lists {
				t.Errorf("LapsedOrgs lists the organisation: %v, want %v", listed, step.lists)
			}
			testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
				n, err := pdpa.AnonymiseLapsed(ctx, tx, step.now)
				if n != step.want {
					t.Errorf("anonymised %d, want %d", n, step.want)
				}
				return err
			})
		})
	}
	if n := f.count(t, "SELECT count(*) FROM audit_events WHERE action = 'person.erased' AND actor_kind = 'system' AND target_id = $1"); n != 1 {
		t.Errorf("Vein's person.erased events = %d, want 1", n)
	}
	t.Run("AC-61/reactivating clears the date", func(t *testing.T) {
		var deactivated, reactivated *time.Time
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			if _, err := people.SetActive(ctx, tx, f.ben.ID, false); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, "SELECT deactivated_at FROM persons WHERE id = $1", f.ben.ID).Scan(&deactivated); err != nil {
				return err
			}
			if _, err := people.SetActive(ctx, tx, f.ben.ID, true); err != nil {
				return err
			}
			return tx.QueryRow(ctx, "SELECT deactivated_at FROM persons WHERE id = $1", f.ben.ID).Scan(&reactivated)
		})
		if deactivated == nil || reactivated != nil {
			t.Errorf("deactivated_at = %v, then %v; want a time, then none", deactivated, reactivated)
		}
	})
}

// AC-61: the anonymiser serve runs erases a lapsed person, and carries on
// after a failure until it is stopped.
func TestAC61TheAnonymiserRunsUntilStopped(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	f.deactivate(t, f.ann)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	due := func(ctx context.Context, now time.Time) ([]string, error) {
		if calls.Add(1) == 1 {
			panic("first round fails")
		}
		return []string{f.org.ID}, nil
	}
	yearOn := func() time.Time { return time.Now().AddDate(1, 0, 1) }
	wait := pdpa.StartAnonymiser(ctx, pool, 10*time.Millisecond, yearOn, due,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	deadline := time.Now().Add(5 * time.Second)
	for f.count(t, "SELECT count(*) FROM persons WHERE id = $1 AND erased_at IS NOT NULL") == 0 {
		if time.Now().After(deadline) {
			t.Fatal("AC-61: the anonymiser did not erase Ann")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	wait()
}

// AC-61: one organisation's failure, partial or a panic, leaves what it
// erased and the other organisations' erasures committed.
func TestAC61AnonymiseOrgsCarriesOnPastAFailure(t *testing.T) {
	ctx := context.Background()
	yearOn := time.Now().AddDate(1, 0, 1)
	erased := func(t *testing.T, f fixture) bool {
		t.Helper()
		return f.count(t, "SELECT count(*) FROM persons WHERE id = $1 AND erased_at IS NOT NULL") == 1
	}
	t.Run("AC-61/a partial failure commits what was erased", func(t *testing.T) {
		pool := testdb.New(t)
		a, b := newFixture(t, pool), newFixture(t, pool)
		a.deactivate(t, a.ann)
		b.deactivate(t, b.ann)
		failure := errors.New("one person would not erase")
		var calls atomic.Int32
		pdpa.ReplaceAnonymiseLapsed(t, func(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
			n, err := pdpa.AnonymiseLapsed(ctx, tx, now)
			if err == nil && calls.Add(1) == 1 {
				err = failure
			}
			return n, err
		})
		n, err := pdpa.AnonymiseOrgs(ctx, pool, yearOn, []string{a.org.ID, b.org.ID})
		if n != 2 {
			t.Errorf("anonymised %d, want 2", n)
		}
		if !errors.Is(err, failure) || !strings.Contains(err.Error(), a.org.ID) {
			t.Errorf("error = %v, want the failure, naming organisation %s", err, a.org.ID)
		}
		if !erased(t, a) || !erased(t, b) {
			t.Errorf("erased: first organisation's Ann %v, second's %v; want both", erased(t, a), erased(t, b))
		}
	})
	t.Run("AC-61/a panic leaves the next organisation's erasures", func(t *testing.T) {
		pool := testdb.New(t)
		a, b := newFixture(t, pool), newFixture(t, pool)
		a.deactivate(t, a.ann)
		b.deactivate(t, b.ann)
		var calls atomic.Int32
		pdpa.ReplaceAnonymiseLapsed(t, func(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
			n, err := pdpa.AnonymiseLapsed(ctx, tx, now)
			if calls.Add(1) == 1 {
				panic("a broken organisation")
			}
			return n, err
		})
		n, err := pdpa.AnonymiseOrgs(ctx, pool, yearOn, []string{a.org.ID, b.org.ID})
		if n != 1 {
			t.Errorf("anonymised %d, want 1", n)
		}
		if err == nil || !strings.Contains(err.Error(), "panicked") || !strings.Contains(err.Error(), a.org.ID) {
			t.Errorf("error = %v, want the panic, naming organisation %s", err, a.org.ID)
		}
		if erased(t, a) || !erased(t, b) {
			t.Errorf("erased: panicking organisation's Ann %v, next's %v; want only the next's", erased(t, a), erased(t, b))
		}
	})
}

// AC-61: the anonymiser refuses an interval that is not positive, which
// would make its ticker panic, logs why, and runs no round.
func TestAC61StartAnonymiserRefusesANonPositiveInterval(t *testing.T) {
	for _, interval := range []time.Duration{0, -time.Second} {
		t.Run(fmt.Sprintf("AC-61/refuses %v", interval), func(t *testing.T) {
			var logs syncBuffer
			var calls atomic.Int32
			due := func(ctx context.Context, now time.Time) ([]string, error) {
				calls.Add(1)
				return nil, nil
			}
			wait := pdpa.StartAnonymiser(context.Background(), nil, interval, time.Now, due,
				slog.New(slog.NewTextHandler(&logs, nil)))
			stopped := make(chan struct{})
			go func() { wait(); close(stopped) }()
			select {
			case <-stopped:
			case <-time.After(5 * time.Second):
				t.Fatal("wait did not return for a refused interval")
			}
			if calls.Load() != 0 {
				t.Errorf("the anonymiser ran %d rounds, want none", calls.Load())
			}
			if out := logs.String(); !strings.Contains(out, "level=ERROR") || !strings.Contains(out, "interval") {
				t.Errorf("logs = %q, want an error about the interval", out)
			}
		})
	}
}

// AC-61: a shutdown in the middle of an organisation commits what that
// organisation erased, records the organisations it skips, and logs only
// the round's real failures.
func TestAC61AShutdownMidRoundKeepsItsErasures(t *testing.T) {
	yearOn := time.Now().AddDate(1, 0, 1)
	erased := func(t *testing.T, f fixture) bool {
		t.Helper()
		return f.count(t, "SELECT count(*) FROM persons WHERE id = $1 AND erased_at IS NOT NULL") == 1
	}
	t.Run("AC-61/a cancel in the middle of an organisation commits its erasures", func(t *testing.T) {
		pool := testdb.New(t)
		a, b := newFixture(t, pool), newFixture(t, pool)
		a.deactivate(t, a.ann)
		b.deactivate(t, b.ann)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		pdpa.ReplaceAnonymiseLapsed(t, func(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
			n, err := pdpa.AnonymiseLapsed(ctx, tx, now)
			cancel()
			return n, err
		})
		n, err := pdpa.AnonymiseOrgs(ctx, pool, yearOn, []string{a.org.ID, b.org.ID})
		if n != 1 {
			t.Errorf("anonymised %d, want 1", n)
		}
		if !erased(t, a) || erased(t, b) {
			t.Errorf("erased: first organisation's Ann %v, second's %v; want only the first's", erased(t, a), erased(t, b))
		}
		if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "stopped before organisation "+b.org.ID) {
			t.Errorf("error = %v, want it stopped before organisation %s", err, b.org.ID)
		}
	})
	t.Run("AC-61/an organisation that does not finish after a cancel is a failure", func(t *testing.T) {
		pool := testdb.New(t)
		a := newFixture(t, pool)
		a.deactivate(t, a.ann)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		pdpa.SetFinishFor(t, 50*time.Millisecond)
		pdpa.ReplaceAnonymiseLapsed(t, func(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
			n, err := pdpa.AnonymiseLapsed(ctx, tx, now)
			cancel()
			<-ctx.Done()
			return n, err
		})
		n, err := pdpa.AnonymiseOrgs(ctx, pool, yearOn, []string{a.org.ID})
		if n != 0 || erased(t, a) {
			t.Errorf("anonymised %d, Ann erased %v; want the unfinished organisation rolled back", n, erased(t, a))
		}
		if err == nil || errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "did not finish") ||
			!strings.Contains(err.Error(), a.org.ID) {
			t.Errorf("error = %v, want a failure to log, not a cancellation, naming organisation %s", err, a.org.ID)
		}
	})
	t.Run("AC-61/a round that overlaps shutdown logs its real failures", func(t *testing.T) {
		pool := testdb.New(t)
		a, b, c := newFixture(t, pool), newFixture(t, pool), newFixture(t, pool)
		for _, f := range []fixture{a, b, c} {
			f.deactivate(t, f.ann)
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		failure := errors.New("one organisation would not erase")
		var calls atomic.Int32
		pdpa.ReplaceAnonymiseLapsed(t, func(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
			if calls.Add(1) == 1 {
				return 0, failure
			}
			n, err := pdpa.AnonymiseLapsed(ctx, tx, now)
			cancel()
			return n, err
		})
		var logs syncBuffer
		due := func(ctx context.Context, now time.Time) ([]string, error) {
			return []string{a.org.ID, b.org.ID, c.org.ID}, nil
		}
		wait := pdpa.StartAnonymiser(ctx, pool, time.Hour, func() time.Time { return yearOn }, due,
			slog.New(slog.NewTextHandler(&logs, nil)))
		wait()
		out := logs.String()
		if !strings.Contains(out, "level=ERROR") || !strings.Contains(out, failure.Error()) {
			t.Errorf("logs = %q, want the first organisation's failure logged", out)
		}
		if strings.Contains(out, "context canceled") || strings.Contains(out, "stopped before") {
			t.Errorf("logs = %q, want the shutdown left out", out)
		}
		if !strings.Contains(out, "count=1") {
			t.Errorf("logs = %q, want the second organisation's erasure counted", out)
		}
		if erased(t, a) || !erased(t, b) || erased(t, c) {
			t.Errorf("erased: %v, %v, %v; want only the second organisation's Ann", erased(t, a), erased(t, b), erased(t, c))
		}
	})
}
