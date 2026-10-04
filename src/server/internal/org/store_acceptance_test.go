package org_test

// Acceptance tests for VEIN-006 that prove migration 0002_units.sql through
// the application role. Every case runs in a transaction that is rolled back,
// apart from setup rows committed in organisations the test itself creates.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-01: the organisation is the one root, every other unit has exactly one
// parent of its own organisation, and the tree accepts any depth.
func TestAC01TheDatabaseKeepsOneTree(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Siam Hospital")

	t.Run("AC-01/a second root with the root's own name is refused as a second root", func(t *testing.T) {
		// A NULL parent never collides in units_sibling_name_unique, so only
		// units_one_root can refuse this row.
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO units (name, is_trading_boundary) VALUES ($1, true)", o.Name)
			return err
		})
		if !violated(err, "23505", "units_one_root") {
			t.Errorf("second root named %q: error = %v, want 23505 units_one_root", o.Name, err)
		}
	})

	t.Run("AC-01/an organisation with no root may add one with another organisation's root name", func(t *testing.T) {
		bare := newOrgID(t, pool)
		err := inOrgRolledBack(t, pool, bare, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, $2)", bare, o.Name); err != nil {
				t.Fatalf("premise: insert organisation: %v", err)
			}
			var rootID string
			if err := tx.QueryRow(ctx,
				"INSERT INTO units (name, is_trading_boundary) VALUES ($1, true) RETURNING id::text", o.Name,
			).Scan(&rootID); err != nil {
				return err
			}
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			want := org.Unit{ID: rootID, Name: o.Name, Boundary: true}
			if got := tree.Root(); got != want {
				t.Errorf("root = %+v, want %+v", got, want)
			}
			return nil
		})
		if err != nil {
			t.Errorf("root of a new organisation named like another's root: error = %v, want none", err)
		}
	})

	t.Run("AC-01/a unit cannot be its own parent", func(t *testing.T) {
		self := newOrgID(t, pool) // a fresh UUID for the unit
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO units (id, parent_id, name) VALUES ($1, $1, 'Loop')", self)
			return err
		})
		if !violated(err, "23514", "units_not_own_parent") {
			t.Errorf("insert a unit under itself: error = %v, want 23514 units_not_own_parent", err)
		}
		err = inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			ward := insertUnit(t, tx, o.RootUnitID, "Ward 5A")
			_, err := tx.Exec(ctx, "UPDATE units SET parent_id = id WHERE id = $1", ward)
			return err
		})
		if !violated(err, "23514", "units_not_own_parent") {
			t.Errorf("move a unit under itself: error = %v, want 23514 units_not_own_parent", err)
		}
	})

	t.Run("AC-01/a duplicate unit ID in the same organisation is refused", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			ward := insertUnit(t, tx, o.RootUnitID, "Ward 5A")
			_, err := tx.Exec(ctx, "INSERT INTO units (id, parent_id, name) VALUES ($1, $2, 'Ward 5B')", ward, o.RootUnitID)
			return err
		})
		if !violated(err, "23505", "units_pkey") {
			t.Errorf("reuse a unit ID in the same organisation: error = %v, want 23505 units_pkey", err)
		}
	})

	t.Run("AC-01/a chain 100 levels below the root is stored and loaded", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			ids := []string{o.RootUnitID}
			for level := 1; level <= 100; level++ {
				ids = append(ids, insertUnit(t, tx, ids[level-1], fmt.Sprintf("Level %d", level)))
			}
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			for level, id := range ids {
				if d, err := tree.Depth(id); err != nil || d != level {
					t.Errorf("depth of level %d = %d, %v; want %d", level, d, err, level)
				}
				if u, _ := tree.Unit(id); level > 0 && u.ParentID != ids[level-1] {
					t.Errorf("parent of level %d = %q, want %q", level, u.ParentID, ids[level-1])
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("chain of 100 levels: error = %v, want none", err)
		}
	})

	t.Run("AC-01/two siblings cannot share a name", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			insertUnit(t, tx, o.RootUnitID, "Ward 5A")
			_, err := tx.Exec(ctx, "INSERT INTO units (parent_id, name) VALUES ($1, 'Ward 5A')", o.RootUnitID)
			return err
		})
		if !violated(err, "23505", "units_sibling_name_unique") {
			t.Errorf("add a sibling with a taken name: error = %v, want 23505 units_sibling_name_unique", err)
		}
	})

	t.Run("AC-01/a unit cannot be renamed to a sibling's name", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			insertUnit(t, tx, o.RootUnitID, "Ward 5A")
			b := insertUnit(t, tx, o.RootUnitID, "Ward 5B")
			_, err := tx.Exec(ctx, "UPDATE units SET name = 'Ward 5A' WHERE id = $1", b)
			return err
		})
		if !violated(err, "23505", "units_sibling_name_unique") {
			t.Errorf("rename to a sibling's name: error = %v, want 23505 units_sibling_name_unique", err)
		}
	})

	t.Run("AC-01/the same name is allowed under a different parent", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
			medicine := insertUnit(t, tx, o.RootUnitID, "Medicine")
			for _, parent := range []string{surgery, medicine} {
				if _, err := tx.Exec(ctx, "INSERT INTO units (parent_id, name) VALUES ($1, 'Ward 5A')", parent); err != nil {
					return err
				}
			}
			// A unit may also share a name with a unit at another level.
			_, err := tx.Exec(ctx, "INSERT INTO units (parent_id, name) VALUES ($1, 'Surgery')", surgery)
			return err
		})
		if err != nil {
			t.Errorf("same name under different parents: error = %v, want none", err)
		}
	})

	t.Run("AC-01/the same name under the same parent ID is allowed in another organisation", func(t *testing.T) {
		a := createOrg(t, pool, "Hospital A")
		b := createOrg(t, pool, "Hospital B")
		testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
			insertUnit(t, tx, b.RootUnitID, "Ward 5A")
			return nil
		})
		err := inOrgRolledBack(t, pool, a.ID, func(tx pgx.Tx) error {
			// Under A's own root.
			if _, err := tx.Exec(ctx, "INSERT INTO units (parent_id, name) VALUES ($1, 'Ward 5A')", a.RootUnitID); err != nil {
				return fmt.Errorf("under A's root: %w", err)
			}
			// Under a unit of A whose ID is B's root, so that only org_id
			// tells the new row from B's (B, B root, 'Ward 5A').
			if _, err := tx.Exec(ctx, "INSERT INTO units (id, parent_id, name) VALUES ($1, $2, 'Twin')", b.RootUnitID, a.RootUnitID); err != nil {
				return fmt.Errorf("unit with B's root ID: %w", err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO units (parent_id, name) VALUES ($1, 'Ward 5A')", b.RootUnitID); err != nil {
				return fmt.Errorf("under the shared parent ID: %w", err)
			}
			return nil
		})
		if err != nil {
			t.Errorf("a name org B uses: error = %v, want none", err)
		}
	})

	t.Run("AC-01/a unit that has children cannot be deleted", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
			insertUnit(t, tx, surgery, "Ward 5A")
			_, err := tx.Exec(ctx, "DELETE FROM units WHERE id = $1", surgery)
			return err
		})
		if !violated(err, "23503", "units_parent_fk") {
			t.Errorf("delete a unit with a child: error = %v, want 23503 units_parent_fk", err)
		}
	})

	t.Run("AC-01/a leaf unit can be deleted", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
			ward := insertUnit(t, tx, surgery, "Ward 5A")
			tag, err := tx.Exec(ctx, "DELETE FROM units WHERE id = $1", ward)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				t.Errorf("delete leaf: %d rows, want 1", tag.RowsAffected())
			}
			if _, err := org.GetUnit(ctx, tx, ward); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("GetUnit of the deleted leaf: error = %v, want ErrNotFound", err)
			}
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			if _, ok := tree.Unit(surgery); !ok {
				t.Errorf("tree after deleting the leaf lost its parent %s", surgery)
			}
			return nil
		})
		if err != nil {
			t.Errorf("delete a leaf: error = %v, want none", err)
		}
	})

	t.Run("AC-01/an organisation that has units cannot be deleted", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "DELETE FROM orgs WHERE id = $1", o.ID)
			return err
		})
		if !violated(err, "23503", "units_org_id_fkey") {
			t.Errorf("delete an organisation with units: error = %v, want 23503 units_org_id_fkey", err)
		}
	})
}

// AC-02: only the root must be a boundary; every other unit may be one or not.
func TestAC02BoundaryFlagBelowTheRoot(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	t.Run("AC-02/a unit that is not a boundary cannot become a root", func(t *testing.T) {
		// The CHECK is reported before units_one_root would be.
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			ward := insertUnit(t, tx, o.RootUnitID, "Ward 5A")
			_, err := tx.Exec(ctx, "UPDATE units SET parent_id = NULL WHERE id = $1", ward)
			return err
		})
		if !violated(err, "23514", "units_root_is_boundary") {
			t.Errorf("un-parent a non-boundary unit: error = %v, want 23514 units_root_is_boundary", err)
		}
	})

	t.Run("AC-02/a unit below the root can be marked and unmarked as a boundary", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
			ward := insertUnit(t, tx, surgery, "Ward 5A")
			for _, id := range []string{surgery, ward} {
				for _, flag := range []bool{true, false, true} {
					if _, err := tx.Exec(ctx, "UPDATE units SET is_trading_boundary = $1 WHERE id = $2", flag, id); err != nil {
						return fmt.Errorf("set boundary %v on %s: %w", flag, id, err)
					}
					u, err := org.GetUnit(ctx, tx, id)
					if err != nil {
						return err
					}
					if u.Boundary != flag {
						t.Errorf("unit %s after setting boundary %v = %+v", id, flag, u)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("flip the boundary below the root: error = %v, want none", err)
		}
	})

	t.Run("AC-02/a new unit is not a boundary by default", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			var omitted, defaulted bool
			if err := tx.QueryRow(ctx,
				"INSERT INTO units (parent_id, name) VALUES ($1, 'Ward 5A') RETURNING is_trading_boundary", o.RootUnitID,
			).Scan(&omitted); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx,
				"INSERT INTO units (parent_id, name, is_trading_boundary) VALUES ($1, 'Ward 5B', DEFAULT) RETURNING is_trading_boundary", o.RootUnitID,
			).Scan(&defaulted); err != nil {
				return err
			}
			if omitted || defaulted {
				t.Errorf("is_trading_boundary omitted = %v, DEFAULT = %v; want false for both", omitted, defaulted)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// AC-58: organisation A learns nothing about organisation B's units, and no
// unit is reachable or creatable without an existing organisation's scope.
func TestAC58UnitsRevealNothingAcrossOrganisations(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := createOrg(t, pool, "Hospital A")
	b := createOrg(t, pool, "Hospital B")

	t.Run("AC-58/a parent in another organisation is refused like a parent that does not exist", func(t *testing.T) {
		nowhere := newOrgID(t, pool) // a fresh UUID no unit has
		ward := newOrgID(t, pool)    // a fixed ID for the unit moved in each case
		statements := map[string]func(tx pgx.Tx, parent string) error{
			"insert": func(tx pgx.Tx, parent string) error {
				_, err := tx.Exec(ctx, "INSERT INTO units (parent_id, name) VALUES ($1, 'Ward 5A')", parent)
				return err
			},
			"move": func(tx pgx.Tx, parent string) error {
				if _, err := tx.Exec(ctx, "INSERT INTO units (id, parent_id, name) VALUES ($1, $2, 'Ward 5A')", ward, a.RootUnitID); err != nil {
					t.Fatalf("premise: insert unit: %v", err)
				}
				_, err := tx.Exec(ctx, "UPDATE units SET parent_id = $1 WHERE id = $2", parent, ward)
				return err
			},
		}
		for name, stmt := range statements {
			errOther := inOrgRolledBack(t, pool, a.ID, func(tx pgx.Tx) error { return stmt(tx, b.RootUnitID) })
			errNowhere := inOrgRolledBack(t, pool, a.ID, func(tx pgx.Tx) error { return stmt(tx, nowhere) })
			for _, err := range []error{errOther, errNowhere} {
				if !violated(err, "23503", "units_parent_fk") {
					t.Errorf("%s: error = %v, want 23503 units_parent_fk", name, err)
				}
			}
			if o, n := describeError(errOther, b.RootUnitID), describeError(errNowhere, nowhere); o != n {
				t.Errorf("%s: the errors differ beyond the ID\nparent in org B: %s\nparent nowhere:  %s", name, o, n)
			}
		}

		// GetUnit answers the same way too.
		testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
			_, errOther := org.GetUnit(ctx, tx, b.RootUnitID)
			_, errNowhere := org.GetUnit(ctx, tx, nowhere)
			if !errors.Is(errOther, db.ErrNotFound) || !errors.Is(errNowhere, db.ErrNotFound) {
				t.Errorf("GetUnit: errors = %v and %v, want ErrNotFound for both", errOther, errNowhere)
			}
			if o, n := describeError(errOther, b.RootUnitID), describeError(errNowhere, nowhere); o != n {
				t.Errorf("GetUnit: the errors differ beyond the ID\nunit of org B: %s\nunit nowhere:  %s", o, n)
			}
			return nil
		})
	})

	t.Run("AC-58/another organisation's unit ID is as free as an unused one and reads back as this organisation's unit", func(t *testing.T) {
		unused := newOrgID(t, pool)
		err := inOrgRolledBack(t, pool, a.ID, func(tx pgx.Tx) error {
			insert := "INSERT INTO units (id, parent_id, name) VALUES ($1, $2, $3) RETURNING id::text"
			var shared, fresh string
			if err := tx.QueryRow(ctx, insert, b.RootUnitID, a.RootUnitID, "Ward 5A").Scan(&shared); err != nil {
				return fmt.Errorf("insert with org B's root ID: %w", err)
			}
			if err := tx.QueryRow(ctx, insert, unused, a.RootUnitID, "Ward 5B").Scan(&fresh); err != nil {
				return fmt.Errorf("insert with an unused ID: %w", err)
			}
			if shared != b.RootUnitID || fresh != unused {
				t.Errorf("stored IDs = %s, %s; want %s, %s", shared, fresh, b.RootUnitID, unused)
			}
			for id, name := range map[string]string{b.RootUnitID: "Ward 5A", unused: "Ward 5B"} {
				got, err := org.GetUnit(ctx, tx, id)
				if err != nil {
					return fmt.Errorf("GetUnit(%s): %w", id, err)
				}
				want := org.Unit{ID: id, ParentID: a.RootUnitID, Name: name}
				if got != want {
					t.Errorf("GetUnit(%s) = %+v, want org A's unit %+v", id, got, want)
				}
			}
			tree, err := org.LoadTree(ctx, tx)
			if err != nil {
				return err
			}
			if u, ok := tree.Unit(b.RootUnitID); !ok || u.ParentID != a.RootUnitID || u.Name != "Ward 5A" {
				t.Errorf("tree of org A: unit %s = %+v (found %v), want org A's Ward 5A", b.RootUnitID, u, ok)
			}
			return nil
		})
		if err != nil {
			t.Errorf("reuse org B's unit ID: error = %v, want none", err)
		}
	})

	t.Run("AC-58/without an organisation no unit is visible and none can be inserted", func(t *testing.T) {
		outside := func(fn func(tx pgx.Tx) error) error {
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			// Rollback only ends the transaction; nothing in it is kept, and
			// after a failed statement it reports nothing new.
			defer func() { _ = tx.Rollback(ctx) }()
			return fn(tx)
		}
		err := outside(func(tx pgx.Tx) error {
			var units, orgs int
			if err := tx.QueryRow(ctx, "SELECT (SELECT count(*) FROM units), (SELECT count(*) FROM orgs)").Scan(&units, &orgs); err != nil {
				return err
			}
			if units != 0 || orgs != 0 {
				t.Errorf("outside an organisation: %d units and %d organisations visible, want 0", units, orgs)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		inserts := map[string]func(tx pgx.Tx) error{
			"by default": func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO units (parent_id, name) VALUES ($1, 'Ward 5A')", a.RootUnitID)
				return err
			},
			"naming an organisation": func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO units (org_id, parent_id, name) VALUES ($1, $2, 'Ward 5A')", a.ID, a.RootUnitID)
				return err
			},
			"as a root": func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO units (org_id, name, is_trading_boundary) VALUES ($1, 'Root', true)", a.ID)
				return err
			},
		}
		for name, insert := range inserts {
			if err := outside(insert); !rowLevelSecurityRefused(err) {
				t.Errorf("insert %s outside an organisation: error = %v, want a row-level security refusal (42501)", name, err)
			}
		}
	})

	t.Run("AC-58/a scope naming an organisation that does not exist cannot create units", func(t *testing.T) {
		ghost := newOrgID(t, pool)
		err := inOrgRolledBack(t, pool, ghost, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO units (name, is_trading_boundary) VALUES ('Ghost', true)")
			return err
		})
		if !violated(err, "23503", "units_org_id_fkey") {
			t.Errorf("insert a unit for an organisation that does not exist: error = %v, want 23503 units_org_id_fkey", err)
		}
	})
}

// AC-01: a unit, when added or renamed, needs a name with a visible
// character. The database stores the name as given.
func TestAC01UnitNamesInTheDatabase(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	// add inserts a unit under the root; rename adds "Ward 5A" and renames it.
	// Each returns the unit's ID.
	add := func(_ *testing.T, tx pgx.Tx, name any) (string, error) {
		var id string
		err := tx.QueryRow(ctx, "INSERT INTO units (parent_id, name) VALUES ($1, $2) RETURNING id::text", o.RootUnitID, name).Scan(&id)
		return id, err
	}
	rename := func(t *testing.T, tx pgx.Tx, name any) (string, error) {
		id := insertUnit(t, tx, o.RootUnitID, "Ward 5A")
		_, err := tx.Exec(ctx, "UPDATE units SET name = $1 WHERE id = $2", name, id)
		return id, err
	}
	ways := map[string]func(*testing.T, pgx.Tx, any) (string, error){"add": add, "rename": rename}

	t.Run("AC-01/a NULL name is refused", func(t *testing.T) {
		for way, write := range ways {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := write(t, tx, nil)
				return err
			})
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "23502" || pgErr.ColumnName != "name" {
				t.Errorf("%s with a NULL name: error = %v, want 23502 on column name", way, err)
			}
		}
	})

	blank := map[string]string{
		"all 23 invisible code points together":               string(invisibleSpaces),
		"all 23 invisible code points among ASCII whitespace": " \t" + string(invisibleSpaces) + "\n\r\v\f ",
	}
	for _, r := range invisibleSpaces {
		blank[fmt.Sprintf("U+%04X alone", r)] = string(r)
	}
	for what, name := range blank {
		t.Run("AC-01/a name of "+what+" is refused", func(t *testing.T) {
			for way, write := range ways {
				err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
					_, err := write(t, tx, name)
					return err
				})
				if !violated(err, "23514", "units_name_check") {
					t.Errorf("%s %q: error = %v, want 23514 units_name_check", way, name, err)
				}
			}
		})
	}

	visible := map[string]string{
		"a visible character between tabs":             "\tW\t",
		"a visible character between invisible spaces": string(invisibleSpaces) + "W" + string(invisibleSpaces),
		"Thai letters":    "หอผู้ป่วยศัลยกรรม",
		"one Thai letter": "ก",
	}
	for what, name := range visible {
		t.Run("AC-01/a name of "+what+" is accepted as given", func(t *testing.T) {
			for way, write := range ways {
				err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
					id, err := write(t, tx, name)
					if err != nil {
						return err
					}
					u, err := org.GetUnit(ctx, tx, id)
					if err != nil {
						return err
					}
					if u.Name != name {
						t.Errorf("%s: stored name = %q, want %q", way, u.Name, name)
					}
					return nil
				})
				if err != nil {
					t.Errorf("%s %q: error = %v, want none", way, name, err)
				}
			}
		})
	}
}

// violated reports whether err is a PostgreSQL error with the given SQLSTATE
// raised by the named constraint or index.
func violated(err error, code, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code && db.ConstraintViolated(err, constraint)
}

// describeError renders everything err tells its caller, with id replaced by
// a placeholder, so two errors can be compared apart from the ID they name.
func describeError(err error, id string) string {
	if err == nil {
		return "<nil>"
	}
	s := err.Error()
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		s = fmt.Sprintf("%s | code=%s severity=%s message=%q detail=%q hint=%q schema=%q table=%q column=%q constraint=%q where=%q",
			s, pgErr.Code, pgErr.Severity, pgErr.Message, pgErr.Detail, pgErr.Hint,
			pgErr.SchemaName, pgErr.TableName, pgErr.ColumnName, pgErr.ConstraintName, pgErr.Where)
	}
	return strings.ReplaceAll(strings.ToLower(s), strings.ToLower(id), "<id>")
}
