package trade_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// qaShiftIn commits p's shift of type st on day of month m in unit u's
// published roster and returns its ID.
func (f fixture) qaShiftIn(t *testing.T, u org.Unit, p people.Person, st shifttype.Type, m roster.Month, day int) string {
	t.Helper()
	var id string
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, u.ID, m)
		if err != nil {
			return err
		}
		s, err := roster.Build(roster.Place{Tree: tree, UnitID: u.ID, Month: m, Loc: bangkok}, m.Date(day), st, p, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{s})
		if err != nil {
			return err
		}
		id = added[0].ID
		_, _, err = roster.Publish(ctx, tx, r.ID)
		return err
	})
	return id
}

// qaSetRule sets row for the Nursing track at the root.
func (f fixture) qaSetRule(t *testing.T, rule rules.Rule, set rules.Setting) {
	t.Helper()
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		_, err = rules.Set(ctx, tx, tree, f.nursing.ID, rules.Row{UnitID: f.org.RootUnitID, Rule: rule, Setting: set})
		return err
	})
}

// qaCheck runs an action's check of takerID taking shiftID, of listing
// listingID ("" for none), at 00:00 on 1 November.
func (f fixture) qaCheck(t *testing.T, shiftID, takerID, listingID string) rules.Report {
	t.Helper()
	var r rules.Report
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := roster.GetShift(ctx, tx, shiftID)
		if err != nil {
			return err
		}
		r, err = trade.CheckFor(ctx, tx, s, takerID, listingID, at(1, 0))
		return err
	})
	return r
}

func qaResult(t *testing.T, r rules.Report, rule rules.Rule, side rules.Side) rules.Result {
	t.Helper()
	for _, x := range r.Results {
		if x.Rule == rule && x.Side == side {
			return x
		}
	}
	t.Fatalf("no %s result for the %s: %+v", rule, side, r.Results)
	return rules.Result{}
}

func (f fixture) qaCount(t *testing.T, personID string, m roster.Month) int {
	t.Helper()
	var n int
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		from := time.Date(m.Year, m.Month, 1, 0, 0, 0, 0, bangkok)
		var err error
		n, err = trade.Trades(ctx, tx, personID, from, from.AddDate(0, 1, 0), "")
		return err
	})
	return n
}

// AC-45 and decision D7: only releases, approved or pending, are trades.
// Reassignments, rejected, cancelled, expired and still-open listings are
// not.
func TestAC45QAOnlyApprovedAndPendingReleasesAreTrades(t *testing.T) {
	f := newFixture(t)
	reassigned := f.shift(t, f.ward, f.ann, f.morning, 2)
	rejected := f.shift(t, f.ward, f.ann, f.morning, 3)
	cancelled := f.shift(t, f.ward, f.ann, f.morning, 4)
	expired := f.shift(t, f.ward, f.ann, f.morning, 5)
	open := f.shift(t, f.ward, f.ann, f.morning, 6)

	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		// An emergency reassignment from Ann to Cat (AC-40).
		if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = $2 WHERE id = $1", reassigned, f.cat.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO trade_decisions (shift_id, outcome, decided_by, holder_id, taker_id, reason, results)
			VALUES ($1, 'reassigned', $2, $3, $4, 'sick call', '[]')`, reassigned, f.pat.ID, f.ann.ID, f.cat.ID); err != nil {
			return err
		}
		return nil
	})
	// A release of Ann's to Cat, rejected by an approver: back to open with
	// the request rejected and the decision recorded.
	rej := f.tradeRaw(t, rejected, f.cat.ID, trade.KindRelease, trade.Pending)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var req string
		if err := tx.QueryRow(ctx, "SELECT picked_request_id::text FROM listings WHERE id = $1", rej).Scan(&req); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE listings SET state = 'cancelled', picked_request_id = NULL, closed_at = now() WHERE id = $1", rej); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE trade_requests SET state = 'rejected', closed_at = now() WHERE id = $1", req); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO trade_decisions (shift_id, listing_id, request_id, outcome, decided_by, holder_id, taker_id, results)
			VALUES ($1, $2, $3, 'rejected', $4, $5, $6, '[]')`, rejected, rej, req, f.pat.ID, f.ann.ID, f.cat.ID)
		return err
	})
	// Pending releases that were then cancelled and expired.
	for _, c := range []struct {
		shift string
		state trade.State
	}{{cancelled, trade.Cancelled}, {expired, trade.Expired}} {
		l := f.tradeRaw(t, c.shift, f.cat.ID, trade.KindRelease, trade.Pending)
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "UPDATE trade_requests SET state = 'declined', closed_at = now() WHERE listing_id = $1", l); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "UPDATE listings SET state = $2, picked_request_id = NULL, closed_at = now() WHERE id = $1", l, c.state)
			return err
		})
	}
	// An open release Cat has requested, not picked yet.
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var l string
		if err := tx.QueryRow(ctx, "INSERT INTO listings (shift_id, kind, listed_by) VALUES ($1, 'release', $2) RETURNING id::text",
			open, f.ann.ID).Scan(&l); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO trade_requests (listing_id, requester_id) VALUES ($1, $2)", l, f.cat.ID)
		return err
	})

	t.Run("AC-45/a reassignment, a rejection, a cancelled, an expired and an open listing are no trade of the taker's", func(t *testing.T) {
		if n := f.qaCount(t, f.cat.ID, november); n != 0 {
			t.Errorf("Trades(Cat) = %d, want 0", n)
		}
	})
	t.Run("AC-45/nor of the holder's", func(t *testing.T) {
		if n := f.qaCount(t, f.ann.ID, november); n != 0 {
			t.Errorf("Trades(Ann) = %d, want 0", n)
		}
	})
	t.Run("AC-42/none of them is a pending take", func(t *testing.T) {
		f.in(t, func(ctx context.Context, tx pgx.Tx) error {
			got, err := trade.PendingTakes(ctx, tx, f.cat.ID, "")
			if err != nil || len(got) != 0 {
				t.Errorf("PendingTakes(Cat) = %v, %v; want none", got, err)
			}
			return nil
		})
	})
}

// AC-45: the trade quota uses the calendar month of the shift's date in the
// organisation's zone, not UTC's.
func TestAC45QATradeQuotaMonthIsTheOrganisationsZone(t *testing.T) {
	f := newFixture(t)
	december := roster.Month{Year: 2026, Month: time.December}
	var early shifttype.Type
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		early, err = shifttype.Create(ctx, tx, shifttype.Fields{Code: "E", Label: "E", Start: 30, Length: 4 * 60,
			Colour: "#ffd700", TrackID: f.nursing.ID})
		return err
	})
	// 00:30 on 1 December in Bangkok is 17:30 on 30 November in UTC.
	first := f.qaShiftIn(t, f.ward, f.ann, early, december, 1)
	f.tradeRaw(t, first, f.cat.ID, trade.KindRelease, trade.Approved)

	if n := f.qaCount(t, f.cat.ID, december); n != 1 {
		t.Errorf("AC-45: December's trades of Cat = %d, want 1", n)
	}
	if n := f.qaCount(t, f.cat.ID, november); n != 0 {
		t.Errorf("AC-45: November's trades of Cat = %d, want 0", n)
	}

	t.Run("AC-45/a check in late November does not count the 1 December trade", func(t *testing.T) {
		nov := f.shift(t, f.ward, f.ann, f.morning, 28)
		if got := qaResult(t, f.qaCheck(t, nov, f.cat.ID, ""), rules.TradeQuota, rules.Taker); got.Actual != "1" {
			t.Errorf("trade quota = %+v, want 1: this trade only", got)
		}
	})
	t.Run("AC-45/a check in December counts it", func(t *testing.T) {
		dec := f.qaShiftIn(t, f.ward, f.ann, f.morning, december, 10)
		if got := qaResult(t, f.qaCheck(t, dec, f.cat.ID, ""), rules.TradeQuota, rules.Taker); got.Actual != "2" {
			t.Errorf("trade quota = %+v, want 2", got)
		}
	})
}

// AC-45 and AC-46: the trade quota at its exact limit passes; one more
// fails. Both giving and taking count.
func TestAC45QATradeQuotaExactLimit(t *testing.T) {
	f := newFixture(t)
	f.qaSetRule(t, rules.TradeQuota, rules.Setting{Severity: rules.Override, Limit: 2})
	given := f.shift(t, f.ward5b, f.cat, f.morning, 2)
	f.tradeRaw(t, given, f.dee.ID, trade.KindRelease, trade.Approved) // Cat gave one
	target := f.shift(t, f.ward, f.ann, f.morning, 12)

	t.Run("AC-45/one given and this one is exactly the limit of 2", func(t *testing.T) {
		got := qaResult(t, f.qaCheck(t, target, f.cat.ID, ""), rules.TradeQuota, rules.Taker)
		if got.Actual != "2" || !got.Passed || got.Limit != "2" {
			t.Errorf("trade quota = %+v, want 2 of 2, passed", got)
		}
	})
	t.Run("AC-45/one given, one taken pending, and this one exceed it", func(t *testing.T) {
		pending := f.shift(t, f.ward, f.ann, f.afternoon, 20)
		f.tradeRaw(t, pending, f.cat.ID, trade.KindRelease, trade.Pending)
		got := qaResult(t, f.qaCheck(t, target, f.cat.ID, ""), rules.TradeQuota, rules.Taker)
		if got.Actual != "3" || got.Passed {
			t.Errorf("trade quota = %+v, want 3 of 2, failed", got)
		}
	})
}

// AC-42 and AC-45: when an approver checks a pending trade, the trade
// itself counts once, not as a trade before it nor as a pending take.
func TestAC42QAThePendingTradeBeingDecidedCountsOnce(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	listing := f.tradeRaw(t, shift, f.cat.ID, trade.KindRelease, trade.Pending)
	r := f.qaCheck(t, shift, f.cat.ID, listing)
	if got := qaResult(t, r, rules.TradeQuota, rules.Taker); got.Actual != "1" {
		t.Errorf("taker's trade quota = %+v, want 1", got)
	}
	if got := qaResult(t, r, rules.TradeQuota, rules.Holder); got.Actual != "1" {
		t.Errorf("holder's trade quota = %+v, want 1", got)
	}
	if got := qaResult(t, r, rules.Overlap, rules.Taker); got.Actual != "0" || !got.Passed {
		t.Errorf("overlap = %+v, want none", got)
	}
}

// AC-45: the monthly quota per shift type counts shifts taken in pending
// trades, in the shift's calendar month only.
func TestAC45QATypeQuotaCountsPendingTakesOfTheMonth(t *testing.T) {
	f := newFixture(t)
	december := roster.Month{Year: 2026, Month: time.December}
	f.qaSetRule(t, rules.TypeQuota, rules.Setting{Severity: rules.Override,
		Quotas: []rules.Quota{{Codes: []string{"ช"}, Max: 1}}})
	pendingNov := f.shift(t, f.ward, f.ann, f.morning, 5)
	f.tradeRaw(t, pendingNov, f.cat.ID, trade.KindRelease, trade.Pending)
	pendingDec := f.qaShiftIn(t, f.ward, f.ann, f.morning, december, 1)
	f.tradeRaw(t, pendingDec, f.cat.ID, trade.KindRelease, trade.Pending)
	target := f.shift(t, f.ward, f.ann, f.morning, 10)

	got := qaResult(t, f.qaCheck(t, target, f.cat.ID, ""), rules.TypeQuota, rules.Taker)
	if got.Actual != "2" || got.Passed {
		t.Errorf("AC-45: type quota = %+v, want 2 days of ช (the 5th pending and the 10th), failed", got)
	}
}

// AC-42 with another organisation's data: another organisation sees none
// of this one's trades or pending takes.
func TestAC42QAAnotherOrganisationSeesNoTrades(t *testing.T) {
	f := newFixture(t)
	approved := f.shift(t, f.ward, f.ann, f.morning, 2)
	f.tradeRaw(t, approved, f.cat.ID, trade.KindRelease, trade.Approved)
	pending := f.shift(t, f.ward, f.ann, f.morning, 3)
	f.tradeRaw(t, pending, f.cat.ID, trade.KindRelease, trade.Pending)
	if n := f.qaCount(t, f.cat.ID, november); n != 2 {
		t.Fatalf("Trades(Cat) in her organisation = %d, want 2", n)
	}
	other, err := org.CreateOrg(context.Background(), f.pool, "Other Hospital")
	if err != nil {
		t.Fatal(err)
	}
	testdb.InOrg(t, f.pool, other.ID, func(tx pgx.Tx) error {
		ctx := context.Background()
		n, err := trade.Trades(ctx, tx, f.cat.ID, at(1, 0), at(1, 0).AddDate(0, 1, 0), "")
		if err != nil || n != 0 {
			t.Errorf("AC-42/another org's Trades(Cat) = %d, %v; want 0", n, err)
		}
		ids, err := trade.PendingTakes(ctx, tx, f.cat.ID, "")
		if err != nil || len(ids) != 0 {
			t.Errorf("AC-42/another org's PendingTakes(Cat) = %v, %v; want none", ids, err)
		}
		return nil
	})
}
