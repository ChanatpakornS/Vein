package trade_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// tradeRaw commits a listing of kind of shiftID with takerID's request,
// straight into the tables, left pending or approved, and returns the
// listing's ID. An approved one gives the shift to the taker and records
// the decision, as an approval does.
func (f fixture) tradeRaw(t *testing.T, shiftID, takerID string, kind trade.Kind, state trade.State) string {
	t.Helper()
	var listing string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		listing, err = f.tradeIn(ctx, tx, shiftID, takerID, kind, state)
		return err
	})
	return listing
}

// tradeIn writes, in tx, what tradeRaw commits, and returns the listing's
// ID.
func (f fixture) tradeIn(ctx context.Context, tx pgx.Tx, shiftID, takerID string, kind trade.Kind, state trade.State) (string, error) {
	var holder *string
	if err := tx.QueryRow(ctx, "SELECT holder_id::text FROM shifts WHERE id = $1", shiftID).Scan(&holder); err != nil {
		return "", err
	}
	lister := f.pat.ID
	if holder != nil {
		lister = *holder
	}
	var listing, request string
	if err := tx.QueryRow(ctx, `INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, $2, $3) RETURNING id::text`,
		shiftID, kind, lister).Scan(&listing); err != nil {
		return "", err
	}
	if err := tx.QueryRow(ctx, `INSERT INTO trade_requests (listing_id, requester_id) VALUES ($1, $2) RETURNING id::text`,
		listing, takerID).Scan(&request); err != nil {
		return "", err
	}
	rs, closed := "picked", "NULL"
	if state == trade.Approved {
		rs, closed = "approved", "now()"
	}
	if _, err := tx.Exec(ctx, `UPDATE trade_requests SET state = $2, closed_at = `+closed+` WHERE id = $1`, request, rs); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE listings SET state = $2, picked_request_id = $3, closed_at = `+closed+` WHERE id = $1`,
		listing, state, request); err != nil {
		return "", err
	}
	if state != trade.Approved {
		return listing, nil
	}
	if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = $2, traded_at = now() WHERE id = $1", shiftID, takerID); err != nil {
		return "", err
	}
	_, err := tx.Exec(ctx, `INSERT INTO trade_decisions (shift_id, listing_id, request_id, outcome, decided_by, holder_id, taker_id, results)
		VALUES ($1, $2, $3, 'approved', $4, $5, $6, '[]')`, shiftID, listing, request, f.pat.ID, holder, takerID)
	return listing, err
}

// AC-45: the trade quota counts the trades a person gave and took,
// approved and pending, in the month of the shift.
func TestAC45TradesAreCountedGivenAndTaken(t *testing.T) {
	f := newFixture(t)
	given := f.shift(t, f.ward5b, f.cat, f.morning, 2)
	taken := f.shift(t, f.ward, f.ann, f.morning, 3)
	pending := f.shift(t, f.ward, f.ann, f.night, 4)
	vacancy := f.shift(t, f.ward, f.ann, f.morning, 5)
	last := f.shift(t, f.ward, f.ann, f.morning, 30)
	f.tradeRaw(t, given, f.dee.ID, trade.KindRelease, trade.Approved)
	f.tradeRaw(t, taken, f.cat.ID, trade.KindRelease, trade.Approved)
	pendingListing := f.tradeRaw(t, pending, f.cat.ID, trade.KindRelease, trade.Pending)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", vacancy)
		return err
	})
	f.tradeRaw(t, vacancy, f.cat.ID, trade.KindVacancy, trade.Approved)
	f.tradeRaw(t, last, f.dee.ID, trade.KindRelease, trade.Approved)

	count := func(t *testing.T, personID, except string) int {
		t.Helper()
		var n int
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			var err error
			n, err = trade.Trades(ctx, tx, personID, at(1, 0), at(1, 0).AddDate(0, 1, 0), except)
			return err
		})
		return n
	}
	for _, c := range []struct {
		name           string
		person, except string
		want           int
	}{
		{"AC-45/Cat gave one and took one, and takes one pending; her vacancy is no trade", f.cat.ID, "", 3},
		{"AC-45/leaving out the trade being checked", f.cat.ID, pendingListing, 2},
		{"AC-45/Ann gave one and gives one pending", f.ann.ID, "", 3},
		{"AC-45/Dee took two", f.dee.ID, "", 2},
		{"AC-45/Eve made none", f.eve.ID, "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := count(t, c.person, c.except); got != c.want {
				t.Errorf("Trades = %d, want %d", got, c.want)
			}
		})
	}
	t.Run("AC-45/a trade of a shift of another month is that month's", func(t *testing.T) {
		var n int
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			from := time.Date(2026, time.December, 1, 0, 0, 0, 0, bangkok)
			var err error
			n, err = trade.Trades(ctx, tx, f.dee.ID, from, from.AddDate(0, 1, 0), "")
			return err
		})
		if n != 0 {
			t.Errorf("December's trades = %d, want 0", n)
		}
	})
	t.Run("AC-42/the shifts Cat takes in pending trades", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.PendingTakes(ctx, tx, f.cat.ID, "")
			if err != nil || !slices.Equal(got, []string{pending}) {
				t.Errorf("PendingTakes = %v, %v; want the night of the 4th", got, err)
			}
			got, err = trade.PendingTakes(ctx, tx, f.cat.ID, pendingListing)
			if err != nil || len(got) != 0 {
				t.Errorf("PendingTakes without it = %v, %v; want none", got, err)
			}
			return nil
		})
	})
}

// AC-42 and AC-45: an action's check counts both sides' trades and the
// taker's pending takes.
func TestAC42AnActionsCheckCountsTradesAndPendingTakes(t *testing.T) {
	f := newFixture(t)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		_, err = rules.Set(ctx, tx, tree, f.nursing.ID, rules.Row{UnitID: f.org.RootUnitID, Rule: rules.TradeQuota,
			Setting: rules.Setting{Severity: rules.Override, Limit: 1}})
		return err
	})
	night := f.shift(t, f.ward, f.ann, f.night, 9) // 23:00 on the 9th to 07:00
	f.tradeRaw(t, night, f.cat.ID, trade.KindRelease, trade.Pending)
	afternoon := f.shift(t, f.ward, f.ann, f.afternoon, 10) // 15:00 on the 10th
	var r rules.Report
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := roster.GetShift(ctx, tx, afternoon)
		if err != nil {
			return err
		}
		r, err = trade.CheckFor(ctx, tx, s, f.cat.ID, "", at(1, 0))
		return err
	})
	for _, c := range []struct {
		rule   rules.Rule
		side   rules.Side
		actual string
		passed bool
	}{
		{rules.Rest, rules.Taker, "480", false},      // 07:00 to 15:00 after the pending night
		{rules.TradeQuota, rules.Taker, "2", false},  // the pending one, and this
		{rules.TradeQuota, rules.Holder, "2", false}, // Ann gives both
	} {
		found := false
		for _, x := range r.Results {
			if x.Rule == c.rule && x.Side == c.side {
				found = true
				if x.Actual != c.actual || x.Passed != c.passed {
					t.Errorf("%s for the %s = %+v, want %s, passed %v", c.rule, c.side, x, c.actual, c.passed)
				}
			}
		}
		if !found {
			t.Errorf("no %s result for the %s: %+v", c.rule, c.side, r.Results)
		}
	}
}
