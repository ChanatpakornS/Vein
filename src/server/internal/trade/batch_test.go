package trade_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/trade"
)

// TradesOf and PendingTakesOf count many people at once as Trades and
// PendingTakes count each: the trade quota of TestAC45's month.
func TestTradesOfAndPendingTakesOfReadManyPeopleAsOneDoes(t *testing.T) {
	f := newFixture(t)
	given := f.shift(t, f.ward5b, f.cat, f.morning, 2)
	taken := f.shift(t, f.ward, f.ann, f.morning, 3)
	pending := f.shift(t, f.ward, f.ann, f.night, 4)
	last := f.shift(t, f.ward, f.ann, f.morning, 30)
	f.tradeRaw(t, given, f.dee.ID, trade.KindRelease, trade.Approved)
	f.tradeRaw(t, taken, f.cat.ID, trade.KindRelease, trade.Approved)
	pendingListing := f.tradeRaw(t, pending, f.cat.ID, trade.KindRelease, trade.Pending)
	f.tradeRaw(t, last, f.dee.ID, trade.KindRelease, trade.Approved)
	everyone := []string{f.ann.ID, strings.ToUpper(f.cat.ID), f.dee.ID, f.eve.ID}
	from, to := at(1, 0), at(1, 0).AddDate(0, 1, 0)
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for _, except := range []string{"", pendingListing} {
			many, err := trade.TradesOf(ctx, tx, everyone, from, to, except)
			if err != nil {
				return err
			}
			takes, err := trade.PendingTakesOf(ctx, tx, everyone, except)
			if err != nil {
				return err
			}
			for _, id := range everyone {
				one, err := trade.Trades(ctx, tx, id, from, to, except)
				if err != nil {
					return err
				}
				if many[strings.ToLower(id)] != one {
					t.Errorf("except %q: TradesOf[%s] = %d, Trades = %d", except, id, many[strings.ToLower(id)], one)
				}
				oneTakes, err := trade.PendingTakes(ctx, tx, id, except)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(takes[strings.ToLower(id)], oneTakes) {
					t.Errorf("except %q: PendingTakesOf[%s] = %v, PendingTakes = %v", except, id, takes[strings.ToLower(id)], oneTakes)
				}
			}
		}
		many, err := trade.TradesOf(ctx, tx, everyone, from, to, "")
		if err != nil {
			return err
		}
		if want := map[string]int{f.ann.ID: 3, f.cat.ID: 3, f.dee.ID: 2}; !reflect.DeepEqual(many, want) {
			t.Errorf("TradesOf = %v, want %v: Eve, with none, left out", many, want)
		}
		if _, err := trade.TradesOf(ctx, tx, []string{"nope"}, from, to, ""); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("TradesOf(malformed) = %v, want ErrNotFound", err)
		}
		if _, err := trade.PendingTakesOf(ctx, tx, []string{"nope"}, ""); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("PendingTakesOf(malformed) = %v, want ErrNotFound", err)
		}
		return nil
	})
}

// A checker prepared for many takers of one shift checks each reading
// nothing more, with the report an unprepared one gives.
func TestAPreparedCheckerChecksManyTakersReadingNothingMore(t *testing.T) {
	f := newFixture(t)
	shift := f.shift(t, f.ward, f.ann, f.morning, 10)
	takers := append([]people.Person{f.cat}, f.staffOf(t, f.ward5b, "T", 5)...)
	for i, p := range takers {
		f.shift(t, f.ward5b, p, f.night, 8+i%3)
	}
	ids := make([]string, 0, len(takers))
	for _, p := range takers {
		ids = append(ids, p.ID)
	}
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		s, err := roster.GetShift(ctx, tx, shift)
		if err != nil {
			return err
		}
		var want []rules.Report
		for _, id := range ids {
			r, err := trade.CheckFor(ctx, tx, s, id, "", at(1, 0))
			if err != nil {
				return err
			}
			want = append(want, r)
		}
		reads := 0
		c, err := trade.NewCheckerFor(ctx, countingTx{Tx: tx, reads: &reads}, at(1, 0))
		if err != nil {
			return err
		}
		if err := c.Prepare(ctx, s, ids, ""); err != nil {
			return err
		}
		prepared := reads
		for i, id := range ids {
			got, err := c.Check(ctx, s, id, "")
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(got, want[i]) {
				t.Errorf("taker %d: prepared = %+v, unprepared = %+v", i+1, got, want[i])
			}
		}
		if reads != prepared {
			t.Errorf("%d checks after preparing took %d reads, want 0", len(ids), reads-prepared)
		}
		return nil
	})
}

// staffOf commits n more RNs at home in unit u, named by prefix, and
// returns them.
func (f fixture) staffOf(t *testing.T, u org.Unit, prefix string, n int) []people.Person {
	t.Helper()
	var out []people.Person
	f.in(t, func(ctx context.Context, tx pgx.Tx) error {
		for i := range n {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: fmt.Sprintf("%s%03d", prefix, i), Name: fmt.Sprintf("%s %d", prefix, i),
				TrackID: f.nursing.ID, RankID: f.nursing.Ranks[0].ID, HomeUnitID: u.ID})
			if err != nil {
				return err
			}
			out = append(out, p)
		}
		return nil
	})
	return out
}
