package trade_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// vacancy commits a vacancy listing of a shift on day of November in unit
// u, rostered to member and then left vacant, listed by Oli, and returns
// the shift's and the listing's IDs.
func (f fixture) vacancy(t *testing.T, u org.Unit, member people.Person, day int) (shift, listing string) {
	t.Helper()
	shift = f.shift(t, u, member, f.morning, day)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", shift); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'vacancy', $2) RETURNING id::text",
			shift, f.oli.ID).Scan(&listing)
	})
	return shift, listing
}

// reopenings returns the actor kind and the before and after states of
// every listing.reopened event about shiftID, oldest first.
func (f fixture) reopenings(t *testing.T, shiftID string) [][3]string {
	t.Helper()
	var out [][3]string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT actor_kind, coalesce(before->>'state', ''), coalesce(after->>'state', '')
			FROM audit_events WHERE target_type = 'shift' AND target_id = $1 AND action = 'listing.reopened'
			ORDER BY occurred_at, id`, shiftID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e [3]string
			if err := rows.Scan(&e[0], &e[1], &e[2]); err != nil {
				return err
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out
}

// requestCount returns how many requests listingID has.
func (f fixture) requestCount(t *testing.T, listingID string) int {
	t.Helper()
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM trade_requests WHERE listing_id = $1", listingID).Scan(&n)
	})
	return n
}

// AC-28 and AC-33: a vacancy request nobody could decide is refused before
// it is stored. Ward 3A's only approver is Oli, the Org Admin; Oli
// requests a Ward 3A vacancy, so no one is left to decide it.
func TestAC28AVacancyRequestNobodyCanDecideIsRefused(t *testing.T) {
	f := newFixture(t)
	_, listing := f.vacancy(t, f.ward3a, f.eve, 20)
	t.Run("AC-28/Oli's request for the Ward 3A vacancy is refused, and nothing is stored", func(t *testing.T) {
		if _, _, err := f.ask(t, f.oli, listing); !errors.Is(err, trade.ErrNoApprover) {
			t.Fatalf("MakeRequest = %v, want ErrNoApprover", err)
		}
		if n := f.requestCount(t, listing); n != 0 {
			t.Errorf("the listing has %d requests, want none", n)
		}
	})
}

// AC-28 and AC-32: withdrawing a vacancy request tells its approvers, as
// there is no holder.
func TestAC28AVacancyWithdrawalTellsTheApprovers(t *testing.T) {
	f := newFixture(t)
	shift, listing := f.vacancy(t, f.ward, f.ann, 20)
	cat, _, err := f.ask(t, f.cat, listing)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("AC-28/Cat withdraws her vacancy request, and Pat, its approver, is told", func(t *testing.T) {
		if _, err := f.withdraw(t, f.cat, cat.ID); err != nil {
			t.Fatal(err)
		}
		if !f.told(t, f.pat, notice.KindTradeWithdrawn, shift) {
			t.Errorf("Pat was not told of the withdrawal")
		}
	})
}

// AC-28 and AC-53: a pending listing that returns to open, because its
// picked request is withdrawn or declined, tells the approvers the pick
// was routed to and records listing.reopened.
func TestAC28APendingListingReopensWithItsApproversTold(t *testing.T) {
	t.Run("AC-28/Cat withdraws her picked request: Pat is told, and the reopening is recorded", func(t *testing.T) {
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
		if _, err := f.withdraw(t, f.cat, cat.ID); err != nil {
			t.Fatal(err)
		}
		if !f.told(t, f.pat, notice.KindTradeWithdrawn, shift) {
			t.Errorf("Pat was not told of the withdrawal")
		}
		if got := f.reopenings(t, shift); len(got) != 1 || got[0] != [3]string{"person", "pending", "open"} {
			t.Errorf("listing.reopened = %v, want one by a person, pending to open", got)
		}
	})
	t.Run("AC-53/Cat's picked request is declined as not eligible: Pat is told, and the reopening is recorded", func(t *testing.T) {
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
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE units SET is_trading_boundary = (id = $1) WHERE id IN ($1, $2)", f.ward5b.ID, f.surgery.ID)
			return err
		})
		f.review(t, l.ID)
		if !f.told(t, f.pat, notice.KindTradeDeclined, shift) {
			t.Errorf("Pat was not told of the decline")
		}
		if got := f.reopenings(t, shift); len(got) != 1 || got[0] != [3]string{"system", "pending", "open"} {
			t.Errorf("listing.reopened = %v, want one by Vein, pending to open", got)
		}
	})
	t.Run("AC-28/withdrawing a request that was not picked reopens nothing", func(t *testing.T) {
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
		if _, err := f.withdraw(t, f.cat, cat.ID); err != nil {
			t.Fatal(err)
		}
		if f.told(t, f.pat, notice.KindTradeWithdrawn, shift) {
			t.Errorf("Pat was told of a withdrawal with nothing to decide")
		}
		if got := f.reopenings(t, shift); len(got) != 0 {
			t.Errorf("listing.reopened = %v, want none", got)
		}
	})
}

// AC-52: a request is closed, or picked, only while it is live, and only
// into a state it may move to; anything else changes nothing.
func TestAC52ARequestIsClosedOnlyWhileLive(t *testing.T) {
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
	dee, _, err := f.ask(t, f.dee, l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.withdraw(t, f.cat, cat.ID); err != nil {
		t.Fatal(err)
	}
	state := func(t *testing.T, id string) trade.Request {
		t.Helper()
		var r trade.Request
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			r, err = trade.GetRequest(ctx, tx, id)
			return err
		})
		return r
	}
	t.Run("AC-52/rejecting Cat's withdrawn request is already decided, and it stays withdrawn", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := trade.CloseRequest(ctx, tx, cat.ID, trade.RequestRejected, "short-staffed", at(1, 2)); !errors.Is(err, trade.ErrAlreadyDecided) {
				t.Errorf("CloseRequest = %v, want ErrAlreadyDecided", err)
			}
			return nil
		})
		if r := state(t, cat.ID); r.State != trade.RequestWithdrawn || r.Reason != "" {
			t.Errorf("request = %+v, want withdrawn with no reason", r)
		}
		if _, _, err := f.ask(t, f.cat, l.ID); err != nil {
			t.Errorf("MakeRequest = %v; Cat, who withdrew, may request again", err)
		}
	})
	for _, to := range []trade.RequestState{trade.RequestActive, trade.RequestPicked, "unknown"} {
		t.Run("AC-52/closing Dee's request into "+string(to)+" is refused", func(t *testing.T) {
			f.in(t, func(ctx context.Context, tx pgx.Tx) error {
				if _, err := trade.CloseRequest(ctx, tx, dee.ID, to, "", at(1, 2)); !errors.Is(err, trade.ErrNotClosed) {
					t.Errorf("CloseRequest = %v, want ErrNotClosed", err)
				}
				return nil
			})
			if r := state(t, dee.ID); r.State != trade.RequestActive || !r.ClosedAt.IsZero() {
				t.Errorf("request = %+v, want active", r)
			}
		})
	}
	t.Run("AC-52/picking Cat's withdrawn request is already decided, and it stays withdrawn", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			if err := trade.PickRequest(ctx, tx, cat.ID); !errors.Is(err, trade.ErrAlreadyDecided) {
				t.Errorf("PickRequest = %v, want ErrAlreadyDecided", err)
			}
			return nil
		})
		if r := state(t, cat.ID); r.State != trade.RequestWithdrawn {
			t.Errorf("request = %+v, want withdrawn", r)
		}
	})
}
