package org_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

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

// The schema refuses a second root, an unknown parent and a unit that is its
// own parent, but not a longer cycle; MoveUnit (VEIN-007) checks for those.
// LoadTree must report such a stored tree, not return it.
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
