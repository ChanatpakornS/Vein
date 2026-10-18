package notice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-64: RosterChanged tells no one about another organisation's shift, and
// never another organisation's person; an ID that is not a UUID is not found.
func TestAC64QARosterChangedStaysInItsOrganisation(t *testing.T) {
	pool := testdb.New(t)
	f, g := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	var theirs string
	testdb.InOrg(t, pool, g.org.ID, func(tx pgx.Tx) error {
		theirs = g.shiftIn(ctx, t, tx)
		return nil
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		ours := f.shiftIn(ctx, t, tx)
		t.Run("AC-64/other org's shift tells no one", func(t *testing.T) {
			if told, err := notice.RosterChanged(ctx, tx, theirs, []string{f.ann.ID}); err != nil || told != 0 {
				t.Errorf("RosterChanged = %d, %v; want 0, nil", told, err)
			}
		})
		t.Run("AC-64/other org's person is not told", func(t *testing.T) {
			if told, err := notice.RosterChanged(ctx, tx, ours, []string{g.ann.ID}); err != nil || told != 0 {
				t.Errorf("RosterChanged = %d, %v; want 0, nil", told, err)
			}
		})
		t.Run("AC-64/no one to tell tells no one", func(t *testing.T) {
			if told, err := notice.RosterChanged(ctx, tx, ours, nil); err != nil || told != 0 {
				t.Errorf("RosterChanged = %d, %v; want 0, nil", told, err)
			}
		})
		t.Run("AC-64/an ID that is not a UUID is not found", func(t *testing.T) {
			if _, err := notice.RosterChanged(ctx, tx, "not-a-uuid", []string{f.ann.ID}); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("shift: err = %v, want db.ErrNotFound", err)
			}
			if _, err := notice.RosterChanged(ctx, tx, ours, []string{"not-a-uuid"}); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("person: err = %v, want db.ErrNotFound", err)
			}
		})
		if list, _, err := notice.List(ctx, tx, f.ann.ID); err != nil || len(list) != 0 {
			t.Errorf("AC-64: Ann's notices = %+v, %v; want none", list, err)
		}
		return nil
	})
	testdb.InOrg(t, pool, g.org.ID, func(tx pgx.Tx) error {
		if list, _, err := notice.List(ctx, tx, g.ann.ID); err != nil || len(list) != 0 {
			t.Errorf("AC-64: the other org's Ann's notices = %+v, %v; want none", list, err)
		}
		return nil
	})
}
