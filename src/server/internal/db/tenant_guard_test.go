package db_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58: TestAC58EveryTableHasTheTenantPolicy guards every later migration,
// so it must catch each kind of schema object that would show one
// organisation's rows to another, and pass the safe ones. Each case creates
// its objects in an admin transaction that is always rolled back, so no
// other test or package ever sees them.
func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
	admin := testdb.Admin(t)
	appRole := currentUser(t, testdb.New(t))
	ctx := context.Background()

	// In setup, {s} is a scratch name and {app} the app role. A nil map
	// means the guard's own allowlist; allowlist keys are schema.name.
	const tenantTable = `CREATE TABLE {s} (org_id uuid NOT NULL DEFAULT current_org_id());
		ALTER TABLE {s} ENABLE ROW LEVEL SECURITY;`
	const isolatedTable = tenantTable + `
		CREATE POLICY tenant_isolation ON {s} USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());`
	tests := []struct {
		name      string
		setup     string
		nonTenant map[string]bool
		reviewed  map[string]bool
		leakFrom  string // the object every leak must name, or "" for none
	}{
		{name: "AC-58/flags a view over orgs",
			setup:    "CREATE VIEW {s} AS SELECT * FROM orgs",
			leakFrom: "{s}"},
		{name: "AC-58/flags an unreviewed view even with security_invoker",
			setup:    "CREATE VIEW {s} WITH (security_invoker) AS SELECT * FROM orgs",
			leakFrom: "{s}"},
		{name: "AC-58/flags a reviewed view without security_invoker, which runs as its owner",
			setup:    "CREATE VIEW {s} AS SELECT * FROM orgs",
			reviewed: map[string]bool{"public.{s}": true},
			leakFrom: "{s}"},
		{name: "AC-58/flags a reviewed view with security_invoker = false",
			setup:    "CREATE VIEW {s} WITH (security_invoker = false) AS SELECT * FROM orgs",
			reviewed: map[string]bool{"public.{s}": true},
			leakFrom: "{s}"},
		{name: "AC-58/flags a materialized view over orgs",
			setup:    "CREATE MATERIALIZED VIEW {s} AS SELECT * FROM orgs WITH NO DATA",
			leakFrom: "{s}"},
		{name: "AC-58/flags a foreign table",
			setup: `CREATE FOREIGN DATA WRAPPER {s}_fdw;
				CREATE SERVER {s}_server FOREIGN DATA WRAPPER {s}_fdw;
				CREATE FOREIGN TABLE {s} (org_id uuid) SERVER {s}_server;`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a SECURITY DEFINER function",
			setup:    "CREATE FUNCTION {s}() RETURNS bigint LANGUAGE sql SECURITY DEFINER AS $$ SELECT count(*) FROM orgs $$",
			leakFrom: "{s}"},
		{name: "AC-58/flags a table without row-level security or a policy",
			setup:    "CREATE TABLE {s} (org_id uuid NOT NULL DEFAULT current_org_id())",
			leakFrom: "{s}"},
		{name: "AC-58/flags a table whose tenant_isolation policy is on but row-level security is off",
			setup: `CREATE TABLE {s} (org_id uuid NOT NULL DEFAULT current_org_id());
				CREATE POLICY tenant_isolation ON {s} USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a table with row-level security but another policy instead of tenant_isolation",
			setup: tenantTable + `
				CREATE POLICY open ON {s} USING (true) WITH CHECK (true);`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy for SELECT only",
			setup: tenantTable + `
				CREATE POLICY tenant_isolation ON {s} FOR SELECT USING (org_id = current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy without WITH CHECK",
			setup: tenantTable + `
				CREATE POLICY tenant_isolation ON {s} USING (org_id = current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy without USING",
			setup: tenantTable + `
				CREATE POLICY tenant_isolation ON {s} WITH CHECK (org_id = current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy for UPDATE even with USING and WITH CHECK",
			setup: tenantTable + `
				CREATE POLICY tenant_isolation ON {s} FOR UPDATE
					USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());`,
			leakFrom: "{s}"},

		// The policy's expressions, not only its shape.
		{name: "AC-58/flags a tenant_isolation policy USING (true) WITH CHECK (true)",
			setup: tenantTable + `
				CREATE POLICY tenant_isolation ON {s} USING (true) WITH CHECK (true);`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy whose USING matches every row",
			setup: tenantTable + `
				CREATE POLICY tenant_isolation ON {s} USING (true) WITH CHECK (org_id = current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy whose WITH CHECK accepts every row",
			setup: tenantTable + `
				CREATE POLICY tenant_isolation ON {s} USING (org_id = current_org_id()) WITH CHECK (true);`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy that ORs the organisation test with true",
			setup: tenantTable + `
				CREATE POLICY tenant_isolation ON {s}
					USING (org_id = current_org_id() OR true) WITH CHECK (org_id = current_org_id() OR true);`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy that compares another column",
			setup: `CREATE TABLE {s} (org_id uuid NOT NULL DEFAULT current_org_id(), owner_org uuid);
				ALTER TABLE {s} ENABLE ROW LEVEL SECURITY;
				CREATE POLICY tenant_isolation ON {s} USING (owner_org = current_org_id()) WITH CHECK (owner_org = current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy that compares id on a table other than orgs",
			setup: `CREATE TABLE {s} (id uuid PRIMARY KEY, org_id uuid NOT NULL DEFAULT current_org_id());
				ALTER TABLE {s} ENABLE ROW LEVEL SECURITY;
				CREATE POLICY tenant_isolation ON {s} USING (id = current_org_id()) WITH CHECK (id = current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a tenant_isolation policy that calls another schema's current_org_id",
			setup: `CREATE SCHEMA {s}_fn;
				CREATE FUNCTION {s}_fn.current_org_id() RETURNS uuid LANGUAGE sql STABLE AS $$ SELECT NULL::uuid $$;` + tenantTable + `
				CREATE POLICY tenant_isolation ON {s}
					USING (org_id = {s}_fn.current_org_id()) WITH CHECK (org_id = {s}_fn.current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a restrictive tenant_isolation policy, which needs a permissive policy beside it",
			setup: tenantTable + `
				CREATE POLICY tenant_isolation ON {s} AS RESTRICTIVE
					USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a second permissive policy beside a correct tenant_isolation",
			setup: isolatedTable + `
				CREATE POLICY {s}_read ON {s} FOR SELECT USING (true);`,
			leakFrom: "{s}"},
		{name: "AC-58/flags a second permissive policy that repeats the organisation test",
			setup: isolatedTable + `
				CREATE POLICY {s}_also ON {s} USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());`,
			leakFrom: "{s}"},

		// Privileges row-level security does not restrict.
		{name: "AC-58/flags TRUNCATE on a tenant table for the app role",
			setup:    isolatedTable + "GRANT TRUNCATE ON {s} TO {app};",
			leakFrom: "{s}"},
		{name: "AC-58/flags TRUNCATE on a tenant table granted to PUBLIC",
			setup:    isolatedTable + "GRANT TRUNCATE ON {s} TO PUBLIC;",
			leakFrom: "{s}"},
		{name: "AC-58/flags REFERENCES on a tenant table for the app role",
			setup:    isolatedTable + "GRANT REFERENCES ON {s} TO {app};",
			leakFrom: "{s}"},
		{name: "AC-58/flags REFERENCES on a column of a tenant table for the app role",
			setup:    isolatedTable + "GRANT REFERENCES (org_id) ON {s} TO {app};",
			leakFrom: "{s}"},
		{name: "AC-58/flags TRIGGER on a tenant table for the app role",
			setup:    isolatedTable + "GRANT TRIGGER ON {s} TO {app};",
			leakFrom: "{s}"},

		// Every schema but the system ones.
		{name: "AC-58/flags a table without a policy in another schema",
			setup:    "CREATE SCHEMA {s}; CREATE TABLE {s}.t (org_id uuid NOT NULL DEFAULT current_org_id());",
			leakFrom: "{s}"},
		{name: "AC-58/flags a view in another schema",
			setup:    "CREATE SCHEMA {s}; CREATE VIEW {s}.v AS SELECT * FROM orgs;",
			leakFrom: "{s}"},
		{name: "AC-58/flags a SECURITY DEFINER function in another schema",
			setup:    "CREATE SCHEMA {s}; CREATE FUNCTION {s}.f() RETURNS bigint LANGUAGE sql SECURITY DEFINER AS $$ SELECT count(*) FROM orgs $$;",
			leakFrom: "{s}"},
		{name: "AC-58/flags a table named like an allowlisted one in another schema",
			setup:    "CREATE SCHEMA {s}; CREATE TABLE {s}.schema_migrations (version text PRIMARY KEY);",
			leakFrom: "{s}.schema_migrations"},

		{name: "AC-58/flags schema_migrations readable by the app role",
			setup:    "GRANT SELECT ON schema_migrations TO {app}",
			leakFrom: "schema_migrations"},
		{name: "AC-58/flags a column of schema_migrations writable by the app role",
			setup:    "GRANT UPDATE (version) ON schema_migrations TO {app}",
			leakFrom: "schema_migrations"},
		{name: "AC-58/flags a non-tenant table on the allowlist that does not exist",
			setup:     "SELECT 1",
			nonTenant: map[string]bool{"public.schema_migrations": true, "public.{s}": true},
			leakFrom:  "{s}"},
		{name: "AC-58/flags a reviewed relation on the allowlist that does not exist",
			setup:    "SELECT 1",
			reviewed: map[string]bool{"public.{s}": true},
			leakFrom: "{s}"},

		{name: "AC-58/passes a tenant table with row-level security and tenant_isolation for all commands with USING and WITH CHECK",
			setup: isolatedTable},
		{name: "AC-58/passes a correct tenant_isolation with a restrictive policy beside it",
			setup: isolatedTable + `
				CREATE POLICY {s}_narrow ON {s} AS RESTRICTIVE FOR SELECT USING (true);`},
		{name: "AC-58/passes a tenant table with the policy in another schema",
			setup: `CREATE SCHEMA {s};
				CREATE TABLE {s}.t (org_id uuid NOT NULL DEFAULT current_org_id());
				ALTER TABLE {s}.t ENABLE ROW LEVEL SECURITY;
				CREATE POLICY tenant_isolation ON {s}.t USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());`},
		{name: "AC-58/passes an allowlisted non-tenant table in another schema",
			setup:     "CREATE SCHEMA {s}; CREATE TABLE {s}.t (x int);",
			nonTenant: map[string]bool{"public.schema_migrations": true, "{s}.t": true}},
		{name: "AC-58/passes a reviewed view with security_invoker",
			setup:    "CREATE VIEW {s} WITH (security_invoker) AS SELECT * FROM orgs",
			reviewed: map[string]bool{"public.{s}": true}},
		{name: "AC-58/passes a SECURITY INVOKER function",
			setup: "CREATE FUNCTION {s}() RETURNS bigint LANGUAGE sql AS $$ SELECT count(*) FROM orgs $$"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scratch := "guard_scratch_" + randomSuffix(t)
			expand := strings.NewReplacer("{s}", scratch, "{app}", pgx.Identifier{appRole}.Sanitize()).Replace
			nonTenant, reviewed := nonTenantTables, reviewedRelations
			if tc.nonTenant != nil {
				nonTenant = expandKeys(tc.nonTenant, expand)
			}
			if tc.reviewed != nil {
				reviewed = expandKeys(tc.reviewed, expand)
			}

			err := rolledBack(t, admin, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, expand(tc.setup)); err != nil {
					return fmt.Errorf("setup: %w", err)
				}
				leaks, _ := tenantLeaks(t, tx, appRole, nonTenant, reviewed)
				if tc.leakFrom == "" {
					for _, leak := range leaks {
						t.Errorf("guard flagged a safe schema: %s", leak)
					}
					return nil
				}
				want := expand(tc.leakFrom)
				if len(leaks) == 0 {
					t.Errorf("guard found no leak, want one naming %s", want)
				}
				for _, leak := range leaks {
					if !strings.Contains(leak, want) {
						t.Errorf("guard flagged %q, want only leaks naming %s", leak, want)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// expandKeys returns a copy of m with expand applied to each key.
func expandKeys(m map[string]bool, expand func(string) string) map[string]bool {
	out := make(map[string]bool, len(m))
	for k, v := range m {
		out[expand(k)] = v
	}
	return out
}

// currentUser returns the role q's statements run as.
func currentUser(t *testing.T, q querier) string {
	t.Helper()
	var role string
	if err := q.QueryRow(context.Background(), "SELECT current_user").Scan(&role); err != nil {
		t.Fatal(err)
	}
	return role
}
