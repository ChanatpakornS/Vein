package rules_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/rules"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// For AC-74: a Checker that preloads many takers, the shift and their
// schedules checks each of them reading nothing more, and gives each the
// report Check gives: the reads do not grow with the takers.
func TestACheckerPreloadsManyTakersInAFixedNumberOfReads(t *testing.T) {
	f := newTrading(t, testdb.New(t))
	shift := f.add(t, f.ward.ID, f.ann, f.morning, november, 10, true)
	takers := []people.Person{f.cat}
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		for i := range 5 {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: fmt.Sprintf("T%04d", i), Name: fmt.Sprintf("Taker %d", i),
				TrackID: f.nursing.ID, RankID: f.nursing.Ranks[0].ID, HomeUnitID: f.ward5b.ID})
			if err != nil {
				return err
			}
			takers = append(takers, p)
		}
		return nil
	})
	for i, p := range takers {
		f.add(t, f.ward5b.ID, p, f.night, november, 9-i%3, true)
	}
	now := time.Date(2026, time.November, 1, 0, 0, 0, 0, bangkok)
	ids := make([]string, 0, len(takers))
	want := make([]rules.Report, 0, len(takers))
	for _, p := range takers {
		r, err := f.check(t, rules.Request{ShiftID: shift, TakerID: p.ID, Now: now})
		if err != nil {
			t.Fatal(err)
		}
		ids, want = append(ids, p.ID), append(want, r)
	}
	var preload, checks int
	f.in(t, func(ctx context.Context, tx pgx.Tx, _ *org.Tree) error {
		reads := 0
		c, err := rules.NewChecker(ctx, countingTx{Tx: tx, reads: &reads})
		if err != nil {
			return err
		}
		reads = 0
		s, err := roster.GetScheduled(ctx, tx, shift)
		if err != nil {
			return err
		}
		if err := c.PreloadPeople(ctx, append([]string{f.ann.ID}, ids...)); err != nil {
			return err
		}
		if err := c.PreloadShifts(ctx, []string{shift}); err != nil {
			return err
		}
		if err := c.PreloadSchedules(ctx, ids, s.StartsAt, s.EndsAt); err != nil {
			return err
		}
		preload, reads = reads, 0
		for i, id := range ids {
			got, err := c.Check(ctx, rules.Request{ShiftID: shift, TakerID: id, Now: now})
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(got, want[i]) {
				t.Errorf("AC-74: taker %d: preloaded Checker = %+v, Check = %+v", i+1, got, want[i])
			}
		}
		checks = reads
		return nil
	})
	t.Run("the preload reads people, their track's rules, the shift and the schedules once each", func(t *testing.T) {
		if preload != 5 {
			t.Errorf("preloading %d takers took %d reads, want 5", len(takers), preload)
		}
	})
	t.Run("the checks read nothing more", func(t *testing.T) {
		if checks != 0 {
			t.Errorf("%d checks took %d reads, want 0", len(takers), checks)
		}
	})
}
