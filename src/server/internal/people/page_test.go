package people_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// staffIDs returns the staff IDs of list, in its order.
func staffIDs(list []people.Person) []string {
	ids := make([]string, 0, len(list))
	for _, p := range list {
		ids = append(ids, p.StaffID)
	}
	return ids
}

// AC-73: the people list comes a page at a time, by staff ID, each page
// after the key of the one before's last person, of the home units asked
// for, and searched by name or staff ID on the server, in any case.
func TestAC73PeopleComeAPageAtATimeAndAreSearched(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		for _, p := range []people.NewPerson{
			f.rn("N001", f.ward5A.ID), f.rn("N002", f.ward5A.ID), f.rn("N003", f.ward5A.ID),
			f.rn("N004", f.ward5B.ID), f.rn("X005", f.ward5A.ID),
		} {
			if p.StaffID == "X005" {
				p.Name = "สมศรี มีสุข"
			}
			if _, err := people.Create(ctx, tx, p); err != nil {
				return err
			}
		}
		return nil
	})
	page := func(q people.PageQuery) ([]people.Person, bool) {
		t.Helper()
		var list []people.Person
		var more bool
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			var err error
			list, more, err = people.Page(ctx, tx, q)
			return err
		})
		return list, more
	}
	ward := []string{f.ward5A.ID}
	t.Run("AC-73/pages of two of Ward 5A's people, by staff ID, until no more follow", func(t *testing.T) {
		var got []string
		var after *people.Key
		for pages := 0; ; pages++ {
			list, more := page(people.PageQuery{HomeUnits: ward, After: after, Limit: 2})
			got = append(got, staffIDs(list)...)
			if !more {
				if pages != 1 || len(list) != 2 {
					t.Errorf("last page = %v after %d pages, want the second, of two", staffIDs(list), pages)
				}
				break
			}
			last := list[len(list)-1]
			after = &people.Key{StaffID: last.StaffID, ID: last.ID}
		}
		if want := []string{"N001", "N002", "N003", "X005"}; !slices.Equal(got, want) {
			t.Errorf("pages = %v, want %v: Ward 5B's N004 left out", got, want)
		}
	})
	t.Run("AC-73/a search finds people by name or staff ID, in any case", func(t *testing.T) {
		both := []string{f.ward5A.ID, f.ward5B.ID}
		for _, c := range []struct {
			search string
			want   []string
		}{
			{"nurse n00", []string{"N001", "N002", "N003", "N004"}},
			{"x0", []string{"X005"}},
			{"มีสุข", []string{"X005"}},
			{"004", []string{"N004"}},
			{"%", nil},
		} {
			list, more := page(people.PageQuery{HomeUnits: both, Search: c.search, Limit: 10})
			if got := staffIDs(list); !slices.Equal(got, c.want) || more {
				t.Errorf("search %q = %v, more %v; want %v", c.search, got, more, c.want)
			}
		}
	})
	t.Run("AC-73/no units or no room asks nothing; an ID that is not a UUID is not found", func(t *testing.T) {
		if list, more := page(people.PageQuery{Limit: 10}); len(list) != 0 || more {
			t.Errorf("no units = %v, more %v", staffIDs(list), more)
		}
		if list, more := page(people.PageQuery{HomeUnits: ward}); len(list) != 0 || more {
			t.Errorf("limit 0 = %v, more %v", staffIDs(list), more)
		}
		testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
			_, _, err := people.Page(ctx, tx, people.PageQuery{HomeUnits: ward, After: &people.Key{StaffID: "N001", ID: "nope"}, Limit: 1})
			if !errors.Is(err, db.ErrNotFound) {
				t.Errorf("after a malformed ID = %v, want ErrNotFound", err)
			}
			return nil
		})
	})
}
