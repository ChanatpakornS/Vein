package notice_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/notice"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// qaShiftIDs returns n distinct well-formed shift IDs, in order. Digest
// stores the IDs it is given; the shifts are read through row-level
// security when the digest is shown.
func qaShiftIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
	}
	return ids
}

// AC-49: a digest names its first MaxDigested shifts in the order given and
// counts them all, at the limit, one past it and well under it.
func TestAC49QADigestBoundaries(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		given int
		named int
	}{
		{"AC-49/one listing is named and counted", 1, 1},
		{"AC-49/exactly MaxDigested listings are all named", notice.MaxDigested, notice.MaxDigested},
		{"AC-49/one past MaxDigested names MaxDigested and counts all", notice.MaxDigested + 1, notice.MaxDigested},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
				ids := qaShiftIDs(c.given)
				given, err := notice.Digest(ctx, tx, f.ann.ID, ids)
				if err != nil || !given {
					t.Fatalf("Digest = %v, %v; want given", given, err)
				}
				list, unread, err := notice.List(ctx, tx, f.ann.ID)
				if err != nil || unread != 1 || len(list) != 1 {
					t.Fatalf("List = %+v, %d, %v; want one digest", list, unread, err)
				}
				if list[0].Kind != notice.KindDigest || list[0].Count != c.given || list[0].ShiftID != "" {
					t.Errorf("notice = %+v; want a digest counting %d", list[0], c.given)
				}
				named, total, err := notice.DigestShifts(ctx, tx, list[0].ID)
				if err != nil || total != c.given || !slices.Equal(named, ids[:c.named]) {
					t.Errorf("DigestShifts = %v, %d, %v; want %v, %d", named, total, err, ids[:c.named], c.given)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// AC-49: an ID that is not a UUID names no row, so Digest writes nothing
// and says not found.
func TestAC49QADigestRefusesMalformedIDs(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	for _, c := range []struct {
		name   string
		person string
		shifts []string
	}{
		{"AC-49/a malformed shift ID is not found", f.ann.ID, append(qaShiftIDs(2), "not-a-uuid")},
		{"AC-49/a malformed person ID is not found", "not-a-uuid", qaShiftIDs(2)},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := testdb.InOrgRolledBack(t, pool, f.org.ID, func(tx pgx.Tx) error {
				given, err := notice.Digest(ctx, tx, c.person, c.shifts)
				if given || !errors.Is(err, db.ErrNotFound) {
					t.Errorf("Digest = %v, %v; want not found", given, err)
				}
				if list, _, err := notice.List(ctx, tx, f.ann.ID); err != nil || len(list) != 0 {
					t.Errorf("Ann's notices = %+v, %v; want none", list, err)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// AC-58: another organisation's digest names nothing, and its person
// cannot be listed, from this organisation.
func TestAC58QAAnotherOrganisationsDigestIsNotFound(t *testing.T) {
	pool := testdb.New(t)
	f, other := newFixture(t, pool), newFixture(t, pool)
	ctx := context.Background()
	var theirs string
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		if given, err := notice.Digest(ctx, tx, other.ann.ID, qaShiftIDs(3)); err != nil || !given {
			t.Fatalf("Digest = %v, %v", given, err)
		}
		list, _, err := notice.List(ctx, tx, other.ann.ID)
		if err != nil || len(list) != 1 {
			t.Fatalf("List = %+v, %v", list, err)
		}
		theirs = list[0].ID
		return nil
	})
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		t.Run("AC-58/DigestShifts of org B's digest names nothing", func(t *testing.T) {
			if named, total, err := notice.DigestShifts(ctx, tx, theirs); err != nil || named != nil || total != 0 {
				t.Errorf("DigestShifts = %v, %d, %v; want nothing", named, total, err)
			}
		})
		t.Run("AC-58/org B's person has no notices here", func(t *testing.T) {
			if list, unread, err := notice.List(ctx, tx, other.ann.ID); err != nil || len(list) != 0 || unread != 0 {
				t.Errorf("List = %+v, %d, %v; want none", list, unread, err)
			}
		})
		return nil
	})
	testdb.InOrg(t, pool, other.org.ID, func(tx pgx.Tx) error {
		t.Run("AC-58/control: org B still reads its own digest", func(t *testing.T) {
			if named, total, err := notice.DigestShifts(ctx, tx, theirs); err != nil || len(named) != 3 || total != 3 {
				t.Errorf("DigestShifts = %v, %d, %v; want 3 named of 3", named, total, err)
			}
		})
		return nil
	})
}

// AC-47, AC-48: through About, a reminder waits for LINE, and a flag stays
// in the app; a notice that is not a digest counts nothing.
func TestAC47QAReminderWaitsForLINEAndAFlagDoesNot(t *testing.T) {
	pool := testdb.New(t)
	f := newFixture(t, pool)
	ctx := context.Background()
	testdb.InOrg(t, pool, f.org.ID, func(tx pgx.Tx) error {
		shift := f.shiftIn(ctx, t, tx)
		for _, k := range []notice.Kind{notice.KindTradeReminder, notice.KindShiftFlagged} {
			if told, err := notice.About(ctx, tx, k, shift, []string{f.ann.ID}); err != nil || told != 1 {
				t.Fatalf("About %s = %d, %v; want 1", k, told, err)
			}
		}
		t.Run("AC-47/a reminder waits for LINE", func(t *testing.T) {
			if got := pushStates(ctx, t, tx, f.ann.ID, notice.KindTradeReminder); got["pending"] != 1 || len(got) != 1 {
				t.Errorf("push states = %v, want one pending", got)
			}
		})
		t.Run("AC-48/a flag stays in the app", func(t *testing.T) {
			if got := pushStates(ctx, t, tx, f.ann.ID, notice.KindShiftFlagged); got["none"] != 1 || len(got) != 1 {
				t.Errorf("push states = %v, want one in-app only", got)
			}
		})
		t.Run("AC-47/a reminder names its shift and counts nothing", func(t *testing.T) {
			list, _, err := notice.List(ctx, tx, f.ann.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range list {
				if n.Kind == notice.KindTradeReminder && (n.ShiftID != shift || n.Count != 0) {
					t.Errorf("reminder = %+v", n)
				}
			}
		})
		return nil
	})
}
