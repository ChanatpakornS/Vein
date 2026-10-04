package db_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// These acceptance tests prove the database half of AC-58 (tenant isolation)
// for migration 0001_tenancy. Cases that need rows commit organisations of
// their own; cases that write run in a transaction that is always rolled
// back, and scratch tables are created only inside such a transaction, so
// no other test or package ever sees them.

// SQLSTATEs the cases expect.
const (
	stateRefused     = "42501" // insufficient_privilege: a row-level security or privilege refusal
	stateInvalidText = "22P02" // invalid_text_representation: here, a malformed uuid
	stateUniqueKey   = "23505" // unique_violation
	stateNotNull     = "23502" // not_null_violation
	stateCheck       = "23514" // check_violation
)

// dataAccess is every privilege the app role should hold on a tenant table.
var dataAccess = []string{"DELETE", "INSERT", "SELECT", "UPDATE"}

// errRolledBack makes db.InOrg roll a case back once its checks have run.
var errRolledBack = errors.New("rolled back by the test")

func TestAC58DatabasePremises(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()

	t.Run("AC-58/the app role is no superuser, cannot bypass row-level security and is not a member of the orgs owner", func(t *testing.T) {
		var super, bypass, member bool
		err := app.QueryRow(ctx, `
			SELECT r.rolsuper, r.rolbypassrls, pg_has_role(current_user, c.relowner, 'MEMBER')
			FROM pg_roles r, pg_class c
			WHERE r.rolname = current_user AND c.oid = 'orgs'::regclass`,
		).Scan(&super, &bypass, &member)
		if err != nil {
			t.Fatal(err)
		}
		if super || bypass || member {
			t.Errorf("app role: superuser = %v, BYPASSRLS = %v, member of the orgs owner = %v; want all false",
				super, bypass, member)
		}
	})

	t.Run("AC-58/orgs has row-level security on and tenant_isolation covers every command with USING and WITH CHECK", func(t *testing.T) {
		var rls, appliesToApp bool
		var command, using, check string
		err := app.QueryRow(ctx, `
			SELECT c.relrowsecurity, p.polcmd::text,
			       p.polroles = '{0}'::oid[] OR (SELECT oid FROM pg_roles WHERE rolname = current_user) = ANY (p.polroles),
			       coalesce(pg_get_expr(p.polqual, p.polrelid), ''),
			       coalesce(pg_get_expr(p.polwithcheck, p.polrelid), '')
			FROM pg_class c JOIN pg_policy p ON p.polrelid = c.oid
			WHERE c.oid = 'orgs'::regclass AND p.polname = 'tenant_isolation'`,
		).Scan(&rls, &command, &appliesToApp, &using, &check)
		if err != nil {
			t.Fatalf("tenant_isolation on orgs: %v", err)
		}
		const want = "(id = current_org_id())"
		if !rls || command != "*" || !appliesToApp || using != want || check != want {
			t.Errorf("orgs: row-level security = %v, policy command = %q, applies to the app role = %v, USING %q, WITH CHECK %q; "+
				"want true, \"*\" (ALL), true, %q and %q", rls, command, appliesToApp, using, check, want, want)
		}
	})
}

func TestAC58WithoutAnOrganisationNoRowIsVisibleOrWritable(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()
	existing := createOrg(t, app, "Hospital") // a row the policy must hide

	states := []struct {
		name     string
		prepare  func(t *testing.T, conn *pgx.Conn)
		wantNull bool // whether app.org_id reads as NULL rather than ''
	}{
		{"setting never set", func(*testing.T, *pgx.Conn) {}, true},
		{"setting empty after a transaction-local set ended", func(t *testing.T, conn *pgx.Conn) {
			t.Helper()
			err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", existing)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		}, false},
	}
	for _, st := range states {
		t.Run("AC-58/"+st.name, func(t *testing.T) {
			conn := freshConn(t, app)
			st.prepare(t, conn)
			var isNull bool
			var setting string
			if err := conn.QueryRow(ctx,
				"SELECT current_setting('app.org_id', true) IS NULL, coalesce(current_setting('app.org_id', true), '')",
			).Scan(&isNull, &setting); err != nil {
				t.Fatal(err)
			}
			if isNull != st.wantNull || setting != "" {
				t.Fatalf("precondition: app.org_id NULL = %v, value %q; want NULL = %v and empty", isNull, setting, st.wantNull)
			}

			t.Run("no row is visible and current_org_id is NULL", func(t *testing.T) {
				var all, byKey int
				var current *string
				if err := conn.QueryRow(ctx,
					"SELECT (SELECT count(*) FROM orgs), (SELECT count(*) FROM orgs WHERE id = $1), current_org_id()::text",
					existing,
				).Scan(&all, &byKey, &current); err != nil {
					t.Fatal(err)
				}
				if all != 0 || byKey != 0 || current != nil {
					t.Errorf("visible orgs = %d, org by key = %d, current_org_id = %v; want 0, 0 and NULL", all, byKey, show(current))
				}
			})

			t.Run("insert is refused", func(t *testing.T) {
				newID := newOrgID(t, app)
				err := rolledBack(t, conn, func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", newID)
					return err
				})
				if sqlState(err) != stateRefused {
					t.Errorf("error = %v, want row-level security refusal (42501)", err)
				}
			})

			for _, write := range []struct{ name, sql string }{
				{"update affects no row", "UPDATE orgs SET name = 'Taken' WHERE id = $1"},
				{"delete affects no row", "DELETE FROM orgs WHERE id = $1"},
			} {
				t.Run(write.name, func(t *testing.T) {
					var affected int64
					err := rolledBack(t, conn, func(tx pgx.Tx) error {
						tag, err := tx.Exec(ctx, write.sql, existing)
						affected = tag.RowsAffected()
						return err
					})
					if err != nil || affected != 0 {
						t.Errorf("rows affected = %d, error = %v; want 0 and no error", affected, err)
					}
				})
			}
		})
	}
}

func TestAC58AMalformedOrganisationSettingFailsRatherThanMatchingRows(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()
	existing := createOrg(t, app, "Hospital") // gives the policy a row to evaluate

	settings := []struct{ name, value string }{
		{"not a UUID", "not-a-uuid"},
		{"whitespace", "   "},
		{"SQL text", "x' OR '1'='1"},
	}
	statements := []struct {
		name string
		sql  string
		args []any
	}{
		{"select", "SELECT id::text FROM orgs", nil},
		{"insert", "INSERT INTO orgs (id, name) VALUES (gen_random_uuid(), 'Other') RETURNING id::text", nil},
		{"delete", "DELETE FROM orgs WHERE id = $1 RETURNING id::text", []any{existing}},
	}
	for _, setting := range settings {
		for _, stmt := range statements {
			t.Run("AC-58/"+setting.name+"/"+stmt.name+" fails as an invalid uuid", func(t *testing.T) {
				rowsSeen := 0
				err := rolledBack(t, app, func(tx pgx.Tx) error {
					if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", setting.value); err != nil {
						t.Fatalf("set app.org_id: %v", err)
					}
					rows, err := tx.Query(ctx, stmt.sql, stmt.args...)
					if err != nil {
						return err
					}
					defer rows.Close()
					for rows.Next() {
						rowsSeen++
					}
					return rows.Err()
				})
				if sqlState(err) != stateInvalidText || rowsSeen != 0 {
					t.Errorf("rows = %d, error = %v; want no rows and invalid uuid (22P02)", rowsSeen, err)
				}
			})
		}
	}

	// Only the Go checks reject the nil UUID (db.ValidOrgID, which db.InOrg
	// applies, and db.CheckID); the database takes it as an organisation that
	// owns nothing.
	t.Run("AC-58/the nil UUID passes the database and matches no row", func(t *testing.T) {
		var all, byKey int
		err := rolledBack(t, app, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)",
				"00000000-0000-0000-0000-000000000000"); err != nil {
				return err
			}
			return tx.QueryRow(ctx,
				"SELECT (SELECT count(*) FROM orgs), (SELECT count(*) FROM orgs WHERE id = $1)", existing,
			).Scan(&all, &byKey)
		})
		if err != nil || all != 0 || byKey != 0 {
			t.Errorf("visible orgs = %d, org by key = %d, error = %v; want 0, 0 and no error", all, byKey, err)
		}
	})
}

func TestAC58EachOrganisationReadsOnlyItsOwnRow(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()
	orgA, orgB := createOrg(t, app, "Hospital A"), createOrg(t, app, "Hospital B")

	tests := []struct {
		name, self, other string
	}{
		{"AC-58/org A sees only its own row and not org B's by key", orgA, orgB},
		{"AC-58/org B sees only its own row and not org A's by key", orgB, orgA},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testdb.InOrg(t, app, tc.self, func(tx pgx.Tx) error {
				if got := visibleOrgs(t, tx); !slices.Equal(got, []string{tc.self}) {
					t.Errorf("visible orgs = %v, want only %s", got, tc.self)
				}
				var name string
				err := tx.QueryRow(ctx, "SELECT name FROM orgs WHERE id = $1", tc.other).Scan(&name)
				if !errors.Is(err, pgx.ErrNoRows) {
					t.Errorf("other organisation by key: name %q, error = %v; want no rows", name, err)
				}
				return nil
			})
		})
	}

	t.Run("AC-58/a new organisation defaults to Asia/Bangkok and the time it was created", func(t *testing.T) {
		testdb.InOrg(t, app, orgA, func(tx pgx.Tx) error {
			var timeZone string
			var recent bool
			if err := tx.QueryRow(ctx,
				"SELECT time_zone, created_at BETWEEN now() - interval '1 minute' AND now() FROM orgs WHERE id = $1", orgA,
			).Scan(&timeZone, &recent); err != nil {
				return err
			}
			if timeZone != "Asia/Bangkok" || !recent {
				t.Errorf("time_zone = %q, created within the last minute = %v; want Asia/Bangkok and true", timeZone, recent)
			}
			return nil
		})
	})
}

func TestAC58WritesReachOnlyTheOrganisationsOwnRow(t *testing.T) {
	app := testdb.New(t)
	orgA, orgB := createOrg(t, app, "Hospital A"), createOrg(t, app, "Hospital B")
	orgC := newOrgID(t, app) // an organisation without a row yet

	const insert = "INSERT INTO orgs (id, name) VALUES ($1, $2)"
	tests := []struct {
		name       string
		org        string
		sql        string
		args       []any
		wantState  string // SQLSTATE, or "" for success
		constraint string // constraint the error must name, if any
		wantRows   int64
	}{
		{name: "AC-58/insert reusing org B's id is refused by the policy, not reported as a duplicate key",
			org: orgA, sql: insert, args: []any{orgB, "Taken"}, wantState: stateRefused},
		{name: "AC-58/insert repeating its own id is a duplicate key on orgs_pkey",
			org: orgA, sql: insert, args: []any{orgA, "Again"}, wantState: stateUniqueKey, constraint: "orgs_pkey"},
		{name: "AC-58/insert of its own organisation with a NULL name is refused",
			org: orgC, sql: insert, args: []any{orgC, nil}, wantState: stateNotNull},
		{name: "AC-58/insert of its own organisation with a blank name is refused",
			org: orgC, sql: insert, args: []any{orgC, "   "}, wantState: stateCheck},
		{name: "AC-58/insert of its own organisation with a name padded by spaces succeeds",
			org: orgC, sql: insert, args: []any{orgC, " x "}, wantRows: 1},
		{name: "AC-58/update of its own row succeeds",
			org: orgA, sql: "UPDATE orgs SET name = 'Renamed' WHERE id = $1", args: []any{orgA}, wantRows: 1},
		{name: "AC-58/update of every row changes only its own",
			org: orgA, sql: "UPDATE orgs SET name = 'Renamed'", wantRows: 1},
		{name: "AC-58/update of org B's row affects no row",
			org: orgA, sql: "UPDATE orgs SET name = 'Renamed' WHERE id = $1", args: []any{orgB}},
		{name: "AC-58/update moving its row to a new organisation id is refused",
			org: orgA, sql: "UPDATE orgs SET id = gen_random_uuid() WHERE id = $1", args: []any{orgA}, wantState: stateRefused},
		{name: "AC-58/update moving its row to org B's id is refused by the policy, not reported as a duplicate key",
			org: orgA, sql: "UPDATE orgs SET id = $2 WHERE id = $1", args: []any{orgA, orgB}, wantState: stateRefused},
		{name: "AC-58/update pulling org B's row into its own id affects no row",
			org: orgA, sql: "UPDATE orgs SET id = $1 WHERE id = $2", args: []any{orgA, orgB}},
		{name: "AC-58/update to a NULL name is refused",
			org: orgA, sql: "UPDATE orgs SET name = NULL WHERE id = $1", args: []any{orgA}, wantState: stateNotNull},
		{name: "AC-58/update to a blank name is refused",
			org: orgA, sql: "UPDATE orgs SET name = '   ' WHERE id = $1", args: []any{orgA}, wantState: stateCheck},
		{name: "AC-58/delete of its own row succeeds",
			org: orgA, sql: "DELETE FROM orgs WHERE id = $1", args: []any{orgA}, wantRows: 1},
		{name: "AC-58/delete of every row removes only its own",
			org: orgA, sql: "DELETE FROM orgs", wantRows: 1},
		{name: "AC-58/delete of org B's row affects no row",
			org: orgA, sql: "DELETE FROM orgs WHERE id = $1", args: []any{orgB}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var affected int64
			err := inOrgRolledBack(t, app, tc.org, func(tx pgx.Tx) error {
				tag, err := tx.Exec(context.Background(), tc.sql, tc.args...)
				affected = tag.RowsAffected()
				return err
			})
			if tc.wantState == "" {
				if err != nil || affected != tc.wantRows {
					t.Errorf("rows affected = %d, error = %v; want %d and no error", affected, err, tc.wantRows)
				}
				return
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tc.wantState {
				t.Fatalf("error = %v, want SQLSTATE %s", err, tc.wantState)
			}
			if tc.constraint != "" && !db.ConstraintViolated(err, tc.constraint) {
				t.Errorf("error names constraint %q, want %q", pgErr.ConstraintName, tc.constraint)
			}
			// A refusal naming a key or org B's ID would tell org A that org B exists.
			if tc.wantState == stateRefused &&
				(pgErr.ConstraintName != "" || strings.Contains(pgErr.Message, orgB) || strings.Contains(pgErr.Detail, orgB)) {
				t.Errorf("refusal reveals more than the policy: constraint %q, message %q, detail %q",
					pgErr.ConstraintName, pgErr.Message, pgErr.Detail)
			}
		})
	}
}

func TestAC58OrganisationSetInASavepointRevertsOnRollbackToSavepoint(t *testing.T) {
	app := testdb.New(t)
	orgA, orgB := createOrg(t, app, "Hospital A"), createOrg(t, app, "Hospital B")

	t.Run("AC-58/inside InOrg the organisation returns to the one InOrg set", func(t *testing.T) {
		testdb.InOrg(t, app, orgA, func(tx pgx.Tx) error {
			switchInSavepoint(t, tx, orgB)
			if got := currentOrg(t, tx); got == nil || *got != orgA {
				t.Errorf("current_org_id after ROLLBACK TO SAVEPOINT = %v, want %s", show(got), orgA)
			}
			if got := visibleOrgs(t, tx); !slices.Equal(got, []string{orgA}) {
				t.Errorf("visible orgs after ROLLBACK TO SAVEPOINT = %v, want only %s", got, orgA)
			}
			return nil
		})
	})

	t.Run("AC-58/outside InOrg the setting returns to no organisation", func(t *testing.T) {
		err := rolledBack(t, app, func(tx pgx.Tx) error {
			switchInSavepoint(t, tx, orgB)
			if got := currentOrg(t, tx); got != nil {
				t.Errorf("current_org_id after ROLLBACK TO SAVEPOINT = %s, want NULL", *got)
			}
			if got := visibleOrgs(t, tx); len(got) != 0 {
				t.Errorf("visible orgs after ROLLBACK TO SAVEPOINT = %v, want none", got)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestAC58CurrentOrgID(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()
	id := newOrgID(t, app) // canonical lower case

	tests := []struct{ name, set string }{
		{"AC-58/returns the organisation InOrg set, as a uuid", id},
		{"AC-58/an upper-case organisation ID normalises to the canonical lower case", strings.ToUpper(id)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testdb.InOrg(t, app, tc.set, func(tx pgx.Tx) error {
				var got, typ string
				if err := tx.QueryRow(ctx,
					"SELECT current_org_id()::text, pg_typeof(current_org_id())::text",
				).Scan(&got, &typ); err != nil {
					return err
				}
				if got != id || typ != "uuid" {
					t.Errorf("current_org_id() = %q of type %s, want %q of type uuid", got, typ, id)
				}
				return nil
			})
		})
	}

	t.Run("AC-58/is STABLE, SECURITY INVOKER and LANGUAGE sql, and the app role may execute it", func(t *testing.T) {
		var volatility, language string
		var definer, returnsUUID, canExecute bool
		err := app.QueryRow(ctx, `
			SELECT p.provolatile::text, p.prosecdef, l.lanname, p.prorettype = 'uuid'::regtype,
			       has_function_privilege(p.oid, 'EXECUTE')
			FROM pg_proc p
			JOIN pg_language l ON l.oid = p.prolang
			JOIN pg_namespace n ON n.oid = p.pronamespace
			WHERE n.nspname = 'public' AND p.proname = 'current_org_id' AND p.pronargs = 0`,
		).Scan(&volatility, &definer, &language, &returnsUUID, &canExecute)
		if err != nil {
			t.Fatalf("current_org_id(): %v", err)
		}
		if volatility != "s" || definer || language != "sql" || !returnsUUID || !canExecute {
			t.Errorf("current_org_id(): volatility %q, SECURITY DEFINER = %v, language %q, returns uuid = %v, app may execute = %v; "+
				"want \"s\" (STABLE), false, \"sql\", true, true", volatility, definer, language, returnsUUID, canExecute)
		}
	})
}

func TestAC58AppRoleHasDataAccessOnly(t *testing.T) {
	app := testdb.New(t)
	admin := testdb.Admin(t)
	ctx := context.Background()
	var appRole string
	if err := app.QueryRow(ctx, "SELECT current_user").Scan(&appRole); err != nil {
		t.Fatal(err)
	}

	t.Run("AC-58/the app role holds exactly SELECT, INSERT, UPDATE and DELETE on orgs", func(t *testing.T) {
		if got := grantsTo(t, app, appRole, "orgs"); !slices.Equal(got, dataAccess) {
			t.Errorf("grants on orgs = %v, want %v", got, dataAccess)
		}
		if got := otherTablePrivileges(t, app, appRole, "orgs"); len(got) != 0 {
			t.Errorf("app role also holds %v on orgs, want none of TRUNCATE, REFERENCES, TRIGGER", got)
		}
	})

	t.Run("AC-58/a table the owner creates later gets the same grants by default", func(t *testing.T) {
		table := "qa_ac58_default_grants_" + randomSuffix(t)
		err := rolledBack(t, admin, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "CREATE TABLE "+table+" (id int)"); err != nil {
				return err
			}
			if got := grantsTo(t, tx, appRole, table); !slices.Equal(got, dataAccess) {
				t.Errorf("grants on a new table = %v, want %v", got, dataAccess)
			}
			if got := otherTablePrivileges(t, tx, appRole, table); len(got) != 0 {
				t.Errorf("app role also holds %v on a new table, want none of TRUNCATE, REFERENCES, TRIGGER", got)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("AC-58/on schema public the app role is granted USAGE only and cannot create", func(t *testing.T) {
		var explicit []string
		var canCreate bool
		if err := app.QueryRow(ctx, `
			SELECT coalesce((SELECT array_agg(a.privilege_type ORDER BY a.privilege_type)
			                 FROM pg_namespace n, aclexplode(n.nspacl) a
			                 WHERE n.nspname = 'public'
			                   AND a.grantee = (SELECT oid FROM pg_roles WHERE rolname = current_user)), '{}'),
			       has_schema_privilege('public', 'CREATE')`,
		).Scan(&explicit, &canCreate); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(explicit, []string{"USAGE"}) || canCreate {
			t.Errorf("schema public: explicit grants %v, may create = %v; want [USAGE] and false", explicit, canCreate)
		}
	})

	t.Run("AC-58/the app role cannot create in the database", func(t *testing.T) {
		var canCreate bool
		if err := app.QueryRow(ctx, "SELECT has_database_privilege(current_database(), 'CREATE')").Scan(&canCreate); err != nil {
			t.Fatal(err)
		}
		if canCreate {
			t.Error("app role holds CREATE on the database, want not")
		}
	})

	refused := []struct{ name, sql string }{
		{"create a table", "CREATE TABLE qa_ac58_refused_" + randomSuffix(t) + " (id int)"},
		{"replace current_org_id", "CREATE OR REPLACE FUNCTION current_org_id() RETURNS uuid LANGUAGE sql STABLE AS $$ SELECT NULL::uuid $$"},
		{"disable row-level security on orgs", "ALTER TABLE orgs DISABLE ROW LEVEL SECURITY"},
		{"drop orgs", "DROP TABLE orgs"},
		{"truncate orgs", "TRUNCATE orgs"},
		{"drop the tenant policy", "DROP POLICY tenant_isolation ON orgs"},
		{"loosen the tenant policy", "ALTER POLICY tenant_isolation ON orgs USING (true)"},
		{"add a policy to orgs", "CREATE POLICY qa_ac58_open ON orgs USING (true)"},
	}
	for _, tc := range refused {
		t.Run("AC-58/the app role cannot "+tc.name, func(t *testing.T) {
			err := rolledBack(t, app, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, tc.sql)
				return err
			})
			if sqlState(err) != stateRefused {
				t.Errorf("%s: error = %v, want privilege refusal (42501)", tc.sql, err)
			}
		})
	}

	t.Run("AC-58/with row_security off a query on orgs fails instead of bypassing the policy", func(t *testing.T) {
		conn := freshConn(t, app) // the session setting dies with this connection
		if _, err := conn.Exec(ctx, "SET row_security = off"); err != nil {
			t.Fatal(err)
		}
		var n int
		err := conn.QueryRow(ctx, "SELECT count(*) FROM orgs").Scan(&n)
		if sqlState(err) != stateRefused {
			t.Errorf("count = %d, error = %v; want row-level security refusal (42501)", n, err)
		}
	})

	t.Run("AC-58/the app role cannot read schema_migrations", func(t *testing.T) {
		var n int
		err := app.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&n)
		if sqlState(err) != stateRefused {
			t.Errorf("count = %d, error = %v; want privilege refusal (42501)", n, err)
		}
	})
}

// querier is what the catalog helpers need: a pool or a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// beginner is a pool or a connection that can start a transaction.
type beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// createOrg commits a new organisation named name and returns its ID.
func createOrg(t *testing.T, pool *pgxpool.Pool, name string) string {
	t.Helper()
	id := newOrgID(t, pool)
	testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), "INSERT INTO orgs (id, name) VALUES ($1, $2)", id, name)
		return err
	})
	return id
}

// inOrgRolledBack runs fn through db.InOrg and then rolls the transaction
// back, so the case leaves no trace. It returns fn's error, or nil when fn
// succeeded.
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

// rolledBack runs fn in a transaction on conn and always rolls it back, so
// nothing a case does persists, even a write that should have been refused.
func rolledBack(t *testing.T, conn beginner, fn func(pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The rollback only ends the transaction; fn's error is the result. If
	// the rollback fails, pgx closes the connection, which also ends it.
	defer func() { _ = tx.Rollback(ctx) }()
	return fn(tx)
}

// freshConn opens a connection with pool's settings that no earlier
// transaction has used, and closes it when the test ends.
func freshConn(t *testing.T, pool *pgxpool.Pool) *pgx.Conn {
	t.Helper()
	conn, err := pgx.ConnectConfig(context.Background(), pool.Config().ConnConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Closing only discards the session; there is nothing to report.
		_ = conn.Close(context.Background())
	})
	return conn
}

// switchInSavepoint sets app.org_id to orgID inside a savepoint of tx,
// checks that the switch took effect, and rolls back to the savepoint.
func switchInSavepoint(t *testing.T, tx pgx.Tx, orgID string) {
	t.Helper()
	ctx := context.Background()
	savepoint, err := tx.Begin(ctx) // SAVEPOINT
	if err != nil {
		t.Fatal(err)
	}
	if _, err := savepoint.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", orgID); err != nil {
		t.Fatal(err)
	}
	if got := visibleOrgs(t, savepoint); !slices.Equal(got, []string{orgID}) {
		t.Fatalf("inside the savepoint: visible orgs = %v, want only %s", got, orgID)
	}
	if err := savepoint.Rollback(ctx); err != nil { // ROLLBACK TO SAVEPOINT
		t.Fatal(err)
	}
}

// visibleOrgs returns the IDs of the orgs rows tx can see, in order.
func visibleOrgs(t *testing.T, tx pgx.Tx) []string {
	t.Helper()
	rows, err := tx.Query(context.Background(), "SELECT id::text FROM orgs ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// currentOrg returns current_org_id() as text, or nil when it is NULL.
func currentOrg(t *testing.T, q querier) *string {
	t.Helper()
	var id *string
	if err := q.QueryRow(context.Background(), "SELECT current_org_id()::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// grantsTo returns the privileges granted explicitly to role on table, sorted.
func grantsTo(t *testing.T, q querier, role, table string) []string {
	t.Helper()
	var privileges []string
	if err := q.QueryRow(context.Background(), `
		SELECT coalesce(array_agg(a.privilege_type ORDER BY a.privilege_type), '{}')
		FROM pg_class c, aclexplode(c.relacl) a
		WHERE c.oid = to_regclass($1) AND a.grantee = (SELECT oid FROM pg_roles WHERE rolname = $2)`,
		table, role,
	).Scan(&privileges); err != nil {
		t.Fatal(err)
	}
	return privileges
}

// otherTablePrivileges returns which of TRUNCATE, REFERENCES and TRIGGER role
// holds on table by any route, sorted.
func otherTablePrivileges(t *testing.T, q querier, role, table string) []string {
	t.Helper()
	var privileges []string
	if err := q.QueryRow(context.Background(), `
		SELECT coalesce(array_agg(p ORDER BY p), '{}')
		FROM unnest(ARRAY['REFERENCES', 'TRIGGER', 'TRUNCATE']) AS p
		WHERE has_table_privilege($1::name, $2::text, p)`,
		role, table,
	).Scan(&privileges); err != nil {
		t.Fatal(err)
	}
	return privileges
}

// sqlState returns err's SQLSTATE, or "" when err is not a PostgreSQL error.
func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// show renders a nullable text value for a failure message.
func show(s *string) string {
	if s == nil {
		return "NULL"
	}
	return *s
}
