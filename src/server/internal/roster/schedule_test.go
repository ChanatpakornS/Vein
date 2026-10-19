package roster_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// For AC-74: ScheduledIn and SchedulesOf read many shifts and many people's
// schedules in one statement each, as GetScheduled and ScheduleOf read
// one: published shifts only.
func TestScheduledInAndSchedulesOfReadManyAtOnce(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		ben, err := people.Create(ctx, tx, people.NewPerson{StaffID: "N002", Name: "Ben", TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[1].ID, HomeUnitID: f.ward.ID})
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		bens, err := roster.Build(f.place(t, tx), f.month.Date(4), f.morning, ben, "")
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.morning, 2), f.shift(t, tx, f.night, 3), bens})
		if err != nil {
			return err
		}
		draft, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month.Next())
		if err != nil {
			return err
		}
		next := roster.Place{Tree: f.place(t, tx).Tree, UnitID: f.ward.ID, Month: f.month.Next(), Loc: mustLoc(t, f.org.TimeZone)}
		drafted, err := roster.Build(next, f.month.Next().Date(1), f.morning, f.ann, "")
		if err != nil {
			return err
		}
		unpublished, err := roster.Add(ctx, tx, draft, []roster.NewShift{drafted})
		if err != nil {
			return err
		}
		if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
			return err
		}
		ids := []string{strings.ToUpper(added[0].ID), added[2].ID, unpublished[0].ID, testdb.NewID(t, tx)}
		t.Run("ScheduledIn reads the published shifts named, by lower-cased ID", func(t *testing.T) {
			got, err := roster.ScheduledIn(ctx, tx, ids)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 2 || got[added[0].ID].Code != "ช" || got[added[2].ID].HolderID != ben.ID {
				t.Errorf("ScheduledIn = %+v, want Ann's and Ben's published shifts only", got)
			}
			one, err := roster.GetScheduled(ctx, tx, added[0].ID)
			if err != nil || got[added[0].ID] != one {
				t.Errorf("ScheduledIn's shift = %+v, GetScheduled's = %+v, %v", got[added[0].ID], one, err)
			}
		})
		from := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2026, time.December, 31, 0, 0, 0, 0, time.UTC)
		t.Run("SchedulesOf reads each person's published schedule, as ScheduleOf does", func(t *testing.T) {
			got, err := roster.SchedulesOf(ctx, tx, []string{strings.ToUpper(f.ann.ID), ben.ID, testdb.NewID(t, tx)}, from, to)
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{f.ann.ID, ben.ID} {
				one, err := roster.ScheduleOf(ctx, tx, id, from, to)
				if err != nil || !slices.Equal(got[id], one) {
					t.Errorf("SchedulesOf[%s] = %+v, ScheduleOf = %+v, %v", id, got[id], one, err)
				}
			}
			if len(got) != 2 || len(got[f.ann.ID]) != 2 || len(got[ben.ID]) != 1 {
				t.Errorf("SchedulesOf = %+v, want Ann's two published shifts and Ben's one", got)
			}
		})
		t.Run("an ID that is not a UUID", func(t *testing.T) {
			if _, err := roster.ScheduledIn(ctx, tx, []string{"nope"}); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("ScheduledIn = %v, want ErrNotFound", err)
			}
			if _, err := roster.SchedulesOf(ctx, tx, []string{"nope"}, from, to); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("SchedulesOf = %v, want ErrNotFound", err)
			}
		})
		t.Run("none asked, none read", func(t *testing.T) {
			if got, err := roster.ScheduledIn(ctx, tx, nil); err != nil || len(got) != 0 {
				t.Errorf("ScheduledIn(nil) = %v, %v", got, err)
			}
			if got, err := roster.SchedulesOf(ctx, tx, nil, from, to); err != nil || len(got) != 0 {
				t.Errorf("SchedulesOf(nil) = %v, %v", got, err)
			}
		})
		return nil
	})
}
