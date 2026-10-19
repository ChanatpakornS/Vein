package db_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

func TestMigrateIsRepeatable(t *testing.T) {
	admin := testdb.Admin(t)
	ctx := context.Background()

	if err := db.Migrate(ctx, admin); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	var applied bool
	err := admin.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = '0001_tenancy')").Scan(&applied)
	if err != nil || !applied {
		t.Errorf("0001_tenancy recorded = %v, err %v", applied, err)
	}
}

func TestAC58InOrgScopesRowsToTheOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	orgA, orgB := newOrgID(t, pool), newOrgID(t, pool)
	for _, id := range []string{orgA, orgB} {
		testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", id)
			return err
		})
	}

	testdb.InOrg(t, pool, orgA, func(tx pgx.Tx) error {
		var visible []string
		rows, err := tx.Query(ctx, "SELECT id::text FROM orgs")
		if err != nil {
			return err
		}
		visible, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(visible) != 1 || visible[0] != orgA {
			t.Errorf("visible orgs = %v, want only %s", visible, orgA)
		}
		return nil
	})
}

func TestAC58OutsideInOrgNoTenantRowIsVisible(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	id := newOrgID(t, pool)
	testdb.InOrg(t, pool, id, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'Hospital')", id)
		return err
	})

	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM orgs").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("orgs visible without InOrg = %d, want 0", n)
	}
}

func TestAC58InOrgRejectsRowsForAnotherOrganisation(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	err := db.InOrg(ctx, pool, newOrgID(t, pool), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES (gen_random_uuid(), 'Other')")
		return err
	})
	// 42501 also means a missing privilege, so the message must name
	// row-level security too.
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" || !strings.Contains(pgErr.Message, "row-level security") {
		t.Errorf("insert for another org: error = %v, want row-level security violation (42501)", err)
	}
}

// nonTenantTables hold no organisation's data, so they need no tenant policy,
// and the app role must hold no privilege on them. Keys are schema.name.
// Review every entry.
var nonTenantTables = map[string]bool{"public.schema_migrations": true}

// reviewedRelations are the views, materialized views and foreign tables that
// a review has found to leak no organisation's rows, keyed schema.name. A
// view must also have security_invoker, or it reads tables as its owner,
// whom row-level security does not restrict. Empty: there are none yet.
var reviewedRelations = map[string]bool{}

// reviewedKeys are the unique indexes, primary keys and foreign keys on
// tenant tables that a review has found safe although they do not lead with
// the tenant column, keyed schema.table.name. A unique key without org_id
// tells one organisation, through a duplicate-key error, what another holds,
// and a foreign key without it can point into another organisation.
var reviewedKeys = map[string]bool{
	// A slug is a public address, unique across organisations, that only an
	// operator sets (migration 0006).
	"public.orgs.orgs_slug_unique": true,
}

// definer is the reviewed definition of a SECURITY DEFINER function.
type definer struct {
	source  string // the body, exactly as pg_proc.prosrc holds it
	returns string // the result type, as format_type writes it
	// writes is a function reviewed to change rows, which PostgreSQL lets
	// only a VOLATILE function do; every other one is STABLE.
	writes bool
}

// reviewedDefiners are the SECURITY DEFINER functions a review has found to
// show no more than their purpose needs, keyed schema.name(argument types).
// Such a function runs as its owner, whom row-level security does not
// restrict, so the guard pins every part of it: its body and result type,
// which may not be a set; LANGUAGE sql and STABLE, or VOLATILE for the
// one reviewed to write (definer.writes); search_path set to
// exactly pg_catalog, pg_temp, and no other setting, so only its
// schema-qualified names reach tables; the owner of public.orgs as its
// owner; and EXECUTE granted to the app role alone. Changing a body means
// changing its entry here, in the same review.
var reviewedDefiners = map[string]definer{
	// The organisation for a subdomain, before anyone signs in; only its ID
	// (migration 0006).
	"public.org_by_slug(text)": {source: " SELECT o.id FROM public.orgs o WHERE o.slug = p_slug ", returns: "uuid"},
	// The organisations with a listing due to expire, for the cutoff
	// sweep; only their IDs, in an array, not a set (migration 0020).
	"public.orgs_with_due_listings(timestamp with time zone)": {
		source: " SELECT coalesce(array_agg(DISTINCT l.org_id), '{}') FROM public.listings l JOIN public.shifts s ON s.org_id = " +
			"l.org_id AND s.id = l.shift_id JOIN public.orgs o ON o.id = l.org_id WHERE l.state IN ('open', 'pending') AND " +
			"s.starts_at - make_interval(hours => o.trade_cutoff_hours) <= p_now ",
		returns: "uuid[]"},
	// The organisations with a notice to push, a listing to remind about
	// or a digest due, for the notifier; only their IDs, in an array. A
	// subscription in a zone PostgreSQL does not know, or in localtime or
	// posixrules, is due once a UTC day, so the notifier warns about the
	// zone (migrations 0021, 0027).
	"public.orgs_with_notice_work(timestamp with time zone)": {
		source: " SELECT coalesce(array_agg(DISTINCT w.org_id), '{}') FROM (SELECT n.org_id FROM public.notifications n WHERE " +
			"n.push_state IN ('pending', 'sending') AND coalesce(n.push_after, '-infinity') <= p_now UNION ALL SELECT " +
			"l.org_id FROM public.listings l JOIN public.shifts s ON s.org_id = l.org_id AND s.id = l.shift_id JOIN " +
			"public.orgs o ON o.id = l.org_id WHERE l.state IN ('open', 'pending') AND l.reminded_at IS NULL AND " +
			"s.starts_at - make_interval(hours => o.trade_cutoff_hours + 12) <= p_now AND s.starts_at - " +
			"make_interval(hours => o.trade_cutoff_hours) > p_now AND (l.state = 'pending' OR EXISTS (SELECT 1 FROM " +
			"public.trade_requests r WHERE r.org_id = l.org_id AND r.listing_id = l.id AND r.state = 'active')) UNION ALL " +
			"SELECT d.org_id FROM public.digest_subscriptions d JOIN public.orgs o ON o.id = d.org_id WHERE CASE WHEN o.time_zone " +
			"NOT IN ('localtime', 'posixrules') AND o.time_zone IN (SELECT z.name FROM pg_catalog.pg_timezone_names z) THEN " +
			"(p_now AT TIME ZONE o.time_zone)::time >= d.send_at AND (d.last_sent_on IS NULL OR d.last_sent_on < " +
			"(p_now AT TIME ZONE o.time_zone)::date) ELSE d.last_sent_on IS NULL OR d.last_sent_on < (p_now AT TIME ZONE " +
			"'UTC')::date END) w ",
		returns: "uuid[]"},
	// orgs_with_lapsed_people: the organisations with someone deactivated
	// a year ago and not yet erased, for the anonymiser; only their IDs, in
	// an array (migration 0022).
	"public.orgs_with_lapsed_people(timestamp with time zone)": {
		source: " SELECT coalesce(array_agg(DISTINCT p.org_id), '{}') FROM public.persons p WHERE NOT p.active AND " +
			"p.erased_at IS NULL AND p.deactivated_at <= p_before ",
		returns: "uuid[]"},
	// erase_audit_reasons: marks the free-text reasons in the audit events
	// an erased person made as "(erased)", in the organisation the
	// transaction is scoped to, and returns how many; the one definer that
	// writes, and audit_events_append_only lets it change nothing else
	// (migration 0025, AC-65).
	"public.erase_audit_reasons(uuid)": {
		source: " WITH e AS (UPDATE public.audit_events a SET after = jsonb_set(a.after, '{reason}', '\"(erased)\"') WHERE " +
			"a.org_id = public.current_org_id() AND a.actor_person_id = p_person AND a.action IN ('listing.released', " +
			"'listing.approved', 'listing.rejected', 'shift.reassigned') AND a.after ->> 'reason' <> '(erased)' AND EXISTS " +
			"(SELECT 1 FROM public.persons p WHERE p.org_id = a.org_id AND p.id = p_person AND p.erased_at IS NOT NULL) " +
			"RETURNING 1) SELECT count(*)::integer FROM e ",
		returns: "integer", writes: true},
	// orgs_with_expired_sign_ins: the organisations with a session or a
	// LINE link request that expired before p_before, for the anonymiser's
	// round to clear; only their IDs, in an array (migration 0028, AC-67).
	"public.orgs_with_expired_sign_ins(timestamp with time zone)": {
		source: " SELECT coalesce(array_agg(DISTINCT w.org_id), '{}') FROM (SELECT s.org_id FROM public.sessions s WHERE " +
			"s.expires_at < p_before UNION ALL SELECT r.org_id FROM public.line_link_requests r WHERE r.expires_at < " +
			"p_before) w ",
		returns: "uuid[]"},
}

// appendOnlyTables are the tenant tables whose rows are never changed or
// deleted, keyed schema.name. The app role, and every role it can become,
// may hold neither UPDATE, on the table or any column, nor DELETE on them,
// and enabled BEFORE triggers must refuse UPDATE, DELETE and TRUNCATE from
// every role.
var appendOnlyTables = map[string]bool{
	"public.audit_events": true, // AC-50, migration 0008
}

// organisationTables are the tables whose tenant column is id, not org_id,
// keyed schema.name: each row is an organisation.
var organisationTables = map[string]bool{"public.orgs": true}

// guardLists are what guardLeaks takes as given: the reviewed exceptions,
// and the organisations tables. A guard case may list a scratch table among
// the organisations tables, so that it need not change the shared orgs.
type guardLists struct {
	nonTenant, reviewed, reviewedKeys, appendOnly, orgs map[string]bool
	definers                                            map[string]definer
}

// realGuardLists are the lists above, which the real guard uses.
var realGuardLists = guardLists{nonTenant: nonTenantTables, reviewed: reviewedRelations, reviewedKeys: reviewedKeys,
	appendOnly: appendOnlyTables, orgs: organisationTables, definers: reviewedDefiners}

// AC-58: a table without row-level security would show every organisation's
// rows, so every table the migrations create must carry the tenant policy.
// A view, materialized view, foreign table, rewrite rule or SECURITY DEFINER
// function can also bypass it, so none may exist without review, and a
// reviewed SECURITY DEFINER function must match its review exactly. The guard
// runs in one transaction, so every catalog query sees one search_path and
// one snapshot.
func TestAC58EveryTableHasTheTenantPolicy(t *testing.T) {
	admin := testdb.Admin(t)
	appRole := currentUser(t, testdb.New(t))
	err := rolledBack(t, admin, func(tx pgx.Tx) error {
		leaks, tenantTables := guardLeaks(t, tx, appRole, realGuardLists)
		for _, leak := range leaks {
			t.Error(leak)
		}
		if tenantTables == 0 {
			t.Error("no tenant tables found; did the migrations run?")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// catalog is a pool or transaction to read the system catalogs through.
type catalog interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// ownSchemas selects the schemas the database's own objects live in: every
// schema except pg_catalog, information_schema and the other system schemas,
// whose names start with pg_ (reserved: no user can create one), such as
// pg_toast and each session's pg_temp_N.
const ownSchemas = `n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname !~ '^pg_'`

// appRoles selects, as m, every role the app role ($1) is a member of, with
// or without inheritance, and itself: it can SET ROLE to most of them (not
// one granted WITH SET FALSE, which whoever administers the role can change
// without the app role reconnecting). has_table_privilege counts PUBLIC's
// grants for each.
const appRoles = `SELECT m.oid FROM pg_roles m WHERE pg_has_role($1::name, m.oid, 'MEMBER')`

// pinnedSearchPath is the search_path every trigger function sets: the
// system catalog first and the session's temporary schema last, so no
// temporary object stands in for one the function names.
const pinnedSearchPath = "search_path=pg_catalog, pg_temp"

// currentOrgIDSource is the body migration 0001 gives public.current_org_id().
const currentOrgIDSource = " SELECT NULLIF(current_setting('app.org_id', true), '')::uuid "

// policyCommands names the commands pg_policy.polcmd stands for.
var policyCommands = map[string]string{"*": "ALL", "r": "SELECT", "a": "INSERT", "w": "UPDATE", "d": "DELETE"}

// tenantLeaks is guardLeaks with the real reviewedKeys, appendOnlyTables,
// reviewedDefiners and organisations tables, for the cases that replace only
// the other two allowlists.
func tenantLeaks(t *testing.T, q catalog, appRole string, nonTenant, reviewed map[string]bool) (leaks []string, tenantTables int) {
	t.Helper()
	return guardLeaks(t, q, appRole, guardLists{nonTenant: nonTenant, reviewed: reviewed, reviewedKeys: reviewedKeys,
		appendOnly: appendOnlyTables, orgs: organisationTables, definers: reviewedDefiners})
}

// guardLeaks returns each way the objects in the database's own schemas (see
// ownSchemas) could show one organisation's rows to another, and the number
// of tenant tables it checked. appRole is the role the server connects as;
// lists holds the reviewed exceptions and the organisations tables.
//
// A tenant table needs row-level security on and a permissive
// tenant_isolation policy for all commands whose USING and WITH CHECK both
// compare the tenant column (org_id; for an organisations table, id) with
// current_org_id().
// Any other permissive policy is ORed with it, so none may exist; restrictive
// ones are ANDed with it and may. No role the app role can act as may hold
// TRUNCATE, REFERENCES or TRIGGER on a tenant table, because row-level
// security restricts none of them, or any privilege on a non-tenant table.
// Every unique index and primary key of a tenant table leads with the tenant
// column, and every foreign key pairs it with the tenant column of the table
// it references, unless reviewed. No role the app role can act as may update
// or delete the rows of an append-only table (see appendOnlyTables), on the
// table or any column, and each has enabled BEFORE triggers that refuse
// UPDATE and DELETE of every row and TRUNCATE. No relation of any kind has a rewrite rule
// other than a view's own SELECT rule, because a rule's actions run as the
// relation's owner. A view, materialized view or foreign table is a leak
// unless reviewed, and a reviewed view needs security_invoker.
// public.current_org_id() must be the function migration 0001 made. A
// SECURITY DEFINER function runs as its owner, whom row-level security does
// not restrict, so none may exist unless reviewed, and a reviewed one must
// match its review exactly (see reviewedDefiners). Every trigger function
// pins its search_path. No role the app role can act as may hold CREATE on, or own,
// any schema but pg_toast and the temporary ones (pg_catalog and
// information_schema included), or hold CREATE on the database, so the app
// role can create nothing outside pg_temp, where no function or operator is
// found unqualified: none of its own can stand ahead of pg_catalog's on a
// search_path that names pg_catalog later, and no schema named after it
// ahead of public on the default "$user", public.
func guardLeaks(t *testing.T, q catalog, appRole string, lists guardLists) (leaks []string, tenantTables int) {
	t.Helper()
	ctx := context.Background()
	// collect returns the one text column sql selects.
	collect := func(sql string, args ...any) []string {
		t.Helper()
		rows, err := q.Query(ctx, sql, args...)
		if err != nil {
			t.Fatal(err)
		}
		found, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return found
	}

	// pg_get_expr writes current_org_id() without its schema only while
	// search_path finds that very function, and the regprocedure output
	// follows the same rule, so in one session the two agree exactly when a
	// policy calls public.current_org_id().
	currentOrgID := collect("SELECT coalesce(to_regprocedure('public.current_org_id()')::text, '')")[0]
	if currentOrgID == "" {
		leaks = append(leaks, "function public.current_org_id() does not exist, so no tenant policy can be correct")
	}

	// current_org_id() is what every policy compares with, so it must be the
	// function 0001 made: the same body, STABLE (an IMMUTABLE one may be
	// folded into a cached plan and answer for another organisation), SQL,
	// SECURITY INVOKER, with no settings, owned by the owner of orgs.
	leaks = append(leaks, collect(`
		SELECT format('function public.current_org_id() differs from migration 0001: %s', d)
		FROM pg_proc p
		JOIN pg_language l ON l.oid = p.prolang
		CROSS JOIN LATERAL unnest(ARRAY[
		    CASE WHEN p.prosrc <> $1 THEN format('body %L', p.prosrc) END,
		    CASE WHEN p.provolatile <> 's' THEN format('volatility %L, want STABLE', p.provolatile) END,
		    CASE WHEN p.prosecdef THEN 'SECURITY DEFINER' END,
		    CASE WHEN l.lanname <> 'sql' THEN format('language %s', l.lanname) END,
		    CASE WHEN p.prorettype <> 'uuid'::regtype THEN format('returns %s', p.prorettype::regtype) END,
		    CASE WHEN p.proconfig IS NOT NULL THEN format('settings %s', p.proconfig) END,
		    CASE WHEN p.proowner IS DISTINCT FROM (SELECT relowner FROM pg_class WHERE oid = to_regclass('public.orgs'))
		         THEN format('owner %s, want the owner of orgs', pg_get_userbyid(p.proowner)) END
		]) AS d
		WHERE p.oid = to_regprocedure('public.current_org_id()') AND d IS NOT NULL
		ORDER BY 1`, currentOrgIDSource)...)

	rows, err := q.Query(ctx, `
		SELECT n.nspname || '.' || c.relname, c.relkind::text, c.relrowsecurity,
		       p.oid IS NOT NULL, coalesce(p.polcmd::text, ''), coalesce(p.polpermissive, false),
		       coalesce(pg_get_expr(p.polqual, p.polrelid), ''), coalesce(pg_get_expr(p.polwithcheck, p.polrelid), ''),
		       ARRAY(SELECT o.polname::text FROM pg_policy o
		             WHERE o.polrelid = c.oid AND o.polpermissive AND o.polname <> 'tenant_isolation'
		             ORDER BY 1),
		       EXISTS (SELECT 1 FROM (`+appRoles+`) m
		               WHERE has_table_privilege(m.oid, c.oid, 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER')
		                  OR has_any_column_privilege(m.oid, c.oid, 'SELECT, INSERT, UPDATE, REFERENCES')),
		       ARRAY(SELECT priv FROM unnest(ARRAY['TRUNCATE', 'REFERENCES', 'TRIGGER']) AS priv
		             WHERE EXISTS (SELECT 1 FROM (`+appRoles+`) m
		                           WHERE CASE priv WHEN 'REFERENCES' THEN has_any_column_privilege(m.oid, c.oid, priv)
		                                           ELSE has_table_privilege(m.oid, c.oid, priv) END)),
		       coalesce((SELECT o.option_value::boolean FROM pg_options_to_table(c.reloptions) o
		                 WHERE o.option_name = 'security_invoker'), false)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		LEFT JOIN pg_policy p ON p.polrelid = c.oid AND p.polname = 'tenant_isolation'
		WHERE `+ownSchemas+` AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
		ORDER BY 1`, appRole)
	if err != nil {
		t.Fatal(err)
	}
	type relation struct {
		name, kind             string
		rls, hasPolicy         bool
		command                string
		permissive             bool
		using, check           string
		otherPermissive        []string
		appHasAccess           bool
		unrestrictedPrivileges []string
		securityInvoker        bool
	}
	relations, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (relation, error) {
		var r relation
		err := row.Scan(&r.name, &r.kind, &r.rls, &r.hasPolicy, &r.command, &r.permissive, &r.using, &r.check,
			&r.otherPermissive, &r.appHasAccess, &r.unrestrictedPrivileges, &r.securityInvoker)
		return r, err
	})
	if err != nil {
		t.Fatal(err)
	}

	kinds := map[string]string{"v": "view", "m": "materialized view", "f": "foreign table"}
	seen := map[string]bool{}
	for _, r := range relations {
		seen[r.name] = true
		switch {
		case kinds[r.kind] != "":
			switch {
			case !lists.reviewed[r.name]:
				leaks = append(leaks, fmt.Sprintf("%s %s is not in reviewedRelations; it may show every organisation's rows",
					kinds[r.kind], r.name))
			case r.kind == "v" && !r.securityInvoker:
				leaks = append(leaks, fmt.Sprintf("view %s lacks security_invoker, so it reads tables as its owner, bypassing row-level security",
					r.name))
			}
		case lists.nonTenant[r.name]:
			if r.appHasAccess {
				leaks = append(leaks, fmt.Sprintf("non-tenant table %s: role %s, or a role it can become, holds a privilege on it; want none", r.name, appRole))
			}
		default:
			tenantTables++
			column := "org_id"
			if lists.orgs[r.name] {
				column = "id"
			}
			want := fmt.Sprintf("(%s = %s)", column, currentOrgID)
			if !r.rls {
				leaks = append(leaks, fmt.Sprintf("table %s: row-level security is off; want it on", r.name))
			}
			if !r.hasPolicy {
				leaks = append(leaks, fmt.Sprintf("table %s has no tenant_isolation policy", r.name))
			}
			if r.hasPolicy && (!r.permissive || r.command != "*" || r.using != want || r.check != want) {
				kind := "PERMISSIVE"
				if !r.permissive {
					kind = "RESTRICTIVE"
				}
				leaks = append(leaks, fmt.Sprintf("table %s: policy tenant_isolation is AS %s FOR %s USING %q WITH CHECK %q; "+
					"want AS PERMISSIVE FOR ALL USING %q WITH CHECK %q",
					r.name, kind, policyCommands[r.command], r.using, r.check, want, want))
			}
			for _, policy := range r.otherPermissive {
				leaks = append(leaks, fmt.Sprintf("table %s: permissive policy %s is ORed with tenant_isolation, so it may show "+
					"other organisations' rows; drop it or make it AS RESTRICTIVE", r.name, policy))
			}
			if len(r.unrestrictedPrivileges) > 0 {
				leaks = append(leaks, fmt.Sprintf("table %s: role %s, or a role it can become, holds %s, which row-level security does not restrict; want none",
					r.name, appRole, strings.Join(r.unrestrictedPrivileges, ", ")))
			}
		}
	}

	// tenantTable selects, as c in n, a regular or partitioned table in an
	// own schema that is not on the non-tenant allowlist ($1); tenantColumn
	// is its tenant column's name, id for an organisations table ($2), and
	// referencedColumn the tenant column of the table foreign key con
	// references.
	const tenantColumn = `CASE WHEN n.nspname || '.' || c.relname = ANY ($2) THEN 'id' ELSE 'org_id' END`
	const referencedColumn = `CASE WHEN (SELECT rn.nspname || '.' || rc.relname FROM pg_class rc
	                                     JOIN pg_namespace rn ON rn.oid = rc.relnamespace
	                                     WHERE rc.oid = con.confrelid) = ANY ($2)
	                               THEN 'id' ELSE 'org_id' END`
	const tenantTable = `c.relkind IN ('r', 'p') AND ` + ownSchemas + ` AND NOT (n.nspname || '.' || c.relname = ANY ($1))`

	// Keys: a unique index (primary keys and unique constraints have one)
	// leads with the tenant column, and a foreign key pairs the tenant column
	// with the referenced table's tenant column.
	for _, key := range collect(`
		SELECT n.nspname || '.' || c.relname || '.' || i.relname
		FROM pg_index x
		JOIN pg_class i ON i.oid = x.indexrelid
		JOIN pg_class c ON c.oid = x.indrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE `+tenantTable+` AND x.indisunique
		  AND (x.indkey[0] = 0 OR (SELECT a.attname FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attnum = x.indkey[0]) <> `+tenantColumn+`)
		UNION ALL
		SELECT n.nspname || '.' || c.relname || '.' || con.conname
		FROM pg_constraint con
		JOIN pg_class c ON c.oid = con.conrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE `+tenantTable+` AND con.contype = 'f'
		  AND NOT EXISTS (
		      SELECT 1 FROM unnest(con.conkey, con.confkey) AS k(col, ref)
		      WHERE (SELECT a.attname FROM pg_attribute a WHERE a.attrelid = con.conrelid AND a.attnum = k.col) = `+tenantColumn+`
		        AND (SELECT a.attname FROM pg_attribute a WHERE a.attrelid = con.confrelid AND a.attnum = k.ref) = `+referencedColumn+`)
		ORDER BY 1`, listed(lists.nonTenant), listed(lists.orgs)) {
		seen[key] = true
		if !lists.reviewedKeys[key] {
			leaks = append(leaks, fmt.Sprintf("key %s does not lead with, or carry, the tenant column, so it may reach or reveal "+
				"another organisation's rows; add org_id or list it in reviewedKeys", key))
		}
	}

	// Append-only tables: no role the app role can act as may update, on
	// the table or any column, or delete their rows.
	for _, table := range collect(`
		SELECT n.nspname || '.' || c.relname
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p') AND n.nspname || '.' || c.relname = ANY ($2)
		  AND EXISTS (SELECT 1 FROM (`+appRoles+`) m
		              WHERE has_table_privilege(m.oid, c.oid, 'UPDATE, DELETE')
		                 OR has_any_column_privilege(m.oid, c.oid, 'UPDATE'))
		ORDER BY 1`, appRole, listed(lists.appendOnly)) {
		leaks = append(leaks, fmt.Sprintf("append-only table %s: role %s, or a role it can become, may update or delete its rows; want neither",
			table, appRole))
	}

	// And triggers refuse every role, the owner included: for UPDATE and for
	// DELETE an enabled BEFORE row trigger, and for TRUNCATE an enabled
	// BEFORE trigger, each firing on every row or statement: no WHEN
	// condition and no UPDATE OF columns. Enabled means in the normal
	// (origin) session mode: ENABLE or ENABLE ALWAYS, not REPLICA.
	// pg_trigger.tgtype bits: 1 row, 2 before, 8 delete, 16 update,
	// 32 truncate, 64 instead of.
	for _, missing := range collect(`
		SELECT format('%s.%s has no enabled, unconditional BEFORE %s trigger', n.nspname, c.relname, e.name)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		CROSS JOIN (VALUES ('UPDATE row', 16, 1), ('DELETE row', 8, 1), ('TRUNCATE', 32, 0)) AS e(name, bit, row)
		WHERE c.relkind IN ('r', 'p') AND n.nspname || '.' || c.relname = ANY ($1)
		  AND NOT EXISTS (
		      SELECT 1 FROM pg_trigger tg
		      WHERE tg.tgrelid = c.oid AND NOT tg.tgisinternal AND tg.tgenabled IN ('O', 'A')
		        AND tg.tgtype & e.bit <> 0 AND tg.tgtype & 1 = e.row AND tg.tgtype & 2 <> 0 AND tg.tgtype & 64 = 0
		        AND tg.tgqual IS NULL AND cardinality(tg.tgattr::int2[]) = 0)
		ORDER BY 1`, listed(lists.appendOnly)) {
		leaks = append(leaks, fmt.Sprintf("append-only table %s, so a role that may change rows, the owner among them, can; "+
			"want the triggers migration 0008 gives audit_events", missing))
	}

	// A view's own rule is its ON SELECT rule (ev_type 1), which the view
	// checks above cover. Every other rule, on a relation of any kind, runs
	// its actions as the relation's owner: on a view, even one with
	// security_invoker, which only governs the view's own query.
	for _, rule := range collect(`
		SELECT n.nspname || '.' || c.relname || ' rule ' || r.rulename
		FROM pg_rewrite r
		JOIN pg_class c ON c.oid = r.ev_class
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE ` + ownSchemas + ` AND r.ev_type <> '1'
		ORDER BY 1`) {
		leaks = append(leaks, fmt.Sprintf("relation %s: a rewrite rule's actions run as the relation's owner, bypassing row-level security", rule))
	}

	for _, allowlist := range []struct {
		name  string
		names map[string]bool
	}{{"nonTenantTables", lists.nonTenant}, {"reviewedRelations", lists.reviewed}, {"reviewedKeys", lists.reviewedKeys},
		{"appendOnlyTables", lists.appendOnly}} {
		for name := range allowlist.names {
			if !seen[name] {
				leaks = append(leaks, fmt.Sprintf("%s lists %s, which does not exist or needs no review; remove it",
					allowlist.name, name))
			}
		}
	}

	leaks = append(leaks, definerLeaks(t, q, appRole, lists.definers)...)

	for _, fn := range collect(`
		SELECT DISTINCT p.oid::regprocedure::text
		FROM pg_trigger tg
		JOIN pg_class c ON c.oid = tg.tgrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_proc p ON p.oid = tg.tgfoid
		WHERE `+ownSchemas+` AND NOT tg.tgisinternal
		  AND (p.proconfig IS NULL OR NOT ($1 = ANY (p.proconfig)))
		ORDER BY 1`, pinnedSearchPath) {
		leaks = append(leaks, fmt.Sprintf("trigger function %s does not set %s, so a session's temporary objects may stand in for those it names",
			fn, pinnedSearchPath))
	}

	// has_schema_privilege and has_database_privilege count ownership and
	// PUBLIC's grants. TEMPORARY on the database creates only in pg_temp.
	// Every schema counts, pg_catalog and information_schema included, as
	// either may be on a search_path, except pg_toast and the temporary
	// schemas (pg_toast_temp_N among them).
	for _, where := range collect(`
		SELECT 'schema ' || n.nspname
		FROM pg_namespace n
		WHERE n.nspname !~ '^pg_(toast|temp)'
		  AND EXISTS (SELECT 1 FROM (`+appRoles+`) m WHERE has_schema_privilege(m.oid, n.oid, 'CREATE'))
		UNION ALL
		SELECT 'database ' || current_database()
		WHERE EXISTS (SELECT 1 FROM (`+appRoles+`) m WHERE has_database_privilege(m.oid, current_database(), 'CREATE'))
		ORDER BY 1`, appRole) {
		leaks = append(leaks, fmt.Sprintf("%s: role %s, or a role it is a member of, holds CREATE on it, so it could create a function "+
			"or operator that a search_path finds ahead of pg_catalog's; want none", where, appRole))
	}
	return leaks, tenantTables
}

// definerLeaks returns each SECURITY DEFINER function in the database's own
// schemas that is not in reviewed, each part of a reviewed one that differs
// from its review (see reviewedDefiners), and each entry of reviewed that
// names no SECURITY DEFINER function.
func definerLeaks(t *testing.T, q catalog, appRole string, reviewed map[string]definer) (leaks []string) {
	t.Helper()
	rows, err := q.Query(context.Background(), `
		SELECT n.nspname || '.' || p.proname || '(' || oidvectortypes(p.proargtypes) || ')',
		       p.prosrc, format_type(p.prorettype, NULL), p.proretset, l.lanname, p.provolatile::text,
		       coalesce(p.proconfig, '{}'),
		       p.proowner IS NOT DISTINCT FROM (SELECT relowner FROM pg_class WHERE oid = to_regclass('public.orgs')),
		       ARRAY(SELECT CASE WHEN a.grantee = 0 THEN 'PUBLIC' ELSE pg_get_userbyid(a.grantee)::text END
		             FROM aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
		             WHERE a.privilege_type = 'EXECUTE' AND a.grantee <> p.proowner
		             ORDER BY 1)
		FROM pg_proc p
		JOIN pg_namespace n ON n.oid = p.pronamespace
		JOIN pg_language l ON l.oid = p.prolang
		WHERE `+ownSchemas+` AND p.prosecdef
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	type definerRow struct {
		key, source, returns string
		returnsSet           bool
		language, volatility string
		config               []string
		ownedByOrgsOwner     bool
		executors            []string
	}
	definers, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (definerRow, error) {
		var d definerRow
		err := row.Scan(&d.key, &d.source, &d.returns, &d.returnsSet, &d.language, &d.volatility,
			&d.config, &d.ownedByOrgsOwner, &d.executors)
		return d, err
	})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, d := range definers {
		seen[d.key] = true
		want, ok := reviewed[d.key]
		if !ok {
			leaks = append(leaks, fmt.Sprintf("function %s is SECURITY DEFINER, so it runs as its owner, bypassing row-level security; "+
				"make it SECURITY INVOKER or review it into reviewedDefiners", d.key))
			continue
		}
		var diffs []string
		if d.source != want.source {
			diffs = append(diffs, fmt.Sprintf("body %q, reviewed %q", d.source, want.source))
		}
		if d.returns != want.returns || d.returnsSet {
			diffs = append(diffs, fmt.Sprintf("returns %s (set: %v), reviewed %s", d.returns, d.returnsSet, want.returns))
		}
		volatility, volatile := "s", "STABLE"
		if want.writes {
			volatility, volatile = "v", "VOLATILE"
		}
		if d.language != "sql" || d.volatility != volatility {
			diffs = append(diffs, fmt.Sprintf("language %s, volatility %s; want sql, %s", d.language, d.volatility, volatile))
		}
		if len(d.config) != 1 || d.config[0] != pinnedSearchPath {
			diffs = append(diffs, fmt.Sprintf("settings %q; want exactly %q", d.config, pinnedSearchPath))
		}
		if !d.ownedByOrgsOwner {
			diffs = append(diffs, "owner is not the owner of public.orgs")
		}
		if len(d.executors) != 1 || d.executors[0] != appRole {
			diffs = append(diffs, fmt.Sprintf("EXECUTE granted to %q; want only %s", d.executors, appRole))
		}
		for _, diff := range diffs {
			leaks = append(leaks, fmt.Sprintf("SECURITY DEFINER function %s differs from its review: %s", d.key, diff))
		}
	}
	for key := range reviewed {
		if !seen[key] {
			leaks = append(leaks, fmt.Sprintf("reviewedDefiners lists %s, which does not exist or is not SECURITY DEFINER; remove it", key))
		}
	}
	return leaks
}

// listed returns the names m lists, never as a nil slice: pgx sends nil as
// NULL, and x = ANY (NULL) is NULL for every x, so NOT of it would match
// nothing.
func listed(m map[string]bool) []string {
	return slices.AppendSeq(make([]string, 0, len(m)), maps.Keys(m))
}

// newOrgID returns a fresh organisation ID with no row behind it. It is
// testdb.NewID under the name this package's tests, the acceptance tests
// among them, call it by.
var newOrgID = testdb.NewID
