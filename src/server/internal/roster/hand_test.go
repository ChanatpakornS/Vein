package roster_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-36 and AC-52: Hand gives a shift away only from the holder the caller
// read; a holder that has changed since is refused, and the shift is left
// as it is.
func TestAC36HandComparesTheHolderItReplaces(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	at := time.Date(2026, time.November, 1, 4, 0, 0, 0, time.UTC)
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		bob, err := people.Create(ctx, tx, people.NewPerson{StaffID: "N002", Name: "Bob", TrackID: f.nursing.ID,
			RankID: f.nursing.Ranks[1].ID, HomeUnitID: f.ward.ID})
		if err != nil {
			return err
		}
		r, _, err := roster.Ensure(ctx, tx, f.ward.ID, f.month)
		if err != nil {
			return err
		}
		added, err := roster.Add(ctx, tx, r, []roster.NewShift{f.shift(t, tx, f.morning, 2), f.shift(t, tx, f.morning, 3)})
		if err != nil {
			return err
		}
		id, vacant := added[0].ID, added[1].ID
		t.Run("AC-52/a holder other than the one read is refused", func(t *testing.T) {
			if _, err := roster.Hand(ctx, tx, id, bob.ID, bob.ID, at); !errors.Is(err, roster.ErrHolderChanged) {
				t.Errorf("Hand from Bob = %v, want ErrHolderChanged", err)
			}
			if s, err := roster.GetShift(ctx, tx, id); err != nil || s.HolderID != f.ann.ID || s.Traded {
				t.Errorf("shift = %+v, %v; want Ann's, not traded", s, err)
			}
		})
		t.Run("AC-36/from the holder read, the shift is handed", func(t *testing.T) {
			s, err := roster.Hand(ctx, tx, id, f.ann.ID, bob.ID, at)
			if err != nil || s.HolderID != bob.ID || !s.Traded || s.RosteredHolderID != f.ann.ID {
				t.Errorf("Hand = %+v, %v; want Bob's, traded, rostered to Ann", s, err)
			}
		})
		t.Run("AC-52/a second hand from the old holder is refused", func(t *testing.T) {
			if _, err := roster.Hand(ctx, tx, id, f.ann.ID, f.ann.ID, at); !errors.Is(err, roster.ErrHolderChanged) {
				t.Errorf("Hand again = %v, want ErrHolderChanged", err)
			}
			if s, err := roster.GetShift(ctx, tx, id); err != nil || s.HolderID != bob.ID {
				t.Errorf("shift = %+v, %v; want Bob's still", s, err)
			}
		})
		t.Run("AC-36/a vacant shift is handed from no one", func(t *testing.T) {
			if _, err := tx.Exec(ctx, "UPDATE shifts SET holder_id = NULL WHERE id = $1", vacant); err != nil {
				t.Fatal(err)
			}
			if _, err := roster.Hand(ctx, tx, vacant, f.ann.ID, bob.ID, at); !errors.Is(err, roster.ErrHolderChanged) {
				t.Errorf("Hand of a vacant shift from Ann = %v, want ErrHolderChanged", err)
			}
			if s, err := roster.Hand(ctx, tx, vacant, "", bob.ID, at); err != nil || s.HolderID != bob.ID {
				t.Errorf("Hand of a vacant shift = %+v, %v; want Bob's", s, err)
			}
		})
		t.Run("AC-36/a shift that is not there is not found", func(t *testing.T) {
			if _, err := roster.Hand(ctx, tx, f.ward.ID, f.ann.ID, bob.ID, at); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("Hand of a missing shift = %v, want db.ErrNotFound", err)
			}
		})
		return nil
	})
}
