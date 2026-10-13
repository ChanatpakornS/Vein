package notice_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/people"
	"github.com/ChanatpakornS/Vein/src/server/internal/roster"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
	"github.com/ChanatpakornS/Vein/src/server/internal/track"
)

// fixture is Hospital → Ward 5A, Ward 5B, with Ann at home in 5A, Ben at
// home in 5B and a secondary member of 5A, Cat at home in 5A but switched
// off, Dee at home in 5B, and a roster of 5A for next month.
type fixture struct {
	pool               *db.AppPool
	org                org.Org
	ann, ben, cat, dee people.Person
	roster             roster.Roster
}

func newFixture(t *testing.T, pool *db.AppPool) fixture {
	t.Helper()
	ctx := context.Background()
	o, err := org.CreateOrg(ctx, pool, "Hospital")
	if err != nil {
		t.Fatal(err)
	}
	loc, err := roster.Location(o.TimeZone)
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{pool: pool, org: o}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		a, err := org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5A")
		if err != nil {
			return err
		}
		b, err := org.AddUnit(ctx, tx, o.RootUnitID, "Ward 5B")
		if err != nil {
			return err
		}
		nursing, err := track.Create(ctx, tx, "Nursing", []string{"RN"})
		if err != nil {
			return err
		}
		add := func(staffID, name, home string) people.Person {
			p, err := people.Create(ctx, tx, people.NewPerson{StaffID: staffID, Name: name, TrackID: nursing.ID,
				RankID: nursing.Ranks[0].ID, HomeUnitID: home})
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		f.ann, f.ben, f.cat, f.dee = add("N001", "Ann", a.ID), add("N002", "Ben", b.ID), add("N003", "Cat", a.ID), add("N004", "Dee", b.ID)
		if err := people.AddSecondary(ctx, tx, f.ben.ID, a.ID); err != nil {
			return err
		}
		if _, err := people.SetActive(ctx, tx, f.cat.ID, false); err != nil {
			return err
		}
		f.roster, _, err = roster.Ensure(ctx, tx, a.ID, roster.MonthAt(time.Now(), loc).Next())
		return err
	})
	return f
}

// AC-14: a published roster tells each active member of its unit, home or
// secondary, and each reads only their own notices.
func TestAC14APublishedRosterNotifiesTheUnitsMembers(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		told, err := notice.RosterPublished(ctx, tx, strings.ToUpper(f.roster.ID))
		if err != nil || told != 2 {
			t.Errorf("RosterPublished = %d, %v; want Ann and Ben told", told, err)
		}
		for _, c := range []struct {
			name   string
			p      people.Person
			unread int
		}{{"AC-14/Ann at home", f.ann, 1}, {"AC-14/Ben, a secondary member", f.ben, 1}, {"AC-14/Cat, switched off", f.cat, 0}, {"AC-14/Dee of another ward", f.dee, 0}} {
			t.Run(c.name, func(t *testing.T) {
				list, unread, err := notice.List(ctx, tx, c.p.ID)
				if err != nil || unread != c.unread || len(list) != c.unread {
					t.Fatalf("List = %+v, %d, %v; want %d", list, unread, err, c.unread)
				}
				if c.unread == 1 {
					n := list[0]
					if n.Kind != notice.KindRosterPublished || n.RosterID != f.roster.ID || n.UnitID != f.roster.UnitID ||
						n.Month != f.roster.Month.String() || n.CreatedAt.IsZero() || !n.ReadAt.IsZero() {
						t.Errorf("notice = %+v", n)
					}
				}
			})
		}
		list, _, err := notice.List(ctx, tx, f.ann.ID)
		if err != nil {
			return err
		}
		benList, _, err := notice.List(ctx, tx, f.ben.ID)
		if err != nil {
			return err
		}
		marked, err := notice.MarkRead(ctx, tx, f.ann.ID, []string{strings.ToUpper(list[0].ID), benList[0].ID, "not-a-uuid"})
		if err != nil || marked != 1 {
			t.Errorf("MarkRead = %d, %v; want only Ann's own notice", marked, err)
		}
		if again, err := notice.MarkRead(ctx, tx, f.ann.ID, []string{list[0].ID}); err != nil || again != 0 {
			t.Errorf("MarkRead again = %d, %v; want 0", again, err)
		}
		if after, unread, err := notice.List(ctx, tx, f.ann.ID); err != nil || unread != 0 || after[0].ReadAt.IsZero() {
			t.Errorf("Ann's notices after reading = %+v, %d, %v", after, unread, err)
		}
		if _, unread, err := notice.List(ctx, tx, f.ben.ID); err != nil || unread != 1 {
			t.Errorf("Ben's unread = %d, %v; want 1", unread, err)
		}
		return nil
	})
}

// AC-14: List returns at most MaxListed notices, newest first, and counts
// every unread one.
func TestAC14ListReturnsTheNewestNoticesAndCountsAllUnread(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		for range notice.MaxListed + 2 {
			if _, err := notice.RosterPublished(ctx, tx, f.roster.ID); err != nil {
				return err
			}
		}
		list, unread, err := notice.List(ctx, tx, f.ann.ID)
		if err != nil {
			return err
		}
		if len(list) != notice.MaxListed || unread != notice.MaxListed+2 {
			t.Errorf("List = %d notices, %d unread; want %d and %d", len(list), unread, notice.MaxListed, notice.MaxListed+2)
		}
		for i := 1; i < len(list); i++ {
			if list[i].CreatedAt.After(list[i-1].CreatedAt) {
				t.Errorf("notice %d is newer than notice %d", i, i-1)
			}
		}
		return nil
	})
}

// AC-58: another organisation's notices are neither listed nor marked.
func TestAC58AnotherOrganisationsNoticesAreNotSeen(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	var theirs []notice.Notice
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		if _, err := notice.RosterPublished(ctx, tx, other.roster.ID); err != nil {
			return err
		}
		var err error
		theirs, _, err = notice.List(ctx, tx, other.ann.ID)
		return err
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		if told, err := notice.RosterPublished(ctx, tx, other.roster.ID); err != nil || told != 0 {
			t.Errorf("RosterPublished of another organisation's roster = %d, %v; want 0", told, err)
		}
		if list, unread, err := notice.List(ctx, tx, other.ann.ID); err != nil || len(list) != 0 || unread != 0 {
			t.Errorf("List another organisation's person = %+v, %d, %v; want none", list, unread, err)
		}
		if marked, err := notice.MarkRead(ctx, tx, other.ann.ID, []string{theirs[0].ID}); err != nil || marked != 0 {
			t.Errorf("MarkRead another organisation's notice = %d, %v; want 0", marked, err)
		}
		return nil
	})
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		if _, unread, err := notice.List(ctx, tx, other.ann.ID); err != nil || unread != 1 {
			t.Errorf("their unread = %d, %v; want 1", unread, err)
		}
		return nil
	})
}

// AC-10: unread notices come first, so that none is out of reach: once the
// listed ones are read, the next list shows the older unread ones.
func TestAC10ListShowsUnreadNoticesFirst(t *testing.T) {
	f := newFixture(t, testdb.New(t))
	ctx := context.Background()
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		for range notice.MaxListed + 2 {
			if _, err := notice.RosterPublished(ctx, tx, f.roster.ID); err != nil {
				return err
			}
		}
		first, _, err := notice.List(ctx, tx, f.ann.ID)
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(first))
		for _, n := range first {
			ids = append(ids, n.ID)
		}
		if marked, err := notice.MarkRead(ctx, tx, f.ann.ID, ids); err != nil || marked != notice.MaxListed {
			t.Fatalf("MarkRead = %d, %v", marked, err)
		}
		next, unread, err := notice.List(ctx, tx, f.ann.ID)
		if err != nil {
			return err
		}
		if unread != 2 || len(next) != notice.MaxListed || !next[0].ReadAt.IsZero() || !next[1].ReadAt.IsZero() ||
			next[2].ReadAt.IsZero() {
			t.Errorf("after reading the first %d: %d unread, list starts %+v; want the 2 older unread first",
				notice.MaxListed, unread, next[:3])
		}
		for _, n := range next[:2] {
			for _, id := range ids {
				if n.ID == id {
					t.Errorf("notice %s was listed and read before", id)
				}
			}
		}
		return nil
	})
}
