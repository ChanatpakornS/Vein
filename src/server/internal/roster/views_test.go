package roster_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// ids returns the IDs of shifts, in their order.
func ids(shifts []roster.Listed) []string {
	out := make([]string, 0, len(shifts))
	for _, s := range shifts {
		out = append(out, s.ID)
	}
	return out
}

// AC-18 and AC-19: a person's own shifts, from published rosters only, by
// start, within a range of dates.
func TestAC18HeldByListsAPersonsPublishedShifts(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.night, 3), f.shift(t, tx, f.morning, 2),
			f.shift(t, tx, f.morning, 30)})
		if err != nil {
			return err
		}
		t.Run("AC-18/a Draft's shifts are not listed, the holder's own included", func(t *testing.T) {
			got, err := roster.HeldBy(ctx, tx, f.ann.ID, "2026-11-01", "2026-11-07")
			if err != nil || len(got) != 0 {
				t.Errorf("HeldBy before publishing = %+v, %v; want none", got, err)
			}
		})
		if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
			return err
		}
		t.Run("AC-18/the range's shifts, by start, with the holder's name", func(t *testing.T) {
			got, err := roster.HeldBy(ctx, tx, f.ann.ID, "2026-11-01", "2026-11-07")
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{added[1].ID, added[0].ID}; !slices.Equal(ids(got), want) {
				t.Errorf("HeldBy = %v, want %v", ids(got), want)
			}
			if got[0].HolderName != "Ann" || got[0].UnitID != f.ward.ID || got[0].Date != "2026-11-02" {
				t.Errorf("first = %+v", got[0])
			}
		})
		t.Run("AC-19/both ends of the range are included", func(t *testing.T) {
			got, err := roster.HeldBy(ctx, tx, f.ann.ID, "2026-11-03", "2026-11-30")
			if want := []string{added[0].ID, added[2].ID}; err != nil || !slices.Equal(ids(got), want) {
				t.Errorf("HeldBy = %v, %v; want %v", ids(got), err, want)
			}
		})
		t.Run("AC-19/six weeks at most, ending on or after the start", func(t *testing.T) {
			if _, err := roster.HeldBy(ctx, tx, f.ann.ID, "2026-11-01", "2026-12-12"); err != nil {
				t.Errorf("42 days = %v, want them listed", err)
			}
			for _, c := range [][2]string{{"2026-11-01", "2026-12-13"}, {"2026-11-02", "2026-11-01"}} {
				if _, err := roster.HeldBy(ctx, tx, f.ann.ID, c[0], c[1]); !errors.Is(err, roster.ErrInvalidRange) {
					t.Errorf("HeldBy(%s, %s) = %v, want ErrInvalidRange", c[0], c[1], err)
				}
			}
			for _, c := range [][2]string{{"", "2026-11-01"}, {"2026-11-01", "2026-11-31"}, {"1999-12-31", "2000-01-01"},
				{"2026-11-1", "2026-11-02"}} {
				if _, err := roster.HeldBy(ctx, tx, f.ann.ID, c[0], c[1]); !errors.Is(err, roster.ErrInvalidDate) {
					t.Errorf("HeldBy(%q, %q) = %v, want ErrInvalidDate", c[0], c[1], err)
				}
			}
		})
		t.Run("AC-58/a person ID that is not a UUID", func(t *testing.T) {
			if _, err := roster.HeldBy(ctx, tx, "nobody", "2026-11-01", "2026-11-02"); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("HeldBy = %v, want ErrNotFound", err)
			}
		})
		return nil
	})
}

// AC-20: a day's shifts of the given units, from published rosters only.
func TestAC20OnDayListsADaysPublishedShifts(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.night, 2), f.shift(t, tx, f.morning, 3)})
		if err != nil {
			return err
		}
		if got, err := roster.OnDay(ctx, tx, []string{f.ward.ID}, "2026-11-02"); err != nil || len(got) != 0 {
			t.Errorf("OnDay of a Draft = %+v, %v; want none", got, err)
		}
		if _, _, err := roster.Publish(ctx, tx, r.ID); err != nil {
			return err
		}
		got, err := roster.OnDay(ctx, tx, []string{f.ward.ID}, "2026-11-02")
		if err != nil || !slices.Equal(ids(got), []string{added[0].ID}) || got[0].HolderName != "Ann" {
			t.Errorf("OnDay = %+v, %v; want the night of the 2nd", got, err)
		}
		if got, err := roster.OnDay(ctx, tx, nil, "2026-11-02"); err != nil || len(got) != 0 {
			t.Errorf("OnDay of no units = %+v, %v", got, err)
		}
		if _, err := roster.OnDay(ctx, tx, []string{f.ward.ID}, "2026-02-30"); !errors.Is(err, roster.ErrInvalidDate) {
			t.Errorf("OnDay of 30 February = %v, want ErrInvalidDate", err)
		}
		if _, err := roster.OnDay(ctx, tx, []string{"ward"}, "2026-11-02"); !errors.Is(err, db.ErrNotFound) {
			t.Errorf("OnDay of a malformed unit = %v, want ErrNotFound", err)
		}
		return nil
	})
}
