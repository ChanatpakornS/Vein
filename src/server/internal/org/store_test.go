package org_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func createOrg(t *testing.T, pool *pgxpool.Pool, name string) org.Org {
	t.Helper()
	o, err := org.CreateOrg(context.Background(), pool, name)
	if err != nil {
		t.Fatalf("CreateOrg: %v", err)
	}
	return o
}

func TestCreateOrgMakesABoundaryRoot(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "  Siam Hospital ")

	if o.Name != "Siam Hospital" || o.TimeZone != "Asia/Bangkok" {
		t.Errorf("org = %+v, want trimmed name and Asia/Bangkok", o)
	}
	var root org.Unit
	var storedName, storedZone string
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT name, time_zone FROM orgs WHERE id = $1", o.ID).Scan(&storedName, &storedZone); err != nil {
			return err
		}
		var err error
		root, err = org.GetUnit(ctx, tx, o.RootUnitID)
		return err
	})
	if storedName != o.Name || storedZone != o.TimeZone {
		t.Errorf("stored org = %q, %q; want %q, %q", storedName, storedZone, o.Name, o.TimeZone)
	}

	t.Run("AC-01/the organisation is the root unit", func(t *testing.T) {
		if root.ID != o.RootUnitID || root.ParentID != "" || root.Name != o.Name {
			t.Errorf("root = %+v, want unit %s with no parent, named %q", root, o.RootUnitID, o.Name)
		}
	})
	t.Run("AC-01/a second root is rejected", func(t *testing.T) {
		err := db.InOrg(ctx, pool, o.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO units (name, is_trading_boundary) VALUES ('Second Root', true)")
			return err
		})
		if !db.ConstraintViolated(err, "units_one_root") {
			t.Errorf("second root: error = %v, want a units_one_root violation", err)
		}
	})
	t.Run("AC-01/no other unit can become a second root", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			ward := insertUnit(t, tx, o.RootUnitID, "Ward 5A")
			_, err := tx.Exec(ctx, "UPDATE units SET parent_id = NULL, is_trading_boundary = true WHERE id = $1", ward)
			return err
		})
		if !db.ConstraintViolated(err, "units_one_root") {
			t.Errorf("unit made a second root: error = %v, want a units_one_root violation", err)
		}
	})
	t.Run("AC-02/the root unit is a trading boundary", func(t *testing.T) {
		if !root.Boundary {
			t.Errorf("root = %+v, want a trading boundary", root)
		}
	})
}

// AC-02: the root is a boundary because a CHECK says so, not only because
// CreateOrg sets the flag.
func TestAC02TheDatabaseKeepsTheRootABoundary(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	t.Run("AC-02/the root's boundary cannot be unset", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "UPDATE units SET is_trading_boundary = false WHERE id = $1", o.RootUnitID)
			return err
		})
		if !db.ConstraintViolated(err, "units_root_is_boundary") {
			t.Errorf("unset the root's boundary: error = %v, want a units_root_is_boundary violation", err)
		}
	})
	t.Run("AC-02/a root stored without the boundary flag is refused", func(t *testing.T) {
		bare := newOrgID(t, pool) // an organisation row with no units yet
		err := inOrgRolledBack(t, pool, bare, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Bare')", bare); err != nil {
				t.Fatalf("premise: insert organisation: %v", err)
			}
			_, err := tx.Exec(ctx, "INSERT INTO units (name) VALUES ('Bare')")
			return err
		})
		if !db.ConstraintViolated(err, "units_root_is_boundary") {
			t.Errorf("root without the boundary flag: error = %v, want a units_root_is_boundary violation", err)
		}
	})
	t.Run("AC-02/a unit below the root need not be a boundary", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			ward, err := org.GetUnit(ctx, tx, insertUnit(t, tx, o.RootUnitID, "Ward 5A"))
			if err == nil && ward.Boundary {
				t.Errorf("new unit = %+v, want not a boundary", ward)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// AC-01: the organisation is the root, so the database keeps the one root it
// has. units_one_root refuses a second; units_keep_root refuses deleting the
// root or giving it a parent, which would leave the organisation without one.
func TestAC01TheDatabaseKeepsTheRoot(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	b := createOrg(t, pool, "Hospital B")

	refusedAsTheRoot := func(t *testing.T, what string, err error) {
		t.Helper()
		if !violated(err, "23514", "units_keep_root") {
			t.Errorf("%s: error = %v, want 23514 units_keep_root", what, err)
		}
	}

	t.Run("AC-01/the root cannot be deleted", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "DELETE FROM units WHERE id = $1", o.RootUnitID)
			return err
		})
		refusedAsTheRoot(t, "delete the childless root", err)
	})
	t.Run("AC-01/the whole tree cannot be deleted at once", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			insertUnit(t, tx, insertUnit(t, tx, o.RootUnitID, "Surgery"), "Ward 5A")
			_, err := tx.Exec(ctx, "DELETE FROM units")
			return err
		})
		refusedAsTheRoot(t, "delete every unit", err)
	})

	// The refusal comes before units_parent_fk is checked, so it is the same
	// whichever parent is named, in this organisation, nowhere or in another.
	parents := map[string]func(t *testing.T, tx pgx.Tx) string{
		"a unit below it": func(t *testing.T, tx pgx.Tx) string {
			return insertUnit(t, tx, insertUnit(t, tx, o.RootUnitID, "Surgery"), "Ward 5A")
		},
		"a unit that does not exist":  func(t *testing.T, _ pgx.Tx) string { return newOrgID(t, pool) },
		"another organisation's root": func(*testing.T, pgx.Tx) string { return b.RootUnitID },
	}
	for what, parent := range parents {
		t.Run("AC-01/the root cannot be moved under "+what, func(t *testing.T) {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "UPDATE units SET parent_id = $1 WHERE id = $2", parent(t, tx), o.RootUnitID)
				return err
			})
			refusedAsTheRoot(t, "give the root a parent", err)
		})
	}

	t.Run("AC-01/the root can still be renamed and written in place", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			for _, stmt := range []string{
				"UPDATE units SET name = 'Siam Hospital' WHERE id = $1",
				"UPDATE units SET parent_id = NULL WHERE id = $1",
				"UPDATE units SET parent_id = parent_id, is_trading_boundary = true WHERE id = $1",
			} {
				tag, err := tx.Exec(ctx, stmt, o.RootUnitID)
				if err != nil {
					return fmt.Errorf("%s: %w", stmt, err)
				}
				if tag.RowsAffected() != 1 {
					t.Errorf("%s changed %d rows, want 1", stmt, tag.RowsAffected())
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("write the root in place: error = %v, want none", err)
		}
	})
	t.Run("AC-01/a unit below the root can still be moved and deleted", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
			medicine := insertUnit(t, tx, o.RootUnitID, "Medicine")
			ward := insertUnit(t, tx, surgery, "Ward 5A")
			for _, stmt := range []struct{ sql, arg1, arg2 string }{
				{"UPDATE units SET parent_id = $1 WHERE id = $2", medicine, ward},
				{"UPDATE units SET parent_id = $1 WHERE id = $2", o.RootUnitID, ward},
				{"DELETE FROM units WHERE id = $1 OR id = $2", ward, surgery},
			} {
				if _, err := tx.Exec(ctx, stmt.sql, stmt.arg1, stmt.arg2); err != nil {
					return fmt.Errorf("%s: %w", stmt.sql, err)
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("move and delete below the root: error = %v, want none", err)
		}
	})

	t.Run("AC-01/the application role cannot switch units_keep_root off", func(t *testing.T) {
		for _, stmt := range []string{
			"ALTER TABLE units DISABLE TRIGGER units_keep_root",
			"DROP TRIGGER units_keep_root ON units",
			"DROP FUNCTION units_keep_root() CASCADE",
			"ALTER FUNCTION units_keep_root() RENAME TO units_kept_root",
			"CREATE OR REPLACE FUNCTION units_keep_root() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN OLD; END $$",
			"SET LOCAL session_replication_role = replica",
		} {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, stmt)
				return err
			})
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
				t.Errorf("%s: error = %v, want insufficient privilege (42501)", stmt, err)
			}
		}
	})
}

// AC-01: a unit's ID never changes, so Org.RootUnitID, and every other
// reference to a unit, keeps naming the unit it named. units_id_immutable
// refuses any UPDATE that gives a unit, root or not, another ID.
func TestAC01UnitIDsNeverChange(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	b := createOrg(t, pool, "Hospital B")

	const (
		// $1 is the unit's ID, $2 the ID it would take.
		changeAlone        = "UPDATE units SET id = $2 WHERE id = $1"
		changeWithChildren = `UPDATE units
			SET id = CASE WHEN id = $1 THEN $2::uuid ELSE id END,
			    parent_id = CASE WHEN parent_id = $1 THEN $2::uuid ELSE parent_id END
			WHERE id = $1 OR parent_id = $1`
	)
	refused := func(t *testing.T, what string, err error) {
		t.Helper()
		if !violated(err, "23514", "units_id_immutable") {
			t.Errorf("%s: error = %v, want 23514 units_id_immutable", what, err)
		}
	}

	changes := []struct {
		name string
		sql  string
		unit func(t *testing.T, tx pgx.Tx) string // the unit whose ID the case changes
	}{
		{"AC-01/a childless root's ID cannot change", changeAlone,
			func(*testing.T, pgx.Tx) string { return o.RootUnitID }},
		{"AC-01/a root's ID cannot change with its children re-pointed in the same statement", changeWithChildren,
			func(t *testing.T, tx pgx.Tx) string {
				insertUnit(t, tx, o.RootUnitID, "Surgery")
				insertUnit(t, tx, o.RootUnitID, "Medicine")
				return o.RootUnitID
			}},
		{"AC-01/a childless unit's ID below the root cannot change", changeAlone,
			func(t *testing.T, tx pgx.Tx) string { return insertUnit(t, tx, o.RootUnitID, "Ward 5A") }},
		{"AC-01/a unit's ID below the root cannot change with its children re-pointed in the same statement", changeWithChildren,
			func(t *testing.T, tx pgx.Tx) string {
				surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
				insertUnit(t, tx, surgery, "Ward 5A")
				return surgery
			}},
	}
	for _, tc := range changes {
		t.Run(tc.name, func(t *testing.T) {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, tc.sql, tc.unit(t, tx), newOrgID(t, pool))
				return err
			})
			refused(t, "change the ID", err)
		})
	}

	forms := []struct {
		name string
		run  func(t *testing.T, tx pgx.Tx) error
	}{
		{"AC-01/MERGE cannot change a unit's ID", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "MERGE INTO units u USING (SELECT $1::uuid AS id) s ON u.id = s.id WHEN MATCHED THEN UPDATE SET id = $2",
				o.RootUnitID, newOrgID(t, pool))
			return err
		}},
		{"AC-01/an upsert cannot change a unit's ID", func(t *testing.T, tx pgx.Tx) error {
			_, err := tx.Exec(ctx,
				"INSERT INTO units (id, name, is_trading_boundary) VALUES ($1, 'Upsert', true) ON CONFLICT (org_id, id) DO UPDATE SET id = $2",
				o.RootUnitID, newOrgID(t, pool))
			return err
		}},
		{"AC-01/a unit's ID cannot change through a view", func(t *testing.T, tx pgx.Tx) error {
			// A temporary view, created in this transaction and rolled back with it.
			if _, err := tx.Exec(ctx, "CREATE TEMP VIEW units_seen_through AS SELECT * FROM units"); err != nil {
				t.Fatalf("premise: create a temporary view: %v", err)
			}
			_, err := tx.Exec(ctx, "UPDATE units_seen_through SET id = $2 WHERE id = $1",
				insertUnit(t, tx, o.RootUnitID, "Ward 5A"), newOrgID(t, pool))
			return err
		}},
		{"AC-01/every unit's ID cannot change at once", func(t *testing.T, tx pgx.Tx) error {
			insertUnit(t, tx, insertUnit(t, tx, o.RootUnitID, "Surgery"), "Ward 5A")
			_, err := tx.Exec(ctx, "UPDATE units SET id = gen_random_uuid()")
			return err
		}},
	}
	for _, tc := range forms {
		t.Run(tc.name, func(t *testing.T) {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error { return tc.run(t, tx) })
			refused(t, "change the ID", err)
		})
	}

	t.Run("AC-01/a unit's ID can be written back unchanged", func(t *testing.T) {
		err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
			for _, unit := range []string{o.RootUnitID, insertUnit(t, tx, o.RootUnitID, "Ward 5A")} {
				for _, stmt := range []struct {
					sql  string
					args []any
				}{
					{"UPDATE units SET id = id WHERE id = $1", []any{unit}},
					{changeAlone, []any{unit, unit}},
					// The same UUID written in upper case: the value is compared, not the text.
					{"UPDATE units SET id = upper($2)::uuid, name = name || ' (renamed)' WHERE id = $1", []any{unit, unit}},
					{changeWithChildren, []any{unit, unit}},
				} {
					tag, err := tx.Exec(ctx, stmt.sql, stmt.args...)
					if err != nil {
						return fmt.Errorf("%s: %w", stmt.sql, err)
					}
					if tag.RowsAffected() < 1 {
						t.Errorf("%s changed no row", stmt.sql)
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Errorf("write the same ID back: error = %v, want none", err)
		}
	})

	t.Run("AC-58/an ID changed to another organisation's unit ID is refused as one changed to an unused ID", func(t *testing.T) {
		unused := newOrgID(t, pool)
		change := func(to string) error {
			return inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, changeAlone, o.RootUnitID, to)
				return err
			})
		}
		errOther, errUnused := change(b.RootUnitID), change(unused)
		for _, err := range []error{errOther, errUnused} {
			refused(t, "change the root's ID", err)
		}
		if other, none := describeError(errOther, b.RootUnitID), describeError(errUnused, unused); other != none {
			t.Errorf("the errors differ beyond the ID\nID of org B's root: %s\nunused ID:          %s", other, none)
		}
	})

	t.Run("AC-01/the application role cannot switch units_id_immutable off", func(t *testing.T) {
		for _, stmt := range []string{
			"ALTER TABLE units DISABLE TRIGGER units_id_immutable",
			"DROP TRIGGER units_id_immutable ON units",
			"ALTER TRIGGER units_id_immutable ON units RENAME TO units_id_mutable",
			"DROP FUNCTION units_id_immutable() CASCADE",
			"ALTER FUNCTION units_id_immutable() RENAME TO units_id_mutable",
			"ALTER FUNCTION units_id_immutable() OWNER TO CURRENT_USER",
			"CREATE OR REPLACE FUNCTION units_id_immutable() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$",
		} {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, stmt)
				return err
			})
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
				t.Errorf("%s: error = %v, want insufficient privilege (42501)", stmt, err)
			}
		}
	})

	for _, each := range []org.Org{o, b} {
		testdb.InOrg(t, pool, each.ID, func(tx pgx.Tx) error {
			tree, err := org.LoadTree(ctx, tx)
			if err == nil && tree.Root().ID != each.RootUnitID {
				t.Errorf("root of %s after every attempt = %+v, want unit %s", each.Name, tree.Root(), each.RootUnitID)
			}
			return err
		})
	}
}

// invisibleSpaces are the characters beyond ASCII whitespace that the name
// checks of migrations 0001 and 0002 treat as blank.
var invisibleSpaces = []rune{
	0x0085, 0x00A0, 0x1680, 0x180E,
	0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A, 0x200B,
	0x2028, 0x2029, 0x202F, 0x205F, 0x2060, 0x3000, 0xFEFF,
}

// CreateOrg must refuse with ErrEmptyName every name the database would
// refuse as blank, rather than pass the database's check violation on.
func TestCreateOrgRequiresAName(t *testing.T) {
	pool := testdb.New(t)
	names := []string{"", "  ", "\t\n", " \t\n\v\f\r", string(invisibleSpaces)}
	for _, r := range invisibleSpaces {
		names = append(names, string(r), " "+string(r)+"\t")
	}
	for _, name := range names {
		t.Run(fmt.Sprintf("%q", name), func(t *testing.T) {
			if _, err := org.CreateOrg(context.Background(), pool, name); !errors.Is(err, org.ErrEmptyName) {
				t.Errorf("error = %v, want ErrEmptyName", err)
			}
		})
	}
}

func TestCreateOrgTrimsInvisibleSpacesFromTheEnds(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "\u200b\u00a0Siam\u00a0Hospital\u3000\ufeff\n")
	if o.Name != "Siam\u00a0Hospital" {
		t.Errorf("name = %q, want %q", o.Name, "Siam\u00a0Hospital")
	}
}

// CreateOrg must refuse with ErrInvalidName every name PostgreSQL cannot
// store as text (a NUL byte, invalid UTF-8) or the migrations cap (more than
// MaxNameLength characters), rather than pass the database's error on. The
// error does not quote the name, which may be long or unprintable.
func TestCreateOrgRefusesAnInvalidName(t *testing.T) {
	pool := testdb.New(t)
	names := map[string]string{
		"a NUL byte inside":                    "Siam\x00Hospital",
		"a NUL byte alone":                     "\x00",
		"a NUL byte between spaces":            " \x00 ",
		"a byte that is not UTF-8":             "Siam\xffHospital",
		"a cut-off UTF-8 sequence":             "Siam\xe0\xb8",
		"an encoded surrogate half":            "Siam\xed\xa0\x80",
		"invalid UTF-8 between spaces":         " \xff ",
		"one ASCII letter over the maximum":    strings.Repeat("a", org.MaxNameLength+1),
		"one Thai letter over the maximum":     strings.Repeat("\u0e01", org.MaxNameLength+1),
		"over the maximum once trimmed, inner": "\u00a0" + strings.Repeat("\u0e01", org.MaxNameLength) + " \u0e01\u00a0",
	}
	for what, name := range names {
		t.Run(what, func(t *testing.T) {
			_, err := org.CreateOrg(context.Background(), pool, name)
			if !errors.Is(err, org.ErrInvalidName) {
				t.Errorf("error = %v, want ErrInvalidName", err)
			}
			quoted := strconv.Quote(name)
			if err != nil && (strings.Contains(err.Error(), name) || strings.Contains(err.Error(), quoted[1:len(quoted)-1])) {
				t.Errorf("error %q quotes the name", err)
			}
		})
	}
}

// MaxNameLength counts characters, not bytes, in the name as stored: once
// trimmed. The database accepts the longest name CreateOrg does, for the
// organisation and its root.
func TestCreateOrgAcceptsANameOfTheMaximumLength(t *testing.T) {
	pool := testdb.New(t)
	for _, letter := range []string{"a", "\u0e01", "\U0001F600"} { // 1, 3 and 4 bytes
		longest := strings.Repeat(letter, org.MaxNameLength)
		o := createOrg(t, pool, " \u00a0"+longest+"\u3000\n")
		if o.Name != longest {
			t.Errorf("name = %d characters, want %d characters of %q", utf8.RuneCountInString(o.Name), org.MaxNameLength, letter)
		}
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			root, err := org.GetUnit(context.Background(), tx, o.RootUnitID)
			if err == nil && root.Name != longest {
				t.Errorf("root name = %d characters, want %d characters of %q", utf8.RuneCountInString(root.Name), org.MaxNameLength, letter)
			}
			return err
		})
	}
}

// units.name and orgs.name hold at most org.MaxNameLength characters, the
// limit CreateOrg applies, however many bytes each character takes. The
// limit keeps a unit's name within what its btree index can hold.
func TestNamesInTheDatabaseHaveAMaximumLength(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	fresh := newOrgID(t, pool) // an organisation that does not exist yet
	writes := []struct {
		what, orgID, sql, arg, constraint string
	}{
		{"add a unit", o.ID, "INSERT INTO units (parent_id, name) VALUES ($1, $2)", o.RootUnitID, "units_name_length"},
		{"rename a unit", o.ID, "UPDATE units SET name = $2 WHERE id = $1", o.RootUnitID, "units_name_length"},
		{"add an organisation", fresh, "INSERT INTO orgs (id, name) VALUES ($1, $2)", fresh, "orgs_name_length"},
		{"rename an organisation", o.ID, "UPDATE orgs SET name = $2 WHERE id = $1", o.ID, "orgs_name_length"},
	}
	for _, letter := range []string{"a", "\u0e01", "\U0001F600"} { // 1, 3 and 4 bytes
		longest := strings.Repeat(letter, org.MaxNameLength)
		for _, w := range writes {
			t.Run(fmt.Sprintf("%s with %q", w.what, letter), func(t *testing.T) {
				err := inOrgRolledBack(t, pool, w.orgID, func(tx pgx.Tx) error {
					tag, err := tx.Exec(ctx, w.sql, w.arg, longest)
					if err == nil && tag.RowsAffected() != 1 {
						t.Errorf("%d rows written, want 1", tag.RowsAffected())
					}
					return err
				})
				if err != nil {
					t.Errorf("%d characters: error = %v, want none", org.MaxNameLength, err)
				}
				err = inOrgRolledBack(t, pool, w.orgID, func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, w.sql, w.arg, longest+letter)
					return err
				})
				if !violated(err, "23514", w.constraint) {
					t.Errorf("%d characters: error = %v, want 23514 %s", org.MaxNameLength+1, err, w.constraint)
				}
			})
		}
	}
}

// units.name has the same check as orgs.name, whose own tests prove it
// under every locale.
func TestUnitNameCheckIsTheOrgNameCheck(t *testing.T) {
	pool := testdb.New(t)
	var orgCheck, unitCheck string
	err := pool.QueryRow(context.Background(), `
		SELECT (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'orgs'::regclass AND conname = 'orgs_name_check'),
		       (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'units'::regclass AND conname = 'units_name_check')`,
	).Scan(&orgCheck, &unitCheck)
	if err != nil {
		t.Fatal(err)
	}
	if unitCheck != orgCheck {
		t.Errorf("units_name_check = %s\nwant orgs_name_check = %s", unitCheck, orgCheck)
	}
}

func TestUnitNameNeedsAVisibleCharacter(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	tests := []struct {
		name    string
		unit    string
		refused bool
	}{
		{"empty is refused", "", true},
		{"tabs and newlines are refused", " \t\n\r", true},
		{"every invisible space is refused", string(invisibleSpaces), true},
		{"a no-break space alone is refused", "\u00a0", true},
		{"a zero-width space alone is refused", "\u200b", true},
		{"a name between tabs is accepted", "\tWard 5A\t", false},
		{"a Thai name is accepted", "หอผู้ป่วยศัลยกรรม", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(context.Background(),
					"INSERT INTO units (parent_id, name) VALUES ($1, $2)", o.RootUnitID, tc.unit)
				return err
			})
			if tc.refused != db.ConstraintViolated(err, "units_name_check") || (!tc.refused && err != nil) {
				t.Errorf("insert unit %q: error = %v, want refused by units_name_check = %v", tc.unit, err, tc.refused)
			}
		})
	}
}

// AC-58: another organisation's data reads as not found.
func TestAC58AnotherOrganisationsUnitIsNotFound(t *testing.T) {
	pool := testdb.New(t)
	a := createOrg(t, pool, "Hospital A")
	b := createOrg(t, pool, "Hospital B")

	err := db.InOrg(context.Background(), pool, a.ID, func(tx pgx.Tx) error {
		_, err := org.GetUnit(context.Background(), tx, b.RootUnitID)
		return err
	})
	if !errors.Is(err, db.ErrNotFound) {
		t.Errorf("GetUnit of org B from org A: error = %v, want ErrNotFound", err)
	}
}

func TestAC58LoadTreeSeesOnlyTheCurrentOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := createOrg(t, pool, "Hospital A")
	b := createOrg(t, pool, "Hospital B")
	var surgery, ward, bWard string
	testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
		surgery = insertUnit(t, tx, a.RootUnitID, "Surgery")
		ward = insertUnit(t, tx, surgery, "Ward 5A")
		return nil
	})
	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		bWard = insertUnit(t, tx, b.RootUnitID, "Ward 5A")
		return nil
	})

	testdb.InOrg(t, pool, a.ID, func(tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		if tree.Root().ID != a.RootUnitID {
			t.Errorf("root = %s, want %s", tree.Root().ID, a.RootUnitID)
		}
		if u, ok := tree.Unit(ward); !ok || u.ParentID != surgery || u.Name != "Ward 5A" || u.Boundary {
			t.Errorf("Ward 5A = %+v (found %v), want parent %s and no boundary", u, ok, surgery)
		}
		if d, err := tree.Depth(ward); err != nil || d != 2 {
			t.Errorf("depth of Ward 5A = %d, %v; want 2", d, err)
		}
		for _, id := range []string{b.RootUnitID, bWard} {
			if u, ok := tree.Unit(id); ok {
				t.Errorf("tree of org A holds unit %+v of org B", u)
			}
		}
		return nil
	})
}

// The schema refuses a second root, moving the root, an unknown parent and a
// unit that is its own parent, but not a longer cycle below the root;
// MoveUnit (VEIN-007) checks for those. LoadTree must report such a stored
// tree, not return it.
func TestLoadTreeReportsAStoredCycle(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
		ward := insertUnit(t, tx, surgery, "Ward 5A")
		if _, err := tx.Exec(ctx, "UPDATE units SET parent_id = $1 WHERE id = $2", ward, surgery); err != nil {
			t.Fatalf("premise: the schema stores a two-unit cycle: %v (if it now refuses one, delete this test)", err)
		}
		_, err := org.LoadTree(ctx, tx)
		return err
	})
	if !errors.Is(err, org.ErrInvalidTree) {
		t.Errorf("LoadTree of a stored cycle: error = %v, want ErrInvalidTree", err)
	}
}

// AC-58: a transaction that no organisation scopes sees no unit at all.
func TestAC58OutsideAnOrganisationNoUnitIsFound(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := createOrg(t, pool, "Hospital A")
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Rollback only ends the read-only transaction; there is nothing to keep.
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := org.GetUnit(ctx, tx, a.RootUnitID); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("GetUnit outside an organisation: error = %v, want ErrNotFound", err)
	}
	if _, err := org.LoadTree(ctx, tx); !errors.Is(err, db.ErrNotFound) {
		t.Errorf("LoadTree outside an organisation: error = %v, want ErrNotFound", err)
	}
}

// AC-58: organisation A can neither reach nor probe organisation B's units.
// Every case runs in a transaction of A that is rolled back.
func TestAC58UnitsOfAnotherOrganisationCannotBeChanged(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := createOrg(t, pool, "Hospital A")
	b := createOrg(t, pool, "Hospital B")

	tests := []struct {
		name string
		run  func(t *testing.T, tx pgx.Tx) error
		want func(err error) bool
		show string
	}{
		{name: "AC-58/a unit cannot be added under another organisation's unit",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO units (parent_id, name) VALUES ($1, 'Ward 5A')", b.RootUnitID)
				return err
			},
			want: func(err error) bool { return db.ConstraintViolated(err, "units_parent_fk") },
			show: "a units_parent_fk violation"},
		{name: "AC-58/a unit cannot move under another organisation's unit",
			run: func(t *testing.T, tx pgx.Tx) error {
				ward := insertUnit(t, tx, a.RootUnitID, "Ward 5A")
				_, err := tx.Exec(ctx, "UPDATE units SET parent_id = $1 WHERE id = $2", b.RootUnitID, ward)
				return err
			},
			want: func(err error) bool { return db.ConstraintViolated(err, "units_parent_fk") },
			show: "a units_parent_fk violation"},
		{name: "AC-58/a unit cannot be inserted for another organisation",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "INSERT INTO units (org_id, parent_id, name) VALUES ($1, $2, 'Ward 5A')", b.ID, b.RootUnitID)
				return err
			},
			want: rowLevelSecurityRefused,
			show: "a row-level security refusal (42501)"},
		{name: "AC-58/a unit cannot be handed to another organisation",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "UPDATE units SET org_id = $1 WHERE id = $2", b.ID, a.RootUnitID)
				return err
			},
			want: rowLevelSecurityRefused,
			show: "a row-level security refusal (42501)"},
		{name: "AC-58/another organisation's unit cannot be renamed, moved or deleted",
			run: func(t *testing.T, tx pgx.Tx) error {
				for _, stmt := range []string{
					"UPDATE units SET name = 'Taken' WHERE id = $1",
					"UPDATE units SET parent_id = NULL WHERE id = $1",
					"DELETE FROM units WHERE id = $1",
				} {
					tag, err := tx.Exec(ctx, stmt, b.RootUnitID)
					if err != nil {
						return fmt.Errorf("%s: %w", stmt, err)
					}
					if tag.RowsAffected() != 0 {
						t.Errorf("%s changed %d rows of org B, want 0", stmt, tag.RowsAffected())
					}
				}
				return nil
			},
			want: func(err error) bool { return err == nil },
			show: "no error and no row changed"},
		{name: "AC-58/reusing another organisation's unit ID reveals nothing about it",
			run: func(t *testing.T, tx pgx.Tx) error {
				// With a key on id alone, a duplicate-key error would tell A
				// that B has a unit with this ID.
				_, err := tx.Exec(ctx, "INSERT INTO units (id, parent_id, name) VALUES ($1, $2, 'Ward 5A')", b.RootUnitID, a.RootUnitID)
				return err
			},
			want: func(err error) bool { return err == nil },
			show: "no error"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := inOrgRolledBack(t, pool, a.ID, func(tx pgx.Tx) error { return tc.run(t, tx) })
			if !tc.want(err) {
				t.Errorf("error = %v, want %s", err, tc.show)
			}
		})
	}

	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		root, err := org.GetUnit(ctx, tx, b.RootUnitID)
		if err == nil && (root.Name != "Hospital B" || root.ParentID != "" || !root.Boundary) {
			t.Errorf("root of org B = %+v after org A's attempts, want it unchanged", root)
		}
		return err
	})
}

// A malformed ID matches no unit. GetUnit must say so without sending it to
// PostgreSQL, whose cast error would abort the caller's transaction.
func TestGetUnitOfAMalformedIDIsNotFound(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	ids := []string{
		"",
		"not-a-uuid",
		"00000000-0000-0000-0000-000000000000",
		strings.ReplaceAll(o.RootUnitID, "-", ""),
		"{" + o.RootUnitID + "}",
		o.RootUnitID + "\n",
		" " + o.RootUnitID,
		o.RootUnitID[:35] + "g",
		o.RootUnitID[:8] + "_" + o.RootUnitID[9:],
	}

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		for _, id := range ids {
			if _, err := org.GetUnit(ctx, tx, id); !errors.Is(err, db.ErrNotFound) {
				t.Errorf("GetUnit(%q): error = %v, want ErrNotFound", id, err)
			}
		}
		// The transaction is still usable, and the ID's case does not matter.
		root, err := org.GetUnit(ctx, tx, strings.ToUpper(o.RootUnitID))
		if err == nil && root.ID != o.RootUnitID {
			t.Errorf("GetUnit(upper case) = %+v, want unit %s", root, o.RootUnitID)
		}
		return err
	})
}

// GetUnit's error for a malformed ID does not quote it, as db.InOrg does not
// quote a malformed organisation ID: it may be any caller's text, of any
// length.
func TestGetUnitDoesNotQuoteAMalformedID(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	ids := []string{
		"not-a-uuid",
		strings.Repeat("x", 10_000),
		"{" + o.RootUnitID + "}",
		o.RootUnitID + "\n",
		"\xff",
	}

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		for _, id := range ids {
			_, err := org.GetUnit(ctx, tx, id)
			if !errors.Is(err, db.ErrNotFound) {
				t.Errorf("GetUnit(%.40q): error = %v, want ErrNotFound", id, err)
				continue
			}
			quoted := strconv.Quote(id)
			if msg := err.Error(); strings.Contains(msg, id) || strings.Contains(msg, quoted[1:len(quoted)-1]) {
				t.Errorf("GetUnit(%.40q): error %.80q quotes the ID", id, msg)
			}
		}
		return nil
	})
}

// Only a missing row is ErrNotFound; any other failure is reported as itself.
func TestStoreReportsQueryFailuresAsThemselves(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	calls := map[string]func(tx pgx.Tx) error{
		"GetUnit": func(tx pgx.Tx) error {
			_, err := org.GetUnit(cancelled, tx, o.RootUnitID)
			return err
		},
		"LoadTree": func(tx pgx.Tx) error {
			_, err := org.LoadTree(cancelled, tx)
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			err := db.InOrg(context.Background(), pool, o.ID, call)
			if !errors.Is(err, context.Canceled) || errors.Is(err, db.ErrNotFound) {
				t.Errorf("%s with a cancelled context: error = %v, want context.Canceled and not ErrNotFound", name, err)
			}
		})
	}
	if _, err := org.CreateOrg(cancelled, pool, "Hospital"); !errors.Is(err, context.Canceled) {
		t.Errorf("CreateOrg with a cancelled context: error = %v, want context.Canceled", err)
	}
}

// insertUnit adds a unit under parentID with plain SQL and returns its ID.
func insertUnit(t *testing.T, tx pgx.Tx, parentID, name string) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(context.Background(),
		"INSERT INTO units (parent_id, name) VALUES ($1, $2) RETURNING id::text", parentID, name,
	).Scan(&id); err != nil {
		t.Fatalf("insert unit %q: %v", name, err)
	}
	return id
}

// newOrgID returns a fresh organisation ID with no row behind it.
func newOrgID(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), "SELECT gen_random_uuid()::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

var errRolledBack = errors.New("rolled back by the test")

// inOrgRolledBack runs fn through db.InOrg and then rolls the transaction
// back, so the case leaves nothing behind. It returns fn's error, or nil when
// fn succeeded.
func inOrgRolledBack(t *testing.T, pool *pgxpool.Pool, orgID string, fn func(pgx.Tx) error) error {
	t.Helper()
	err := db.InOrg(context.Background(), pool, orgID, func(tx pgx.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		return errRolledBack
	})
	if errors.Is(err, errRolledBack) {
		return nil
	}
	return err
}

// rowLevelSecurityRefused reports whether err is PostgreSQL refusing a row
// under a row-level security policy. 42501 alone also means a missing
// privilege, so the message must name row-level security.
func rowLevelSecurityRefused(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42501" && strings.Contains(pgErr.Message, "row-level security")
}
