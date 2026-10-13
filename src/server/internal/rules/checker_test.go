package rules_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-42 and AC-45: the shifts a taker takes in trades still pending count
// in their schedule after the trade, each once.
func TestAC42PendingTradesCountInTheTakersSchedule(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true) // 07:00 on the 10th
	pending := f.add(t, f.ward.ID, f.ann, f.night, november, 9, true)  // 22:00 on the 9th to 06:00
	own := f.add(t, f.ward5b.ID, f.cat, f.morning, november, 20, true) // Cat's own, far away
	req := rules.Request{ShiftID: shift, TakerID: f.cat.ID}

	t.Run("AC-42/without the pending trade the rest is whole", func(t *testing.T) {
		r, err := f.check(t, req)
		if err != nil {
			t.Fatal(err)
		}
		if got := result(t, r, rules.Rest, rules.Taker); !got.Passed {
			t.Errorf("rest = %+v, want a pass", got)
		}
	})
	t.Run("AC-45/a night she is taking in a pending trade leaves one hour's rest", func(t *testing.T) {
		with := req
		with.Adds = []string{pending, pending, own, shift}
		r, err := f.check(t, with)
		if err != nil {
			t.Fatal(err)
		}
		if got := result(t, r, rules.Rest, rules.Taker); got.Passed || got.Actual != "60" {
			t.Errorf("rest = %+v, want a failure at 60 minutes", got)
		}
		if got := result(t, r, rules.Overlap, rules.Taker); got.Actual != "0" {
			t.Errorf("overlap = %+v, want none: each shift counts once", got)
		}
	})
	t.Run("AC-42/a pending trade of a Draft's shift is not found", func(t *testing.T) {
		draft := f.add(t, f.ward.ID, f.ann, f.morning, december, 3, false)
		with := req
		with.Adds = []string{draft}
		if _, err := f.check(t, with); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("Check = %v, want db.ErrNotFound", err)
		}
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

// AC-59: a Checker gives every check the report Check gives it, and reads
// what the checks share once: a month of open shifts costs about one read
// per shift, not ten.
func TestAC59ACheckerReadsWhatChecksShareOnce(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	f.addRun(t, f.ward.ID, f.ann, f.morning, time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC), 30)
	f.addRun(t, f.ward5b.ID, f.cat, f.night, time.Date(2026, time.November, 3, 0, 0, 0, 0, time.UTC), 5)
	var shifts []string
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		s, err := roster.ScheduleOf(ctx, tx, f.ann.ID, time.Date(2026, time.November, 1, 0, 0, 0, 0, bangkok),
			time.Date(2026, time.December, 1, 0, 0, 0, 0, bangkok))
		for _, x := range s {
			shifts = append(shifts, x.ID)
		}
		return err
	})
	if len(shifts) != 30 {
		t.Fatalf("Ann has %d shifts, want 30", len(shifts))
	}
	now := time.Date(2026, time.October, 1, 0, 0, 0, 0, bangkok)
	var want []rules.Report
	for _, id := range shifts {
		r, err := f.check(t, rules.Request{ShiftID: id, TakerID: f.cat.ID, Now: now})
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, r)
	}
	reads := 0
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		c, err := rules.NewChecker(ctx, countingTx{Tx: tx, reads: &reads})
		if err != nil {
			return err
		}
		if err := c.Preload(ctx, f.cat.ID, time.Date(2026, time.November, 1, 0, 0, 0, 0, bangkok),
			time.Date(2026, time.December, 1, 0, 0, 0, 0, bangkok)); err != nil {
			return err
		}
		for i, id := range shifts {
			got, err := c.Check(ctx, rules.Request{ShiftID: id, TakerID: f.cat.ID, Now: now})
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(got, want[i]) {
				t.Errorf("AC-59: shift %d: Checker = %+v, Check = %+v", i+1, got, want[i])
			}
		}
		return nil
	})
	if limit := len(shifts) + 12; reads > limit {
		t.Errorf("AC-59: %d checks took %d reads, want at most %d", len(shifts), reads, limit)
	}
}

// AC-42: after the transaction writes, a reset Checker reads the shifts
// and the taker's schedule again.
func TestAC42AResetCheckerReadsTheShiftsAndSchedulesAgain(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true) // 07:00 on the 10th
	night := f.add(t, f.ward.ID, f.ann, f.night, november, 9, true)    // 22:00 on the 9th to 06:00
	now := time.Date(2026, time.November, 1, 0, 0, 0, 0, bangkok)
	req := rules.Request{ShiftID: shift, TakerID: f.cat.ID, Now: now}
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		c, err := rules.NewChecker(ctx, tx)
		if err != nil {
			return err
		}
		r, err := c.Check(ctx, req)
		if err != nil {
			return err
		}
		if got := result(t, r, rules.Rest, rules.Taker); !got.Passed {
			t.Errorf("AC-42/before: rest = %+v, want a pass", got)
		}

		if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = $2 WHERE id = $1", night, f.cat.ID); err != nil {
			return err
		}
		c.Reset()
		r, err = c.Check(ctx, req)
		if err != nil {
			return err
		}
		if got := result(t, r, rules.Rest, rules.Taker); got.Passed || got.Actual != "60" {
			t.Errorf("AC-42/after the night is Cat's: rest = %+v, want a failure at 60 minutes", got)
		}

		if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = $2 WHERE id = $1", shift, f.cat.ID); err != nil {
			return err
		}
		c.Reset()
		if _, err := c.Check(ctx, req); !errors.Is(err, rules.ErrOwnShift) {
			t.Errorf("AC-42/after the shift is Cat's: Check = %v, want rules.ErrOwnShift", err)
		}
		return nil
	})
}
