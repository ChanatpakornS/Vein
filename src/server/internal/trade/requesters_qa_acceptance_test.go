package trade_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/pdpa"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qaReviewCounted reviews listingID at 00:00 on 1 November and returns the
// statements it read with what it returned.
func (f fixture) qaReviewCounted(t *testing.T, listingID string) (int, []trade.Reviewed) {
	t.Helper()
	n := 0
	var out []trade.Reviewed
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = trade.Review(ctx, countingTx{Tx: tx, reads: &n}, listingID, at(1, 0))
		return err
	})
	return n, out
}

// qaErase commits p as inactive and erased (AC-61), on Oli's behalf.
func (f fixture) qaErase(t *testing.T, p people.Person) {
	t.Helper()
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := people.SetActive(ctx, tx, p.ID, false); err != nil {
			return err
		}
		_, err := pdpa.Erase(ctx, tx, audit.Person(f.oli.ID), p.ID)
		return err
	})
}

// AC-74, with AC-29, AC-53 and AC-54: a review that reads the requesters at
// once still gives each live request its own requester and the results a
// check of that requester alone gives (pass, override, block), and still
// declines an inactive, an erased and a no longer eligible requester, the
// requesters after each decline named as before.
func TestAC74QAReviewNamesEachRequesterWithItsOwnOutcome(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Override, Limit: 11 * 60}})
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Block, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10) // 07:00 to 15:00 on the 10th
	f.shift(t, f.surgery, f.dee, f.afternoon, 9)      // 8 hours' rest: override
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	extra := f.staffOf(t, f.ward5b, "QA", 4) // gone, erased, moved, last
	gone, erased, moved, last := extra[0], extra[1], extra[2], extra[3]
	order := []people.Person{f.cat, gone, f.dee, erased, f.sam, moved, last}
	ids := map[string]string{}
	for _, p := range order {
		r, _, err := f.ask(t, p, l.ID)
		if err != nil {
			t.Fatalf("%s asks: %v", p.Name, err)
		}
		ids[p.ID] = r.ID
	}
	// Sam's night before, added after he asked, which a block would
	// refuse: 16 hours' duty.
	f.shift(t, f.surgery, f.sam, f.night, 9)
	live := []people.Person{f.cat, f.dee, f.sam, last}
	want := map[string]rules.Report{}
	for _, p := range live {
		want[p.ID] = f.qaCheck(t, shift, p.ID, l.ID)
	}
	f.deactivate(t, gone)
	f.qaErase(t, erased)
	// Moved to Ward 3A, outside Surgery: no longer eligible (AC-22).
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE memberships SET unit_id = $2 WHERE person_id = $1 AND is_home", moved.ID, f.ward3a.ID)
		return err
	})
	_, got := f.qaReviewCounted(t, l.ID)
	t.Run("AC-74/each live request comes with its own requester, in order", func(t *testing.T) {
		if len(got) != len(live) {
			t.Fatalf("Review = %d requests, want %d", len(got), len(live))
		}
		for i, x := range got {
			p := live[i]
			if x.Request.ID != ids[p.ID] || x.Request.RequesterID != p.ID || x.Requester.ID != p.ID || x.Requester.Name != p.Name {
				t.Errorf("request %d = %s by %+v, want %s by %s", i+1, x.Request.ID, x.Requester, ids[p.ID], p.Name)
			}
			if !x.Requester.Active || x.Requester.Erased {
				t.Errorf("request %d: requester %+v, want active and not erased", i+1, x.Requester)
			}
		}
	})
	t.Run("AC-74/each requester's outcome is a check of them alone: pass, override, block, pass", func(t *testing.T) {
		outcomes := []rules.Outcome{rules.Pass, rules.NeedOverride, rules.Blocked, rules.Pass}
		for i, x := range got {
			if i >= len(live) {
				break
			}
			if o := x.Report.Outcome(); o != outcomes[i] {
				t.Errorf("%s's outcome = %s, want %s", live[i].Name, o, outcomes[i])
			}
			if !reflect.DeepEqual(x.Report, want[live[i].ID]) {
				t.Errorf("%s's report = %+v, want the check alone's %+v", live[i].Name, x.Report, want[live[i].ID])
			}
		}
	})
	t.Run("AC-53/the inactive, erased and moved requesters are declined as before", func(t *testing.T) {
		for _, c := range []struct {
			p      people.Person
			reason string
		}{{gone, trade.DeclinedInactive}, {erased, trade.DeclinedInactive}, {moved, trade.DeclinedNotEligible}} {
			if state, reason := f.requestState(t, ids[c.p.ID]); state != trade.RequestDeclined || reason != c.reason {
				t.Errorf("%s's request = %s, %s; want declined, %s", c.p.Name, state, reason, c.reason)
			}
		}
	})
}

// AC-74 with AC-53: a requester declined during the review costs the same
// statements whether the listing has two requesters besides or eight.
func TestAC74QAAReviewWithADeclineIsAFixedNumberOfStatements(t *testing.T) {
	f := newFixture(t)
	review := func(prefix string, n int, day int) (int, []trade.Reviewed, []people.Person) {
		shift := f.shift(t, f.ward, f.ann, f.morning, day)
		l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		askers := f.staffOf(t, f.ward5b, prefix, n+1)
		for _, p := range askers {
			if _, _, err := f.ask(t, p, l.ID); err != nil {
				t.Fatalf("%s asks: %v", p.Name, err)
			}
		}
		f.deactivate(t, askers[1])
		reads, got := f.qaReviewCounted(t, l.ID)
		return reads, got, append(askers[:1:1], askers[2:]...)
	}
	two, gotTwo, liveTwo := review("QB", 2, 10)
	eight, gotEight, liveEight := review("QC", 8, 12)
	t.Run("AC-74/one decline among two requesters costs what it does among eight", func(t *testing.T) {
		if two != eight {
			t.Errorf("Review with a decline: 2 live in %d statements, 8 live in %d; want the same number", two, eight)
		}
	})
	t.Run("AC-74/the requesters left after the decline are named", func(t *testing.T) {
		for _, c := range []struct {
			got  []trade.Reviewed
			want []people.Person
		}{{gotTwo, liveTwo}, {gotEight, liveEight}} {
			if len(c.got) != len(c.want) {
				t.Errorf("Review = %d requests, want %d", len(c.got), len(c.want))
				continue
			}
			for i, x := range c.got {
				if x.Requester.ID != c.want[i].ID || x.Requester.Name != c.want[i].Name || x.Request.RequesterID != c.want[i].ID {
					t.Errorf("request %d by %+v, want %s", i+1, x.Requester, c.want[i].Name)
				}
			}
		}
	})
}
