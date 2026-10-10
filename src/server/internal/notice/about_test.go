package notice_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/shifttype"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// shiftIn adds Ann's shift on the first day of the fixture's roster, in
// tx, and returns its ID.
func (f fixture) shiftIn(ctx context.Context, t *testing.T, tx pgx.Tx) string {
	t.Helper()
	tree, err := org.LoadTree(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	loc, err := roster.Location(f.org.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	st, err := shifttype.Create(ctx, tx, shifttype.Fields{Code: "ช", Label: "ช", Start: 7 * 60, Length: 8 * 60,
		Colour: "#ffd700", TrackID: f.ann.TrackID})
	if err != nil {
		t.Fatal(err)
	}
	s, err := roster.Build(roster.Place{Tree: tree, UnitID: f.roster.UnitID, Month: f.roster.Month, Loc: loc},
		f.roster.Month.Date(1), st, f.ann, "")
	if err != nil {
		t.Fatal(err)
	}
	added, err := roster.Add(ctx, tx, f.roster, []roster.NewShift{s})
	if err != nil {
		t.Fatal(err)
	}
	return added[0].ID
}

// AC-30: About tells each active person named, once, about the shift, and
// List shows which shift.
func TestAC30AboutTellsEachActivePersonOnce(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	var shift string
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		shift = f.shiftIn(ctx, t, tx)
		told, err := notice.About(ctx, tx, notice.KindTradeCancelled, strings.ToUpper(shift),
			[]string{f.ann.ID, strings.ToUpper(f.ann.ID), f.ben.ID, f.cat.ID, other.ann.ID})
		if err != nil || told != 2 {
			t.Errorf("About = %d, %v; want Ann and Ben told, once each", told, err)
		}
		for _, c := range []struct {
			name string
			id   string
			want int
		}{{"AC-30/Ann is told once", f.ann.ID, 1}, {"AC-30/Ben is told", f.ben.ID, 1},
			{"AC-30/Cat, switched off, is not told", f.cat.ID, 0}, {"AC-30/Dee, not named, is not told", f.dee.ID, 0}} {
			t.Run(c.name, func(t *testing.T) {
				list, _, err := notice.List(ctx, tx, c.id)
				if err != nil || len(list) != c.want {
					t.Fatalf("List = %+v, %v; want %d", list, err, c.want)
				}
				if c.want == 1 {
					if n := list[0]; n.Kind != notice.KindTradeCancelled || n.ShiftID != shift || n.RosterID != "" {
						t.Errorf("notice = %+v", n)
					}
				}
			})
		}
		t.Run("AC-30/no one named tells no one", func(t *testing.T) {
			if told, err := notice.About(ctx, tx, notice.KindTradeExpired, shift, nil); err != nil || told != 0 {
				t.Errorf("About = %d, %v; want 0", told, err)
			}
		})
		t.Run("AC-30/IDs that are not UUIDs are refused before the database sees them", func(t *testing.T) {
			if _, err := notice.About(ctx, tx, notice.KindTradeExpired, "not-a-uuid", []string{f.ann.ID}); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("About with a bad shift = %v, want not found", err)
			}
			if _, err := notice.About(ctx, tx, notice.KindTradeExpired, shift, []string{"not-a-uuid"}); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("About with a bad person = %v, want not found", err)
			}
			var one int
			if err := tx.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
				t.Errorf("transaction unusable: %v", err)
			}
		})
		return nil
	})
	t.Run("AC-58/another organisation's shift tells no one", func(t *testing.T) {
		testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
			if told, err := notice.About(ctx, tx, notice.KindTradeCancelled, shift, []string{other.ann.ID}); err != nil || told != 0 {
				t.Errorf("About = %d, %v; want 0", told, err)
			}
			return nil
		})
	})
}
