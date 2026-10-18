package db_test

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58: TestAC58EveryTableHasTheTenantPolicy guards every later migration,
// so it must catch each kind of schema object that would show one
// organisation's rows to another, and pass the safe ones. Each case creates
// its objects in an admin transaction that is always rolled back, so no
// other test or package ever sees them. No case adds a key, foreign key or
// trigger to a shared table such as orgs, or points a foreign key at one:
// that would lock the table against other packages' tests until the
// rollback. The cases build those on scratch tables.
func TestAC58TenantGuardFindsEachLeak(t *testing.T) {
	admin := testdb.Admin(t)
	appRole := currentUser(t, testdb.New(t))
	ctx := context.Background()
	var database string
	if err := admin.QueryRow(ctx, "SELECT current_database()::text").Scan(&database); err != nil {
		t.Fatal(err)
	}

	// In setup, {s} is a scratch name, {app} the app role and {db} the
	// database's name. A nil map means the guard's own allowlist; allowlist
	// keys are schema.name.
	const tenantTable = `CREATE TABLE {s} (org_id uuid NOT NULL DEFAULT current_org_id());
		ALTER TABLE {s} ENABLE ROW LEVEL SECURITY;`
	const isolatedTable = tenantTable + `
		CREATE POLICY tenant_isolation ON {s} USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());`
	// parentTable is a second tenant table, {s}_parent, whose id alone is
	// unique: a reviewed key, so that a case can reference it without the
	// guard flagging the index the reference needs.
	const parentTable = `CREATE TABLE {s}_parent (org_id uuid NOT NULL DEFAULT current_org_id(), id uuid NOT NULL);
		ALTER TABLE {s}_parent ENABLE ROW LEVEL SECURITY;
		CREATE POLICY tenant_isolation ON {s}_parent USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());
		ALTER TABLE {s}_parent ADD CONSTRAINT {s}_parent_org_id_id_key UNIQUE (org_id, id), ADD CONSTRAINT {s}_parent_id_key UNIQUE (id);`
	reviewedParentKey := map[string]bool{"public.orgs.orgs_slug_unique": true, "public.{s}_parent.{s}_parent_id_key": true}
	// orgsTable is a scratch organisations table, {s}_orgs, whose tenant
	// column is id, as orgs' is. A case that lists it in orgs can point a
	// foreign key at an organisation without touching the shared orgs table:
	// a foreign key locks the table it references, and other packages' tests
	// write to orgs while this one runs.
	const orgsTable = `CREATE TABLE {s}_orgs (id uuid NOT NULL DEFAULT current_org_id() PRIMARY KEY);
		ALTER TABLE {s}_orgs ENABLE ROW LEVEL SECURITY;
		CREATE POLICY tenant_isolation ON {s}_orgs USING (id = current_org_id()) WITH CHECK (id = current_org_id());`
	scratchOrgs := map[string]bool{"public.orgs": true, "public.{s}_orgs": true}
	// appendOnlyTable is a tenant table the app role can neither update nor
	// delete from; rowTrigger and truncateTrigger add the triggers that
	// refuse every role, as migration 0008's do for audit_events. A case
	// lists it beside audit_events with withScratch. The cases never touch
	// audit_events' own triggers: that would lock the shared table.
	const appendOnlyTable = isolatedTable + `
		REVOKE UPDATE, DELETE ON {s} FROM {app};`
	const rowTrigger = `
		CREATE TRIGGER {s}_ro BEFORE UPDATE OR DELETE ON {s} FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();`
	const truncateTrigger = `
		CREATE TRIGGER {s}_nt BEFORE TRUNCATE ON {s} FOR EACH STATEMENT EXECUTE FUNCTION audit_events_append_only();`
	withScratch := map[string]bool{"public.audit_events": true, "public.{s}": true}
	tests := []struct {
		name         string
		setup        string
		nonTenant    map[string]bool
		reviewed     map[string]bool
		reviewedKeys map[string]bool
		appendOnly   map[string]bool
		definers     map[string]definer
		orgs         map[string]bool // the organisations tables; nil means the guard's own
		leakFrom     string          // the object every leak must name, or "" for none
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

		// VEIN-013: privileges through any role the app role can become.
		{name: "AC-58/flags TRUNCATE granted to a role the app role can SET ROLE to without inheriting it",
			setup: isolatedTable + `CREATE ROLE {s}_role NOLOGIN;
				GRANT TRUNCATE ON {s} TO {s}_role;
				GRANT {s}_role TO {app} WITH INHERIT FALSE;`,
			leakFrom: "{s}"},
		{name: "AC-58/flags TRUNCATE granted to a role two memberships away from the app role",
			setup: isolatedTable + `CREATE ROLE {s}_inner NOLOGIN; CREATE ROLE {s}_outer NOLOGIN;
				GRANT TRUNCATE ON {s} TO {s}_inner;
				GRANT {s}_inner TO {s}_outer;
				GRANT {s}_outer TO {app} WITH INHERIT FALSE;`,
			leakFrom: "{s}"},
		{name: "AC-58/flags REFERENCES and TRIGGER granted to a role the app role can SET ROLE to without inheriting it",
			setup: isolatedTable + `CREATE ROLE {s}_role NOLOGIN;
				GRANT REFERENCES, TRIGGER ON {s} TO {s}_role;
				GRANT {s}_role TO {app} WITH INHERIT FALSE;`,
			leakFrom: "{s}"},
		{name: "AC-58/flags SELECT on schema_migrations granted to a role the app role can SET ROLE to",
			setup: `CREATE ROLE {s}_role NOLOGIN;
				GRANT SELECT ON schema_migrations TO {s}_role;
				GRANT {s}_role TO {app} WITH INHERIT FALSE;`,
			leakFrom: "schema_migrations"},

		// VEIN-013: rewrite rules run as the table's owner.
		{name: "AC-58/flags a rewrite rule on a tenant table",
			setup: isolatedTable + `CREATE TABLE {s}_copy (org_id uuid);
				ALTER TABLE {s}_copy ENABLE ROW LEVEL SECURITY;
				CREATE POLICY tenant_isolation ON {s}_copy USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());
				CREATE RULE {s}_rule AS ON INSERT TO {s} DO ALSO INSERT INTO {s}_copy SELECT org_id FROM {s};`,
			leakFrom: "{s} rule {s}_rule"},
		// A view's own SELECT rule is how it reads; any other rule on it runs
		// its actions as the view's owner, even with security_invoker.
		{name: "AC-58/flags an INSERT rule on a reviewed view with security_invoker",
			setup: isolatedTable + `CREATE VIEW {s}_view WITH (security_invoker) AS SELECT org_id FROM {s};
				CREATE RULE {s}_rule AS ON INSERT TO {s}_view DO INSTEAD INSERT INTO {s} (org_id) VALUES (NEW.org_id);`,
			reviewed: map[string]bool{"public.{s}_view": true},
			leakFrom: "{s}_view rule {s}_rule"},
		{name: "AC-58/passes a reviewed view with security_invoker over a tenant table, which has only its SELECT rule",
			setup:    isolatedTable + `CREATE VIEW {s}_view WITH (security_invoker) AS SELECT org_id FROM {s};`,
			reviewed: map[string]bool{"public.{s}_view": true}},

		// VEIN-013: current_org_id() is pinned to migration 0001's definition.
		{name: "AC-58/flags a current_org_id() redefined as IMMUTABLE",
			setup:    "CREATE OR REPLACE FUNCTION current_org_id() RETURNS uuid LANGUAGE sql IMMUTABLE AS $$ SELECT NULLIF(current_setting('app.org_id', true), '')::uuid $$",
			leakFrom: "current_org_id()"},
		{name: "AC-58/flags a current_org_id() with another body",
			setup:    "CREATE OR REPLACE FUNCTION current_org_id() RETURNS uuid LANGUAGE sql STABLE AS $$ SELECT NULL::uuid $$",
			leakFrom: "current_org_id()"},
		{name: "AC-58/flags a current_org_id() owned by another role",
			setup:    "CREATE ROLE {s}_owner NOLOGIN; ALTER FUNCTION current_org_id() OWNER TO {s}_owner;",
			leakFrom: "current_org_id()"},
		{name: "AC-58/flags a current_org_id() with a setting of its own",
			setup:    "ALTER FUNCTION current_org_id() SET search_path = pg_temp, public",
			leakFrom: "current_org_id()"},

		// VEIN-013: keys lead with, or carry, the tenant column.
		{name: "AC-58/flags a unique constraint on a tenant table without org_id",
			setup:    isolatedTable + "ALTER TABLE {s} ADD COLUMN code text, ADD CONSTRAINT {s}_code_unique UNIQUE (code);",
			leakFrom: "{s}_code_unique"},
		{name: "AC-58/flags a unique index on a tenant table that does not lead with org_id",
			setup:    isolatedTable + "ALTER TABLE {s} ADD COLUMN code text; CREATE UNIQUE INDEX {s}_code_org ON {s} (code, org_id);",
			leakFrom: "{s}_code_org"},
		{name: "AC-58/flags a unique index on an expression of a tenant table",
			setup:    isolatedTable + "ALTER TABLE {s} ADD COLUMN code text; CREATE UNIQUE INDEX {s}_code_lower ON {s} (lower(code), org_id);",
			leakFrom: "{s}_code_lower"},
		{name: "AC-58/flags a primary key on a tenant table on id alone",
			setup:    isolatedTable + "ALTER TABLE {s} ADD COLUMN id uuid PRIMARY KEY;",
			leakFrom: "{s}_pkey"},
		{name: "AC-58/flags a foreign key between tenant tables without org_id",
			setup: isolatedTable + parentTable + `ALTER TABLE {s} ADD COLUMN parent_id uuid,
				ADD CONSTRAINT {s}_parent_fk FOREIGN KEY (parent_id) REFERENCES {s}_parent (id);`,
			reviewedKeys: reviewedParentKey,
			leakFrom:     "{s}_parent_fk"},
		{name: "AC-58/flags a foreign key that pairs org_id with another column of the referenced table",
			setup: isolatedTable + parentTable + `ALTER TABLE {s} ADD COLUMN parent_id uuid,
				ADD CONSTRAINT {s}_parent_fk FOREIGN KEY (parent_id, org_id) REFERENCES {s}_parent (org_id, id);`,
			reviewedKeys: reviewedParentKey,
			leakFrom:     "{s}_parent_fk"},
		{name: "AC-58/flags a foreign key to an organisations table on a column other than org_id",
			setup: isolatedTable + orgsTable + `ALTER TABLE {s} ADD COLUMN other_org uuid,
				ADD CONSTRAINT {s}_other_org_fk FOREIGN KEY (other_org) REFERENCES {s}_orgs (id);`,
			orgs:     scratchOrgs,
			leakFrom: "{s}_other_org_fk"},
		{name: "AC-58/passes a foreign key from org_id to an organisations table",
			setup: isolatedTable + orgsTable + `ALTER TABLE {s}
				ADD CONSTRAINT {s}_org_id_fkey FOREIGN KEY (org_id) REFERENCES {s}_orgs (id);`,
			orgs: scratchOrgs},
		{name: "AC-58/passes keys that lead with org_id and foreign keys composite with it",
			setup: isolatedTable + parentTable + `ALTER TABLE {s} ADD COLUMN code text, ADD COLUMN parent_id uuid,
				ADD CONSTRAINT {s}_code_unique UNIQUE (org_id, code),
				ADD CONSTRAINT {s}_parent_fk FOREIGN KEY (org_id, parent_id) REFERENCES {s}_parent (org_id, id);`,
			reviewedKeys: reviewedParentKey},
		{name: "AC-58/passes a reviewed unique constraint without org_id",
			setup:        isolatedTable + "ALTER TABLE {s} ADD COLUMN code text, ADD CONSTRAINT {s}_code_unique UNIQUE (code);",
			reviewedKeys: map[string]bool{"public.orgs.orgs_slug_unique": true, "public.{s}.{s}_code_unique": true}},
		{name: "AC-58/flags a reviewed key that does not exist",
			setup:        "SELECT 1",
			reviewedKeys: map[string]bool{"public.orgs.orgs_slug_unique": true, "public.{s}.{s}_code_unique": true},
			leakFrom:     "{s}_code_unique"},
		{name: "AC-58/flags a reviewed key that leads with org_id, which needs no review",
			setup:        isolatedTable + "ALTER TABLE {s} ADD COLUMN code text, ADD CONSTRAINT {s}_code_unique UNIQUE (org_id, code);",
			reviewedKeys: map[string]bool{"public.orgs.orgs_slug_unique": true, "public.{s}.{s}_code_unique": true},
			leakFrom:     "{s}_code_unique"},

		// VEIN-013: the app role can create nothing outside pg_temp, so that
		// no function or operator of its own can stand ahead of pg_catalog's
		// on a search_path, nor a schema named after it ahead of public.
		{name: "AC-58/flags CREATE on an own schema for the app role",
			setup:    "CREATE SCHEMA {s}; GRANT CREATE ON SCHEMA {s} TO {app};",
			leakFrom: "schema {s}"},
		{name: "AC-58/flags an own schema the app role owns",
			setup:    "CREATE SCHEMA {s} AUTHORIZATION {app};",
			leakFrom: "schema {s}"},
		{name: "AC-58/flags CREATE on an own schema granted to a role the app role is a member of, WITH INHERIT FALSE, SET FALSE",
			setup: `CREATE SCHEMA {s}; CREATE ROLE {s}_role NOLOGIN;
				GRANT CREATE ON SCHEMA {s} TO {s}_role;
				GRANT {s}_role TO {app} WITH INHERIT FALSE, SET FALSE;`,
			leakFrom: "schema {s}"},
		{name: "AC-58/flags CREATE on the database granted to a role the app role is a member of",
			setup: `CREATE ROLE {s}_role NOLOGIN;
				DO $$ BEGIN EXECUTE format('GRANT CREATE ON DATABASE %I TO {s}_role', current_database()); END $$;
				GRANT {s}_role TO {app} WITH INHERIT FALSE;`,
			leakFrom: "database {db}"},
		{name: "AC-58/passes an own schema the app role may only use",
			setup: "CREATE SCHEMA {s}; GRANT USAGE ON SCHEMA {s} TO {app};"},
		// pg_catalog and information_schema are on every search_path, so
		// CREATE on either is checked too; only pg_toast and the temporary
		// schemas are not.
		{name: "AC-58/flags CREATE on pg_catalog granted to a role the app role is a member of",
			setup: `CREATE ROLE {s}_role NOLOGIN;
				GRANT CREATE ON SCHEMA pg_catalog TO {s}_role;
				GRANT {s}_role TO {app} WITH INHERIT FALSE;`,
			leakFrom: "schema pg_catalog"},
		{name: "AC-58/flags CREATE on information_schema granted to the app role",
			setup:    "GRANT CREATE ON SCHEMA information_schema TO {app};",
			leakFrom: "schema information_schema"},

		// VEIN-013: trigger functions pin search_path.
		{name: "AC-58/flags a trigger function that does not pin search_path",
			setup: isolatedTable + `CREATE FUNCTION {s}_fn() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$;
				CREATE TRIGGER {s}_trigger BEFORE INSERT ON {s} FOR EACH ROW EXECUTE FUNCTION {s}_fn();`,
			leakFrom: "{s}_fn()"},
		{name: "AC-58/flags a trigger function whose search_path puts public first",
			setup: isolatedTable + `CREATE FUNCTION {s}_fn() RETURNS trigger LANGUAGE plpgsql SET search_path = public, pg_temp AS $$ BEGIN RETURN NEW; END $$;
				CREATE TRIGGER {s}_trigger BEFORE INSERT ON {s} FOR EACH ROW EXECUTE FUNCTION {s}_fn();`,
			leakFrom: "{s}_fn()"},
		{name: "AC-58/passes a trigger function that pins search_path",
			setup: isolatedTable + `CREATE FUNCTION {s}_fn() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, pg_temp AS $$ BEGIN RETURN NEW; END $$;
				CREATE TRIGGER {s}_trigger BEFORE INSERT ON {s} FOR EACH ROW EXECUTE FUNCTION {s}_fn();`},

		// A reviewed SECURITY DEFINER function must match its review exactly.
		{name: "AC-58/flags org_by_slug given another body",
			setup:    "CREATE OR REPLACE FUNCTION org_by_slug(p_slug text) RETURNS uuid LANGUAGE sql STABLE STRICT SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$ SELECT o.id FROM public.orgs o LIMIT 1 $$",
			leakFrom: "org_by_slug(text)"},
		{name: "AC-58/flags org_by_slug without its pinned search_path",
			setup:    "ALTER FUNCTION org_by_slug(text) RESET search_path",
			leakFrom: "org_by_slug(text)"},
		{name: "AC-58/flags org_by_slug with public first on its search_path",
			setup:    "ALTER FUNCTION org_by_slug(text) SET search_path = public, pg_catalog, pg_temp",
			leakFrom: "org_by_slug(text)"},
		{name: "AC-58/flags org_by_slug executable by PUBLIC",
			setup:    "GRANT EXECUTE ON FUNCTION org_by_slug(text) TO PUBLIC",
			leakFrom: "org_by_slug(text)"},
		{name: "AC-58/flags org_by_slug executable by another role",
			setup:    "CREATE ROLE {s}_role NOLOGIN; GRANT EXECUTE ON FUNCTION org_by_slug(text) TO {s}_role;",
			leakFrom: "org_by_slug(text)"},
		{name: "AC-58/flags org_by_slug owned by another role",
			setup:    "CREATE ROLE {s}_role NOLOGIN; ALTER FUNCTION org_by_slug(text) OWNER TO {s}_role;",
			leakFrom: "org_by_slug(text)"},
		{name: "AC-58/flags org_by_slug made VOLATILE",
			setup:    "ALTER FUNCTION org_by_slug(text) VOLATILE",
			leakFrom: "org_by_slug(text)"},
		{name: "AC-58/flags a reviewed SECURITY DEFINER function that does not exist",
			setup:    "SELECT 1",
			definers: reviewedWith("public.{s}(text)", definer{source: " SELECT 1 ", returns: "integer"}),
			leakFrom: "{s}(text)"},
		{name: "AC-58/passes a reviewed SECURITY DEFINER function that matches its review",
			setup: `CREATE FUNCTION {s}(p text) RETURNS integer LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$ SELECT 1 $$;
				REVOKE ALL ON FUNCTION {s}(text) FROM PUBLIC;
				GRANT EXECUTE ON FUNCTION {s}(text) TO {app};`,
			definers: reviewedWith("public.{s}(text)", definer{source: " SELECT 1 ", returns: "integer"})},
		{name: "AC-65/flags erase_audit_reasons, the definer reviewed to write, made STABLE",
			setup:    "ALTER FUNCTION erase_audit_reasons(uuid) STABLE",
			leakFrom: "erase_audit_reasons(uuid)"},
		{name: "AC-65/flags a definer reviewed to read made VOLATILE, so it could write",
			setup: `CREATE FUNCTION {s}(p text) RETURNS integer LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$ SELECT 1 $$;
				REVOKE ALL ON FUNCTION {s}(text) FROM PUBLIC;
				GRANT EXECUTE ON FUNCTION {s}(text) TO {app};`,
			definers: reviewedWith("public.{s}(text)", definer{source: " SELECT 1 ", returns: "integer"}),
			leakFrom: "{s}(text)"},
		{name: "AC-65/passes a definer reviewed to write that is VOLATILE",
			setup: `CREATE FUNCTION {s}(p text) RETURNS integer LANGUAGE sql VOLATILE SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$ SELECT 1 $$;
				REVOKE ALL ON FUNCTION {s}(text) FROM PUBLIC;
				GRANT EXECUTE ON FUNCTION {s}(text) TO {app};`,
			definers: reviewedWith("public.{s}(text)", definer{source: " SELECT 1 ", returns: "integer", writes: true})},

		// AC-50: the audit log stays append-only.
		{name: "AC-50/flags UPDATE on audit_events for the app role",
			setup:    "GRANT UPDATE ON audit_events TO {app}",
			leakFrom: "audit_events"},
		{name: "AC-50/flags UPDATE on a column of audit_events for the app role",
			setup:    "GRANT UPDATE (actor_name) ON audit_events TO {app}",
			leakFrom: "audit_events"},
		{name: "AC-50/flags DELETE on audit_events through a role the app role can SET ROLE to",
			setup: `CREATE ROLE {s}_role NOLOGIN;
				GRANT DELETE ON audit_events TO {s}_role;
				GRANT {s}_role TO {app} WITH INHERIT FALSE;`,
			leakFrom: "audit_events"},
		{name: "AC-50/flags an append-only table that does not exist",
			setup:      "SELECT 1",
			appendOnly: map[string]bool{"public.audit_events": true, "public.{s}": true},
			leakFrom:   "{s}"},
		{name: "AC-50/flags an append-only table without the triggers that refuse UPDATE, DELETE and TRUNCATE",
			setup:      appendOnlyTable,
			appendOnly: withScratch,
			leakFrom:   "{s}"},
		{name: "AC-50/flags an append-only table without a BEFORE TRUNCATE trigger",
			setup:      appendOnlyTable + rowTrigger,
			appendOnly: withScratch,
			leakFrom:   "{s}"},
		{name: "AC-50/flags an append-only table without a BEFORE UPDATE OR DELETE row trigger",
			setup:      appendOnlyTable + truncateTrigger,
			appendOnly: withScratch,
			leakFrom:   "{s}"},
		{name: "AC-50/flags an append-only table whose row trigger refuses UPDATE only",
			setup: appendOnlyTable + truncateTrigger + `
				CREATE TRIGGER {s}_ro BEFORE UPDATE ON {s} FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();`,
			appendOnly: withScratch,
			leakFrom:   "{s}"},
		{name: "AC-50/flags an append-only table whose UPDATE OR DELETE trigger fires per statement, not per row",
			setup: appendOnlyTable + truncateTrigger + `
				CREATE TRIGGER {s}_ro BEFORE UPDATE OR DELETE ON {s} FOR EACH STATEMENT EXECUTE FUNCTION audit_events_append_only();`,
			appendOnly: withScratch,
			leakFrom:   "{s}"},
		{name: "AC-50/flags an append-only table whose triggers fire AFTER",
			setup: appendOnlyTable + `
				CREATE TRIGGER {s}_ro AFTER UPDATE OR DELETE ON {s} FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();
				CREATE TRIGGER {s}_nt AFTER TRUNCATE ON {s} FOR EACH STATEMENT EXECUTE FUNCTION audit_events_append_only();`,
			appendOnly: withScratch,
			leakFrom:   "{s}"},
		{name: "AC-50/flags an append-only table whose row trigger is disabled",
			setup: appendOnlyTable + rowTrigger + truncateTrigger + `
				ALTER TABLE {s} DISABLE TRIGGER {s}_ro;`,
			appendOnly: withScratch,
			leakFrom:   "{s}"},
		{name: "AC-50/flags an append-only table whose TRUNCATE trigger is disabled",
			setup: appendOnlyTable + rowTrigger + truncateTrigger + `
				ALTER TABLE {s} DISABLE TRIGGER {s}_nt;`,
			appendOnly: withScratch,
			leakFrom:   "{s}"},
		{name: "AC-50/flags an append-only table whose triggers fire only in replica mode",
			setup: appendOnlyTable + rowTrigger + truncateTrigger + `
				ALTER TABLE {s} ENABLE REPLICA TRIGGER {s}_ro;
				ALTER TABLE {s} ENABLE REPLICA TRIGGER {s}_nt;`,
			appendOnly: withScratch,
			leakFrom:   "{s}"},
		{name: "AC-50/flags an append-only table whose row trigger has a WHEN condition",
			setup: appendOnlyTable + truncateTrigger + `
				CREATE TRIGGER {s}_ro BEFORE UPDATE OR DELETE ON {s} FOR EACH ROW WHEN (OLD.org_id IS NULL)
					EXECUTE FUNCTION audit_events_append_only();`,
			appendOnly: withScratch,
			leakFrom:   "{s}"},
		{name: "AC-50/flags an append-only table whose row trigger fires on UPDATE of one column only",
			setup: appendOnlyTable + truncateTrigger + `
				CREATE TRIGGER {s}_ro BEFORE UPDATE OF org_id OR DELETE ON {s} FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();`,
			appendOnly: withScratch,
			leakFrom:   "{s}"},
		{name: "AC-50/passes an append-only table no role the app role can become may change, with both triggers",
			setup:      appendOnlyTable + rowTrigger + truncateTrigger,
			appendOnly: withScratch},
		{name: "AC-50/passes an append-only table with separate BEFORE UPDATE and BEFORE DELETE row triggers",
			setup: appendOnlyTable + truncateTrigger + `
				CREATE TRIGGER {s}_ru BEFORE UPDATE ON {s} FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();
				CREATE TRIGGER {s}_rd BEFORE DELETE ON {s} FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();`,
			appendOnly: withScratch},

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
			expand := strings.NewReplacer("{s}", scratch, "{app}", pgx.Identifier{appRole}.Sanitize(), "{db}", database).Replace
			lists := realGuardLists
			if tc.orgs != nil {
				lists.orgs = expandKeys(tc.orgs, expand)
			}
			if tc.nonTenant != nil {
				lists.nonTenant = expandKeys(tc.nonTenant, expand)
			}
			if tc.reviewed != nil {
				lists.reviewed = expandKeys(tc.reviewed, expand)
			}
			if tc.reviewedKeys != nil {
				lists.reviewedKeys = expandKeys(tc.reviewedKeys, expand)
			}
			if tc.appendOnly != nil {
				lists.appendOnly = expandKeys(tc.appendOnly, expand)
			}
			if tc.definers != nil {
				lists.definers = map[string]definer{}
				for k, v := range tc.definers {
					lists.definers[expand(k)] = v
				}
			}

			err := rolledBack(t, admin, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, expand(tc.setup)); err != nil {
					return fmt.Errorf("setup: %w", err)
				}
				leaks, _ := guardLeaks(t, tx, appRole, lists)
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

// reviewedWith returns reviewedDefiners and the function key, reviewed as
// d: the real reviews, so that the migrations' own functions pass, and a
// scratch one.
func reviewedWith(key string, d definer) map[string]definer {
	out := maps.Clone(reviewedDefiners)
	out[key] = d
	return out
}
