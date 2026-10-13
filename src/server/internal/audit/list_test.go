package audit_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// actions returns the events' actions, in their order.
func actions(es []audit.Entry) []string {
	got := make([]string, len(es))
	for i, e := range es {
		got[i] = e.Action
	}
	return got
}

// AC-50: the viewer reads the events of the units it is given, newest
// first, those of the whole organisation only when asked, within a time
// range and an action, a page at a time; never another organisation's.
func TestAC50ListReadsTheEventsInScope(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o, ann := newOrgWithPerson(t, pool)
	other, bob := newOrgWithPerson(t, pool)
	var ward, ward5b org.Unit
	start := time.Now().Add(-time.Minute)
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		var err error
		if ward, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A"); err != nil {
			return err
		}
		if ward5b, err = org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5B"); err != nil {
			return err
		}
		return audit.RecordAll(ctx, tx, audit.Person(ann.ID), []audit.Event{
			{Action: "org.settings_changed", TargetType: "org", TargetID: o.ID, ScopeUnitID: o.RootUnitID},
			{Action: "listing.released", TargetType: "shift", TargetID: ward.ID, TargetLabel: "2026-11-10", ScopeUnitID: ward.ID},
			{Action: "listing.approved", TargetType: "shift", TargetID: ward.ID, TargetLabel: "2026-11-10", ScopeUnitID: ward.ID,
				After: map[string]string{"override": "true", "reason": "short-staffed"}},
			{Action: "shift.updated", TargetType: "shift", TargetID: ward5b.ID, ScopeUnitID: ward5b.ID},
			{Action: "org.created", TargetType: "org", TargetID: o.ID},
		})
	})
	testdb.InOrg(t, pool, other.ID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.Person(bob.ID), audit.Event{Action: "listing.released", TargetType: "shift",
			ScopeUnitID: other.RootUnitID})
	})
	end := time.Now().Add(time.Minute)
	list := func(t *testing.T, q audit.Query) []audit.Entry {
		t.Helper()
		var got []audit.Entry
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			var err error
			got, err = audit.List(ctx, tx, q)
			return err
		})
		return got
	}
	all := []string{o.RootUnitID, ward.ID, ward5b.ID}
	t.Run("AC-50/an Org Admin sees every event, newest first", func(t *testing.T) {
		got := list(t, audit.Query{Units: all, Unscoped: true, From: start, To: end, Limit: 10})
		want := []string{"org.created", "shift.updated", "listing.approved", "listing.released", "org.settings_changed"}
		if !slices.Equal(actions(got), want) {
			t.Errorf("events = %v, want %v", actions(got), want)
		}
	})
	t.Run("AC-50/an approver sees the events of their scope only", func(t *testing.T) {
		got := list(t, audit.Query{Units: []string{ward.ID}, From: start, To: end, Limit: 10})
		if !slices.Equal(actions(got), []string{"listing.approved", "listing.released"}) {
			t.Errorf("events = %v", actions(got))
		}
	})
	t.Run("AC-50/an override is shown with its reason, actor, target and time", func(t *testing.T) {
		got := list(t, audit.Query{Units: []string{ward.ID}, From: start, To: end, Action: "listing.approved", Limit: 10})
		if len(got) != 1 {
			t.Fatalf("events = %v", actions(got))
		}
		e := got[0]
		if e.ActorName != "Admin Ann" || e.ActorKind != audit.ActorPerson || e.TargetType != "shift" || e.TargetLabel != "2026-11-10" ||
			e.UnitID != ward.ID || e.After["override"] != "true" || e.After["reason"] != "short-staffed" || e.At.IsZero() {
			t.Errorf("event = %+v", e)
		}
	})
	t.Run("AC-50/an action's prefix reads its family", func(t *testing.T) {
		got := list(t, audit.Query{Units: all, Unscoped: true, From: start, To: end, Action: "listing", Limit: 10})
		if !slices.Equal(actions(got), []string{"listing.approved", "listing.released"}) {
			t.Errorf("events = %v", actions(got))
		}
	})
	t.Run("AC-50/pages follow on", func(t *testing.T) {
		first := list(t, audit.Query{Units: all, Unscoped: true, From: start, To: end, Limit: 2})
		next := list(t, audit.Query{Units: all, Unscoped: true, From: start, To: end, Limit: 2, Before: first[1].ID})
		if !slices.Equal(actions(first), []string{"org.created", "shift.updated"}) ||
			!slices.Equal(actions(next), []string{"listing.approved", "listing.released"}) {
			t.Errorf("pages = %v, %v", actions(first), actions(next))
		}
	})
	t.Run("AC-50/an action family is a literal prefix, _ no wildcard", func(t *testing.T) {
		// As a LIKE pattern, list_ng.% would match listing.approved.
		if got := list(t, audit.Query{Units: all, Unscoped: true, From: start, To: end, Action: "list_ng", Limit: 10}); len(got) != 0 {
			t.Errorf("events = %v, want none", actions(got))
		}
	})
	t.Run("AC-50/a page cursor outside the reader's scope reads nothing", func(t *testing.T) {
		var newer, unscoped string
		for _, e := range list(t, audit.Query{Units: all, Unscoped: true, From: start, To: end, Limit: 10}) {
			switch e.Action {
			case "shift.updated":
				newer = e.ID
			case "org.created":
				unscoped = e.ID
			}
		}
		// Both are newer than the ward's events, which a cursor that
		// ignored the scope would page on to.
		for _, before := range []string{newer, unscoped} {
			if got := list(t, audit.Query{Units: []string{ward.ID}, From: start, To: end, Before: before, Limit: 10}); len(got) != 0 {
				t.Errorf("before %s: events = %v, want none", before, actions(got))
			}
		}
		if got := list(t, audit.Query{Units: []string{ward.ID}, Unscoped: true, From: start, To: end, Before: unscoped, Limit: 10}); !slices.Equal(actions(got), []string{"listing.approved", "listing.released"}) {
			t.Errorf("before an organisation-wide event, read as unscoped: events = %v", actions(got))
		}
	})
	t.Run("AC-50/a time range leaves out the rest", func(t *testing.T) {
		if got := list(t, audit.Query{Units: all, Unscoped: true, From: end, To: end.Add(time.Hour), Limit: 10}); len(got) != 0 {
			t.Errorf("events = %v, want none", actions(got))
		}
	})
	t.Run("AC-58/another organisation's events are never read", func(t *testing.T) {
		got := list(t, audit.Query{Units: append(all, other.RootUnitID), Unscoped: true, From: start, To: end, Limit: 100})
		if len(got) != 5 {
			t.Errorf("events = %v, want this organisation's five", actions(got))
		}
	})
	t.Run("AC-50/a malformed query is refused", func(t *testing.T) {
		for _, q := range []audit.Query{
			{Units: all, From: start, To: end, Limit: 0},
			{Units: all, From: start, To: end, Limit: audit.MaxListed + 1},
			{Units: all, From: end, To: start, Limit: 10},
			{Units: all, From: start, To: end, Limit: 10, Action: "Listing"},
			{Units: all, From: start, To: end, Limit: 10, Before: "nope"},
			{Units: append([]string{"nope"}, all...), From: start, To: end, Limit: 10},
		} {
			testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
				if _, err := audit.List(ctx, tx, q); !errors.Is(err, audit.ErrInvalidQuery) {
					t.Errorf("List(%+v) = %v, want ErrInvalidQuery", q, err)
				}
				return nil
			})
		}
	})
}
