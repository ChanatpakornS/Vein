package trade_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/audit"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// ask runs trade.MakeRequest in a committed transaction, at the start of
// November, and returns its answer.
func (f fixture) ask(t *testing.T, p people.Person, listingID string) (trade.Request, rules.Report, error) {
	t.Helper()
	var r trade.Request
	var report rules.Report
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		r, report, refused = trade.MakeRequest(ctx, tx, p.ID, listingID, at(1, 0))
		return nil
	})
	return r, report, refused
}

// withdraw runs trade.Withdraw in a committed transaction.
func (f fixture) withdraw(t *testing.T, p people.Person, requestID string) (trade.Request, error) {
	t.Helper()
	var r trade.Request
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		r, refused = trade.Withdraw(ctx, tx, p.ID, requestID, at(1, 1))
		return nil
	})
	return r, refused
}

// pick runs trade.Pick in a committed transaction.
func (f fixture) pick(t *testing.T, holder people.Person, listingID, requestID string) (trade.Listing, rules.Report, error) {
	t.Helper()
	var l trade.Listing
	var report rules.Report
	var refused error
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		l, report, refused = trade.Pick(ctx, tx, holder.ID, listingID, requestID, at(1, 2))
		return nil
	})
	return l, report, refused
}

// review runs trade.Review in a committed transaction.
func (f fixture) review(t *testing.T, listingID string) []trade.Reviewed {
	t.Helper()
	var out []trade.Reviewed
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = trade.Review(ctx, tx, listingID, at(1, 3))
		return err
	})
	return out
}

// AC-28: an eligible person requests a listing once, seeing their rule
// results, and may withdraw it before approval.
func TestAC28APersonRequestsAListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	r, report, err := f.ask(t, f.cat, l.ID)
	t.Run("AC-28/Cat's request is active, with her rule results", func(t *testing.T) {
		if err != nil || r.State != trade.RequestActive || r.RequesterID != f.cat.ID || report.Outcome() != rules.Pass ||
			len(report.Results) == 0 {
			t.Errorf("MakeRequest = %+v, %+v, %v; want an active request that passes", r, report, err)
		}
		if !f.told(t, f.ann, notice.KindTradeRequested, shift) {
			t.Errorf("Ann was not told of the request")
		}
	})
	for _, c := range []struct {
		name string
		who  people.Person
		want error
	}{
		{"AC-28/one live request per person and listing", f.cat, trade.ErrAlreadyRequested},
		{"AC-28/the holder cannot request her own shift", f.ann, trade.ErrOwnShift},
		{"AC-41/a Block failure refuses the request: Eve is beyond Surgery's boundary", f.eve, trade.ErrBlocked},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := f.ask(t, c.who, l.ID); !errors.Is(err, c.want) {
				t.Errorf("MakeRequest = %v, want %v", err, c.want)
			}
		})
	}
	t.Run("AC-25/a refused request reports each failing check with its limit and actual value", func(t *testing.T) {
		_, report, _ := f.ask(t, f.eve, l.ID)
		if report.Outcome() != rules.Blocked {
			t.Fatalf("Outcome = %s, want block", report.Outcome())
		}
		for _, x := range report.Results {
			if x.Rule == rules.Eligibility && !x.Passed && x.Detail == "boundary" && x.Limit != "" && x.Actual != "" {
				return
			}
		}
		t.Errorf("no failing boundary check with its limit and actual value: %+v", report.Results)
	})
	t.Run("AC-28/only the requester withdraws", func(t *testing.T) {
		if _, err := f.withdraw(t, f.dee, r.ID); !errors.Is(err, trade.ErrNotRequester) {
			t.Errorf("Withdraw = %v, want ErrNotRequester", err)
		}
	})
	t.Run("AC-28/Cat withdraws her request, and Ann is told in the app", func(t *testing.T) {
		got, err := f.withdraw(t, f.cat, r.ID)
		if err != nil || got.State != trade.RequestWithdrawn {
			t.Errorf("Withdraw = %+v, %v", got, err)
		}
		if !f.told(t, f.ann, notice.KindTradeWithdrawn, shift) {
			t.Errorf("Ann was not told of the withdrawal")
		}
	})
	t.Run("AC-52/a withdrawn request cannot be withdrawn again", func(t *testing.T) {
		if _, err := f.withdraw(t, f.cat, r.ID); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Withdraw = %v, want ErrAlreadyDecided", err)
		}
	})
	t.Run("AC-28/having withdrawn, Cat may request again", func(t *testing.T) {
		if _, _, err := f.ask(t, f.cat, l.ID); err != nil {
			t.Errorf("MakeRequest = %v", err)
		}
	})
	t.Run("AC-26/a listing past its cutoff takes no request", func(t *testing.T) {
		var err error
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, _, err = trade.MakeRequest(ctx, tx, f.dee.ID, l.ID, at(9, 7))
			return nil
		})
		if !errors.Is(err, trade.ErrCutoffPassed) {
			t.Errorf("MakeRequest = %v, want ErrCutoffPassed", err)
		}
	})
}

// AC-29: the holder sees each request with ✅, ⚠️ or 🔶 and its rule
// detail, and picks one: the listing moves to PENDING and the picked
// requester and the approvers are told.
func TestAC29TheHolderPicksARequest(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Warn, Limit: 11 * 60}})
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Duty, Setting: rules.Setting{Severity: rules.Override, Limit: 12 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10) // 07:00 to 15:00 on the 10th
	f.shift(t, f.surgery, f.dee, f.afternoon, 9)      // 15:00 to 23:00 on the 9th: 8 hours' rest
	f.shift(t, f.surgery, f.sam, f.night, 9)          // 23:00 on the 9th to 07:00: 16 hours' duty
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	var requests []trade.Request
	for _, p := range []people.Person{f.cat, f.dee, f.sam} {
		r, _, err := f.ask(t, p, l.ID)
		if err != nil {
			t.Fatal(err)
		}
		requests = append(requests, r)
	}
	cat, sam := requests[0], requests[2]
	t.Run("AC-29/each request shows its outcome and its rule detail", func(t *testing.T) {
		got := f.review(t, l.ID)
		if len(got) != 3 {
			t.Fatalf("Review = %+v, want three", got)
		}
		for i, want := range []rules.Outcome{rules.Pass, rules.Warned, rules.NeedOverride} {
			if got[i].Request.ID != requests[i].ID || got[i].Report.Outcome() != want {
				t.Errorf("request %d = %s, %s; want %s, %s", i+1, got[i].Request.ID, got[i].Report.Outcome(), requests[i].ID, want)
			}
		}
		for _, x := range got[1].Report.Results {
			if x.Rule == rules.Rest && (x.Passed || x.Actual != "480" || x.Limit != "660") {
				t.Errorf("Dee's rest = %+v, want ⚠️ 480 of 660 minutes", x)
			}
		}
	})
	t.Run("AC-29/only the holder picks", func(t *testing.T) {
		if _, _, err := f.pick(t, f.cat, l.ID, cat.ID); !errors.Is(err, trade.ErrNotHolder) {
			t.Errorf("Pick = %v, want ErrNotHolder", err)
		}
	})
	t.Run("AC-29/Ann picks Sam: the listing is pending, and Sam and the approvers are told", func(t *testing.T) {
		got, report, err := f.pick(t, f.ann, l.ID, sam.ID)
		if err != nil || got.State != trade.Pending || got.PickedRequestID != sam.ID || report.Outcome() != rules.NeedOverride {
			t.Fatalf("Pick = %+v, %s, %v", got, report.Outcome(), err)
		}
		if !f.told(t, f.sam, notice.KindTradePicked, shift) || !f.told(t, f.pat, notice.KindTradePicked, shift) {
			t.Errorf("Sam and Pat should be told of the pick")
		}
		if f.told(t, f.oli, notice.KindTradePicked, shift) {
			t.Errorf("Oli, the Org Admin, was told though Pat can decide")
		}
	})
	t.Run("AC-52/a second pick finds the listing decided", func(t *testing.T) {
		if _, _, err := f.pick(t, f.ann, l.ID, cat.ID); !errors.Is(err, trade.ErrAlreadyDecided) {
			t.Errorf("Pick = %v, want ErrAlreadyDecided", err)
		}
	})
	t.Run("AC-28/Sam withdraws his picked request, and the listing is open again", func(t *testing.T) {
		if _, err := f.withdraw(t, f.sam, sam.ID); err != nil {
			t.Fatal(err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.Get(ctx, tx, l.ID)
			if err != nil || got.State != trade.Open || got.PickedRequestID != "" {
				t.Errorf("listing = %+v, %v; want open", got, err)
			}
			return nil
		})
	})
	t.Run("AC-29/a vacancy is not picked by a holder", func(t *testing.T) {
		vacant := f.shift(t, f.ward, f.ann, f.morning, 20)
		var listing string
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", vacant); err != nil {
				return err
			}
			return tx.QueryRow(ctx, "INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'vacancy', $2) RETURNING id::text",
				vacant, f.pat.ID).Scan(&listing)
		})
		if _, _, err := f.pick(t, f.ann, listing, cat.ID); !errors.Is(err, trade.ErrWrongKind) {
			t.Errorf("Pick = %v, want ErrWrongKind", err)
		}
	})
}

// AC-53: when a request is next checked, one whose requester is no longer
// eligible is declined with the reason.
func TestAC53ARequestNoLongerEligibleIsDeclined(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.pick(t, f.ann, l.ID, cat.ID); err != nil {
		t.Fatal(err)
	}
	// Surgery stops being a boundary and Ward 5B becomes one: Ward 5A is
	// now beyond Cat's.
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE units SET is_trading_boundary = (id = $1) WHERE id IN ($1, $2)", f.ward5b.ID, f.surgery.ID)
		return err
	})
	got := f.review(t, l.ID)
	t.Run("AC-53/the request is declined as not eligible, and the listing is open again", func(t *testing.T) {
		if len(got) != 0 {
			t.Errorf("Review = %+v, want no live request", got)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			r, err := trade.GetRequest(ctx, tx, cat.ID)
			if err != nil || r.State != trade.RequestDeclined || r.Reason != trade.DeclinedNotEligible {
				t.Errorf("request = %+v, %v; want declined, not_eligible", r, err)
			}
			listing, err := trade.Get(ctx, tx, l.ID)
			if err != nil || listing.State != trade.Open {
				t.Errorf("listing = %+v, %v; want open", listing, err)
			}
			return nil
		})
		if !f.told(t, f.cat, notice.KindTradeDeclined, shift) {
			t.Errorf("Cat was not told")
		}
	})
	t.Run("AC-54/a requester who is deactivated is declined too", func(t *testing.T) {
		dee, _, err := f.ask(t, f.dee, l.ID)
		if err != nil {
			t.Fatal(err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err := people.SetActive(ctx, tx, f.dee.ID, false)
			return err
		})
		if got := f.review(t, l.ID); len(got) != 0 {
			t.Errorf("Review = %+v, want none", got)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			r, err := trade.GetRequest(ctx, tx, dee.ID)
			if err != nil || r.Reason != trade.DeclinedInactive {
				t.Errorf("request = %+v, %v; want declined, requester_inactive", r, err)
			}
			return nil
		})
	})
}

// race runs first in a transaction it leaves open, then second in another
// one, which must wait for the first's lock; it commits the first, and
// returns second's answer once it has, committing second's transaction
// unless it failed.
func (f fixture) race(t *testing.T, first, second func(ctx context.Context, tx pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	tx1 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	if err := first(ctx, tx1); err != nil {
		t.Fatal(err)
	}
	tx2 := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	pid, holder := testdb.BackendPID(t, tx2), testdb.BackendPID(t, tx1)
	done := make(chan error, 1)
	go func() { done <- second(ctx, tx2) }()
	testdb.WaitUntilBlockedBy(t, f.pool, pid, holder, done)
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	err := <-done
	if err == nil {
		if cerr := tx2.Commit(ctx); cerr != nil {
			t.Fatal(cerr)
		}
	}
	return err
}

// AC-52: of a pick and a withdrawal of one request, the first wins and the
// second finds it already decided.
func TestAC52APickAndAWithdrawal(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	err = f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := trade.Withdraw(ctx, tx, f.cat.ID, cat.ID, at(1, 1))
		return err
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Pick(ctx, tx, f.ann.ID, l.ID, cat.ID, at(1, 1).Add(time.Second))
		return err
	})
	if !errors.Is(err, trade.ErrAlreadyDecided) {
		t.Errorf("AC-52: the pick after the withdrawal = %v, want ErrAlreadyDecided", err)
	}
}

// AC-28 and AC-39: a person whose request for a listing an approver
// rejected cannot request it again; anyone else still may.
func TestAC28ARejectedRequesterCannotRequestAgain(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO trade_requests (listing_id, requester_id, state, reason, closed_at)
			VALUES ($1, $2, 'rejected', 'short-staffed that day', $3)`, l.ID, f.cat.ID, at(1, 0))
		return err
	})
	t.Run("AC-28/Cat, rejected for this listing, cannot request it again", func(t *testing.T) {
		if _, _, err := f.ask(t, f.cat, l.ID); !errors.Is(err, trade.ErrRejectedBefore) {
			t.Errorf("MakeRequest = %v, want ErrRejectedBefore", err)
		}
	})
	t.Run("AC-28/Dee, never rejected, may request it", func(t *testing.T) {
		if _, _, err := f.ask(t, f.dee, l.ID); err != nil {
			t.Errorf("MakeRequest = %v", err)
		}
	})
}

// AC-52: a withdrawal that waits on a pick of the same request sees the
// pick, and returns the listing to open: no pending listing is left with a
// withdrawn pick.
func TestAC52AWithdrawalAfterAPickReopensTheListing(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	err = f.race(t, func(ctx context.Context, tx pgx.Tx) error {
		_, _, err := trade.Pick(ctx, tx, f.ann.ID, l.ID, cat.ID, at(1, 1))
		return err
	}, func(ctx context.Context, tx pgx.Tx) error {
		_, err := trade.Withdraw(ctx, tx, f.cat.ID, cat.ID, at(1, 1).Add(time.Second))
		return err
	})
	t.Run("AC-52/the withdrawal after the pick withdraws the picked request and reopens the listing", func(t *testing.T) {
		if err != nil {
			t.Fatalf("Withdraw = %v", err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.Get(ctx, tx, l.ID)
			if err != nil || got.State != trade.Open || got.PickedRequestID != "" {
				t.Errorf("listing = %+v, %v; want open, nothing picked", got, err)
			}
			r, err := trade.GetRequest(ctx, tx, cat.ID)
			if err != nil || r.State != trade.RequestWithdrawn {
				t.Errorf("request = %+v, %v; want withdrawn", r, err)
			}
			return nil
		})
	})
}

// AC-29 and AC-33: a pick nobody could decide is refused, and leaves the
// listing open. Eve's shift is in Ward 3A, where only Oli, the Org Admin,
// approves; Oli requests it, so no one is left to decide.
func TestAC29APickNobodyCanDecideIsRefused(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward3a, f.eve, f.morning, 10)
	l, err := f.release(t, f.eve, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	oli, _, err := f.ask(t, f.oli, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-29/Eve's pick of Oli is refused, as no one can approve it", func(t *testing.T) {
		if _, _, err := f.pick(t, f.eve, l.ID, oli.ID); !errors.Is(err, trade.ErrNoApprover) {
			t.Fatalf("Pick = %v, want ErrNoApprover", err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.Get(ctx, tx, l.ID)
			if err != nil || got.State != trade.Open || got.PickedRequestID != "" {
				t.Errorf("listing = %+v, %v; want open", got, err)
			}
			r, err := trade.GetRequest(ctx, tx, oli.ID)
			if err != nil || r.State != trade.RequestActive {
				t.Errorf("request = %+v, %v; want active", r, err)
			}
			return nil
		})
		if f.told(t, f.oli, notice.KindTradePicked, shift) {
			t.Errorf("Oli was told of a pick that did not happen")
		}
	})
}

// AC-29, AC-41 and AC-53: the pick rechecks the request first; one no
// longer eligible is declined and the pick refused with ErrNotEligible,
// and one a rule now blocks is refused with ErrBlocked and the report.
func TestAC29APickRechecksTheRequest(t *testing.T) {
	f := newFixture(t)
	f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Warn, Limit: 11 * 60}})
	shift := f.shift(t, f.ward, f.ann, f.morning, 10) // 07:00 to 15:00 on the 10th
	f.shift(t, f.surgery, f.dee, f.afternoon, 9)      // 15:00 to 23:00 on the 9th: 8 hours' rest
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	dee, _, err := f.ask(t, f.dee, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-41/a rule that now blocks Dee refuses the pick with the report", func(t *testing.T) {
		f.setRule(t, rules.Row{UnitID: f.surgery.ID, Rule: rules.Rest, Setting: rules.Setting{Severity: rules.Block, Limit: 11 * 60}})
		_, report, err := f.pick(t, f.ann, l.ID, dee.ID)
		if !errors.Is(err, trade.ErrBlocked) || report.Outcome() != rules.Blocked {
			t.Errorf("Pick = %s, %v; want block, ErrBlocked", report.Outcome(), err)
		}
	})
	t.Run("AC-53/Cat, no longer eligible, is declined and the pick refused", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE units SET is_trading_boundary = (id = $1) WHERE id IN ($1, $2)", f.ward5b.ID, f.surgery.ID)
			return err
		})
		if _, _, err := f.pick(t, f.ann, l.ID, cat.ID); !errors.Is(err, trade.ErrNotEligible) {
			t.Errorf("Pick = %v, want ErrNotEligible", err)
		}
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			r, err := trade.GetRequest(ctx, tx, cat.ID)
			if err != nil || r.State != trade.RequestDeclined || r.Reason != trade.DeclinedNotEligible {
				t.Errorf("request = %+v, %v; want declined, not_eligible", r, err)
			}
			got, err := trade.Get(ctx, tx, l.ID)
			if err != nil || got.State != trade.Open {
				t.Errorf("listing = %+v, %v; want open", got, err)
			}
			return nil
		})
	})
}

// AC-53: Vein declines a request only with a reason.
func TestAC53ADeclineNeedsAReason(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	l, err := f.release(t, f.ann, shift, trade.Offer{}, at(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	cat, _, err := f.ask(t, f.cat, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{"", " \t "} {
		t.Run("AC-53/declining a request with the reason "+strconv.Quote(reason)+" is refused", func(t *testing.T) {
			f.in(t, func(ctx context.Context, tx pgx.Tx) error {
				if _, err := trade.CloseRequest(ctx, tx, cat.ID, trade.RequestDeclined, reason, at(1, 1)); !errors.Is(err, trade.ErrReasonRequired) {
					t.Errorf("CloseRequest = %v, want ErrReasonRequired", err)
				}
				return nil
			})
		})
		t.Run("AC-53/closing a listing with the decline reason "+strconv.Quote(reason)+" is refused", func(t *testing.T) {
			f.in(t, func(ctx context.Context, tx pgx.Tx) error {
				s, err := roster.GetShift(ctx, tx, shift)
				if err != nil {
					return err
				}
				if _, err := trade.CloseListing(ctx, tx, audit.Person(f.ann.ID), l, s, trade.EventCancel, reason, at(1, 1)); !errors.Is(err, trade.ErrReasonRequired) {
					t.Errorf("CloseListing = %v, want ErrReasonRequired", err)
				}
				return nil
			})
		})
	}
	t.Run("AC-53/the listing and the request are as they were", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.Get(ctx, tx, l.ID)
			if err != nil || got.State != trade.Open {
				t.Errorf("listing = %+v, %v; want open", got, err)
			}
			r, err := trade.GetRequest(ctx, tx, cat.ID)
			if err != nil || r.State != trade.RequestActive {
				t.Errorf("request = %+v, %v; want active", r, err)
			}
			return nil
		})
	})
}
