package roster_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-13 and AC-57: within one batch, a night that crosses midnight overlaps
// the holder's early shift the next morning, whatever their order in the
// batch and whoever else's shifts come between; another holder's shift at
// the same time is no overlap.
func TestAC13AC57QAABatchOverlapAcrossMidnightIsRefused(t *testing.T) {
	f := qaFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		early, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "E", Label: "Early", Start: 7 * 60, Length: 8 * 60,
			Colour: "#00ff00", TrackID: f.nursing.ID})
		if err != nil {
			return err
		}
		cat, err := people.Create(ctx, tx, people.NewPerson{StaffID: "N009", Name: "Cat", TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[0].ID, HomeUnitID: f.ward.ID})
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		pl := f.place(t, tx)
		pl.Month = f.month
		catsShift := func(st shifttype.Type, day int) roster.NewShift {
			s, err := roster.Build(pl, f.month.Date(day), st, cat, "")
			if err != nil {
				t.Fatal(err)
			}
			return s
		}
		night := f.buildIn(t, tx, f.month, f.night, 3, "") // 20:00 day 3 to 08:00 day 4
		morning := f.buildIn(t, tx, f.month, early, 4, "") // 07:00 to 15:00 day 4
		catsEarly, catsNight := catsShift(early, 4), catsShift(f.night, 3)
		for _, c := range []struct {
			name  string
			batch []roster.NewShift
		}{
			{"AC-13/the night first", []roster.NewShift{night, catsEarly, morning}},
			{"AC-13/the morning first", []roster.NewShift{morning, catsNight, catsEarly, night}},
		} {
			t.Run(c.name, func(t *testing.T) {
				if _, err := roster.Add(ctx, tx, r, c.batch); !errors.Is(err, roster.ErrOverlap) {
					t.Errorf("Add = %v, want ErrOverlap", err)
				}
				if stored, err := roster.Shifts(ctx, tx, r.ID); err != nil || len(stored) != 0 {
					t.Errorf("shifts after the refusal = %+v, %v; want none", stored, err)
				}
			})
		}
		t.Run("AC-13/two holders on the same night and morning are written", func(t *testing.T) {
			added, err := roster.Add(ctx, tx, r, []roster.NewShift{night, catsEarly})
			if err != nil || len(added) != 2 {
				t.Errorf("Add = %+v, %v; want both shifts", added, err)
			}
		})
		return nil
	})
}

// Two changes worked out from the same revision of a roster in two
// transactions: the one that touches second, after the first commits, is
// refused, even when it waited for the first.
func TestQATouchRefusesTheSecondOfTwoConcurrentChanges(t *testing.T) {
	f := qaFixture(t, testdb.New(t))
	ctx := context.Background()
	var r roster.Roster
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		var err error
		r, _, err = roster.Ensure(ctx, tx, f.ward.ID, f.month)
		return err
	})
	first := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	if _, err := roster.Touch(ctx, first, r.ID, r.Revision); err != nil {
		t.Fatal(err)
	}
	second := testdb.BeginInOrg(t, f.pool, f.org.ID, pgx.ReadCommitted)
	defer func() { _ = second.Rollback(ctx) }()
	secondPID, firstPID := testdb.BackendPID(t, second), testdb.BackendPID(t, first)
	done := make(chan error, 1)
	go func() { _, err := roster.Touch(ctx, second, r.ID, r.Revision); done <- err }()
	testdb.WaitUntilWaitingOn(t, f.pool, secondPID, firstPID, done)
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, roster.ErrStaleRoster) {
		t.Errorf("second Touch at revision %d = %v, want ErrStaleRoster", r.Revision, err)
	}
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		now, err := roster.Get(ctx, tx, r.ID)
		if err != nil || now.Revision != r.Revision+1 {
			t.Errorf("roster = %+v, %v; want revision %d", now, err, r.Revision+1)
		}
		return nil
	})
}
