package trade_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// approve runs trade.Approve in a committed transaction, even when it is
// refused, as the API does to keep an expiry (AC-55).
func (f fixture) approve(t *testing.T, approver people.Person, listingID, requestID string, d trade.Decision,
	now time.Time) (trade.Listing, rules.Report, error) {
	t.Helper()
	var l trade.Listing
	var report rules.Report
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, report, refused = trade.Approve(ctx, tx, approver.ID, listingID, requestID, d, now)
		return nil
	})
	return l, report, refused
}

// reject runs trade.Reject in a committed transaction.
func (f fixture) reject(t *testing.T, approver people.Person, listingID, requestID, reason string) (trade.Listing, error) {
	t.Helper()
	var l trade.Listing
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, refused = trade.Reject(ctx, tx, approver.ID, listingID, requestID, reason, at(1, 4))
		return nil
	})
	return l, refused
}

// decision is a stored decision, as a test reads it.
type decision struct {
	outcome, decidedBy, holder, taker, reason string
	override                                  bool
	results                                   int
}

// decisions returns the decisions about shiftID, oldest first.
func (f fixture) decisions(t *testing.T, shiftID string) []decision {
	t.Helper()
	var out []decision
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT outcome, decided_by::text, coalesce(holder_id::text, ''), taker_id::text, coalesce(reason, ''), override,
			       jsonb_array_length(results)
			FROM trade_decisions WHERE shift_id = $1 ORDER BY decided_at, id`, shiftID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (decision, error) {
			var d decision
			err := row.Scan(&d.outcome, &d.decidedBy, &d.holder, &d.taker, &d.reason, &d.override, &d.results)
			return d, err
		})
		return err
	})
	return out
}

// picked releases holder's shift, has each of takers request it, and has
// the holder pick the first; it returns the listing and the requests.
func (f fixture) picked(t *testing.T, holder people.Person, shiftID string, takers ...people.Person) (trade.Listing, []trade.Request) {
	t.Helper()
	l, err := f.release(t, holder, shiftID, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	var requests []trade.Request
	for _, p := range takers {
		r, _, err := f.ask(t, p, l.ID)
		if err != nil {
			t.Fatalf("%s asks: %v", p.Name, err)
		}
		requests = append(requests, r)
	}
	if l, _, err = f.pick(t, holder, l.ID, requests[0].ID); err != nil {
		t.Fatal(err)
	}
	return l, requests
}

// holderOf returns the holder of shiftID and whether it was traded.
func (f fixture) holderOf(t *testing.T, shiftID string) (string, bool) {
	t.Helper()
	var s roster.Shift
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		s, err = roster.GetShift(ctx, tx, shiftID)
		return err
	})
	return s.HolderID, s.Traded
}

// AC-36 and AC-35: an approver approves the picked request: the taker
// holds the shift, the other requests are declined, the decision is kept
// with its rule results, and the taker's home approvers get an FYI.
func TestAC36AnApproverApprovesATrade(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat, f.dee)
	cat, dee := requests[0], requests[1]
	t.Run("AC-34/a party to the trade cannot decide it", func(t *testing.T) {
		for _, p := range []people.Person{f.ann, f.cat} {
			if _, _, err := f.approve(t, p, l.ID, cat.ID, trade.Decision{}, at(1, 4)); !errors.Is(err, trade.ErrConflict) {
				t.Errorf("%s approves = %v, want ErrConflict", p.Name, err)
			}
		}
	})
	t.Run("AC-36/only the picked request is approved", func(t *testing.T) {
		if _, _, err := f.approve(t, f.pat, l.ID, dee.ID, trade.Decision{}, at(1, 4)); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Approve(Dee) = %v, want ErrAlreadyDecided", err)
		}
	})
	t.Run("AC-36/a request of another listing is not found", func(t *testing.T) {
		other := f.shift(t, f.ward, f.ann, f.afternoon, 12)
		ol, err := f.release(t, f.ann, other, trade.Offer{}, at(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		eve, _, err := f.ask(t, f.dee, ol.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.approve(t, f.pat, l.ID, eve.ID, trade.Decision{}, at(1, 4)); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Approve(another listing's request) = %v, want db.ErrNotFound", err)
		}
	})
	var before roster.Shift
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		before, err = roster.GetShift(ctx, tx, shift)
		return err
	})
	got, report, err := f.approve(t, f.pat, l.ID, cat.ID, trade.Decision{}, at(1, 4))
	t.Run("AC-36/Pat approves: Cat holds the shift and the listing is approved", func(t *testing.T) {
		if err != nil || got.State != trade.Approved || got.PickedRequestID != cat.ID || report.Outcome() != rules.Pass {
			t.Fatalf("Approve = %+v, %s, %v", got, report.Outcome(), err)
		}
		if holder, traded := f.holderOf(t, shift); holder != f.cat.ID || !traded {
			t.Errorf("shift holder = %s, traded %v; want Cat, traded", holder, traded)
		}
	})
	t.Run("AC-15/the shift keeps its track, minimum rank and rostered holder", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			after, err := roster.GetShift(ctx, tx, shift)
			if err != nil || after.MinRankID != before.MinRankID || after.TrackID != before.TrackID ||
				after.RosteredHolderID != f.ann.ID {
				t.Errorf("shift after = %+v, %v; want the minimum rank, track and rostered holder of %+v", after, err, before)
			}
			return nil
		})
	})
	t.Run("AC-36/the other requests are declined, as taken", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			r, err := trade.GetRequest(ctx, tx, dee.ID)
			if err != nil || r.State != trade.RequestDeclined || r.Reason != trade.DeclinedTaken {
				t.Errorf("Dee's request = %+v, %v; want declined, listing_taken", r, err)
			}
			r, err = trade.GetRequest(ctx, tx, cat.ID)
			if err != nil || r.State != trade.RequestApproved {
				t.Errorf("Cat's request = %+v, %v; want approved", r, err)
			}
			return nil
		})
	})
	t.Run("AC-36/the decision is kept with its rule results", func(t *testing.T) {
		ds := f.decisions(t, shift)
		if len(ds) != 1 || ds[0].outcome != "approved" || ds[0].decidedBy != f.pat.ID || ds[0].holder != f.ann.ID ||
			ds[0].taker != f.cat.ID || ds[0].override || ds[0].results != len(report.Results) || ds[0].results == 0 {
			t.Errorf("decisions = %+v, want Pat's approval of Ann to Cat with %d results", ds, len(report.Results))
		}
		if acts := f.actions(t, shift); acts[len(acts)-1] != "listing.approved" {
			t.Errorf("audit = %v, want listing.approved last", acts)
		}
	})
	t.Run("AC-36/the parties are told", func(t *testing.T) {
		if !f.told(t, f.ann, notice.KindTradeApproved, shift) || !f.told(t, f.cat, notice.KindTradeApproved, shift) {
			t.Errorf("Ann and Cat should be told of the approval")
		}
		if !f.told(t, f.dee, notice.KindTradeDeclined, shift) {
			t.Errorf("Dee should be told her request was declined")
		}
	})
	t.Run("AC-35/Cat's home approvers get an FYI, the shift's do not", func(t *testing.T) {
		if !f.told(t, f.sam, notice.KindTradeFYI, shift) {
			t.Errorf("Sam, nearest approver of Cat's Ward 5B, got no FYI")
		}
		if f.told(t, f.pat, notice.KindTradeFYI, shift) {
			t.Errorf("Pat, the shift's approver, got an FYI")
		}
	})
	t.Run("AC-52/a second approval finds the listing decided", func(t *testing.T) {
		if _, _, err := f.approve(t, f.sam, l.ID, cat.ID, trade.Decision{}, at(1, 5)); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Approve = %v, want ErrAlreadyDecided", err)
		}
		if _, err := f.reject(t, f.sam, l.ID, cat.ID, ""); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Reject = %v, want ErrAlreadyDecided", err)
		}
	})
}

// AC-35: a taker from another unit sends an FYI to its approvers; a taker
// at home in the shift's own unit sends none.
func TestAC35NoFYIForATakerOfTheSameUnit(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward5b, f.cat, f.morning, 10)
	l, requests := f.picked(t, f.cat, shift, f.ann)
	if _, _, err := f.approve(t, f.sam, l.ID, requests[0].ID, trade.Decision{}, at(1, 4)); err != nil {
		t.Fatal(err)
	}
	// Ann is at home in Ward 5A, whose approver is Pat: Pat is told.
	if !f.told(t, f.pat, notice.KindTradeFYI, shift) {
		t.Errorf("AC-35: Pat, Ann's home approver, got no FYI")
	}
	shift2 := f.shift(t, f.ward, f.ann, f.morning, 11)
	l2, requests2 := f.picked(t, f.ann, shift2, f.pat)
	if _, _, err := f.approve(t, f.sam, l2.ID, requests2[0].ID, trade.Decision{}, at(1, 4)); err != nil {
		t.Fatal(err)
	}
	for _, p := range []people.Person{f.pat, f.sam, f.oli} {
		if f.told(t, p, notice.KindTradeFYI, shift2) {
			t.Errorf("AC-35: %s got an FYI for a taker of the shift's own unit", p.Name)
		}
	}
}

// AC-37 and AC-38: a check failing at Override needs an override, by
// someone with Rule Override, with a reason; one failing at Block cannot be
// approved at all.
func TestAC37AC38OverridesAndBlocks(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.shift(t, f.surgery, f.sam, f.night, 9) // 16 hours' duty if Sam takes the morning
	l, requests := f.picked(t, f.ann, shift, f.sam)
	sam := requests[0]
	for _, c := range []struct {
		name string
		d    trade.Decision
		want error
	}{
		{"AC-37/without an override", trade.Decision{}, trade.ErrOverrideRequired},
		{"AC-37/without the Rule Override permission", trade.Decision{Override: true, Reason: "short-staffed"}, trade.ErrOverrideNotAllowed},
		{"AC-37/without a reason", trade.Decision{Override: true, MayOverride: true, Reason: "  "}, trade.ErrReasonRequired},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, report, err := f.approve(t, f.pat, l.ID, sam.ID, c.d, at(1, 4))
			if !errors.Is(err, c.want) || report.Outcome() != rules.NeedOverride {
				t.Errorf("Approve = %s, %v; want override, %v", report.Outcome(), err, c.want)
			}
			if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
				t.Errorf("holder = %s, want Ann still", holder)
			}
		})
	}
	t.Run("AC-38/a check failing at Block refuses even an override", func(t *testing.T) {
		f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Block, Limit: 12 * 60}})
		_, report, err := f.approve(t, f.pat, l.ID, sam.ID, trade.Decision{Override: true, MayOverride: true, Reason: "x"}, at(1, 4))
		if !errors.Is(err, trade.ErrBlocked) || report.Outcome() != rules.Blocked {
			t.Errorf("Approve = %s, %v; want block, ErrBlocked", report.Outcome(), err)
		}
		if ds := f.decisions(t, shift); len(ds) != 0 {
			t.Errorf("decisions = %+v, want none", ds)
		}
		f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	})
	t.Run("AC-37/with all three the override approves, and is kept", func(t *testing.T) {
		got, _, err := f.approve(t, f.pat, l.ID, sam.ID,
			trade.Decision{Override: true, MayOverride: true, Reason: "short-staffed"}, at(1, 4))
		if err != nil || got.State != trade.Approved {
			t.Fatalf("Approve = %+v, %v", got, err)
		}
		ds := f.decisions(t, shift)
		if len(ds) != 1 || !ds[0].override || ds[0].reason != "short-staffed" {
			t.Errorf("decisions = %+v, want an override with its reason", ds)
		}
	})
}

// AC-39: an approver rejects the picked request: the listing is open
// again, the other requests stay, and the rejected person cannot ask again.
func TestAC39AnApproverRejectsATrade(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat, f.dee)
	cat, dee := requests[0], requests[1]
	t.Run("AC-34/a party to the trade cannot reject it", func(t *testing.T) {
		for _, p := range []people.Person{f.ann, f.cat} {
			if _, err := f.reject(t, p, l.ID, cat.ID, ""); !errors.Is(err, trade.ErrConflict) {
				t.Errorf("%s rejects = %v, want ErrConflict", p.Name, err)
			}
		}
	})
	t.Run("AC-39/only the picked request is rejected", func(t *testing.T) {
		if _, err := f.reject(t, f.pat, l.ID, dee.ID, ""); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Reject(Dee) = %v, want ErrAlreadyDecided", err)
		}
	})
	got, err := f.reject(t, f.pat, l.ID, cat.ID, "Cat is needed in 5B")
	t.Run("AC-39/the listing is open again and Dee's request stays", func(t *testing.T) {
		if err != nil || got.State != trade.Open || got.PickedRequestID != "" {
			t.Fatalf("Reject = %+v, %v", got, err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			r, err := trade.GetRequest(ctx, tx, cat.ID)
			if err != nil || r.State != trade.RequestRejected || r.Reason != "Cat is needed in 5B" {
				t.Errorf("Cat's request = %+v, %v; want rejected with the reason", r, err)
			}
			r, err = trade.GetRequest(ctx, tx, dee.ID)
			if err != nil || r.State != trade.RequestActive {
				t.Errorf("Dee's request = %+v, %v; want active", r, err)
			}
			stored, err := trade.Get(ctx, tx, l.ID)
			if err != nil || stored.State != trade.Open || stored.PickedRequestID != "" {
				t.Errorf("stored listing = %+v, %v; want open, no pick", stored, err)
			}
			return nil
		})
		if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
			t.Errorf("holder = %s, want Ann still", holder)
		}
	})
	t.Run("AC-39/Cat and Ann are told, and the decision is kept", func(t *testing.T) {
		if !f.told(t, f.cat, notice.KindTradeRejected, shift) || !f.told(t, f.ann, notice.KindTradeRejected, shift) {
			t.Errorf("Cat and Ann should be told")
		}
		if f.told(t, f.pat, notice.KindTradeRejected, shift) {
			t.Errorf("Pat, who rejected it, was told")
		}
		ds := f.decisions(t, shift)
		if len(ds) != 1 || ds[0].outcome != "rejected" || ds[0].reason != "Cat is needed in 5B" || ds[0].decidedBy != f.pat.ID ||
			ds[0].holder != f.ann.ID || ds[0].taker != f.cat.ID {
			t.Errorf("decisions = %+v", ds)
		}
		if acts := f.actions(t, shift); acts[len(acts)-1] != "listing.rejected" {
			t.Errorf("audit = %v, want listing.rejected last", acts)
		}
	})
	t.Run("AC-39/Cat cannot request the listing again", func(t *testing.T) {
		if _, _, err := f.ask(t, f.cat, l.ID); !errors.Is(err, trade.ErrRejectedBefore) {
			t.Errorf("ask = %v, want ErrRejectedBefore", err)
		}
	})
	t.Run("AC-39/an open listing has nothing to reject", func(t *testing.T) {
		if _, err := f.reject(t, f.pat, l.ID, dee.ID, ""); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Reject = %v, want ErrAlreadyDecided", err)
		}
	})
	t.Run("AC-39/a rejection without a reason is kept without one", func(t *testing.T) {
		if _, _, err := f.pick(t, f.ann, l.ID, dee.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.reject(t, f.pat, l.ID, dee.ID, "  "); err != nil {
			t.Fatalf("Reject = %v", err)
		}
		ds := f.decisions(t, shift)
		found := false
		for _, d := range ds {
			found = found || (d.taker == f.dee.ID && d.outcome == "rejected" && d.reason == "")
		}
		if len(ds) != 2 || !found {
			t.Errorf("decisions = %+v, want a rejection of Dee with no reason", ds)
		}
	})
}

// AC-55: a decision after the cutoff expires the listing instead.
func TestAC55ADecisionAfterTheCutoffExpiresTheListing(t *testing.T) {
	for _, c := range []struct {
		name   string
		decide func(t *testing.T, f fixture, l trade.Listing, r trade.Request, now time.Time) error
	}{
		{"approve", func(t *testing.T, f fixture, l trade.Listing, r trade.Request, now time.Time) error {
			_, _, err := f.approve(t, f.pat, l.ID, r.ID, trade.Decision{}, now)
			return err
		}},
		{"reject", func(t *testing.T, f fixture, l trade.Listing, r trade.Request, now time.Time) error {
			var err error
			f.in(t, func(ctx context.Context, tx pgx.Tx) error {
				_, err = trade.Reject(ctx, tx, f.pat.ID, l.ID, r.ID, "", now)
				return nil
			})
			return err
		}},
	} {
		t.Run("AC-55/"+c.name+" at the cutoff", func(t *testing.T) {
			f := newFixture(t)
			shift := f.shift(t, f.ward, f.ann, f.morning, 10)
			l, requests := f.picked(t, f.ann, shift, f.cat, f.dee)
			// The cutoff is 24 hours: 07:00 on the 9th.
			if err := c.decide(t, f, l, requests[0], at(9, 7)); !errors.Is(err, trade.ErrExpired) {
				t.Fatalf("decide = %v, want ErrExpired", err)
			}
			f.in(t, func(ctx context.Context, tx pgx.Tx) error {
				got, err := trade.Get(ctx, tx, l.ID)
				if err != nil || got.State != trade.Expired {
					t.Errorf("listing = %+v, %v; want expired", got, err)
				}
				for _, r := range requests {
					r, err := trade.GetRequest(ctx, tx, r.ID)
					if err != nil || r.State != trade.RequestDeclined || r.Reason != trade.DeclinedExpired {
						t.Errorf("request = %+v, %v; want declined, listing_expired", r, err)
					}
				}
				return nil
			})
			if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
				t.Errorf("holder = %s, want Ann still", holder)
			}
			if !f.told(t, f.ann, notice.KindTradeExpired, shift) {
				t.Errorf("Ann was not told the listing expired")
			}
			if ds := f.decisions(t, shift); len(ds) != 0 {
				t.Errorf("decisions = %+v, want none", ds)
			}
		})
	}
}

// AC-52: of two approvers approving at once, the first wins and the
// second finds the trade decided.
func TestAC52TwoApproversAtOnce(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat)
	err := f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Approve(ctx, tx, f.pat.ID, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
		return err
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Approve(ctx, tx, f.sam.ID, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
		return err
	})
	if !errors.Is(err, trade.ErrAlreadyDecided) {
		t.Errorf("AC-52: the second approval = %v, want ErrAlreadyDecided", err)
	}
	if ds := f.decisions(t, shift); len(ds) != 1 || ds[0].decidedBy != f.pat.ID {
		t.Errorf("AC-52: decisions = %+v, want Pat's only", ds)
	}
}

// AC-52: an approval and a rejection at once: the first wins.
func TestAC52AnApprovalAndARejectionAtOnce(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat)
	err := f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := trade.Reject(ctx, tx, f.sam.ID, l.ID, requests[0].ID, "", at(1, 4))
		return err
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Approve(ctx, tx, f.pat.ID, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
		return err
	})
	if !errors.Is(err, trade.ErrAlreadyDecided) {
		t.Errorf("AC-52: the approval after the rejection = %v, want ErrAlreadyDecided", err)
	}
	if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
		t.Errorf("AC-52: holder = %s, want Ann still", holder)
	}
}

// AC-52 and D20: Approve takes the shift's lock before the listing's, as
// Release does, so a transaction holding the shift that then takes the
// listing never deadlocks with it: the approval waits on the shift and
// holds no listing lock meanwhile.
func TestAC52ApproveLocksTheShiftBeforeTheListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat)
	ctx := context.Background()
	tx1 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	if _, err := roster.LockShift(ctx, tx1, shift); err != nil {
		t.Fatal(err)
	}
	tx2 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	pid, holder := testdb.BackendPID(t, tx2), testdb.BackendPID(t, tx1)
	done := make(chan error, 1)
	go func() {
		_, _, err := trade.Approve(ctx, tx2, f.pat.ID, l.ID, requests[0].ID, trade.Decision{}, at(1, 4))
		done <- err
	}()
	testdb.WaitUntilBlockedBy(t, f.pool, pid, holder, done)
	// The approval waits on the shift; the listing is free for tx1, as it
	// is for a Release that locked the shift first.
	if _, err := tx1.Exec(ctx, "SELECT 1 FROM listings WHERE id = $1 FOR UPDATE NOWAIT", l.ID); err != nil {
		t.Errorf("AC-52: tx1 cannot lock the listing while the approval waits: %v", err)
	}
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("AC-52: Approve = %v", err)
	}
	if err := tx2.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if holder, _ := f.holderOf(t, shift); holder != f.cat.ID {
		t.Errorf("holder = %s, want Cat", holder)
	}
}

// AC-32: a request of an open vacancy is approved straight away: there is
// no holder to pick.
func TestAC32AVacancyRequestIsApproved(t *testing.T) {
	f := newFixture(t)
	vacant, listing := f.vacancy(t, f.ward, f.ann, 20)
	cat, _, err := f.ask(t, f.cat, listing)
	if err != nil {
		t.Fatal(err)
	}
	dee, _, err := f.ask(t, f.dee, listing)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.reject(t, f.pat, listing, cat.ID, ""); !errors.Is(err, trade.ErrWrongKind) {
		t.Errorf("AC-32: Reject = %v, want ErrWrongKind", err)
	}
	if _, _, err := f.approve(t, f.cat, listing, cat.ID, trade.Decision{}, at(1, 4)); !errors.Is(err, trade.ErrConflict) {
		t.Errorf("AC-34: Cat approves her own request = %v, want ErrConflict", err)
	}
	got, _, err := f.approve(t, f.pat, listing, cat.ID, trade.Decision{}, at(1, 4))
	if err != nil || got.State != trade.Approved || got.PickedRequestID != cat.ID {
		t.Fatalf("AC-32: Approve = %+v, %v", got, err)
	}
	if holder, _ := f.holderOf(t, vacant); holder != f.cat.ID {
		t.Errorf("AC-32: holder = %s, want Cat", holder)
	}
	if ds := f.decisions(t, vacant); len(ds) != 1 || ds[0].holder != "" || ds[0].taker != f.cat.ID {
		t.Errorf("AC-32: decisions = %+v, want one with no holder", ds)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		r, err := trade.GetRequest(ctx, tx, dee.ID)
		if err != nil || r.State != trade.RequestDeclined || r.Reason != trade.DeclinedTaken {
			t.Errorf("AC-32: Dee's request = %+v, %v; want declined, listing_taken", r, err)
		}
		return nil
	})
	if !f.told(t, f.cat, notice.KindTradeApproved, vacant) {
		t.Errorf("AC-32: Cat was not told")
	}
}

// AC-53: an approval rechecks the picked request; a requester no longer
// active is declined, the listing is open again, and the approval is
// refused with ErrNotEligible.
func TestAC53AnApprovalRechecksThePick(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, requests := f.picked(t, f.ann, shift, f.cat)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := people.SetActive(ctx, tx, f.cat.ID, false)
		return err
	})
	if _, _, err := f.approve(t, f.pat, l.ID, requests[0].ID, trade.Decision{}, at(1, 4)); !errors.Is(err, trade.ErrNotEligible) {
		t.Fatalf("AC-53: Approve = %v, want ErrNotEligible", err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		got, err := trade.Get(ctx, tx, l.ID)
		if err != nil || got.State != trade.Open {
			t.Errorf("AC-53: listing = %+v, %v; want open", got, err)
		}
		return nil
	})
	if holder, _ := f.holderOf(t, shift); holder != f.ann.ID {
		t.Errorf("AC-53: holder = %s, want Ann still", holder)
	}
}

// A decision names the shift, listing and request it is about: one whose
// shift is not the listing's, or whose request is another listing's, is
// refused before it is written.
func TestWriteDecisionChecksItsParts(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	other := f.shift(t, f.ward, f.ann, f.morning, 11)
	l, requests := f.picked(t, f.ann, shift, f.cat)
	ol, oreqs := f.picked(t, f.ann, other, f.dee)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := roster.GetShift(ctx, tx, shift)
		if err != nil {
			return err
		}
		os, err := roster.GetShift(ctx, tx, other)
		if err != nil {
			return err
		}
		for _, c := range []struct {
			name string
			l    trade.Listing
			s    roster.Shift
			r    trade.Request
		}{
			{"another shift", l, os, requests[0]},
			{"another listing's request", l, s, oreqs[0]},
			{"another listing", ol, s, requests[0]},
		} {
			if err := trade.WriteDecision(ctx, tx, c.l, c.s, c.r, f.pat.ID, at(1, 4)); !errors.Is(err, trade.ErrMismatch) {
				t.Errorf("%s: WriteDecision = %v, want ErrMismatch", c.name, err)
			}
		}
		return nil
	})
	if ds := f.decisions(t, shift); len(ds) != 0 {
		t.Errorf("decisions = %+v, want none", ds)
	}
}
