package org_test

// Acceptance tests for VEIN-006 feedback round 3: units_id_immutable. No
// statement form the application role has gives a unit another ID, writing
// the same ID back still works, the role cannot get round the trigger, and an
// ID changed to another organisation's unit ID is refused exactly as one
// changed to an unused ID. Every database case runs in a transaction that is
// rolled back; the scratch objects some cases create are temporary, named
// qa_*, and vanish with that transaction.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/org"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// idKept reports whether err is units_id_immutable refusing a new ID.
func idKept(err error) bool { return violated(err, "23514", "units_id_immutable") }

// renumberTree gives every unit a new ID derived from its old one and
// re-points every parent to match, so the tree stays whole and no constraint
// other than units_id_immutable has anything to refuse.
const renumberTree = "UPDATE units SET id = md5(id::text)::uuid, parent_id = md5(parent_id::text)::uuid"

// everythingSaid renders every field of err, PostgreSQL's source location
// included, with id replaced by a placeholder, so two refusals can be
// compared apart from the ID they were given.
func everythingSaid(err error, id string) string {
	if err == nil {
		return "<nil>"
	}
	s := err.Error()
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		s += fmt.Sprintf(" | %#v", *pgErr)
	}
	return strings.ReplaceAll(strings.ToLower(s), strings.ToLower(id), "<id>")
}

// AC-01: the organisation is its root, and the root's ID the application
// keeps (Org.RootUnitID) must keep naming it, so no statement form gives a
// unit, root or not, another ID.
func TestAC01NoStatementFormGivesAUnitAnotherID(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	exec := func(tx pgx.Tx, stmts ...string) error {
		for _, stmt := range stmts {
			if _, err := tx.Exec(ctx, stmt); err != nil {
				return err
			}
		}
		return nil
	}
	premise := func(t *testing.T, tx pgx.Tx, stmts ...string) {
		t.Helper()
		if err := exec(tx, stmts...); err != nil {
			t.Fatalf("premise: %v", err)
		}
	}
	tree := func(t *testing.T, tx pgx.Tx) (surgery string) {
		t.Helper()
		surgery = insertUnit(t, tx, o.RootUnitID, "Surgery")
		insertUnit(t, tx, surgery, "Ward 5A")
		insertUnit(t, tx, o.RootUnitID, "Medicine")
		return surgery
	}

	cases := []struct {
		name string
		run  func(t *testing.T, tx pgx.Tx) error
		want func(error) bool
		show string
	}{
		{name: "AC-01/an upsert that conflicts on the one root cannot give the root another ID",
			run: func(t *testing.T, tx pgx.Tx) error {
				return exec(tx, "INSERT INTO units (name, is_trading_boundary) VALUES ('Hospital again', true) "+
					"ON CONFLICT (org_id) WHERE parent_id IS NULL DO UPDATE SET id = EXCLUDED.id")
			}},
		{name: "AC-01/an upsert that conflicts on a sibling's name cannot give the unit another ID",
			run: func(t *testing.T, tx pgx.Tx) error {
				tree(t, tx)
				_, err := tx.Exec(ctx, "INSERT INTO units (parent_id, name) VALUES ($1, 'Surgery') "+
					"ON CONFLICT ON CONSTRAINT units_sibling_name_unique DO UPDATE SET id = EXCLUDED.id", o.RootUnitID)
				return err
			}},
		{name: "AC-01/one UPDATE cannot renumber the whole tree with every parent re-pointed",
			run: func(t *testing.T, tx pgx.Tx) error {
				tree(t, tx)
				return exec(tx, renumberTree)
			}},
		{name: "AC-01/one UPDATE cannot renumber a childless root",
			run: func(t *testing.T, tx pgx.Tx) error { return exec(tx, renumberTree) }},
		{name: "AC-01/one MERGE cannot renumber the whole tree with every parent re-pointed",
			run: func(t *testing.T, tx pgx.Tx) error {
				tree(t, tx)
				return exec(tx, "MERGE INTO units u USING (SELECT id FROM units) s ON u.id = s.id "+
					"WHEN MATCHED THEN UPDATE SET id = md5(u.id::text)::uuid, parent_id = md5(u.parent_id::text)::uuid")
			}},
		{name: "AC-01/UPDATE FROM a mapping cannot give the root another ID with its children re-pointed",
			run: func(t *testing.T, tx pgx.Tx) error {
				tree(t, tx)
				_, err := tx.Exec(ctx, `UPDATE units u
					SET id = CASE WHEN u.id = m.old THEN m.new ELSE u.id END,
					    parent_id = CASE WHEN u.parent_id = m.old THEN m.new ELSE u.parent_id END
					FROM (SELECT $1::uuid AS old, $2::uuid AS new) m
					WHERE m.old IN (u.id, u.parent_id)`, o.RootUnitID, newOrgID(t, pool))
				return err
			}},
		{name: "AC-01/a data-modifying WITH cannot give the root another ID",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "WITH moved AS (UPDATE units SET id = $2 WHERE id = $1 RETURNING id) SELECT count(*) FROM moved",
					o.RootUnitID, newOrgID(t, pool))
				return err
			}},
		{name: "AC-01/a multi-column assignment cannot give the root another ID",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "UPDATE units SET (id, name) = (SELECT $2::uuid, name) WHERE id = $1",
					o.RootUnitID, newOrgID(t, pool))
				return err
			}},
		{name: "AC-01/UPDATE WHERE CURRENT OF a cursor cannot give the root another ID",
			run: func(t *testing.T, tx pgx.Tx) error {
				premise(t, tx,
					"DECLARE qa_root CURSOR FOR SELECT id FROM units WHERE parent_id IS NULL FOR UPDATE",
					"FETCH qa_root")
				_, err := tx.Exec(ctx, "UPDATE units SET id = $1 WHERE CURRENT OF qa_root", newOrgID(t, pool))
				return err
			}},
		{name: "AC-01/a DO block cannot give the root another ID",
			run: func(t *testing.T, tx pgx.Tx) error {
				return exec(tx, "DO $$ BEGIN UPDATE units SET id = gen_random_uuid() WHERE parent_id IS NULL; END $$")
			}},
		{name: "AC-01/a function of the application role's own cannot give the root another ID",
			run: func(t *testing.T, tx pgx.Tx) error {
				premise(t, tx, "CREATE FUNCTION pg_temp.qa_renumber(p_old uuid, p_new uuid) RETURNS void "+
					"LANGUAGE sql SECURITY DEFINER AS 'UPDATE public.units SET id = p_new WHERE id = p_old'")
				_, err := tx.Exec(ctx, "SELECT pg_temp.qa_renumber($1, $2)", o.RootUnitID, newOrgID(t, pool))
				return err
			}},
		{name: "AC-01/a view with an INSTEAD OF trigger cannot give a unit another ID",
			run: func(t *testing.T, tx pgx.Tx) error {
				surgery := tree(t, tx)
				premise(t, tx,
					"CREATE TEMP VIEW qa_units_passed_on AS SELECT * FROM units",
					"CREATE FUNCTION pg_temp.qa_pass_on() RETURNS trigger LANGUAGE plpgsql AS "+
						"$$ BEGIN UPDATE public.units SET id = NEW.id WHERE id = OLD.id; RETURN NEW; END $$",
					"CREATE TRIGGER qa_pass_on INSTEAD OF UPDATE ON qa_units_passed_on FOR EACH ROW EXECUTE FUNCTION pg_temp.qa_pass_on()")
				_, err := tx.Exec(ctx, "UPDATE qa_units_passed_on SET id = $2 WHERE id = $1", surgery, newOrgID(t, pool))
				return err
			}},
		{name: "AC-01/a rule on a temporary view cannot give the root another ID",
			run: func(t *testing.T, tx pgx.Tx) error {
				premise(t, tx,
					"CREATE TEMP VIEW qa_units_ruled AS SELECT * FROM units",
					"CREATE RULE qa_pass_on AS ON UPDATE TO qa_units_ruled DO INSTEAD UPDATE public.units SET id = NEW.id WHERE id = OLD.id")
				_, err := tx.Exec(ctx, "UPDATE qa_units_ruled SET id = $2 WHERE id = $1", o.RootUnitID, newOrgID(t, pool))
				return err
			}},
		{name: "AC-01/a unit's ID cannot be emptied",
			run: func(t *testing.T, tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "UPDATE units SET id = NULL WHERE id = $1", o.RootUnitID)
				return err
			},
			want: func(err error) bool {
				var pgErr *pgconn.PgError
				return idKept(err) || errors.As(err, &pgErr) && pgErr.Code == "23502" && pgErr.ColumnName == "id"
			},
			show: "23514 units_id_immutable or 23502 not null on id"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error { return tc.run(t, tx) })
			want, show := tc.want, tc.show
			if want == nil {
				want, show = idKept, "23514 units_id_immutable"
			}
			if !want(err) {
				t.Errorf("error = %v, want %s", err, show)
			}
		})
	}

	testdb.InOrg(t, pool, o.ID, func(tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err == nil && tree.Root().ID != o.RootUnitID {
			t.Errorf("root after every attempt = %+v, want unit %s", tree.Root(), o.RootUnitID)
		}
		return err
	})
}

// AC-01: units are still added, renamed and moved, and a statement that
// writes a unit's own ID back, in any form, is no change and goes through.
func TestAC01AUnitsOwnIDCanBeWrittenBack(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
		surgery := insertUnit(t, tx, o.RootUnitID, "Surgery")
		medicine := insertUnit(t, tx, o.RootUnitID, "Medicine")
		ward := insertUnit(t, tx, surgery, "Ward 5A")
		if _, err := tx.Exec(ctx, "CREATE TEMP VIEW qa_units_seen_through AS SELECT * FROM units"); err != nil {
			t.Fatalf("premise: create a temporary view: %v", err)
		}
		steps := []struct {
			what string
			sql  string
			args []any
			rows int64
		}{
			{"an upsert keyed on the ID that writes it back and renames the root",
				"INSERT INTO units (id, name, is_trading_boundary) VALUES ($1, 'Hospital (upserted)', true) " +
					"ON CONFLICT (org_id, id) DO UPDATE SET id = EXCLUDED.id, name = EXCLUDED.name",
				[]any{o.RootUnitID}, 1},
			{"a MERGE that writes the ID back and renames the unit",
				"MERGE INTO units u USING (SELECT $1::uuid AS id) s ON u.id = s.id " +
					"WHEN MATCHED THEN UPDATE SET id = s.id, name = 'Surgery (merged)'",
				[]any{surgery}, 1},
			{"every unit's ID and parent written back from their text form",
				"UPDATE units SET id = id::text::uuid, parent_id = parent_id::text::uuid", nil, 4},
			{"an ID written back through a view",
				"UPDATE qa_units_seen_through SET id = $1::uuid WHERE id = $1", []any{medicine}, 1},
			{"an ID set to itself in a multi-column assignment",
				"UPDATE units SET (id, name) = (SELECT $1::uuid, 'Medicine (set)') WHERE id = $1", []any{medicine}, 1},
			{"a rename that leaves the ID alone",
				"UPDATE units SET name = 'Ward 5A (renamed)' WHERE id = $1", []any{ward}, 1},
			{"a move that leaves the ID alone",
				"UPDATE units SET parent_id = $2 WHERE id = $1", []any{ward, medicine}, 1},
			{"a boundary marked that leaves the ID alone",
				"UPDATE units SET is_trading_boundary = true WHERE id = $1", []any{medicine}, 1},
		}
		for _, s := range steps {
			tag, err := tx.Exec(ctx, s.sql, s.args...)
			if err != nil {
				return fmt.Errorf("%s: %w", s.what, err)
			}
			if tag.RowsAffected() != s.rows {
				t.Errorf("%s: %d rows changed, want %d", s.what, tag.RowsAffected(), s.rows)
			}
		}

		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		want := map[string]org.Unit{
			o.RootUnitID: {ID: o.RootUnitID, Name: "Hospital (upserted)", Boundary: true},
			surgery:      {ID: surgery, ParentID: o.RootUnitID, Name: "Surgery (merged)"},
			medicine:     {ID: medicine, ParentID: o.RootUnitID, Name: "Medicine (set)", Boundary: true},
			ward:         {ID: ward, ParentID: medicine, Name: "Ward 5A (renamed)"},
		}
		if tree.Root().ID != o.RootUnitID {
			t.Errorf("root = %+v, want unit %s", tree.Root(), o.RootUnitID)
		}
		for id, w := range want {
			if got, ok := tree.Unit(id); !ok || got != w {
				t.Errorf("unit %s = %+v (found %v), want %+v", id, got, ok, w)
			}
		}
		return nil
	})
	if err != nil {
		t.Errorf("error = %v, want none", err)
	}
}

// AC-01: units_id_immutable is a row trigger owned by the schema owner. The
// application role cannot switch row triggers off, put a trigger or rule of
// its own beside it, become the table's owner, or change what the trigger's
// comparison means.
func TestAC01TheApplicationRoleCannotGetRoundTheIDTrigger(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	o := createOrg(t, pool, "Hospital")

	var owner string
	if err := pool.QueryRow(ctx, "SELECT tableowner FROM pg_tables WHERE schemaname = 'public' AND tablename = 'units'").Scan(&owner); err != nil {
		t.Fatalf("premise: read the owner of units: %v", err)
	}
	becomeOwner := pgx.Identifier{owner}.Sanitize()

	statements := map[string][]string{
		"switch row triggers off for the session":     {"SET session_replication_role = replica"},
		"switch row triggers off for the transaction": {"SET LOCAL session_replication_role = replica"},
		"switch row triggers off through set_config":  {"SELECT set_config('session_replication_role', 'replica', true)"},
		"make the trigger fire for replicas only":     {"ALTER TABLE units ENABLE REPLICA TRIGGER units_id_immutable"},
		"give the trigger's function a search path":   {"ALTER FUNCTION units_id_immutable() SET search_path = pg_temp"},
		"add a rule that rewrites updates":            {"CREATE RULE qa_units_update AS ON UPDATE TO units DO INSTEAD NOTHING"},
		"add a trigger that puts the old ID back first": {
			"CREATE FUNCTION pg_temp.qa_old_id() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN NEW.id := OLD.id; RETURN NEW; END $$",
			"CREATE TRIGGER aaa_qa_old_id BEFORE UPDATE ON units FOR EACH ROW EXECUTE FUNCTION pg_temp.qa_old_id()",
		},
		"add a trigger that changes the ID after the check": {
			"CREATE FUNCTION pg_temp.qa_new_id() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN NEW.id := gen_random_uuid(); RETURN NEW; END $$",
			"CREATE TRIGGER zzz_qa_new_id BEFORE UPDATE ON units FOR EACH ROW EXECUTE FUNCTION pg_temp.qa_new_id()",
		},
		"create a schema to shadow the comparison in":  {"CREATE SCHEMA qa_shadow"},
		"hang a table of its own under units":          {"CREATE TEMP TABLE qa_units_child () INHERITS (units)"},
		"take over the table":                          {"ALTER TABLE units OWNER TO CURRENT_USER"},
		"become the table's owner":                     {"SET ROLE " + becomeOwner},
		"become the table's owner for the transaction": {"SET LOCAL ROLE " + becomeOwner},
	}
	for what, stmts := range statements {
		t.Run("AC-01/the application role cannot "+what, func(t *testing.T) {
			err := inOrgRolledBack(t, pool, o.ID, func(tx pgx.Tx) error {
				for _, stmt := range stmts {
					if _, err := tx.Exec(ctx, stmt); err != nil {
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

	t.Run("AC-01/an operator of the application role's own does not change what the trigger compares", func(t *testing.T) {
		// New connections, so units_id_immutable is first planned under the
		// search path below, with the role's own <> for uuid in it.
		fresh := testdb.New(t)
		err := inOrgRolledBack(t, fresh, o.ID, func(tx pgx.Tx) error {
			for _, stmt := range []string{
				"CREATE FUNCTION pg_temp.qa_never_differs(uuid, uuid) RETURNS boolean LANGUAGE sql AS 'SELECT false'",
				"CREATE OPERATOR pg_temp.<> (LEFTARG = uuid, RIGHTARG = uuid, FUNCTION = pg_temp.qa_never_differs)",
				"SET LOCAL search_path = pg_temp, pg_catalog, public",
			} {
				if _, err := tx.Exec(ctx, stmt); err != nil {
					t.Fatalf("premise: %s: %v", stmt, err)
				}
			}
			var differs bool
			if err := tx.QueryRow(ctx, "SELECT $1::uuid OPERATOR(pg_temp.<>) $2::uuid", o.RootUnitID, newOrgID(t, pool)).Scan(&differs); err != nil || differs {
				t.Fatalf("premise: the role's own <> says two IDs differ = %v (error %v), want false", differs, err)
			}
			_, err := tx.Exec(ctx, "UPDATE units SET id = $2 WHERE id = $1", o.RootUnitID, newOrgID(t, pool))
			return err
		})
		if !idKept(err) {
			t.Errorf("change the root's ID: error = %v, want 23514 units_id_immutable", err)
		}
	})
}

// AC-58: an ID changed to the ID of another organisation's unit is refused
// with exactly the error of one changed to an unused ID, whatever the unit,
// the statement form and the other organisation's unit.
func TestAC58AnIDChangedToAnotherOrganisationsUnitIDReadsAsAnUnusedOne(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	a := createOrg(t, pool, "Hospital A")
	b := createOrg(t, pool, "Hospital B")
	var bWard string
	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		bWard = insertUnit(t, tx, b.RootUnitID, "Ward 9")
		return nil
	})
	// Fixed IDs for A's units below the root, so the two runs of each case
	// differ only in the ID the unit would take.
	surgery, ward := newOrgID(t, pool), newOrgID(t, pool)

	forms := map[string]string{
		"UPDATE": "UPDATE units SET id = $2 WHERE id = $1",
		"UPDATE with the children re-pointed": `UPDATE units
			SET id = CASE WHEN id = $1 THEN $2::uuid ELSE id END,
			    parent_id = CASE WHEN parent_id = $1 THEN $2::uuid ELSE parent_id END
			WHERE id = $1 OR parent_id = $1`,
		"MERGE": "MERGE INTO units u USING (SELECT $1::uuid AS id) s ON u.id = s.id WHEN MATCHED THEN UPDATE SET id = $2",
		"upsert": "INSERT INTO units (id, name, is_trading_boundary) VALUES ($1, 'Upsert', true) " +
			"ON CONFLICT (org_id, id) DO UPDATE SET id = $2",
	}
	units := map[string]string{"the root": a.RootUnitID, "a unit below the root": surgery}
	others := map[string]string{"org B's root": b.RootUnitID, "a unit below org B's root": bWard}

	change := func(t *testing.T, sql, unit, to string) error {
		return inOrgRolledBack(t, pool, a.ID, func(tx pgx.Tx) error {
			for _, u := range []struct{ id, parent, name string }{{surgery, a.RootUnitID, "Surgery"}, {ward, surgery, "Ward 5A"}} {
				if _, err := tx.Exec(ctx, "INSERT INTO units (id, parent_id, name) VALUES ($1, $2, $3)", u.id, u.parent, u.name); err != nil {
					t.Fatalf("premise: insert %s: %v", u.name, err)
				}
			}
			_, err := tx.Exec(ctx, sql, unit, to)
			return err
		})
	}
	for form, sql := range forms {
		for unitName, unit := range units {
			for otherName, other := range others {
				t.Run(fmt.Sprintf("AC-58/%s of %s to the ID of %s", form, unitName, otherName), func(t *testing.T) {
					unused := newOrgID(t, pool)
					errOther, errUnused := change(t, sql, unit, other), change(t, sql, unit, unused)
					for _, err := range []error{errOther, errUnused} {
						if !idKept(err) {
							t.Errorf("error = %v, want 23514 units_id_immutable", err)
						}
					}
					if o, n := everythingSaid(errOther, other), everythingSaid(errUnused, unused); o != n {
						t.Errorf("the errors differ beyond the ID\nID of %s: %s\nunused ID: %s", otherName, o, n)
					}
				})
			}
		}
	}

	testdb.InOrg(t, pool, b.ID, func(tx pgx.Tx) error {
		tree, err := org.LoadTree(ctx, tx)
		if err != nil {
			return err
		}
		if tree.Root().ID != b.RootUnitID {
			t.Errorf("root of org B = %+v, want unit %s", tree.Root(), b.RootUnitID)
		}
		if u, ok := tree.Unit(bWard); !ok || u.ParentID != b.RootUnitID || u.Name != "Ward 9" {
			t.Errorf("org B's Ward 9 = %+v (found %v), want it unchanged", u, ok)
		}
		return nil
	})
}
