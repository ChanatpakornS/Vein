package roster_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-32: AddVacancy adds a shift no one holds; a shift with a holder, or a
// date outside the roster's month, is refused and leaves tx usable.
func TestAC32AddVacancyAddsAnUnheldShift(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		held := f.shift(t, tx, f.morning, 2)
		t.Run("AC-32/a shift with a holder is refused", func(t *testing.T) {
			if _, err := roster.AddVacancy(ctx, tx, r, held); err == nil {
				t.Errorf("AddVacancy of Ann's shift = nil, want an error")
			}
		})
		t.Run("AC-32/a date outside the month is refused", func(t *testing.T) {
			v := held
			v.HolderID, v.Date = "", "2001-01-01"
			if _, err := roster.AddVacancy(ctx, tx, r, v); !errors.Is(err, roster.ErrInvalidDate) {
				t.Errorf("AddVacancy = %v, want ErrInvalidDate", err)
			}
		})
		t.Run("AC-32/the vacancy is stored with no holder", func(t *testing.T) {
			v := held
			v.HolderID = ""
			s, err := roster.AddVacancy(ctx, tx, r, v)
			if err != nil || s.HolderID != "" || s.RosteredHolderID != "" || s.Traded || s.RosterID != r.ID || s.Date != v.Date {
				t.Fatalf("AddVacancy = %+v, %v", s, err)
			}
			if got, err := roster.GetShift(ctx, tx, s.ID); err != nil || got.HolderID != "" || !got.StartsAt.Equal(s.StartsAt) {
				t.Errorf("GetShift = %+v, %v; want %+v", got, err, s)
			}
		})
		return nil
	})
}
