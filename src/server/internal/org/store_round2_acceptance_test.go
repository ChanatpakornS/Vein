package org_test

// Acceptance tests for VEIN-006 feedback round 2: units_keep_root against
// the statement forms and privileges the application role has, the name cap
// counted in code points, and errors that never repeat the caller's text.
// Every database case runs in a transaction that is rolled back.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-01: the organisation is its root, so no statement form removes the root
// or puts it under another unit.
func TestAC01NoStatementFormRemovesTheRoot(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	b := createOrg(t, pool, "Hospital B")

	keptRoot := func(err error) bool { return violated(err, "23514", "units_keep_root") }
	cases := []struct {
		name string
		run  func(t *testing.T, tx pgx.Tx) error
		want func(error) bool
		show string
	}{
		{name: "AC-01/MERGE cannot delete the root",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "MERGE INTO units u USING (SELECT $1::uuid AS id) s ON u.id = s.id WHEN MATCHED THEN DELETE", o.RootUnitID)
				return err
			},
			want: keptRoot, show: "23514 units_keep_root"},
		{name: "AC-01/MERGE cannot give the root a parent",
			run: func(t *testing.T, tx pgx.Tx) error {
				surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
				_, err := tx.Exec(ctx, "MERGE INTO units u USING (SELECT $1::uuid AS id) s ON u.id = s.id WHEN MATCHED THEN UPDATE SET parent_id = $2", o.RootUnitID, surgery)
				return err
			},
			want: keptRoot, show: "23514 units_keep_root"},
		{name: "AC-01/an upsert cannot give the root a parent",
			run: func(t *testing.T, tx pgx.Tx) error {
				surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
				_, err := tx.Exec(ctx,
					"INSERT INTO units (id, name, is_trading_boundary) VALUES ($1, 'Upsert', true) ON CONFLICT (org_id, id) DO UPDATE SET parent_id = $2",
					o.RootUnitID, surgery)
				return err
			},
			want: keptRoot, show: "23514 units_keep_root"},
		{name: "AC-01/the units and the organisation cannot be deleted in one statement",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "WITH gone AS (DELETE FROM units RETURNING id) DELETE FROM orgs WHERE id = $1 AND EXISTS (SELECT 1 FROM gone)", o.ID)
				return err
			},
			want: keptRoot, show: "23514 units_keep_root"},
		{name: "AC-01/the root cannot be deleted through a view",
			run: func(t *testing.T, tx pgx.Tx) error {
				// A temporary view, created in this transaction and rolled back with it.
				if _, err := tx.Exec(ctx, "CREATE TEMP VIEW units_seen_through AS SELECT * FROM units"); err != nil {
					t.Fatalf("premise: create a temporary view: %v", err)
				}
				_, err := tx.Exec(ctx, "DELETE FROM units_seen_through WHERE id = $1", o.RootUnitID)
				return err
			},
			want: keptRoot, show: "23514 units_keep_root"},
		{name: "AC-01/the root cannot be given a parent through a view",
			run: func(t *testing.T, tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, "CREATE TEMP VIEW units_seen_through AS SELECT * FROM units"); err != nil {
					t.Fatalf("premise: create a temporary view: %v", err)
				}
				surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
				_, err := tx.Exec(ctx, "UPDATE units_seen_through SET parent_id = $1 WHERE id = $2", surgery, o.RootUnitID)
				return err
			},
			want: keptRoot, show: "23514 units_keep_root"},
		{name: "AC-01/one statement cannot swap the root with a unit below it",
			run: func(t *testing.T, tx pgx.Tx) error {
				surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
				if _, err := tx.Exec(ctx, "UPDATE units SET is_trading_boundary = true WHERE id = $1", surgery); err != nil {
					t.Fatalf("premise: mark Surgery a boundary: %v", err)
				}
				// Which constraint answers first depends on the order the rows
				// are updated in; either way the swap is refused.
				_, err := tx.Exec(ctx, "UPDATE units SET parent_id = CASE WHEN id = $1 THEN $2::uuid END WHERE id IN ($1, $2)", o.RootUnitID, surgery)
				return err
			},
			want: func(err error) bool { return keptRoot(err) || violated(err, "23505", "units_one_root") },
			show: "23514 units_keep_root or 23505 units_one_root"},
		{name: "AC-01/the organisation cannot be given another ID",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "UPDATE orgs SET id = $1 WHERE id = $2", newOrgID(t, pool), o.ID)
				return err
			},
			want: rowLevelSecurityRefused, show: "a row-level security refusal (42501)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error { return tc.run(t, tx) })
			if !tc.want(err) {
				t.Errorf("error = %v, want %s", err, tc.show)
			}
		})
	}

	t.Run("AC-58/the root moved under another organisation's unit is refused as under a unit that does not exist", func(t *testing.T) {
		nowhere := newOrgID(t, pool)
		move := func(parent string) error {
			return inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "UPDATE units SET parent_id = $1 WHERE id = $2", parent, o.RootUnitID)
				return err
			})
		}
		errOther, errNowhere := move(b.RootUnitID), move(nowhere)
		for _, err := range []error{errOther, errNowhere} {
			if !keptRoot(err) {
				t.Errorf("move the root: error = %v, want 23514 units_keep_root", err)
			}
		}
		if other, none := describeError(errOther, b.RootUnitID), describeError(errNowhere, nowhere); other != none {
			t.Errorf("the errors differ beyond the ID\nparent in org B: %s\nparent nowhere:  %s", other, none)
		}
	})

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err == nil && tree.Root().ID != o.RootUnitID {
			t.Errorf("root after every attempt = %+v, want unit %s", tree.Root(), o.RootUnitID)
		}
		return err
	})
}

// AC-01: units_keep_root is a row trigger. The application role has no
// privilege that skips it (TRUNCATE fires no row trigger), switches it off,
// or puts something ahead of it.
func TestAC01TheApplicationRoleCannotGetRoundTheRootTrigger(t *testing.T) {
	pool := testdb.New(t)
	o := createOrg(t, pool, "Hospital")
	statements := map[string][]string{
		"truncate units":           {"TRUNCATE units"},
		"truncate orgs in cascade": {"TRUNCATE orgs CASCADE"},
		"disable all triggers":     {"ALTER TABLE units DISABLE TRIGGER ALL"},
		"disable user triggers":    {"ALTER TABLE units DISABLE TRIGGER USER"},
		"rename the trigger":       {"ALTER TRIGGER units_keep_root ON units RENAME TO units_kept_root"},
		"take over the function":   {"ALTER FUNCTION units_keep_root() OWNER TO CURRENT_USER"},
		"add a rule":               {"CREATE RULE units_delete_nothing AS ON DELETE TO units DO INSTEAD NOTHING"},
		"add a trigger": {
			"CREATE FUNCTION pg_temp.units_let_through() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$",
			"CREATE TRIGGER aaa_units_let_through BEFORE DELETE ON units FOR EACH ROW EXECUTE FUNCTION pg_temp.units_let_through()",
		},
	}
	for what, stmts := range statements {
		t.Run("AC-01/the application role cannot "+what, func(t *testing.T) {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				for _, stmt := range stmts {
					if _, err := tx.Exec(context.Background(), stmt); err != nil {
						return err
					}
				}
				return nil
			})
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "42501" || rowLevelSecurityRefused(err) {
				t.Errorf("%s: error = %v, want insufficient privilege (42501)", strings.Join(stmts, "; "), err)
			}
		})
	}
}

// combining returns a Thai name of n code points: consonants each carrying a
// tone mark, so it shows about half as many characters as it has code points.
func combining(n int) string {
	s := strings.Repeat("ก้", n/2)
	if n%2 == 1 {
		s += "ก"
	}
	return s
}

// AC-01: CreateOrg caps names at org.MaxNameLength code points once trimmed,
// refuses an invalid name before reaching the database, and no error repeats
// any part of the name.
func TestAC01CreateOrgNameRules(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	t.Run("AC-01/a name of exactly MaxNameLength code points with combining marks is accepted", func(t *testing.T) {
		name := combining(org.MaxNameLength)
		o := createOrg(t, pool, name)
		if o.Name != name {
			t.Errorf("name = %q, want %q", o.Name, name)
		}
		testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
			root, err := org.GetUnit(ctx, tx, o.RootUnitID)
			if err == nil && root.Name != name {
				t.Errorf("root name = %q, want %q", root.Name, name)
			}
			return err
		})
	})
	t.Run("AC-01/one combining mark over MaxNameLength is refused", func(t *testing.T) {
		_, err := org.CreateOrg(ctx, pool, combining(org.MaxNameLength)+"้")
		if !errors.Is(err, org.ErrInvalidName) {
			t.Errorf("error = %v, want ErrInvalidName", err)
		}
	})
	t.Run("AC-01/more than MaxNameLength blank characters is an empty name", func(t *testing.T) {
		for _, name := range []string{strings.Repeat(" ", org.MaxNameLength+1), strings.Repeat(" ​", org.MaxNameLength)} {
			_, err := org.CreateOrg(ctx, pool, name)
			if !errors.Is(err, org.ErrEmptyName) || errors.Is(err, org.ErrInvalidName) {
				t.Errorf("%d blank code points: error = %v, want ErrEmptyName only", len([]rune(name)), err)
			}
		}
	})

	invalid := map[string]string{
		"a NUL byte":                      "Zebra\x00Clinic",
		"a NUL byte at the end of blanks": "  \x00",
		"invalid UTF-8":                   "Zebra\xffClinic",
		"a cut-off sequence":              "Zebra Clinic\xe0\xb8",
		"too many letters":                strings.Repeat("Zebra ", org.MaxNameLength),
		"too many code points by one":     "Zebra" + strings.Repeat("a", org.MaxNameLength-4),
	}

	t.Run("AC-01/an invalid name is refused before the database is reached", func(t *testing.T) {
		closed := testdb.New(t)
		closed.Close()
		if _, err := org.CreateOrg(ctx, closed, "Hospital"); err == nil || errors.Is(err, org.ErrInvalidName) {
			t.Fatalf("premise: CreateOrg of a valid name on a closed pool: error = %v, want a pool error", err)
		}
		for what, name := range invalid {
			if _, err := org.CreateOrg(ctx, closed, name); !errors.Is(err, org.ErrInvalidName) {
				t.Errorf("%s on a closed pool: error = %v, want ErrInvalidName", what, err)
			}
		}
	})
	t.Run("AC-01/no error repeats any part of the name", func(t *testing.T) {
		for what, name := range invalid {
			_, err := org.CreateOrg(ctx, pool, name)
			if err == nil {
				t.Errorf("%s: no error, want ErrInvalidName", what)
				continue
			}
			msg := strings.ToLower(err.Error())
			for _, part := range []string{"zebra", "clinic", `\x`, `\u`, "\x00", "aaaa"} {
				if strings.Contains(msg, part) {
					t.Errorf("%s: error %q repeats %q from the name", what, err, part)
				}
			}
		}
	})
}

// AC-01: units.name and orgs.name count code points, so a name of
// combining marks is held to the same cap as CreateOrg's.
func TestAC01TheDatabaseCapCountsCodePoints(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	fresh := newOrgID(t, pool)
	writes := []struct{ what, orgID, sql, arg, constraint string }{
		{"add a unit", o.ID, "INSERT INTO units (parent_id, name) VALUES ($1, $2)", o.RootUnitID, "units_name_length"},
		{"rename the root unit", o.ID, "UPDATE units SET name = $2 WHERE id = $1", o.RootUnitID, "units_name_length"},
		{"add an organisation", fresh, "INSERT INTO orgs (id, name) VALUES ($1, $2)", fresh, "orgs_name_length"},
		{"rename the organisation", o.ID, "UPDATE orgs SET name = $2 WHERE id = $1", o.ID, "orgs_name_length"},
	}
	for _, w := range writes {
		t.Run("AC-01/"+w.what+" with combining marks", func(t *testing.T) {
			err := inOrgRolledBack(t, pool, w.orgID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, w.sql, w.arg, combining(org.MaxNameLength))
				return err
			})
			if err != nil {
				t.Errorf("%d code points: error = %v, want none", org.MaxNameLength, err)
			}
			err = inOrgRolledBack(t, pool, w.orgID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, w.sql, w.arg, combining(org.MaxNameLength)+"้")
				return err
			})
			if !violated(err, "23514", w.constraint) {
				t.Errorf("%d code points: error = %v, want 23514 %s", org.MaxNameLength+1, err, w.constraint)
			}
		})
	}
}

// AC-58: GetUnit's answer to a malformed ID is not found, and repeats no part
// of the caller's text.
func TestAC58GetUnitRepeatsNoPartOfAMalformedID(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")
	ids := []string{
		"zebra",
		strings.Repeat("Zebra", 2_000),
		"zebra000-0000-0000-0000-000000000000", // 36 characters, not hex
		"Zebra\x00",
		"Zebra\xff",
	}
	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		for _, id := range ids {
			_, err := org.GetUnit(ctx, tx, id)
			if !errors.Is(err, db.ErrNotFound) {
				t.Errorf("GetUnit(%.40q): error = %v, want ErrNotFound", id, err)
				continue
			}
			if msg := strings.ToLower(err.Error()); strings.Contains(msg, "zebra") || strings.Contains(msg, `\x`) {
				t.Errorf("GetUnit(%.40q): error %.80q repeats the caller's text", id, err)
			}
		}
		// None of them reached PostgreSQL, so the transaction still works.
		_, err := org.GetUnit(ctx, tx, o.RootUnitID)
		return err
	})
}
