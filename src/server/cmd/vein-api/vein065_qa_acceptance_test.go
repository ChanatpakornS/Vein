package main

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 for the production roles, as QA reads it: the roles roles.sql makes
// hold no attribute that escapes row-level security or changes the cluster,
// a rerun changes nothing, the owner owns every migrated object, and
// vein_app is restricted by row-level security and cannot change the schema.
func TestAC58QAProductionRoles(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	p := newProduction(t, admin, testdb.New(t))

	count := func(t *testing.T, q string, args ...any) int {
		t.Helper()
		var n int
		if err := admin.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("AC-58/without VEIN_APP_PASSWORD the script stops and creates nothing", func(t *testing.T) {
		name, _ := freshName(t, "db")
		out, err := p.roles(name, "VEIN_OWNER_PASSWORD="+p.ownerPassword)
		if err == nil || !strings.Contains(out, "VEIN_APP_PASSWORD is not set") {
			t.Fatalf("roles.sql without VEIN_APP_PASSWORD = %v, %s; want it refused", err, out)
		}
		if n := count(t, "SELECT count(*) FROM pg_roles WHERE rolname = $1", p.owner); n != 0 {
			t.Errorf("the owner exists (%d) after the refusal", n)
		}
		if n := count(t, "SELECT count(*) FROM pg_database WHERE datname = $1", name); n != 0 {
			t.Errorf("the database exists (%d) after the refusal", n)
		}
	})

	database := p.database(t, admin)

	t.Run("AC-58/neither role is superuser, createdb, createrole, replication or bypassrls, and both log in", func(t *testing.T) {
		rows, err := admin.Query(ctx, `
			SELECT rolname, rolsuper, rolcreatedb, rolcreaterole, rolreplication, rolbypassrls, rolcanlogin
			FROM pg_roles WHERE rolname IN ($1, 'vein_app') ORDER BY rolname`, p.owner)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		seen := 0
		for rows.Next() {
			var name string
			var super, createDB, createRole, repl, bypass, login bool
			if err := rows.Scan(&name, &super, &createDB, &createRole, &repl, &bypass, &login); err != nil {
				t.Fatal(err)
			}
			seen++
			if super || createDB || createRole || repl || bypass || !login {
				t.Errorf("%s: superuser %v, createdb %v, createrole %v, replication %v, bypassrls %v, login %v",
					name, super, createDB, createRole, repl, bypass, login)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if seen != 2 {
			t.Errorf("found %d of the two roles", seen)
		}
	})

	t.Run("AC-58/the database is UTF8 with C, and only vein_app and the owner may connect", func(t *testing.T) {
		probe, _ := scratchRole(t, admin, "probe", "")
		var enc, collate string
		var pubConnect, pubTemp, pubCreate, appConnect, appTemp, appCreate, probeConnect bool
		err := admin.QueryRow(ctx, `
			SELECT pg_encoding_to_char(encoding), datcollate,
				has_database_privilege('public', datname, 'CONNECT'),
				has_database_privilege('public', datname, 'TEMPORARY'),
				has_database_privilege('public', datname, 'CREATE'),
				has_database_privilege('vein_app', datname, 'CONNECT'),
				has_database_privilege('vein_app', datname, 'TEMPORARY'),
				has_database_privilege('vein_app', datname, 'CREATE'),
				has_database_privilege($2, datname, 'CONNECT')
			FROM pg_database WHERE datname = $1`, database, probe).
			Scan(&enc, &collate, &pubConnect, &pubTemp, &pubCreate, &appConnect, &appTemp, &appCreate, &probeConnect)
		if err != nil {
			t.Fatal(err)
		}
		if enc != "UTF8" || collate != "C" || pubConnect || pubTemp || pubCreate || !appConnect || !appTemp || appCreate || probeConnect {
			t.Errorf("encoding %s, collate %s; PUBLIC connect %v temp %v create %v; vein_app connect %v temp %v create %v; other role connects %v",
				enc, collate, pubConnect, pubTemp, pubCreate, appConnect, appTemp, appCreate, probeConnect)
		}
	})

	t.Run("AC-58/the admin may SET ROLE to the owner but does not inherit its privileges", func(t *testing.T) {
		var inherit, set bool
		err := admin.QueryRow(ctx, `
			SELECT bool_or(m.inherit_option), bool_or(m.set_option) FROM pg_auth_members m
			JOIN pg_roles r ON r.oid = m.roleid JOIN pg_roles g ON g.oid = m.member
			WHERE r.rolname = $1 AND g.rolname = $2
			HAVING count(*) > 0`, p.owner, p.admin).Scan(&inherit, &set)
		if err != nil {
			t.Fatalf("the admin's membership in the owner: %v", err)
		}
		if inherit || !set {
			t.Errorf("membership inherit %v, set %v; want false, true", inherit, set)
		}
	})

	// snapshot is everything about the two roles and the database that a
	// rerun could change, passwords included.
	snapshot := func(t *testing.T) string {
		t.Helper()
		var s string
		err := admin.QueryRow(ctx, `
			SELECT concat_ws(' | ',
				(SELECT string_agg(concat_ws(',', rolname, rolsuper, rolinherit, rolcreaterole, rolcreatedb,
					rolcanlogin, rolreplication, rolbypassrls, rolconnlimit, rolpassword, rolvaliduntil), ';' ORDER BY rolname)
					FROM pg_authid WHERE rolname IN ($1, 'vein_app')),
				(SELECT concat_ws(',', datname, pg_get_userbyid(datdba), encoding, datcollate, datacl::text)
					FROM pg_database WHERE datname = $2),
				(SELECT string_agg(concat_ws(',', roleid::regrole, member::regrole, grantor::regrole,
					admin_option, inherit_option, set_option), ';' ORDER BY roleid, member, grantor)
					FROM pg_auth_members WHERE roleid IN (SELECT oid FROM pg_roles WHERE rolname IN ($1, 'vein_app'))
						OR member IN (SELECT oid FROM pg_roles WHERE rolname IN ($1, 'vein_app'))))`,
			p.owner, database).Scan(&s)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	t.Run("AC-58/a rerun, even with another owner password, leaves roles, passwords and grants unchanged", func(t *testing.T) {
		before := snapshot(t)
		if !strings.Contains(before, p.owner+",") || !strings.Contains(before, "vein_app,") || !strings.Contains(before, "SCRAM-SHA-256$") || !strings.Contains(before, database+",") {
			t.Fatalf("the snapshot misses a role, password or the database: %s", before)
		}
		out, err := p.roles(database, "VEIN_OWNER_PASSWORD=not-"+p.ownerPassword, "VEIN_APP_PASSWORD="+p.appPassword)
		if err != nil {
			t.Fatalf("rerun: %v\n%s", err, out)
		}
		if after := snapshot(t); after != before {
			t.Errorf("the rerun changed the roles or database:\nbefore %s\nafter  %s", before, after)
		}
		conn, err := pgx.Connect(ctx, p.ownerURL(database))
		if err != nil {
			t.Fatalf("the owner cannot log in with its first password after the rerun: %v", err)
		}
		conn.Close(ctx)
	})

	if err := runBounded(t, []string{"migrate"}, envOf(map[string]string{"VEIN_MIGRATE_URL": p.ownerURL(database)})); err != nil {
		t.Fatalf("migrate as %s: %v", p.owner, err)
	}

	owner, err := pgx.Connect(ctx, p.ownerURL(database))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { owner.Close(ctx) })
	app, err := pgx.Connect(ctx, p.appURL(database))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close(ctx) })

	t.Run("AC-58/the owner owns every migrated object and vein_app owns none", func(t *testing.T) {
		rows, err := owner.Query(ctx, `
			SELECT c.relname || ' (' || c.relkind::text || ') ' || pg_get_userbyid(c.relowner) FROM pg_class c
			WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p', 'v', 'm', 'S', 'f')
				AND c.relowner <> $1::regrole
			UNION ALL
			SELECT p.proname || ' (function) ' || pg_get_userbyid(p.proowner) FROM pg_proc p
			WHERE p.pronamespace = 'public'::regnamespace AND p.proowner <> $1::regrole
			UNION ALL
			SELECT t.typname || ' (type) ' || pg_get_userbyid(t.typowner) FROM pg_type t
			WHERE t.typnamespace = 'public'::regnamespace AND t.typowner <> $1::regrole`, p.owner)
		if err != nil {
			t.Fatal(err)
		}
		others, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if len(others) > 0 {
			t.Errorf("objects in public not owned by %s: %v", p.owner, others)
		}
		var tables int
		if err := owner.QueryRow(ctx, `SELECT count(*) FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind = 'r'`).Scan(&tables); err != nil {
			t.Fatal(err)
		}
		if tables < 2 {
			t.Errorf("only %d tables after migrate", tables)
		}
	})

	t.Run("AC-58/every table vein_app can reach has row-level security", func(t *testing.T) {
		rows, err := owner.Query(ctx, `
			SELECT c.relname FROM pg_class c
			WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p') AND NOT c.relrowsecurity
				AND (has_table_privilege('vein_app', c.oid, 'SELECT') OR has_table_privilege('vein_app', c.oid, 'INSERT')
					OR has_table_privilege('vein_app', c.oid, 'UPDATE') OR has_table_privilege('vein_app', c.oid, 'DELETE'))`)
		if err != nil {
			t.Fatal(err)
		}
		open, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if len(open) > 0 {
			t.Errorf("vein_app reaches tables without row-level security: %v", open)
		}
	})

	t.Run("AC-58/vein_app sees another organisation's row as not there", func(t *testing.T) {
		inOrg := func(t *testing.T, org string, fn func(pgx.Tx)) {
			t.Helper()
			tx, err := app.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if org != "" {
				if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", org); err != nil {
					t.Fatal(err)
				}
			}
			fn(tx)
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		}
		var a, b string
		if err := owner.QueryRow(ctx, "SELECT gen_random_uuid()::text, gen_random_uuid()::text").Scan(&a, &b); err != nil {
			t.Fatal(err)
		}
		for _, org := range []string{a, b} {
			inOrg(t, org, func(tx pgx.Tx) {
				if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'QA org')", org); err != nil {
					t.Fatalf("insert own org as vein_app: %v", err)
				}
			})
		}
		seen := func(t *testing.T, as string) (own, other int) {
			t.Helper()
			inOrg(t, as, func(tx pgx.Tx) {
				if err := tx.QueryRow(ctx, "SELECT count(*) FILTER (WHERE id = $1), count(*) FILTER (WHERE id = $2) FROM orgs", a, b).Scan(&own, &other); err != nil {
					t.Fatal(err)
				}
			})
			return own, other
		}
		if own, other := seen(t, a); own != 1 || other != 0 {
			t.Errorf("as org A, vein_app sees A %d times and B %d times; want 1 and 0", own, other)
		}
		if own, other := seen(t, ""); own != 0 || other != 0 {
			t.Errorf("with no organisation, vein_app sees A %d times and B %d times; want 0 and 0", own, other)
		}
		inOrg(t, a, func(tx pgx.Tx) {
			tag, err := tx.Exec(ctx, "UPDATE orgs SET name = 'taken' WHERE id = $1", b)
			if err != nil || tag.RowsAffected() != 0 {
				t.Errorf("as org A, updating org B = %v, %d rows; want 0 rows", err, tag.RowsAffected())
			}
		})
		var total int
		if err := owner.QueryRow(ctx, "SELECT count(*) FROM orgs WHERE id IN ($1, $2) AND name = 'QA org'", a, b).Scan(&total); err != nil || total != 2 {
			t.Errorf("the owner sees %d unchanged orgs (%v); want 2", total, err)
		}
	})

	t.Run("AC-58/vein_app cannot change the schema, roles or databases", func(t *testing.T) {
		for _, stmt := range []string{
			"CREATE TABLE public.qa_probe (i int)",
			"CREATE SCHEMA qa_probe",
			"CREATE FUNCTION public.qa_probe() RETURNS int LANGUAGE sql AS 'SELECT 1'",
			"CREATE VIEW public.qa_probe AS SELECT 1",
			"ALTER TABLE orgs DISABLE ROW LEVEL SECURITY",
			"ALTER TABLE orgs NO FORCE ROW LEVEL SECURITY",
			"DROP POLICY tenant_isolation ON orgs",
			"DROP TABLE orgs",
			"TRUNCATE orgs",
			"CREATE ROLE qa_probe",
			"CREATE DATABASE qa_probe",
			"SELECT count(*) FROM schema_migrations",
			"SET ROLE " + pgx.Identifier{p.owner}.Sanitize(),
		} {
			_, err := app.Exec(ctx, stmt)
			if !testdb.SQLState(err, "42501") {
				t.Errorf("vein_app: %s = %v; want insufficient_privilege (42501)", stmt, err)
			}
		}
	})
}
