package trade_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// AC-45: a listing ID that is not a UUID is not found, and leaves the
// transaction usable.
func TestAC45AListingIDThatIsNoUUIDIsNotFound(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		alive := func(t *testing.T) {
			t.Helper()
			var one int
			if err := tx.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
				t.Fatalf("the transaction is aborted: %v", err)
			}
		}
		t.Run("AC-45/Trades", func(t *testing.T) {
			if _, err := trade.Trades(ctx, tx, f.cat.ID, at(1, 0), at(1, 0).AddDate(0, 1, 0), "abc"); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Trades = %v, want db.ErrNotFound", err)
			}
			alive(t)
		})
		t.Run("AC-42/PendingTakes", func(t *testing.T) {
			if _, err := trade.PendingTakes(ctx, tx, f.cat.ID, "abc"); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("PendingTakes = %v, want db.ErrNotFound", err)
			}
			alive(t)
		})
		t.Run("AC-42/an action's check", func(t *testing.T) {
			s, err := roster.GetShift(ctx, tx, shift)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := trade.CheckFor(ctx, tx, s, f.cat.ID, "abc", at(1, 0)); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("CheckFor = %v, want db.ErrNotFound", err)
			}
			alive(t)
		})
		return nil
	})
}

// AC-42: a pending take of a shift whose roster is no longer published is
// not in the taker's schedule, and does not stop the taker's other checks.
func TestAC42APendingTakeOfAnUnpublishedShiftIsNotAnAdd(t *testing.T) {
	f := newFixture(t)
	night := f.shift(t, f.ward, f.ann, f.night, 30) // 23:00 on 30 November to 07:00
	f.tradeRaw(t, night, f.cat.ID, trade.KindRelease, trade.Pending)
	afternoon := f.qaShiftIn(t, f.ward, f.ann, f.afternoon, roster.Month{Year: 2026, Month: time.December}, 1) // 15:00 on 1 December
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE rosters SET status = 'draft', published_at = NULL
			WHERE id = (SELECT roster_id FROM shifts WHERE id = $1)`, night)
		return err
	})
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		got, err := trade.PendingTakes(ctx, tx, f.cat.ID, "")
		if err != nil || len(got) != 0 {
			t.Errorf("AC-42/PendingTakes = %v, %v; want none", got, err)
		}
		s, err := roster.GetShift(ctx, tx, afternoon)
		if err != nil {
			return err
		}
		r, err := trade.CheckFor(ctx, tx, s, f.cat.ID, "", at(1, 0))
		if err != nil {
			t.Fatalf("AC-42/CheckFor = %v, want a report", err)
		}
		if x := qaResult(t, r, rules.Rest, rules.Taker); !x.Passed {
			t.Errorf("AC-42/rest = %+v, want a pass: the night is no longer published", x)
		}
		return nil
	})
}

// AC-42 and AC-45: after a write, a reset checker reads again the
// holders, the schedules, the trades and the pending takes.
func TestAC42AResetCheckerSeesTheTransactionsWrites(t *testing.T) {
	f := newFixture(t)
	night := f.shift(t, f.ward, f.ann, f.night, 9)          // 23:00 on the 9th to 07:00
	afternoon := f.shift(t, f.ward, f.ann, f.afternoon, 10) // 15:00 on the 10th
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		c, err := trade.NewCheckerFor(ctx, tx, at(1, 0))
		if err != nil {
			return err
		}
		s, err := roster.GetShift(ctx, tx, afternoon)
		if err != nil {
			return err
		}
		r, err := c.Check(ctx, s, f.cat.ID, "")
		if err != nil {
			return err
		}
		if x := qaResult(t, r, rules.TradeQuota, rules.Taker); x.Actual != "1" {
			t.Errorf("AC-45/before: Cat's trades = %+v, want 1", x)
		}
		if x := qaResult(t, r, rules.Rest, rules.Taker); !x.Passed {
			t.Errorf("AC-42/before: rest = %+v, want a pass", x)
		}

		if _, err := f.tradeIn(ctx, tx, night, f.cat.ID, trade.KindRelease, trade.Pending); err != nil {
			return err
		}
		c.Reset()
		r, err = c.Check(ctx, s, f.cat.ID, "")
		if err != nil {
			return err
		}
		if x := qaResult(t, r, rules.TradeQuota, rules.Taker); x.Actual != "2" {
			t.Errorf("AC-45/after a pending trade: Cat's trades = %+v, want 2", x)
		}
		if x := qaResult(t, r, rules.Rest, rules.Taker); x.Passed || x.Actual != "480" {
			t.Errorf("AC-42/after a pending trade: rest = %+v, want a failure at 480", x)
		}

		if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = $2 WHERE id = $1", afternoon, f.cat.ID); err != nil {
			return err
		}
		c.Reset()
		if _, err := c.Check(ctx, s, f.cat.ID, ""); !errors.Is(err, rules.ErrOwnShift) {
			t.Errorf("AC-42/after the shift is given to Cat: Check = %v, want rules.ErrOwnShift", err)
		}
		return nil
	})
}

// countingTx counts the statements that read rows.
type countingTx struct {
	pgx.Tx
	reads *int
}

func (tx countingTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	*tx.reads++
	return tx.Tx.Query(ctx, sql, args...)
}

func (tx countingTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	*tx.reads++
	return tx.Tx.QueryRow(ctx, sql, args...)
}

// AC-59: a listing ID in another case is the same listing, read once.
func TestAC59AListingIDInAnyCaseIsReadOnce(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	listing := f.tradeRaw(t, shift, f.cat.ID, trade.KindRelease, trade.Pending)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := roster.GetShift(ctx, tx, shift)
		if err != nil {
			return err
		}
		reads := 0
		c, err := trade.NewCheckerFor(ctx, countingTx{Tx: tx, reads: &reads}, at(1, 0))
		if err != nil {
			return err
		}
		if _, err := c.Check(ctx, s, f.cat.ID, strings.ToLower(listing)); err != nil {
			return err
		}
		before := reads
		if _, err := c.Check(ctx, s, strings.ToUpper(f.cat.ID), strings.ToUpper(listing)); err != nil {
			return err
		}
		if reads != before {
			t.Errorf("AC-59: the same check in upper case took %d more reads, want 0", reads-before)
		}
		return nil
	})
}
