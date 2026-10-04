package org_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// QA acceptance tests for VEIN-007 (AddUnit, RenameUnit, MoveUnit,
// SetBoundary), judged by AC-01, AC-02 and AC-58 of the M1 story.

// qaRefused runs edit in a transaction scoped to orgID and checks that it is
// refused with an error wrapping want. If usable, the refusal must leave the
// transaction usable: a query after it succeeds and the transaction commits.
// Either way the caller then commits, as one that ignores the error would,
// and the stored units must be exactly as before and still load as one tree
// under the same root.
func qaRefused(t *testing.T, pool *pgxpool.Pool, orgID, rootID string, want error, usable bool, edit func(tx pgx.Tx) error) {
	t.Helper()
	ctx := context.Background()
	before := unitsOf(t, pool, orgID)

	tx := beginInOrg(t, pool, orgID, pgx.ReadCommitted)
	if err := edit(tx); !errors.Is(err, want) {
		t.Errorf("error = %v, want %v", err, want)
	}
	if usable {
		if _, err := org.GetUnit(ctx, tx, rootID); err != nil {
			t.Errorf("after the refusal the transaction is not usable: %v", err)
		}
	}
	if err := tx.Commit(ctx); usable && err != nil {
		t.Errorf("commit after the refusal: %v", err)
	}

	if after := unitsOf(t, pool, orgID); !slices.Equal(after, before) {
		t.Errorf("stored units after the refused edit = %+v, want unchanged %+v", after, before)
	}
	testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			t.Errorf("stored tree after the refused edit does not load: %v", err)
			return nil
		}
		if root := tree.Root(); root.ID != rootID || !root.Boundary {
			t.Errorf("root after the refused edit = %+v, want %s, a boundary", root, rootID)
		}
		return nil
	})
}

// qaChain adds a chain of n units below parentID, named prefix 1..n, and
// returns their IDs, top first.
func qaChain(t *testing.T, tx pgx.Tx, parentID, prefix string, n int) []string {
	t.Helper()
	ids := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		u := addUnit(t, tx, parentID, fmt.Sprintf("%s %d", prefix, i))
		ids = append(ids, u.ID)
		parentID = u.ID
	}
	return ids
}

// qaLoadTree loads the organisation's committed tree in a transaction of its
// own.
func qaLoadTree(t *testing.T, pool *pgxpool.Pool, orgID string) *org.Tree {
	t.Helper()
	var tree *org.Tree
	testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
		var err error
		tree, err = org.LoadTree(context.Background(), tx)
		return err
	})
	return tree
}

func qaSerializationFailure(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40001" || pgErr.Code == "40P01")
}

// AC-01: every move that would put a unit under itself or one of its
// descendants, at any depth, and every move of the root, is refused; so is a
// move under another organisation's unit. After each refusal the stored tree
// is unchanged and whole, even if the caller commits anyway, and a refusal
// that sends no failing statement leaves the caller's transaction usable.
func TestAC01RefusedMovesLeaveTheStoredTreeWhole(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital A")
	b := createOrg(t, pool, "Hospital B")

	var c []string // c[0] is the root, c[k] is at depth k
	var medicine, medLevel2 string
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		c = append([]string{o.RootUnitID}, qaChain(t, tx, o.RootUnitID, "Level", 12)...)
		medicine = addUnit(t, tx, o.RootUnitID, "Medicine").ID
		medLevel2 = addUnit(t, tx, medicine, "Level 2").ID
		return nil
	})
	var bWard string
	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		bWard = addUnit(t, tx, b.RootUnitID, "Level 1").ID
		return nil
	})
	bBefore := unitsOf(t, pool, b.ID)
	up := strings.ToUpper

	type move struct {
		name, unit, parent string
		want               error
		usable             bool
	}
	var moves []move
	for _, k := range []int{1, 6, 12} {
		moves = append(moves, move{fmt.Sprintf("AC-01/a unit at depth %d cannot move under itself", k), c[k], c[k], org.ErrCycle, true})
	}
	for _, p := range [][2]int{{1, 2}, {1, 3}, {1, 7}, {1, 12}, {5, 6}, {5, 9}, {5, 12}, {11, 12}} {
		moves = append(moves, move{
			fmt.Sprintf("AC-01/the unit at depth %d cannot move under its descendant at depth %d", p[0], p[1]),
			c[p[0]], c[p[1]], org.ErrCycle, true,
		})
	}
	moves = append(moves,
		move{"AC-01/a unit cannot move under itself named in another case", c[3], up(c[3]), org.ErrCycle, true},
		move{"AC-01/a unit cannot move under a descendant when both IDs are upper case", up(c[1]), up(c[12]), org.ErrCycle, true},
		move{"AC-01/the root cannot move under itself", c[0], c[0], org.ErrMoveRoot, true},
		move{"AC-01/the root cannot move under its child", c[0], c[1], org.ErrMoveRoot, true},
		move{"AC-01/the root cannot move under a unit at depth 12", c[0], c[12], org.ErrMoveRoot, true},
		move{"AC-01/the root cannot move under another branch", c[0], medicine, org.ErrMoveRoot, true},
		move{"AC-01/the root cannot move when named in upper case", up(c[0]), c[6], org.ErrMoveRoot, true},
		move{"AC-58/the root cannot move under another organisation's root", c[0], b.RootUnitID, db.ErrNotFound, true},
		move{"AC-58/the root cannot move under another organisation's unit", c[0], bWard, db.ErrNotFound, true},
		move{"AC-58/a unit cannot move under another organisation's unit", c[4], bWard, db.ErrNotFound, true},
		move{"AC-58/another organisation's unit cannot move under this one's", bWard, c[4], db.ErrNotFound, true},
		move{"AC-58/another organisation's root cannot move under this one's unit", b.RootUnitID, c[4], db.ErrNotFound, true},
		move{"AC-01/a unit cannot move under a unit that exists nowhere", c[4], newOrgID(t, pool), db.ErrNotFound, true},
		move{"AC-01/a unit cannot move under a parent that has a child of its name", medLevel2, c[1], org.ErrDuplicateName, false},
	)
	for _, m := range moves {
		t.Run(m.name, func(t *testing.T) {
			qaRefused(t, pool, o.ID, o.RootUnitID, m.want, m.usable, func(tx pgx.Tx) error {
				return org.MoveUnit(ctx, tx, m.unit, m.parent)
			})
		})
	}

	t.Run("AC-01/after the refusals the chain is still twelve deep under the root", func(t *testing.T) {
		tree := qaLoadTree(t, pool, o.ID)
		for k := 1; k <= 12; k++ {
			u, _ := tree.Unit(c[k])
			if d, err := tree.Depth(c[k]); err != nil || d != k || u.ParentID != c[k-1] {
				t.Errorf("unit %d: depth %d, %v, parent %s; want depth %d under %s", k, d, err, u.ParentID, k, c[k-1])
			}
		}
	})
	if after := unitsOf(t, pool, b.ID); !slices.Equal(after, bBefore) {
		t.Errorf("units of org B = %+v, want unchanged %+v", after, bBefore)
	}
}

// AC-01: the tree accepts any depth, built by AddUnit or by MoveUnit, and
// cycle protection holds at that depth. Vein supports up to 200 units.
func TestAC01UnitEditsWorkAtAnyDepth(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	t.Run("AC-01/a chain of 200 units added one below the other", func(t *testing.T) {
		o := createOrg(t, pool, "Deep Hospital")
		var chain []string
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			chain = qaChain(t, tx, o.RootUnitID, "Level", 200)
			return nil
		})
		top, bottom := chain[0], chain[len(chain)-1]
		if d, err := qaLoadTree(t, pool, o.ID).Depth(bottom); err != nil || d != 200 {
			t.Fatalf("depth of the bottom unit = %d, %v; want 200", d, err)
		}
		qaRefused(t, pool, o.ID, o.RootUnitID, org.ErrCycle, true, func(tx pgx.Tx) error {
			return org.MoveUnit(ctx, tx, top, bottom)
		})
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			if err := org.RenameUnit(ctx, tx, bottom, "Bottom"); err != nil {
				t.Errorf("rename at depth 200: %v", err)
			}
			if err := org.SetBoundary(ctx, tx, chain[99], true); err != nil {
				t.Errorf("mark at depth 100: %v", err)
			}
			if err := org.MoveUnit(ctx, tx, chain[150], chain[10]); err != nil {
				t.Errorf("move from depth 151 to depth 12: %v", err)
			}
			return nil
		})
		tree := qaLoadTree(t, pool, o.ID)
		if d, err := tree.Depth(bottom); err != nil || d != 61 {
			t.Errorf("depth of the bottom unit after the move = %d, %v; want 61", d, err)
		}
		if nb, err := tree.NearestBoundary(bottom); err != nil || nb != o.RootUnitID {
			t.Errorf("nearest boundary of the moved bottom = %s, %v; want the root (the boundary at depth 100 is no longer above it)", nb, err)
		}
		if nb, err := tree.NearestBoundary(chain[120]); err != nil || nb != chain[99] {
			t.Errorf("nearest boundary at depth 121 = %s, %v; want the unit at depth 100", nb, err)
		}
		if u, _ := tree.Unit(bottom); u.Name != "Bottom" {
			t.Errorf("bottom unit = %+v, want it renamed Bottom", u)
		}
	})

	t.Run("AC-01/a chain of 40 built only by moves", func(t *testing.T) {
		o := createOrg(t, pool, "Moved Hospital")
		ids := make([]string, 40)
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			for i := range ids {
				ids[i] = addUnit(t, tx, o.RootUnitID, fmt.Sprintf("Unit %d", i)).ID
			}
			return nil
		})
		for i := 1; i < len(ids); i++ {
			testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error { return org.MoveUnit(ctx, tx, ids[i], ids[i-1]) })
		}
		if d, err := qaLoadTree(t, pool, o.ID).Depth(ids[39]); err != nil || d != 40 {
			t.Fatalf("depth of the last unit = %d, %v; want 40", d, err)
		}
		qaRefused(t, pool, o.ID, o.RootUnitID, org.ErrCycle, true, func(tx pgx.Tx) error {
			return org.MoveUnit(ctx, tx, ids[0], ids[39])
		})
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error { return org.MoveUnit(ctx, tx, ids[39], o.RootUnitID) })
		if d, err := qaLoadTree(t, pool, o.ID).Depth(ids[39]); err != nil || d != 1 {
			t.Errorf("depth of the last unit moved to the root = %d, %v; want 1", d, err)
		}
	})
}

// AC-01: a rename to a name a sibling has is refused, however it is padded;
// renaming to the unit's own name, or to a cousin's, is not. Of two
// concurrent renames of siblings to one name, the second is refused and its
// transaction stays usable. The root is a unit too, and stays the root and a
// boundary when renamed.
func TestAC01RenamesAndSiblingNames(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	var surgery, medicine, sWard, mWard org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery = addUnit(t, tx, o.RootUnitID, "Surgery")
		medicine = addUnit(t, tx, o.RootUnitID, "Medicine")
		sWard = addUnit(t, tx, surgery.ID, "Ward 5A")
		mWard = addUnit(t, tx, medicine.ID, "Ward 6B")
		return nil
	})

	for name, padded := range map[string]string{
		"exactly":                              "Surgery",
		"padded with ASCII whitespace":         " \tSurgery\n",
		"padded with invisible spaces":         "\u200b\u00a0Surgery\u3000\ufeff",
		"padded with a word joiner and U+180E": "\u2060Surgery\u180e",
	} {
		t.Run("AC-01/a rename to a sibling's name "+name+" is refused", func(t *testing.T) {
			qaRefused(t, pool, o.ID, o.RootUnitID, org.ErrDuplicateName, false, func(tx pgx.Tx) error {
				return org.RenameUnit(ctx, tx, medicine.ID, padded)
			})
		})
	}
	t.Run("AC-01/an added unit with a sibling's name, padded, is refused", func(t *testing.T) {
		qaRefused(t, pool, o.ID, o.RootUnitID, org.ErrDuplicateName, false, func(tx pgx.Tx) error {
			_, err := org.AddUnit(ctx, tx, o.RootUnitID, "\u00a0Medicine ")
			return err
		})
	})

	t.Run("AC-01/a rename to the unit's own name changes nothing", func(t *testing.T) {
		before := unitsOf(t, pool, o.ID)
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error { return org.RenameUnit(ctx, tx, surgery.ID, " Surgery ") })
		if after := unitsOf(t, pool, o.ID); !slices.Equal(after, before) {
			t.Errorf("units = %+v, want unchanged %+v", after, before)
		}
	})
	t.Run("AC-01/a rename to a cousin's name is accepted", func(t *testing.T) {
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error { return org.RenameUnit(ctx, tx, mWard.ID, "Ward 5A") })
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			if u, err := org.GetUnit(ctx, tx, mWard.ID); err != nil || u.Name != "Ward 5A" || u.ParentID != medicine.ID {
				t.Errorf("unit = %+v, %v; want Ward 5A under Medicine", u, err)
			}
			return nil
		})
	})
	t.Run("AC-01/the root can be renamed and stays the root and a boundary", func(t *testing.T) {
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error { return org.RenameUnit(ctx, tx, o.RootUnitID, "Hospital Group") })
		root := qaLoadTree(t, pool, o.ID).Root()
		if want := (org.Unit{ID: o.RootUnitID, Name: "Hospital Group", Boundary: true}); root != want {
			t.Errorf("root = %+v, want %+v", root, want)
		}
	})
	t.Run("AC-01/two concurrent renames of siblings to one name: the second is refused", func(t *testing.T) {
		// Ward 8D is added and committed before the first rename: a
		// transaction that has edited a unit holds the organisation's lock
		// until it ends, so an edit in another transaction of the same
		// organisation would wait for it.
		var eightD org.Unit
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			eightD = addUnit(t, tx, surgery.ID, "Ward 8D")
			return nil
		})
		first := beginInOrg(t, pool, o.ID, pgx.ReadCommitted)
		if err := org.RenameUnit(ctx, first, sWard.ID, "Ward 7C"); err != nil {
			t.Fatalf("first rename: %v", err)
		}
		second := beginInOrg(t, pool, o.ID, pgx.ReadCommitted)
		pid := qaBackendPID(t, second)
		secondCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- org.RenameUnit(secondCtx, second, eightD.ID, "Ward 7C") }()
		qaWaitForLock(t, pool, pid, done)
		if err := first.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, org.ErrDuplicateName) {
			t.Errorf("second rename: error = %v, want ErrDuplicateName", err)
		}
		// The refusal leaves the second transaction usable, with Ward 8D
		// unrenamed, and it commits.
		if u, err := org.GetUnit(ctx, second, eightD.ID); err != nil || u.Name != "Ward 8D" {
			t.Errorf("after the refusal, in the second transaction: unit = %+v, %v; want Ward 8D, the transaction usable", u, err)
		}
		if err := second.Commit(ctx); err != nil {
			t.Errorf("commit the second transaction after the refusal: %v", err)
		}
		tree := qaLoadTree(t, pool, o.ID)
		for id, want := range map[string]string{sWard.ID: "Ward 7C", eightD.ID: "Ward 8D"} {
			if u, ok := tree.Unit(id); !ok || u.Name != want || u.ParentID != surgery.ID {
				t.Errorf("stored unit %s = %+v (found %v), want %s under Surgery", id, u, ok, want)
			}
		}
	})
}

// AC-01: a name with no visible character, of any of the blank characters the
// name rules know, alone or padded, is refused by AddUnit and RenameUnit
// before the database is asked, so the caller's transaction stays usable and
// nothing is stored. Length is counted in code points after trimming.
func TestAC01UnitNameBoundaries(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	var ward org.Unit
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		ward = addUnit(t, tx, o.RootUnitID, "Ward 5A")
		return nil
	})

	var blanks []string
	for _, r := range invisibleSpaces {
		s := string(r)
		blanks = append(blanks, s, s+s+s, " "+s+"\t", "\n"+s+"\u00a0")
	}
	t.Run("AC-01/a name of only one kind of blank character is refused by AddUnit and RenameUnit", func(t *testing.T) {
		before := unitsOf(t, pool, o.ID)
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			for _, name := range blanks {
				if _, err := org.AddUnit(ctx, tx, o.RootUnitID, name); !errors.Is(err, org.ErrEmptyName) {
					t.Errorf("AddUnit(%+q) error = %v, want ErrEmptyName", name, err)
				}
				if err := org.RenameUnit(ctx, tx, ward.ID, name); !errors.Is(err, org.ErrEmptyName) {
					t.Errorf("RenameUnit(%+q) error = %v, want ErrEmptyName", name, err)
				}
			}
			// Nothing was sent, so the transaction is usable and unchanged.
			got, err := org.GetUnit(ctx, tx, ward.ID)
			if err == nil && got.Name != "Ward 5A" {
				t.Errorf("unit after the refused renames = %+v, want Ward 5A", got)
			}
			return err
		})
		if err != nil {
			t.Errorf("after the refusals: %v", err)
		}
		if after := unitsOf(t, pool, o.ID); !slices.Equal(after, before) {
			t.Errorf("units = %+v, want unchanged %+v", after, before)
		}
	})

	maxLen := org.MaxNameLength
	accepted := map[string]struct{ name, stored string }{
		"of the maximum length once padding is trimmed": {"  \u3000" + strings.Repeat("a", maxLen) + "\u200b\n", strings.Repeat("a", maxLen)},
		"of the maximum length in four-byte characters": {strings.Repeat("\U0001F3E5", maxLen), strings.Repeat("\U0001F3E5", maxLen)},
		"of the maximum length with combining marks":    {combining(maxLen), combining(maxLen)},
	}
	refusedLong := map[string]string{
		"one over the maximum in four-byte characters":        strings.Repeat("\U0001F3E5", maxLen+1),
		"one over the maximum with combining marks":           combining(maxLen + 1),
		"one over the maximum with blank padding kept inside": "a" + strings.Repeat(" ", maxLen-1) + "b",
	}
	for what, tc := range accepted {
		t.Run("AC-01/a name "+what+" is accepted by AddUnit and RenameUnit", func(t *testing.T) {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				u, err := org.AddUnit(ctx, tx, ward.ID, tc.name)
				if err != nil {
					return fmt.Errorf("AddUnit: %w", err)
				}
				if u.Name != tc.stored {
					t.Errorf("AddUnit stored %q, want %q", u.Name, tc.stored)
				}
				if err := org.RenameUnit(ctx, tx, ward.ID, tc.name); err != nil {
					return fmt.Errorf("RenameUnit: %w", err)
				}
				got, err := org.GetUnit(ctx, tx, ward.ID)
				if err == nil && got.Name != tc.stored {
					t.Errorf("RenameUnit stored %q, want %q", got.Name, tc.stored)
				}
				return err
			})
			if err != nil {
				t.Errorf("error = %v, want none", err)
			}
		})
	}
	for what, name := range refusedLong {
		t.Run("AC-01/a name "+what+" is refused by AddUnit and RenameUnit", func(t *testing.T) {
			qaRefused(t, pool, o.ID, o.RootUnitID, org.ErrInvalidName, true, func(tx pgx.Tx) error {
				_, err := org.AddUnit(ctx, tx, ward.ID, name)
				return err
			})
			qaRefused(t, pool, o.ID, o.RootUnitID, org.ErrInvalidName, true, func(tx pgx.Tx) error {
				return org.RenameUnit(ctx, tx, ward.ID, name)
			})
		})
	}
}

// AC-02: marking a unit makes it the boundary for itself and every unit below
// it, down to a nearer boundary; unmarking hands over to the next boundary
// above; moves carry a unit's boundary flag and change which boundary its
// subtree uses. The root is always a boundary and cannot be unmarked. Each
// step is committed, and the nearest boundaries are read from a tree loaded
// afresh.
func TestAC02BoundariesAfterMarksUnmarksAndMoves(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	root := o.RootUnitID
	var surgery, ward, team, bay, medicine, wardM string
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery = addUnit(t, tx, root, "Surgery").ID
		ward = addUnit(t, tx, surgery, "Ward 5A").ID
		team = addUnit(t, tx, ward, "Team 5A-1").ID
		bay = addUnit(t, tx, team, "Bay 1").ID
		medicine = addUnit(t, tx, root, "Medicine").ID
		wardM = addUnit(t, tx, medicine, "Ward M").ID
		return nil
	})
	names := map[string]string{root: "root", surgery: "Surgery", ward: "Ward 5A", team: "Team 5A-1", bay: "Bay 1", medicine: "Medicine", wardM: "Ward M"}

	mark := func(id string, b bool) func(tx pgx.Tx) error {
		return func(tx pgx.Tx) error { return org.SetBoundary(ctx, tx, id, b) }
	}
	move := func(id, parent string) func(tx pgx.Tx) error {
		return func(tx pgx.Tx) error { return org.MoveUnit(ctx, tx, id, parent) }
	}
	steps := []struct {
		name    string
		edit    func(tx pgx.Tx) error
		nearest map[string]string // every unit's nearest boundary afterwards
	}{
		{"AC-02/before any mark every unit uses the root", func(pgx.Tx) error { return nil },
			map[string]string{root: root, surgery: root, ward: root, team: root, bay: root, medicine: root, wardM: root}},
		{"AC-02/marking Surgery makes it the boundary of itself and every unit below it", mark(surgery, true),
			map[string]string{root: root, surgery: surgery, ward: surgery, team: surgery, bay: surgery, medicine: root, wardM: root}},
		{"AC-02/marking Team below Surgery makes it the nearer boundary of its subtree only", mark(team, true),
			map[string]string{surgery: surgery, ward: surgery, team: team, bay: team, medicine: root, wardM: root}},
		{"AC-02/marking Team again changes nothing", mark(team, true),
			map[string]string{surgery: surgery, ward: surgery, team: team, bay: team}},
		{"AC-02/a unit moved below Team uses Team", move(wardM, bay),
			map[string]string{wardM: team, medicine: root}},
		{"AC-02/a boundary moved under an unmarked unit stays a boundary for its subtree", move(team, medicine),
			map[string]string{team: team, bay: team, wardM: team, ward: surgery, medicine: root, surgery: surgery}},
		{"AC-02/unmarking Team hands its subtree to the root, as Medicine is no boundary", mark(team, false),
			map[string]string{team: root, bay: root, wardM: root, ward: surgery}},
		{"AC-02/unmarking a unit that is no boundary changes nothing", mark(team, false),
			map[string]string{team: root, bay: root, wardM: root, ward: surgery}},
		{"AC-02/marking Medicine makes it the boundary of the moved subtree", mark(medicine, true),
			map[string]string{medicine: medicine, team: medicine, bay: medicine, wardM: medicine, surgery: surgery, ward: surgery}},
		{"AC-02/moving Surgery, a boundary, under Medicine keeps its own subtree on Surgery", move(surgery, medicine),
			map[string]string{surgery: surgery, ward: surgery, medicine: medicine}},
		{"AC-02/unmarking Surgery hands its subtree to Medicine", mark(surgery, false),
			map[string]string{surgery: medicine, ward: medicine, team: medicine, root: root}},
		{"AC-02/marking the root, already a boundary, is accepted", mark(root, true),
			map[string]string{root: root, ward: medicine}},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			testdb.InOrg(t, pool, o.ID, s.edit)
			tree := qaLoadTree(t, pool, o.ID)
			for id, want := range s.nearest {
				if got, err := tree.NearestBoundary(id); err != nil || got != want {
					t.Errorf("nearest boundary of %s = %s, %v; want %s", names[id], names[got], err, names[want])
				}
			}
			if r := tree.Root(); r.ID != root || !r.Boundary {
				t.Errorf("root = %+v, want %s, a boundary", r, root)
			}
		})
	}

	t.Run("AC-02/a unit added below a boundary is not one itself and uses that boundary", func(t *testing.T) {
		var bed org.Unit
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			bed = addUnit(t, tx, bay, "Bed 1")
			return nil
		})
		if nb, err := qaLoadTree(t, pool, o.ID).NearestBoundary(bed.ID); bed.Boundary || err != nil || nb != medicine {
			t.Errorf("new unit = %+v, nearest boundary %s, %v; want no boundary, using Medicine", bed, names[nb], err)
		}
	})

	for _, tc := range []struct{ name, id string }{
		{"AC-02/the root's boundary cannot be unset", root},
		{"AC-02/the root's boundary cannot be unset when its ID is upper case", strings.ToUpper(root)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			qaRefused(t, pool, o.ID, root, org.ErrRootBoundary, false, mark(tc.id, false))
			testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
				var stored bool
				if err := tx.QueryRow(ctx, "SELECT is_trading_boundary FROM units WHERE parent_id IS NULL").Scan(&stored); err != nil {
					return err
				}
				if !stored {
					t.Error("the stored root is no longer a trading boundary")
				}
				return nil
			})
		})
	}
}

// AC-58: every unit edit naming another organisation's unit, wherever it
// would sit in that organisation (its root, a unit with a sibling of the
// given name, the unit's own current parent, itself, a descendant), reads
// exactly like the same edit naming units that exist nowhere: the same error,
// every field of it, the same sentinel errors, and the same state of the
// caller's transaction afterwards. Nothing of either organisation changes.
func TestAC58UnitEditsRevealNothingOfAnotherOrganisationsTree(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := createOrg(t, pool, "Hospital A")
	b := createOrg(t, pool, "Hospital B")
	var aWard string
	testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
		aWard = addUnit(t, tx, a.RootUnitID, "Level 1").ID
		return nil
	})
	var bWard, bOther, bChild string
	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		w := addUnit(t, tx, b.RootUnitID, "Level 1")
		bWard = w.ID
		bOther = addUnit(t, tx, b.RootUnitID, "Other").ID
		bChild = addUnit(t, tx, w.ID, "Child").ID
		return org.SetBoundary(ctx, tx, w.ID, true)
	})
	aBefore, bBefore := unitsOf(t, pool, a.ID), unitsOf(t, pool, b.ID)
	up := strings.ToUpper

	edits := []struct {
		name string
		ids  []string // org B's units the edit names; each is swapped for one that exists nowhere
		run  func(tx pgx.Tx, ids []string) error
	}{
		{"AC-58/adding under another organisation's root with the name its child has", []string{b.RootUnitID},
			func(tx pgx.Tx, ids []string) error { _, err := org.AddUnit(ctx, tx, ids[0], "Level 1"); return err }},
		{"AC-58/adding under another organisation's unit in upper case", []string{bWard},
			func(tx pgx.Tx, ids []string) error { _, err := org.AddUnit(ctx, tx, up(ids[0]), "Bay"); return err }},
		{"AC-58/renaming another organisation's unit to its sibling's name", []string{bOther},
			func(tx pgx.Tx, ids []string) error { return org.RenameUnit(ctx, tx, ids[0], "Level 1") }},
		{"AC-58/renaming another organisation's unit to its own name", []string{bWard},
			func(tx pgx.Tx, ids []string) error { return org.RenameUnit(ctx, tx, ids[0], "Level 1") }},
		{"AC-58/renaming another organisation's root", []string{b.RootUnitID},
			func(tx pgx.Tx, ids []string) error { return org.RenameUnit(ctx, tx, ids[0], "Taken Over") }},
		{"AC-58/moving a unit under another organisation's root, which has a child of its name", []string{b.RootUnitID},
			func(tx pgx.Tx, ids []string) error { return org.MoveUnit(ctx, tx, aWard, ids[0]) }},
		{"AC-58/moving another organisation's unit under its own current parent", []string{bWard, b.RootUnitID},
			func(tx pgx.Tx, ids []string) error { return org.MoveUnit(ctx, tx, ids[0], ids[1]) }},
		{"AC-58/moving another organisation's unit under itself", []string{bWard},
			func(tx pgx.Tx, ids []string) error { return org.MoveUnit(ctx, tx, ids[0], ids[0]) }},
		{"AC-58/moving another organisation's unit under its descendant", []string{bWard, bChild},
			func(tx pgx.Tx, ids []string) error { return org.MoveUnit(ctx, tx, ids[0], ids[1]) }},
		{"AC-58/moving another organisation's root under its unit, upper case", []string{b.RootUnitID, bWard},
			func(tx pgx.Tx, ids []string) error { return org.MoveUnit(ctx, tx, up(ids[0]), up(ids[1])) }},
		{"AC-58/moving this organisation's root under another organisation's unit", []string{bWard},
			func(tx pgx.Tx, ids []string) error { return org.MoveUnit(ctx, tx, a.RootUnitID, ids[0]) }},
		{"AC-58/moving another organisation's root under this organisation's root", []string{b.RootUnitID},
			func(tx pgx.Tx, ids []string) error { return org.MoveUnit(ctx, tx, ids[0], a.RootUnitID) }},
		{"AC-58/unmarking another organisation's root", []string{b.RootUnitID},
			func(tx pgx.Tx, ids []string) error { return org.SetBoundary(ctx, tx, ids[0], false) }},
		{"AC-58/marking another organisation's unit that is already a boundary", []string{bWard},
			func(tx pgx.Tx, ids []string) error { return org.SetBoundary(ctx, tx, ids[0], true) }},
		{"AC-58/unmarking another organisation's unit that is a boundary", []string{bWard},
			func(tx pgx.Tx, ids []string) error { return org.SetBoundary(ctx, tx, ids[0], false) }},
	}
	sentinels := []error{db.ErrNotFound, org.ErrUnknownUnit, org.ErrCycle, org.ErrMoveRoot, org.ErrRootBoundary, org.ErrDuplicateName, org.ErrInvalidTree}

	// outcome renders everything the caller can observe of one run of the edit:
	// the error, every field of it, its sentinels, and whether the transaction
	// still answers a query afterwards.
	outcome := func(t *testing.T, run func(tx pgx.Tx, ids []string) error, ids []string) string {
		var said string
		// The edit's own error is what is compared; the transaction is
		// rolled back either way, so its error says nothing more.
		_ = inOrgRolledBack(t, pool, a.ID, func(tx pgx.Tx) error {
			err := run(tx, ids)
			said = "<nil>"
			if err != nil {
				said = err.Error()
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) {
					said += fmt.Sprintf(" | %#v", *pgErr)
				}
			}
			said = strings.ToLower(said)
			for i, id := range ids {
				said = strings.ReplaceAll(said, strings.ToLower(id), fmt.Sprintf("<id%d>", i))
			}
			for _, s := range sentinels {
				said += fmt.Sprintf(" | is %q: %v", s, errors.Is(err, s))
			}
			_, after := org.GetUnit(ctx, tx, a.RootUnitID)
			said += fmt.Sprintf(" | transaction usable: %v", after == nil)
			return nil
		})
		return said
	}
	for _, e := range edits {
		t.Run(e.name, func(t *testing.T) {
			nowhere := make([]string, len(e.ids))
			for i := range nowhere {
				nowhere[i] = newOrgID(t, pool)
			}
			other, missing := outcome(t, e.run, e.ids), outcome(t, e.run, nowhere)
			if !strings.Contains(other, `is "not found": true`) {
				t.Errorf("edit naming org B's units: %s\nwant an error wrapping db.ErrNotFound", other)
			}
			if other != missing {
				t.Errorf("the edit reads differently for org B's units and for units that exist nowhere\norg B:   %s\nnowhere: %s", other, missing)
			}
		})
	}

	if after := unitsOf(t, pool, a.ID); !slices.Equal(after, aBefore) {
		t.Errorf("units of org A = %+v, want unchanged %+v", after, aBefore)
	}
	if after := unitsOf(t, pool, b.ID); !slices.Equal(after, bBefore) {
		t.Errorf("units of org B = %+v, want unchanged %+v", after, bBefore)
	}
}

// AC-58: a move in one organisation neither waits for nor reveals a move in
// progress in another: the organisation lock is per organisation.
func TestAC58AMoveDoesNotWaitForAnotherOrganisationsMove(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := createOrg(t, pool, "Hospital A")
	b := createOrg(t, pool, "Hospital B")
	var aWard, aMed, bWard, bMed string
	testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
		aWard, aMed = addUnit(t, tx, a.RootUnitID, "Ward").ID, addUnit(t, tx, a.RootUnitID, "Medicine").ID
		return nil
	})
	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		bWard, bMed = addUnit(t, tx, b.RootUnitID, "Ward").ID, addUnit(t, tx, b.RootUnitID, "Medicine").ID
		return nil
	})

	held := beginInOrg(t, pool, b.ID, pgx.ReadCommitted)
	if err := org.MoveUnit(ctx, held, bWard, bMed); err != nil {
		t.Fatalf("org B's move: %v", err)
	}
	for _, iso := range []pgx.TxIsoLevel{pgx.ReadCommitted, pgx.RepeatableRead, pgx.Serializable} {
		t.Run(fmt.Sprintf("AC-58/a %s move in org A completes while org B holds its lock", iso), func(t *testing.T) {
			tx := beginInOrg(t, pool, a.ID, iso)
			moveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			if err := org.MoveUnit(moveCtx, tx, aWard, aMed); err != nil {
				t.Errorf("org A's move: %v, want it to complete without waiting for org B", err)
			}
			// Only ends the transaction, which may already be aborted; nothing in it is kept.
			_ = tx.Rollback(ctx)
		})
	}
	// Only ends the transaction, which may already be aborted; nothing in it is kept.
	_ = held.Rollback(ctx)
}

func qaBackendPID(t *testing.T, tx pgx.Tx) int32 {
	t.Helper()
	var pid int32
	if err := tx.QueryRow(context.Background(), "SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

// qaWaitForLock returns once backend pid waits for a lock. It fails the test
// if done delivers first, which means the call did not wait.
func qaWaitForLock(t *testing.T, pool *pgxpool.Pool, pid int32, done <-chan error) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		select {
		case err := <-done:
			t.Fatalf("the call finished (error %v) without waiting for the lock", err)
		default:
		}
		var waiting bool
		if err := pool.QueryRow(context.Background(),
			"SELECT coalesce(wait_event_type = 'Lock', false) FROM pg_stat_activity WHERE pid = $1", pid,
		).Scan(&waiting); err != nil {
			t.Fatalf("pg_stat_activity: %v", err)
		}
		if waiting {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the call never waited for the lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// AC-01: two moves that together would form a cycle, each fine alone, never
// both succeed, whatever the isolation levels of the two transactions, whether
// the second began before or after the first took the lock, and however deep
// the units sit. A move that waited and found the first rolled back goes
// ahead. A retried move after a serialization failure is checked against the
// committed tree.
func TestAC01ConcurrentMovesThatTogetherFormACycle(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	n := 0
	// fixture adds Surgery 1-3 and Medicine 1-3 chains below Surgery n and
	// Medicine n, and returns the tops and bottoms.
	fixture := func(t *testing.T) (sTop, sBottom, mTop, mBottom string) {
		t.Helper()
		n++
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			s := qaChain(t, tx, o.RootUnitID, fmt.Sprintf("Surgery %d", n), 4)
			m := qaChain(t, tx, o.RootUnitID, fmt.Sprintf("Medicine %d", n), 4)
			sTop, sBottom, mTop, mBottom = s[0], s[3], m[0], m[3]
			return nil
		})
		return
	}
	// race runs first's move, then second's move in a goroutine, which must
	// wait; then ends first (commit or rollback) and returns second's error.
	race := func(t *testing.T, first, second pgx.Tx, firstMove, secondMove [2]string, commit bool) error {
		t.Helper()
		if err := org.MoveUnit(ctx, first, firstMove[0], firstMove[1]); err != nil {
			t.Fatalf("first move: %v", err)
		}
		pid := qaBackendPID(t, second)
		secondCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- org.MoveUnit(secondCtx, second, secondMove[0], secondMove[1]) }()
		qaWaitForLock(t, pool, pid, done)
		if commit {
			if err := first.Commit(ctx); err != nil {
				t.Fatalf("commit first: %v", err)
			}
		} else if err := first.Rollback(ctx); err != nil {
			t.Fatalf("roll back first: %v", err)
		}
		return <-done
	}
	checkWhole := func(t *testing.T) {
		t.Helper()
		tree := qaLoadTree(t, pool, o.ID)
		if tree.Root().ID != o.RootUnitID {
			t.Errorf("root = %+v, want %s", tree.Root(), o.RootUnitID)
		}
	}

	levels := []pgx.TxIsoLevel{pgx.ReadCommitted, pgx.RepeatableRead, pgx.Serializable}
	for _, firstIso := range levels {
		for _, secondIso := range levels {
			t.Run(fmt.Sprintf("AC-01/a %s move waits for a %s move deep in the other branch and cannot complete the cycle", secondIso, firstIso), func(t *testing.T) {
				sTop, sBottom, mTop, mBottom := fixture(t)
				second := beginInOrg(t, pool, o.ID, secondIso)
				// The second reads the tree first, so under repeatable read and
				// serializable its snapshot predates the first move.
				if _, err := org.LoadTree(ctx, second); err != nil {
					t.Fatal(err)
				}
				first := beginInOrg(t, pool, o.ID, firstIso)
				err := race(t, first, second, [2]string{sTop, mBottom}, [2]string{mTop, sBottom}, true)
				if secondIso == pgx.ReadCommitted {
					if !errors.Is(err, org.ErrCycle) {
						t.Errorf("second move: error = %v, want ErrCycle", err)
					}
				} else if !qaSerializationFailure(err) && !errors.Is(err, org.ErrCycle) {
					t.Errorf("second move: error = %v, want a serialization failure or ErrCycle", err)
				}
				// Only ends the transaction, which may already be aborted; nothing in it is kept.
				_ = second.Rollback(ctx)

				// Retried in a fresh transaction, the move sees the first one.
				retry := beginInOrg(t, pool, o.ID, secondIso)
				if err := org.MoveUnit(ctx, retry, mTop, sBottom); !errors.Is(err, org.ErrCycle) {
					t.Errorf("retried second move: error = %v, want ErrCycle", err)
				}
				// Only ends the transaction, which may already be aborted; nothing in it is kept.
				_ = retry.Rollback(ctx)
				checkWhole(t)
				tree := qaLoadTree(t, pool, o.ID)
				if s, _ := tree.Unit(sTop); s.ParentID != mBottom {
					t.Errorf("Surgery's parent = %s, want Medicine's bottom %s (the first move)", s.ParentID, mBottom)
				}
				if m, _ := tree.Unit(mTop); m.ParentID != o.RootUnitID {
					t.Errorf("Medicine's parent = %s, want the root", m.ParentID)
				}
			})
		}
	}

	for _, iso := range levels {
		t.Run(fmt.Sprintf("AC-01/a %s move that waited for a move rolled back goes ahead", iso), func(t *testing.T) {
			sTop, sBottom, mTop, mBottom := fixture(t)
			first := beginInOrg(t, pool, o.ID, pgx.ReadCommitted)
			second := beginInOrg(t, pool, o.ID, iso)
			if err := race(t, first, second, [2]string{sTop, mBottom}, [2]string{mTop, sBottom}, false); err != nil {
				t.Fatalf("second move: %v, want none", err)
			}
			if err := second.Commit(ctx); err != nil {
				t.Fatalf("commit second: %v", err)
			}
			checkWhole(t)
			if m, _ := qaLoadTree(t, pool, o.ID).Unit(mTop); m.ParentID != sBottom {
				t.Errorf("Medicine's parent = %s, want Surgery's bottom %s", m.ParentID, sBottom)
			}
		})
	}
}

// AC-01: however many moves run at once, at any isolation level, the stored
// tree stays one tree: every unit is still there, the root is unchanged, and
// no unit is its own ancestor. Moves that fail with a serialization failure
// are retried, as MoveUnit's documentation asks.
func TestAC01ConcurrentRandomMovesKeepOneTree(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	for i, iso := range []pgx.TxIsoLevel{pgx.ReadCommitted, pgx.RepeatableRead, pgx.Serializable} {
		t.Run(fmt.Sprintf("AC-01/concurrent random moves at %s keep one tree", iso), func(t *testing.T) {
			o := createOrg(t, pool, fmt.Sprintf("Hospital %d", i))
			ids := make([]string, 10)
			testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
				for k := range ids {
					ids[k] = addUnit(t, tx, o.RootUnitID, fmt.Sprintf("Unit %d", k)).ID
				}
				return nil
			})
			parents := append([]string{o.RootUnitID}, ids...)
			before := unitsOf(t, pool, o.ID)

			const workers, movesEach = 6, 30
			var wg sync.WaitGroup
			var moved, refused, retried atomic.Int64
			unexpected := make(chan error, workers*movesEach)
			for w := range workers {
				wg.Add(1)
				go func(seed uint64) {
					defer wg.Done()
					rng := rand.New(rand.NewPCG(seed, uint64(i)))
					for range movesEach {
						unit, parent := ids[rng.IntN(len(ids))], parents[rng.IntN(len(parents))]
						for attempt := 0; ; attempt++ {
							if attempt == 100 {
								unexpected <- fmt.Errorf("move %s under %s: still failing to serialize after 100 attempts", unit, parent)
								break
							}
							err := func() error {
								tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: iso})
								if err != nil {
									return err
								}
								// After a commit this does nothing; otherwise it only ends the transaction.
								defer func() { _ = tx.Rollback(ctx) }()
								if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", o.ID); err != nil {
									return err
								}
								// Read first, as an admin screen would, so the snapshot of
								// repeatable read and serializable predates the move.
								if _, err := org.LoadTree(ctx, tx); err != nil {
									return err
								}
								if err := org.MoveUnit(ctx, tx, unit, parent); err != nil {
									return err
								}
								return tx.Commit(ctx)
							}()
							switch {
							case qaSerializationFailure(err):
								retried.Add(1)
								continue
							case err == nil:
								moved.Add(1)
							case errors.Is(err, org.ErrCycle):
								refused.Add(1)
							default:
								unexpected <- fmt.Errorf("move %s under %s: %w", unit, parent, err)
							}
							break
						}
					}
				}(uint64(w + 1))
			}
			wg.Wait()
			close(unexpected)
			for err := range unexpected {
				t.Error(err)
			}
			t.Logf("%s: %d moves committed, %d refused as cycles, %d retried after a serialization failure", iso, moved.Load(), refused.Load(), retried.Load())
			if moved.Load() == 0 {
				t.Error("no move committed, so the test proves nothing")
			}

			tree := qaLoadTree(t, pool, o.ID)
			if tree.Root().ID != o.RootUnitID {
				t.Errorf("root = %+v, want %s", tree.Root(), o.RootUnitID)
			}
			after := unitsOf(t, pool, o.ID)
			if len(after) != len(before) {
				t.Fatalf("%d units after the moves, want %d", len(after), len(before))
			}
			for k := range after {
				a, b := after[k], before[k]
				if a.ID != b.ID || a.Name != b.Name || a.Boundary != b.Boundary {
					t.Errorf("unit %+v after the moves, want %+v apart from its parent", a, b)
				}
			}
		})
	}
}
