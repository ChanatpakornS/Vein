package rbac_test

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-73: the role-assignment list comes a page at a time, by unit, then
// staff ID, each page after the key of the one before's last assignment,
// of the units asked for only.
func TestAC73AssignmentsComeAPageAtATime(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newStored(t, pool)
	var want []string
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		for _, a := range []struct {
			person, unit string
			role         rbac.BuiltinRole
		}{
			{s.bee.ID, s.ward.ID, rbac.Staff}, {s.ann.ID, s.ward.ID, rbac.Staff}, {s.ann.ID, s.ward.ID, rbac.Approver},
			{s.ann.ID, s.surgery.ID, rbac.Approver}, {s.bee.ID, s.org.RootUnitID, rbac.OrgAdmin},
		} {
			if _, err := rbac.Assign(ctx, tx, a.person, a.unit, rbac.RoleRef{Builtin: a.role}); err != nil {
				return err
			}
		}
		return nil
	})
	page := func(units []string, after *rbac.AssignmentKey, limit int) ([]rbac.Listed, bool) {
		t.Helper()
		var list []rbac.Listed
		var more bool
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			var err error
			list, more, err = rbac.AssignmentPage(ctx, tx, units, after, limit)
			return err
		})
		return list, more
	}
	units := []string{s.surgery.ID, s.ward.ID}
	all, _ := page(units, nil, 10)
	for _, a := range all {
		want = append(want, a.ID)
	}
	t.Run("AC-73/pages of two, by unit, then staff ID, of the units asked for, until no more follow", func(t *testing.T) {
		if len(all) != 4 || !slices.IsSortedFunc(all, func(a, b rbac.Listed) int {
			return cmp.Or(cmp.Compare(a.UnitID, b.UnitID), cmp.Compare(a.StaffID, b.StaffID))
		}) {
			t.Fatalf("assignments = %+v, want the four at Surgery and Ward 5A, by unit then staff ID", all)
		}
		var got []string
		var after *rbac.AssignmentKey
		for pages := 1; ; pages++ {
			list, more := page(units, after, 2)
			for _, a := range list {
				got = append(got, a.ID)
			}
			if !more {
				if pages != 2 {
					t.Errorf("%d pages, want 2", pages)
				}
				break
			}
			last := list[len(list)-1]
			after = &rbac.AssignmentKey{UnitID: last.UnitID, StaffID: last.StaffID, ID: last.ID}
		}
		if !slices.Equal(got, want) {
			t.Errorf("pages = %v, want %v", got, want)
		}
	})
	t.Run("AC-73/no units or no room asks nothing; an ID that is not a UUID is not found", func(t *testing.T) {
		if list, more := page(nil, nil, 10); len(list) != 0 || more {
			t.Errorf("no units = %+v, more %v", list, more)
		}
		if list, more := page(units, nil, 0); len(list) != 0 || more {
			t.Errorf("limit 0 = %+v, more %v", list, more)
		}
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			_, _, err := rbac.AssignmentPage(ctx, tx, units, &rbac.AssignmentKey{UnitID: "nope", ID: s.ann.ID}, 1)
			if !errors.Is(err, db.ErrNotFound) {
				t.Errorf("after a malformed unit = %v, want ErrNotFound", err)
			}
			return nil
		})
	})
}
