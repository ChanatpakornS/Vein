package pdpa_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// decide adds a reassignment of the fixture's shift, decided by decider
// from holder to taker for reason.
func (f fixture) decide(t *testing.T, decider, holder, taker, reason string) {
	t.Helper()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `
			INSERT INTO trade_decisions (shift_id, outcome, decided_by, holder_id, taker_id, reason, results)
			VALUES ($1, 'reassigned', $2, $3, $4, $5, '[]')`, f.shift, decider, holder, taker, reason)
		return err
	})
}

// AC-61: the export holds the trade decisions the person took, gave or
// took a shift in, and the audit events about them as well as theirs.
func TestAC61TheExportHoldsTheDecisionsAndTheEventsAboutThePerson(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	f.decide(t, f.ann.ID, f.ben.ID, f.ben.ID, "Ann decided")
	f.decide(t, f.ben.ID, f.ann.ID, f.ben.ID, "Ben gave Ann's shift away")
	f.decide(t, f.ben.ID, f.ben.ID, f.ann.ID, "Ben gave Ann a shift")
	f.decide(t, f.ben.ID, f.ben.ID, f.ben.ID, "nothing of Ann's")
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Person(f.ben.ID), audit.Event{Action: "role.assigned", TargetType: "person",
			TargetID: f.ann.ID, TargetLabel: "Ann", ScopeUnitID: f.ward.ID})
	})
	var d pdpa.Data
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		d, err = pdpa.Export(ctx, tx, f.ann.ID, time.Now())
		return err
	})
	t.Run("AC-61/the decisions she took, gave or took a shift in", func(t *testing.T) {
		got := map[string]pdpa.DecisionData{}
		for _, x := range d.Decisions {
			got[x.Reason] = x
		}
		if len(d.Decisions) != 3 {
			t.Errorf("decisions = %+v, want 3", d.Decisions)
		}
		for reason, want := range map[string][3]bool{
			"Ann decided":               {true, false, false},
			"Ben gave Ann's shift away": {false, true, false},
			"Ben gave Ann a shift":      {false, false, true},
		} {
			x, ok := got[reason]
			if !ok || [3]bool{x.AsDecider, x.AsHolder, x.AsTaker} != want || x.Outcome != "reassigned" ||
				x.Date != "2026-11-12" || x.Unit != "Ward 5A" {
				t.Errorf("decision %q = %+v (found %v), want roles %v", reason, x, ok, want)
			}
		}
	})
	t.Run("AC-61/the events about her as well as hers", func(t *testing.T) {
		var mine, about int
		for _, a := range d.Actions {
			switch {
			case a.Action == "listing.released" && a.Made:
				mine++
			case a.Action == "role.assigned" && !a.Made && a.Target == "Ann":
				about++
			default:
				t.Errorf("unexpected action %+v", a)
			}
		}
		if mine != 1 || about != 1 {
			t.Errorf("actions = %+v, want her release and the role given her", d.Actions)
		}
	})
}

// AC-61: an erasure replaces the reasons the person wrote as a decider
// with a marker, as a reassignment must keep one, and leaves the reasons
// others wrote.
func TestAC61ErasureReplacesTheReasonsTheDeciderWrote(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	f.decide(t, f.ann.ID, f.ben.ID, f.ben.ID, "Ann decided")
	f.decide(t, f.ben.ID, f.ben.ID, f.ann.ID, "Ben gave Ann a shift")
	f.deactivate(t, f.ann)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		_, err := pdpa.Erase(context.Background(), tx, audit.Person(f.ben.ID), f.ann.ID)
		return err
	})
	if n := f.count(t, "SELECT count(*) FROM trade_decisions WHERE decided_by = $1 AND reason <> '"+pdpa.ErasedReason+"'"); n != 0 {
		t.Errorf("%d of her decisions keep her reason", n)
	}
	if n := f.count(t, "SELECT count(*) FROM trade_decisions WHERE decided_by = $1 AND reason = '"+pdpa.ErasedReason+"'"); n != 1 {
		t.Errorf("%d of her decisions are marked erased, want 1", n)
	}
	if n := f.count(t, "SELECT count(*) FROM trade_decisions WHERE taker_id = $1 AND reason = 'Ben gave Ann a shift'"); n != 1 {
		t.Errorf("Ben's reason has gone")
	}
}

// AC-61: an erasure updates the person's row before it deletes, so it
// waits for a transaction in flight telling them something, and deletes
// the notice that transaction commits.
func TestAC61AnErasureDeletesANoticeCommittedWhileItWaits(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	f.deactivate(t, f.ann)
	telling := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
	// A trade action that read her as active while she was tells her as
	// notice.About would; its foreign key key-share locks her row.
	if _, err := telling.Exec(ctx, "INSERT INTO notifications (person_id, kind, shift_id) VALUES ($1, $2, $3)",
		f.ann.ID, string(notice.KindTradeRequested), f.shift); err != nil {
		t.Fatal(err)
	}
	erasing := testdb.BeginInOrg(t, pool, f.org.ID, pgx.ReadCommitted)
	erasingPID, tellingPID := testdb.BackendPID(t, erasing), testdb.BackendPID(t, telling)
	done := make(chan error, 1)
	go func() {
		_, err := pdpa.Erase(ctx, erasing, audit.Person(f.ben.ID), f.ann.ID)
		if err == nil {
			err = erasing.Commit(ctx)
		}
		done <- err
	}()
	testdb.WaitUntilBlockedBy(t, pool, erasingPID, tellingPID, done)
	if err := telling.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, "SELECT count(*) FROM notifications WHERE person_id = $1"); n != 0 {
		t.Errorf("%d notices outlive the erasure", n)
	}
}

// AC-61: one person the anonymiser cannot erase does not stop it erasing
// the others, nor undo what it erased.
func TestAC61OneFailingErasureLeavesTheRunGoing(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	// Cat holds the staff ID Ann's erasure would give her.
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		var track, rank string
		if err := tx.QueryRow(ctx, "SELECT track_id::text, rank_id::text FROM persons WHERE id = $1", f.ann.ID).Scan(&track, &rank); err != nil {
			return err
		}
		_, err := people.Create(ctx, tx, people.NewPerson{StaffID: "erased-" + strings.ReplaceAll(f.ann.ID, "-", ""), Name: "Cat",
			TrackID: track, RankID: rank, HomeUnitID: f.ward.ID})
		return err
	})
	f.deactivate(t, f.ann)
	f.deactivate(t, f.ben)
	var n int
	var runErr error
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		n, runErr = pdpa.AnonymiseLapsed(ctx, tx, time.Now().AddDate(1, 0, 1))
		return nil
	})
	if n != 1 || runErr == nil || !strings.Contains(runErr.Error(), f.ann.ID) {
		t.Errorf("AnonymiseLapsed = %d, %v; want 1 and Ann's error", n, runErr)
	}
	var benErased, annErased bool
	var annCreds int
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT
			(SELECT erased_at IS NOT NULL FROM persons WHERE id = $1),
			(SELECT erased_at IS NOT NULL FROM persons WHERE id = $2),
			(SELECT count(*) FROM credentials WHERE person_id = $2)`, f.ben.ID, f.ann.ID).Scan(&benErased, &annErased, &annCreds)
	})
	if !benErased || annErased || annCreds != 1 {
		t.Errorf("Ben erased %v, Ann erased %v with %d credentials; want Ben erased and Ann whole", benErased, annErased, annCreds)
	}
}
