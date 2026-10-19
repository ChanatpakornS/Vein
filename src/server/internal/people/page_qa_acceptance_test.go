package people_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-73 (QA): the page boundaries of people.Page: the tie on staff ID
// broken by ID, an exact last page, a key past the end, a search's wildcards
// taken literally, a search paged, inactive people kept, and another
// organisation's units reading no one.
func TestAC73QAPageBoundaries(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	f := newFixture(t, pool)
	other := newFixture(t, pool)
	created := map[string]people.Person{}
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		for _, c := range []struct{ staffID, name, home string }{
			{"N001", "Ann Lee", f.ward5A.ID},
			{"N_01", "Bo_b", f.ward5A.ID},
			{"NA01", "Cat", f.ward5A.ID},
			{"N%01", "100% Dee", f.ward5A.ID},
			{"N002", `Back\slash`, f.ward5A.ID},
			{"T001", "สมศรี มีสุข", f.ward5A.ID},
			{"B001", "Ben", f.ward5B.ID},
		} {
			in := f.rn(c.staffID, c.home)
			in.Name = c.name
			p, err := people.Create(ctx, tx, in)
			if err != nil {
				return err
			}
			created[c.staffID] = p
		}
		_, err := people.SetActive(ctx, tx, created["N002"].ID, false)
		return err
	})
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		in := other.rn("N001", other.ward5A.ID)
		in.Name = "Ann Lee"
		_, err := people.Create(ctx, tx, in)
		return err
	})
	page := func(t *testing.T, q people.PageQuery) ([]people.Person, bool) {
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
	both := []string{f.ward5A.ID, f.ward5B.ID}
	// all is everyone, by staff ID in the database's order, which places
	// punctuation as its collation does.
	everyone, more := page(t, people.PageQuery{HomeUnits: both, Limit: 100})
	all := staffIDs(everyone)

	t.Run("AC-73/an empty search lists everyone at home in the units, by staff ID", func(t *testing.T) {
		want := []string{"B001", "N%01", "N001", "N002", "NA01", "N_01", "T001"}
		if sorted := slices.Sorted(slices.Values(all)); !slices.Equal(sorted, want) || more {
			t.Errorf("everyone = %v, more %v; want %v", all, more, want)
		}
		if all[0] != "B001" || all[len(all)-1] != "T001" {
			t.Errorf("everyone = %v, want by staff ID", all)
		}
	})
	t.Run("AC-73/pages of one hold the list once each, in its order", func(t *testing.T) {
		var got []string
		var after *people.Key
		for pages := 1; pages <= len(all)+1; pages++ {
			list, more := page(t, people.PageQuery{HomeUnits: both, After: after, Limit: 1})
			got = append(got, staffIDs(list)...)
			if !more {
				break
			}
			last := list[len(list)-1]
			after = &people.Key{StaffID: last.StaffID, ID: last.ID}
		}
		if !slices.Equal(got, all) {
			t.Errorf("pages of one = %v, want %v", got, all)
		}
	})
	t.Run("AC-73/a limit equal to what is left is the last page", func(t *testing.T) {
		list, more := page(t, people.PageQuery{HomeUnits: both, Limit: len(all)})
		if len(list) != len(all) || more {
			t.Errorf("limit %d = %v, more %v; want all, no more", len(all), staffIDs(list), more)
		}
		list, more = page(t, people.PageQuery{HomeUnits: both, Limit: len(all) - 1})
		if len(list) != len(all)-1 || !more {
			t.Errorf("limit %d = %v, more %v; want one fewer, more", len(all)-1, staffIDs(list), more)
		}
	})
	t.Run("AC-73/a key on a staff ID is broken by ID", func(t *testing.T) {
		n001 := created["N001"]
		list, _ := page(t, people.PageQuery{HomeUnits: both, Limit: 1,
			After: &people.Key{StaffID: "N001", ID: "00000000-0000-4000-8000-000000000001"}})
		if got := staffIDs(list); !slices.Equal(got, []string{"N001"}) {
			t.Errorf("after (N001, the lowest ID) = %v, want N001", got)
		}
		list, _ = page(t, people.PageQuery{HomeUnits: both, Limit: 1, After: &people.Key{StaffID: "N001", ID: n001.ID}})
		if got := staffIDs(list); !slices.Equal(got, []string{"N002"}) {
			t.Errorf("after N001 itself = %v, want N002", got)
		}
		list, _ = page(t, people.PageQuery{HomeUnits: both, Limit: 1,
			After: &people.Key{StaffID: "N001", ID: "ffffffff-ffff-ffff-ffff-ffffffffffff"}})
		if got := staffIDs(list); !slices.Equal(got, []string{"N002"}) {
			t.Errorf("after (N001, the highest ID) = %v, want N002", got)
		}
	})
	t.Run("AC-73/a key past the end, or of someone who left, reads on from where they sorted", func(t *testing.T) {
		list, more := page(t, people.PageQuery{HomeUnits: both, Limit: 5,
			After: &people.Key{StaffID: "ZZZ", ID: created["T001"].ID}})
		if len(list) != 0 || more {
			t.Errorf("after the end = %v, more %v; want no one", staffIDs(list), more)
		}
		list, _ = page(t, people.PageQuery{HomeUnits: both, Limit: 1,
			After: &people.Key{StaffID: "N0015", ID: created["N001"].ID}})
		if got := staffIDs(list); !slices.Equal(got, []string{"N002"}) {
			t.Errorf("after a staff ID no one has = %v, want N002", got)
		}
	})
	t.Run("AC-73/a search takes % _ and \\ literally", func(t *testing.T) {
		for _, c := range []struct {
			search string
			want   []string
		}{
			{"%", []string{"N%01"}},
			{"_", []string{"N_01"}},
			{"N_0", []string{"N_01"}},
			{"N%", []string{"N%01"}},
			{`\`, []string{"N002"}},
			{"100%", []string{"N%01"}},
			{"o_B", []string{"N_01"}},
			{"*", nil},
		} {
			list, more := page(t, people.PageQuery{HomeUnits: both, Search: c.search, Limit: 100})
			if got := staffIDs(list); !slices.Equal(got, c.want) || more {
				t.Errorf("search %q = %v, more %v; want %v", c.search, got, more, c.want)
			}
		}
	})
	t.Run("AC-73/a search matches part of a name or staff ID, in any case, in Thai too", func(t *testing.T) {
		for _, c := range []struct {
			search string
			want   []string
		}{
			{"ann", []string{"N001"}},
			{"LEE", []string{"N001"}},
			{"n00", []string{"N001", "N002"}},
			{"a01", []string{"NA01"}},
			{"สมศรี", []string{"T001"}},
			{"ศรี มี", []string{"T001"}},
		} {
			list, more := page(t, people.PageQuery{HomeUnits: both, Search: c.search, Limit: 100})
			if got := staffIDs(list); !slices.Equal(got, c.want) || more {
				t.Errorf("search %q = %v, more %v; want %v", c.search, got, more, c.want)
			}
		}
	})
	t.Run("AC-73/a search comes a page at a time", func(t *testing.T) {
		var got []string
		var after *people.Key
		for pages := 1; pages < 10; pages++ {
			list, more := page(t, people.PageQuery{HomeUnits: both, Search: "n", After: after, Limit: 1})
			got = append(got, staffIDs(list)...)
			if !more {
				break
			}
			last := list[len(list)-1]
			after = &people.Key{StaffID: last.StaffID, ID: last.ID}
		}
		// B001's name, Ben, holds an n, as N's staff IDs do; Cat and T001 do not.
		want := slices.DeleteFunc(slices.Clone(all), func(id string) bool { return id == "T001" })
		if !slices.Equal(got, want) {
			t.Errorf("pages of ?q=n = %v, want %v", got, want)
		}
	})
	t.Run("AC-73/an inactive person is listed as inactive", func(t *testing.T) {
		list, _ := page(t, people.PageQuery{HomeUnits: both, Search: "N002", Limit: 1})
		if len(list) != 1 || list[0].Active {
			t.Errorf("N002 = %+v, want inactive", list)
		}
	})
	t.Run("AC-73/the units given limit the list", func(t *testing.T) {
		list, _ := page(t, people.PageQuery{HomeUnits: []string{f.ward5B.ID}, Limit: 100})
		if got := staffIDs(list); !slices.Equal(got, []string{"B001"}) {
			t.Errorf("Ward 5B = %v, want B001", got)
		}
		list, _ = page(t, people.PageQuery{HomeUnits: []string{f.org.RootUnitID}, Limit: 100})
		if len(list) != 0 {
			t.Errorf("the root, home to no one = %v, want no one: a unit is not its subtree", staffIDs(list))
		}
	})
	t.Run("AC-73/another organisation's units read no one", func(t *testing.T) {
		list, more := page(t, people.PageQuery{HomeUnits: []string{other.ward5A.ID}, Search: "Ann", Limit: 100})
		if len(list) != 0 || more {
			t.Errorf("the other organisation's Ward 5A = %v, want no one", staffIDs(list))
		}
		list, _ = page(t, people.PageQuery{HomeUnits: append(slices.Clone(both), other.ward5A.ID), Search: "Ann", Limit: 100})
		for _, p := range list {
			if p.ID != created["N001"].ID {
				t.Errorf("found %+v, not this organisation's Ann", p)
			}
		}
	})
}
