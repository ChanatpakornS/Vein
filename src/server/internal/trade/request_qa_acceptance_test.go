package trade_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qaRequest reads request id.
func (f fixture) qaRequest(t *testing.T, id string) trade.Request {
	t.Helper()
	var r trade.Request
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		r, err = trade.GetRequest(ctx, tx, id)
		return err
	})
	return r
}

// qaListing reads listing id.
func (f fixture) qaListing(t *testing.T, id string) trade.Listing {
	t.Helper()
	var l trade.Listing
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		l, err = trade.Get(ctx, tx, id)
		return err
	})
	return l
}

// qaRequestCount returns how many requests listingID has from personID.
func (f fixture) qaRequestCount(t *testing.T, listingID, personID string) int {
	t.Helper()
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM trade_requests WHERE listing_id = $1 AND requester_id = $2",
			listingID, personID).Scan(&n)
	})
	return n
}

// qaOpenListing releases Ann's morning shift on day and returns the shift
// and the open listing.
func (f fixture) qaOpenListing(t *testing.T, day int) (string, trade.Listing) {
	t.Helper()
	shift := f.shift(t, f.ward, f.ann, f.morning, day)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	return shift, l
}

// AC-28: the refusals of a request leave nothing behind, and only an open
// listing takes one.
func TestAC28QARequestRefusals(t *testing.T) {
	f := newFixture(t)
	shift, l := f.qaOpenListing(t, 10)
	t.Run("AC-28/an inactive person cannot request, and nothing is written", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err := people.SetActive(ctx, tx, f.dee.ID, false)
			return err
		})
		if _, _, err := f.ask(t, f.dee, l.ID); !errors.Is(err, trade.ErrInactive) {
			t.Errorf("MakeRequest = %v, want ErrInactive", err)
		}
		if n := f.qaRequestCount(t, l.ID, f.dee.ID); n != 0 {
			t.Errorf("Dee has %d requests, want 0", n)
		}
	})
	t.Run("AC-41/a blocked request writes no request and tells the holder nothing", func(t *testing.T) {
		if _, _, err := f.ask(t, f.eve, l.ID); !errors.Is(err, trade.ErrBlocked) {
			t.Fatalf("MakeRequest = %v, want ErrBlocked", err)
		}
		if n := f.qaRequestCount(t, l.ID, f.eve.ID); n != 0 {
			t.Errorf("Eve has %d requests, want 0", n)
		}
		if n := f.qaCountTold(t, f.ann, notice.KindTradeRequested, shift); n != 0 {
			t.Errorf("Ann was told %d times of a refused request", n)
		}
	})
	t.Run("AC-28/a pending listing takes no new request", func(t *testing.T) {
		cat, _, err := f.ask(t, f.cat, l.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.pick(t, f.ann, l.ID, cat.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.ask(t, f.sam, l.ID); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("MakeRequest on a pending listing = %v, want ErrAlreadyDecided", err)
		}
	})
	t.Run("AC-28/a picked request is still live: a second one is refused", func(t *testing.T) {
		if _, _, err := f.ask(t, f.cat, l.ID); !errors.Is(err, trade.ErrAlreadyDecided) && !errors.Is(err, trade.ErrAlreadyRequested) {
			t.Errorf("MakeRequest = %v, want a refusal", err)
		}
	})
}

// AC-28 and AC-58: another organisation cannot request, withdraw or pick
// this organisation's listing; it reads as not found.
func TestAC28QAAnotherOrganisationsListingIsNotFound(t *testing.T) {
	f := newFixture(t)
	_, l := f.qaOpenListing(t, 10)
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	other, err := org.CreateOrg(context.Background(), f.pool, "Other")
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		t.Run("AC-28/another organisation's listing cannot be requested", func(t *testing.T) {
			if _, _, err := trade.MakeRequest(ctx, tx, f.dee.ID, l.ID, at(1, 0)); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("MakeRequest = %v, want db.ErrNotFound", err)
			}
		})
		t.Run("AC-28/another organisation's request cannot be withdrawn", func(t *testing.T) {
			if _, err := trade.Withdraw(ctx, tx, f.cat.ID, cat.ID, at(1, 1)); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Withdraw = %v, want db.ErrNotFound", err)
			}
		})
		t.Run("AC-29/another organisation's listing cannot be picked", func(t *testing.T) {
			if _, _, err := trade.Pick(ctx, tx, f.ann.ID, l.ID, cat.ID, at(1, 2)); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Pick = %v, want db.ErrNotFound", err)
			}
		})
		return nil
	})
	t.Run("AC-28/the listing and the request are untouched", func(t *testing.T) {
		if got := f.qaListing(t, l.ID); got.State != trade.Open {
			t.Errorf("listing = %s, want open", got.State)
		}
		if got := f.qaRequest(t, cat.ID); got.State != trade.RequestActive {
			t.Errorf("request = %s, want active", got.State)
		}
	})
}

// AC-28: a request can be withdrawn only before approval, and only by its
// requester.
func TestAC28QAWithdrawOnlyBeforeApproval(t *testing.T) {
	f := newFixture(t)
	_, l := f.qaOpenListing(t, 10)
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-28/an empty requester ID withdraws nothing", func(t *testing.T) {
		if _, err := f.withdraw(t, people.Person{}, cat.ID); !errors.Is(err, trade.ErrNotRequester) {
			t.Errorf("Withdraw = %v, want ErrNotRequester", err)
		}
	})
	t.Run("AC-28/the holder cannot withdraw the requester's request", func(t *testing.T) {
		if _, err := f.withdraw(t, f.ann, cat.ID); !errors.Is(err, trade.ErrNotRequester) {
			t.Errorf("Withdraw = %v, want ErrNotRequester", err)
		}
		if got := f.qaRequest(t, cat.ID); got.State != trade.RequestActive {
			t.Errorf("request = %s, want active", got.State)
		}
	})
	t.Run("AC-28/an approved request cannot be withdrawn", func(t *testing.T) {
		approved := f.tradeRaw(t, f.shift(t, f.ward, f.ann, f.morning, 12), f.cat.ID, trade.KindRelease, trade.Approved)
		var requestID string
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT id::text FROM trade_requests WHERE listing_id = $1", approved).Scan(&requestID)
		})
		before := f.qaRequest(t, requestID)
		if _, err := f.withdraw(t, f.cat, requestID); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Withdraw = %v, want ErrAlreadyDecided", err)
		}
		if got := f.qaRequest(t, requestID); got.State != before.State {
			t.Errorf("request = %s, want %s", got.State, before.State)
		}
		if got := f.qaListing(t, approved); got.State != trade.Approved {
			t.Errorf("listing = %s, want approved", got.State)
		}
	})
}

// AC-29: the refusals of a pick change nothing.
func TestAC29QAPickRefusals(t *testing.T) {
	f := newFixture(t)
	shift, l := f.qaOpenListing(t, 10)
	_, other := f.qaOpenListing(t, 12)
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	dee, _, err := f.ask(t, f.dee, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	onOther, _, err := f.ask(t, f.cat, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.withdraw(t, f.dee, dee.ID); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		holder  people.Person
		request string
		now     time.Time
		want    error
	}{
		{"AC-29/a request of another listing is not found", f.ann, onOther.ID, at(1, 2), db.ErrNotFound},
		{"AC-29/a withdrawn request cannot be picked", f.ann, dee.ID, at(1, 2), trade.ErrAlreadyDecided},
		{"AC-29/an empty holder ID picks nothing", people.Person{}, cat.ID, at(1, 2), trade.ErrNotHolder},
		{"AC-29/a pick after the cutoff is refused", f.ann, cat.ID, at(9, 7), trade.ErrCutoffPassed},
	} {
		t.Run(c.name, func(t *testing.T) {
			var err error
			f.in(t, func(ctx context.Context, tx pgx.Tx) error {
				_, _, err = trade.Pick(ctx, tx, c.holder.ID, l.ID, c.request, c.now)
				return nil
			})
			if !errors.Is(err, c.want) {
				t.Errorf("Pick = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-29/after the refusals the listing is open and Cat is untold", func(t *testing.T) {
		if got := f.qaListing(t, l.ID); got.State != trade.Open || got.PickedRequestID != "" {
			t.Errorf("listing = %+v, want open", got)
		}
		if got := f.qaRequest(t, cat.ID); got.State != trade.RequestActive {
			t.Errorf("Cat's request = %s, want active", got.State)
		}
		if f.told(t, f.cat, notice.KindTradePicked, shift) || f.told(t, f.pat, notice.KindTradePicked, shift) {
			t.Errorf("someone was told of a pick that was refused")
		}
	})
}

// AC-41 and AC-53 (decided default, question 2): a rule failing at Block on
// recheck refuses the pick but does not decline the request; it stays live
// with its result for the holder and the approver.
func TestAC41QABlockOnRecheckDoesNotDecline(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Warn, Limit: 11 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.shift(t, f.surgery, f.dee, f.afternoon, 9) // 8 hours' rest before the 10th's morning
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	dee, _, err := f.ask(t, f.dee, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 11 * 60}})
	t.Run("AC-41/Review shows Dee's request as blocked and keeps it live", func(t *testing.T) {
		got := f.review(t, l.ID)
		if len(got) != 1 || got[0].Request.ID != dee.ID || got[0].Report.Outcome() != rules.Blocked {
			t.Fatalf("Review = %+v, want Dee's request, blocked", got)
		}
		if r := f.qaRequest(t, dee.ID); r.State != trade.RequestActive {
			t.Errorf("request = %s, want active", r.State)
		}
		if f.told(t, f.dee, notice.KindTradeDeclined, shift) {
			t.Errorf("Dee was told of a decline")
		}
	})
	t.Run("AC-41/the blocked pick leaves the request active and the listing open", func(t *testing.T) {
		if _, _, err := f.pick(t, f.ann, l.ID, dee.ID); !errors.Is(err, trade.ErrBlocked) {
			t.Fatalf("Pick = %v, want ErrBlocked", err)
		}
		if r := f.qaRequest(t, dee.ID); r.State != trade.RequestActive {
			t.Errorf("request = %s, want active", r.State)
		}
		if got := f.qaListing(t, l.ID); got.State != trade.Open || got.PickedRequestID != "" {
			t.Errorf("listing = %+v, want open", got)
		}
	})
	t.Run("AC-41/Off is not checked: with rest off, the pick goes through", func(t *testing.T) {
		f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Off, Limit: 11 * 60}})
		got, report, err := f.pick(t, f.ann, l.ID, dee.ID)
		if err != nil || got.State != trade.Pending {
			t.Fatalf("Pick = %+v, %v", got, err)
		}
		for _, x := range report.Results {
			if x.Rule == rules.Rest && !x.Passed {
				t.Errorf("rest was checked while off: %+v", x)
			}
		}
	})
}

// AC-53: a raised minimum rank declines the request on its next check, with
// the reason; an audit row records it.
func TestAC53QARankChangeDeclinesWithTheReason(t *testing.T) {
	f := newFixture(t)
	shift, l := f.qaOpenListing(t, 10)
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	dee, _, err := f.ask(t, f.dee, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE persons SET rank_id = $2 WHERE id = $1", f.dee.ID, f.nursing.Ranks[1].ID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE shifts SET min_rank_id = $2 WHERE id = $1", shift, f.nursing.Ranks[1].ID)
		return err
	})
	got := f.review(t, l.ID)
	t.Run("AC-53/Cat, below the new minimum rank, is declined as not eligible", func(t *testing.T) {
		r := f.qaRequest(t, cat.ID)
		if r.State != trade.RequestDeclined || r.Reason != trade.DeclinedNotEligible || r.ClosedAt.IsZero() {
			t.Errorf("request = %+v, want declined, not_eligible, closed", r)
		}
		if !f.told(t, f.cat, notice.KindTradeDeclined, shift) {
			t.Errorf("Cat was not told")
		}
	})
	t.Run("AC-53/Dee, a Senior RN now, stays live", func(t *testing.T) {
		if len(got) != 1 || got[0].Request.ID != dee.ID {
			t.Errorf("Review = %+v, want Dee's request only", got)
		}
	})
	t.Run("AC-53/the decline is audited", func(t *testing.T) {
		found := false
		for _, a := range f.actions(t, shift) {
			if a == "request.declined" {
				found = true
			}
		}
		if !found {
			t.Errorf("actions = %v, want request.declined", f.actions(t, shift))
		}
	})
	t.Run("AC-53/a second review declines nothing more", func(t *testing.T) {
		if again := f.review(t, l.ID); len(again) != 1 {
			t.Errorf("Review = %+v, want Dee's request", again)
		}
		if n := f.qaCountTold(t, f.cat, notice.KindTradeDeclined, shift); n != 1 {
			t.Errorf("Cat was told %d times, want once", n)
		}
	})
}

// AC-53 and AC-54: a picked requester who is deactivated is declined on the
// next check, and the listing reopens with nothing picked.
func TestAC53QAInactivePickedRequesterReopensTheListing(t *testing.T) {
	f := newFixture(t)
	shift, l := f.qaOpenListing(t, 10)
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.pick(t, f.ann, l.ID, cat.ID); err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := people.SetActive(ctx, tx, f.cat.ID, false)
		return err
	})
	if got := f.review(t, l.ID); len(got) != 0 {
		t.Errorf("Review = %+v, want none", got)
	}
	t.Run("AC-53/Cat's picked request is declined as inactive, and the listing is open", func(t *testing.T) {
		if r := f.qaRequest(t, cat.ID); r.State != trade.RequestDeclined || r.Reason != trade.DeclinedInactive {
			t.Errorf("request = %+v, want declined, requester_inactive", r)
		}
		if got := f.qaListing(t, l.ID); got.State != trade.Open || got.PickedRequestID != "" {
			t.Errorf("listing = %+v, want open, nothing picked", got)
		}
		// Cat, inactive, gets no notice (notice.About tells active people
		// only); the decline is in the audit.
		found := false
		for _, a := range f.actions(t, shift) {
			found = found || a == "request.declined"
		}
		if !found {
			t.Errorf("actions = %v, want request.declined", f.actions(t, shift))
		}
	})
}

// AC-52: two picks of one listing at once: the first wins, the second is
// already decided.
func TestAC52QATwoPicksAtOnce(t *testing.T) {
	f := newFixture(t)
	_, l := f.qaOpenListing(t, 10)
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	dee, _, err := f.ask(t, f.dee, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	err = f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Pick(ctx, tx, f.ann.ID, l.ID, cat.ID, at(1, 2))
		return err
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Pick(ctx, tx, f.ann.ID, l.ID, dee.ID, at(1, 2).Add(time.Second))
		return err
	})
	t.Run("AC-52/the second pick is already decided, and the first stands", func(t *testing.T) {
		if !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("second Pick = %v, want ErrAlreadyDecided", err)
		}
		if got := f.qaListing(t, l.ID); got.State != trade.Pending || got.PickedRequestID != cat.ID {
			t.Errorf("listing = %+v, want pending with Cat's request", got)
		}
		if r := f.qaRequest(t, dee.ID); r.State != trade.RequestActive {
			t.Errorf("Dee's request = %s, want active", r.State)
		}
	})
}

// AC-52 and AC-28: one person's two requests for one listing at once: the
// second waits for the first and is refused, so only one is live.
func TestAC52QATwoRequestsAtOnce(t *testing.T) {
	f := newFixture(t)
	_, l := f.qaOpenListing(t, 10)
	err := f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.MakeRequest(ctx, tx, f.cat.ID, l.ID, at(1, 0))
		return err
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.MakeRequest(ctx, tx, f.cat.ID, l.ID, at(1, 0).Add(time.Second))
		return err
	})
	t.Run("AC-52/the second request is refused, and Cat has one", func(t *testing.T) {
		if !errors.Is(err, trade.ErrAlreadyRequested) {
			t.Errorf("second MakeRequest = %v, want ErrAlreadyRequested", err)
		}
		if n := f.qaRequestCount(t, l.ID, f.cat.ID); n != 1 {
			t.Errorf("Cat has %d requests, want 1", n)
		}
	})
}

// AC-52 and AC-53: a withdrawal that waits on a review declining the same
// request sees the decline and is already decided.
func TestAC52QAWithdrawalAfterADeclineIsAlreadyDecided(t *testing.T) {
	f := newFixture(t)
	_, l := f.qaOpenListing(t, 10)
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := people.SetActive(ctx, tx, f.cat.ID, false)
		return err
	})
	err = f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := trade.Review(ctx, tx, l.ID, at(1, 1))
		return err
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := trade.Withdraw(ctx, tx, f.cat.ID, cat.ID, at(1, 1).Add(time.Second))
		return err
	})
	t.Run("AC-52/the withdrawal is already decided, and the request stays declined", func(t *testing.T) {
		if !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Withdraw = %v, want ErrAlreadyDecided", err)
		}
		if r := f.qaRequest(t, cat.ID); r.State != trade.RequestDeclined || r.Reason != trade.DeclinedInactive {
			t.Errorf("request = %+v, want declined, requester_inactive", r)
		}
	})
}

// AC-32 and AC-28: a request for a vacancy tells its approvers, as there
// is no holder.
func TestAC28QAVacancyRequestTellsTheApprovers(t *testing.T) {
	f := newFixture(t)
	vacant := f.shift(t, f.ward, f.ann, f.morning, 20)
	var listing string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", vacant); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'vacancy', $2) RETURNING id::text",
			vacant, f.pat.ID).Scan(&listing)
	})
	t.Run("AC-28/Cat requests the vacancy and Pat, its approver, is told", func(t *testing.T) {
		r, _, err := f.ask(t, f.cat, listing)
		if err != nil || r.State != trade.RequestActive {
			t.Fatalf("MakeRequest = %+v, %v", r, err)
		}
		if !f.told(t, f.pat, notice.KindTradeRequested, vacant) {
			t.Errorf("Pat was not told of the request")
		}
	})
}
