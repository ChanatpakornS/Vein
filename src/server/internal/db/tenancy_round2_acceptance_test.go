package db_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// QA acceptance tests for VEIN-005 feedback round 2. Every schema change runs
// in an admin transaction that is always rolled back, every scratch name has
// a random suffix, and every committed row is a migration version that
// cleanup deletes, so no other test or package ever sees any of it.

// AC-58: the application pool must never connect as a role that row-level
// security does not restrict, including when pgx completes a connection
// string that names no user from the PG* environment variables.
func TestAC58OpenAppRefusesASuperuserTakenFromTheEnvironment(t *testing.T) {
	admin := testdb.Admin(t)
	app := testdb.New(t)
	ctx := context.Background()
	ac, pc := admin.Config().ConnConfig, app.Config().ConnConfig

	var super bool
	if err := admin.QueryRow(ctx, "SELECT rolsuper FROM pg_roles WHERE rolname = current_user").Scan(&super); err != nil {
		t.Fatal(err)
	}
	if !super {
		t.Fatalf("premise: the admin role %q is not a superuser", ac.User)
	}

	sslmode := "disable"
	if ac.TLSConfig != nil {
		sslmode = "require"
	}
	userlessURL := (&url.URL{
		Scheme:   "postgres",
		Host:     net.JoinHostPort(ac.Host, strconv.Itoa(int(ac.Port))),
		Path:     "/" + ac.Database,
		RawQuery: "sslmode=" + sslmode,
	}).String()
	userlessKeywords := fmt.Sprintf("host=%s port=%d dbname=%s sslmode=%s", ac.Host, ac.Port, ac.Database, sslmode)
	setUser := func(t *testing.T, user, password string) {
		t.Setenv("PGUSER", user)
		t.Setenv("PGPASSWORD", password)
	}
	setEverything := func(t *testing.T) {
		t.Setenv("PGHOST", ac.Host)
		t.Setenv("PGPORT", strconv.Itoa(int(ac.Port)))
		t.Setenv("PGDATABASE", ac.Database)
		t.Setenv("PGSSLMODE", sslmode)
		setUser(t, ac.User, ac.Password)
	}

	refused := []struct {
		name, conn string
		env        func(t *testing.T)
	}{
		{"AC-58/refuses a URL without a user when PGUSER names the superuser",
			userlessURL, func(t *testing.T) { setUser(t, ac.User, ac.Password) }},
		{"AC-58/refuses a keyword/value string without a user when PGUSER names the superuser",
			userlessKeywords, func(t *testing.T) { setUser(t, ac.User, ac.Password) }},
		{"AC-58/refuses a bare postgres:// URL that the PG* variables complete as the superuser",
			"postgres://", setEverything},
	}
	for _, tc := range refused {
		t.Run(tc.name, func(t *testing.T) {
			tc.env(t)
			// The premise: the string connects, and as the superuser.
			pool, err := db.Open(ctx, tc.conn)
			if err != nil {
				t.Fatalf("premise: Open did not connect through the PG* variables: %v", err)
			}
			var session string
			err = pool.QueryRow(ctx, "SELECT session_user").Scan(&session)
			pool.Close()
			if err != nil || session != ac.User {
				t.Fatalf("premise: Open connected as %q (error %v), want the superuser %q", session, err, ac.User)
			}

			appPool, err := db.OpenApp(ctx, tc.conn)
			if err == nil {
				appPool.Close()
				t.Fatal("OpenApp connected as the superuser, want ErrRoleBypassesRLS")
			}
			if !errors.Is(err, db.ErrRoleBypassesRLS) {
				t.Fatalf("OpenApp error = %v, want ErrRoleBypassesRLS", err)
			}
		})
	}

	t.Run("AC-58/accepts a URL without a user when PGUSER names the app role", func(t *testing.T) {
		setUser(t, pc.User, pc.Password)
		pool, err := db.OpenApp(ctx, userlessURL)
		if err != nil {
			t.Fatalf("OpenApp as the app role through PGUSER: %v", err)
		}
		defer pool.Close()
		var current string
		if err := pool.QueryRow(ctx, "SELECT current_user").Scan(&current); err != nil {
			t.Fatal(err)
		}
		if current != pc.User {
			t.Errorf("connected as %q, want %q", current, pc.User)
		}
	})
}

// AC-58: a policy beside tenant_isolation that is PERMISSIVE is ORed with it,
// so USING (true) shows every organisation's rows. The guard that "every
// table carries the tenant policy" must not pass such a table.
func TestAC58TenantGuardFlagsASecondPermissivePolicy(t *testing.T) {
	admin := testdb.Admin(t)
	appRole := currentUser(t, testdb.New(t))
	ctx := context.Background()
	appIdent := pgx.Identifier{appRole}.Sanitize()

	policies := []struct{ name, sql string }{
		{"AC-58/flags a second permissive policy for all commands with USING (true)",
			"CREATE POLICY {s}_open ON {s} USING (true)"},
		{"AC-58/flags a second permissive policy for SELECT to the app role with USING (true)",
			"CREATE POLICY {s}_read ON {s} FOR SELECT TO {app} USING (true)"},
	}
	for _, p := range policies {
		t.Run(p.name, func(t *testing.T) {
			scratch := "guard_scratch_" + randomSuffix(t)
			expand := strings.NewReplacer("{s}", scratch, "{app}", appIdent).Replace
			orgA, orgB := newOrgID(t, admin), newOrgID(t, admin)

			err := rolledBack(t, admin, func(tx pgx.Tx) error {
				exec := func(sql string, args ...any) {
					t.Helper()
					if _, err := tx.Exec(ctx, expand(sql), args...); err != nil {
						t.Fatalf("%s: %v", expand(sql), err)
					}
				}
				// visible returns the org_id of each scratch row the app role
				// sees in organisation A.
				visible := func() []string {
					t.Helper()
					exec("SET LOCAL ROLE {app}")
					exec("SELECT set_config('app.org_id', $1, true)", orgA)
					rows, err := tx.Query(ctx, expand("SELECT org_id::text FROM {s} ORDER BY org_id"))
					if err != nil {
						t.Fatal(err)
					}
					ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
					if err != nil {
						t.Fatal(err)
					}
					exec("RESET ROLE")
					return ids
				}

				exec(`CREATE TABLE {s} (org_id uuid NOT NULL DEFAULT current_org_id());
					ALTER TABLE {s} ENABLE ROW LEVEL SECURITY;
					CREATE POLICY tenant_isolation ON {s}
						USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());`)
				exec("INSERT INTO {s} (org_id) VALUES ($1), ($2)", orgA, orgB)
				if got := visible(); !slices.Equal(got, []string{orgA}) {
					t.Fatalf("premise: with tenant_isolation alone organisation A sees %v, want only %s", got, orgA)
				}
				if leaks, _ := tenantLeaks(t, tx, appRole, nonTenantTables, reviewedRelations); len(leaks) != 0 {
					t.Fatalf("premise: the guard flags the schema before the second policy: %q", leaks)
				}

				exec(p.sql)
				got := visible()
				if !slices.Contains(got, orgB) {
					t.Fatalf("premise: with the second policy organisation A sees %v; expected organisation B's row %s too", got, orgB)
				}
				leaks, _ := tenantLeaks(t, tx, appRole, nonTenantTables, reviewedRelations)
				if !slices.ContainsFunc(leaks, func(l string) bool { return strings.Contains(l, scratch) }) {
					t.Errorf("guard passed table %s, whose policy %q shows organisation B's row to organisation A (A sees %v); leaks reported: %q",
						scratch, expand(p.sql), got, leaks)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// AC-58: further shapes the round 1 feedback names (policy command, SECURITY
// DEFINER, app privileges on schema_migrations, views) that the guard must
// flag, beyond the developer's cases.
func TestAC58TenantGuardFlagsFurtherShapes(t *testing.T) {
	admin := testdb.Admin(t)
	appRole := currentUser(t, testdb.New(t))
	ctx := context.Background()

	const tenantTable = `CREATE TABLE {s} (org_id uuid NOT NULL DEFAULT current_org_id());
		ALTER TABLE {s} ENABLE ROW LEVEL SECURITY;`
	tests := []struct {
		name, setup string
		reviewed    []string
		leakFrom    string
	}{
		{name: "AC-58/flags a tenant_isolation policy for UPDATE only",
			setup: tenantTable + `CREATE POLICY tenant_isolation ON {s} FOR UPDATE
				USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy for INSERT only",
			setup:    tenantTable + `CREATE POLICY tenant_isolation ON {s} FOR INSERT WITH CHECK (org_id = current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy for DELETE only",
			setup:    tenantTable + `CREATE POLICY tenant_isolation ON {s} FOR DELETE USING (org_id = current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a SECURITY DEFINER procedure in public",
			setup:    "CREATE PROCEDURE {s}() LANGUAGE sql SECURITY DEFINER AS $$ SELECT count(*) FROM orgs $$",
			leakFrom: "{s}"},
		{name: "AC-58/flags schema_migrations readable through a grant to PUBLIC",
			setup:    "GRANT SELECT ON schema_migrations TO PUBLIC",
			leakFrom: "schema_migrations"},
		{name: "AC-58/flags schema_migrations writable by the app role through DELETE",
			setup:    "GRANT DELETE ON schema_migrations TO {app}",
			leakFrom: "schema_migrations"},
		{name: "AC-58/flags a reviewed view with security_invoker = false",
			setup:    "CREATE VIEW {s} WITH (security_invoker = false) AS SELECT * FROM orgs",
			reviewed: []string{"{s}"}, leakFrom: "{s}"},
		{name: "AC-58/flags a partition that lacks the policy of its partitioned parent",
			setup: `CREATE TABLE {s} (org_id uuid NOT NULL DEFAULT current_org_id()) PARTITION BY LIST (org_id);
				ALTER TABLE {s} ENABLE ROW LEVEL SECURITY;
				CREATE POLICY tenant_isolation ON {s} USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());
				CREATE TABLE {s}_part PARTITION OF {s} DEFAULT;`,
			leakFrom: "{s}_part"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scratch := "guard_scratch_" + randomSuffix(t)
			expand := strings.NewReplacer("{s}", scratch, "{app}", pgx.Identifier{appRole}.Sanitize()).Replace
			reviewed := reviewedRelations
			if tc.reviewed != nil {
				reviewed = map[string]bool{}
				for _, name := range tc.reviewed {
					reviewed[expand(name)] = true
				}
			}
			err := rolledBack(t, admin, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, expand(tc.setup)); err != nil {
					t.Fatalf("setup: %v", err)
				}
				leaks, _ := tenantLeaks(t, tx, appRole, nonTenantTables, reviewed)
				want := expand(tc.leakFrom)
				if !slices.ContainsFunc(leaks, func(l string) bool { return strings.Contains(l, want) }) {
					t.Errorf("guard found no leak naming %s; leaks reported: %q", want, leaks)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// AC-58: on the migrated test database, 0001 has left the app role with data
// access only: no CREATE on schema public (for PUBLIC either) and no
// privilege of any kind on schema_migrations.
func TestAC58MigratedDatabaseGivesTheAppRoleNoSchemaOrHistoryPrivileges(t *testing.T) {
	admin := testdb.Admin(t)
	app := testdb.New(t)
	appRole := currentUser(t, app)
	ctx := context.Background()

	t.Run("AC-58/PUBLIC holds no CREATE on schema public", func(t *testing.T) {
		var publicCreate bool
		if err := admin.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM pg_namespace n, aclexplode(coalesce(n.nspacl, acldefault('n', n.nspowner))) a
			               WHERE n.nspname = 'public' AND a.grantee = 0 AND a.privilege_type = 'CREATE')`,
		).Scan(&publicCreate); err != nil {
			t.Fatal(err)
		}
		if publicCreate {
			t.Error("PUBLIC holds CREATE on schema public, want not")
		}
	})

	t.Run("AC-58/the app role cannot create a table in schema public", func(t *testing.T) {
		err := rolledBack(t, app, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "CREATE TABLE public.guard_scratch_"+randomSuffix(t)+" (x int)")
			return err
		})
		if sqlState(err) != stateRefused {
			t.Errorf("CREATE TABLE as the app role: error = %v, want privilege refusal (42501)", err)
		}
	})

	t.Run("AC-58/the app role holds no privilege on schema_migrations by any route", func(t *testing.T) {
		var held bool
		if err := admin.QueryRow(ctx, `
			SELECT has_table_privilege($1::name, 'schema_migrations', 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')
			    OR has_any_column_privilege($1::name, 'schema_migrations', 'SELECT, INSERT, UPDATE, REFERENCES')`, appRole,
		).Scan(&held); err != nil {
			t.Fatal(err)
		}
		if held {
			t.Errorf("role %s holds a privilege on schema_migrations, want none", appRole)
		}
	})

	statements := []string{
		"SELECT version FROM schema_migrations",
		"INSERT INTO schema_migrations (version) VALUES ('9999_qa_never')",
		"UPDATE schema_migrations SET applied_at = now()",
		"DELETE FROM schema_migrations",
		"TRUNCATE schema_migrations",
	}
	for _, stmt := range statements {
		t.Run("AC-58/the app role is refused "+strings.Fields(stmt)[0]+" on schema_migrations", func(t *testing.T) {
			err := rolledBack(t, app, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, stmt)
				return err
			})
			if sqlState(err) != stateRefused {
				t.Errorf("%s as the app role: error = %v, want privilege refusal (42501)", stmt, err)
			}
		})
	}
}

// Round 1 feedback 3: every statement that ends or replaces the migrator's
// transaction fails the migration, records nothing, stops the run before the
// next file, and leaves the migration lock free.
func TestMigrateFailsForEveryWayAMigrationEndsItsTransaction(t *testing.T) {
	admin := testdb.Admin(t)
	ctx := context.Background()

	tests := []struct{ name, sql string }{
		{"END", "SELECT 1;\nEND;"},
		{"ABORT", "SELECT 1;\nABORT;"},
		{"COMMIT AND CHAIN", "SELECT 1;\nCOMMIT AND CHAIN;"},
		{"ROLLBACK AND CHAIN", "SELECT 1;\nROLLBACK AND CHAIN;"},
		{"lower-case commit without a final semicolon", "select 1;\ncommit"},
		{"ROLLBACK then BEGIN", "ROLLBACK;\nBEGIN;\nSELECT 1;"},
		{"COMMIT in a DO block", "DO $$ BEGIN COMMIT; END $$;"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			prefix := "9999_qa_txcontrol_" + randomSuffix(t)
			first, bad, after := prefix+"_1_ok", prefix+"_2_bad", prefix+"_3_ok"
			t.Cleanup(func() {
				if _, err := admin.Exec(context.Background(),
					"DELETE FROM schema_migrations WHERE version LIKE $1", prefix+"%"); err != nil {
					t.Errorf("clean up %s: %v", prefix, err)
				}
			})
			fsys := fstest.MapFS{
				"migrations/" + first + ".sql": {Data: []byte("SELECT 1;")},
				"migrations/" + bad + ".sql":   {Data: []byte(tc.sql)},
				"migrations/" + after + ".sql": {Data: []byte("SELECT 1;")},
			}

			err := db.MigrateFS(ctx, admin, fsys)
			if err == nil || !strings.Contains(err.Error(), bad) {
				t.Errorf("error = %v, want a failure naming %s", err, bad)
			}
			rows, qerr := admin.Query(ctx,
				"SELECT version FROM schema_migrations WHERE version LIKE $1 ORDER BY version", prefix+"%")
			if qerr != nil {
				t.Fatal(qerr)
			}
			recorded, qerr := pgx.CollectRows(rows, pgx.RowTo[string])
			if qerr != nil {
				t.Fatal(qerr)
			}
			if !slices.Equal(recorded, []string{first}) {
				t.Errorf("recorded %v, want only %s: the failing file unrecorded and the run stopped before %s", recorded, first, after)
			}
			waitForLockRelease(t, admin)
		})
	}
}

// Round 1 feedback 5: an empty constraint name matches no error PostgreSQL
// really raises, such as the row-level security refusal of an insert for
// another organisation, while a named constraint still matches.
func TestConstraintViolatedWithAnEmptyNameMatchesNoRealError(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()
	orgA, other := newOrgID(t, app), newOrgID(t, app)

	refusal := inOrgRolledBack(t, app, orgA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Other')", other)
		return err
	})
	if sqlState(refusal) != stateRefused {
		t.Fatalf("premise: insert for another organisation: error = %v, want 42501", refusal)
	}
	if db.ConstraintViolated(refusal, "") {
		t.Errorf("ConstraintViolated(row-level security refusal, \"\") = true, want false")
	}

	check := inOrgRolledBack(t, app, orgA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, $2)", orgA, "\t")
		return err
	})
	if !db.ConstraintViolated(check, "orgs_name_check") {
		t.Fatalf("premise: ConstraintViolated(check violation, orgs_name_check) = false; error = %v", check)
	}
	if db.ConstraintViolated(check, "") {
		t.Errorf("ConstraintViolated(check violation, \"\") = true, want false")
	}
}

// Round 1 feedback (non-blocking): a whitespace-only name is refused when a
// name is changed, not only when an organisation is created.
func TestOrgNameRefusesWhitespaceOnlyOnUpdate(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()
	for _, name := range []string{"\t", "\n", "\r\n", " \t\n ", "\v\f"} {
		t.Run(strconv.Quote(name), func(t *testing.T) {
			id := newOrgID(t, app)
			err := inOrgRolledBack(t, app, id, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Ward 5A')", id); err != nil {
					t.Fatalf("premise: insert: %v", err)
				}
				_, err := tx.Exec(ctx, "UPDATE orgs SET name = $1 WHERE id = $2", name, id)
				return err
			})
			if sqlState(err) != stateCheck || !db.ConstraintViolated(err, "orgs_name_check") {
				t.Errorf("rename to %q: error = %v, want a check violation (23514) of orgs_name_check", name, err)
			}
		})
	}
}
