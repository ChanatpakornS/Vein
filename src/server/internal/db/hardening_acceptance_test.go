package db_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013): InOrg takes only an AppPool, which only OpenApp and
// OpenAppConfig make after checking that row-level security restricts the
// role, so a tenant transaction never runs as a role it does not restrict.
// The check looks at one connection, so every connection the pool opens
// later must be the checked role's too.
func TestAC58AnAppPoolOnlyEverConnectsAsTheCheckedRole(t *testing.T) {
	admin := testdb.Admin(t)
	app := testdb.New(t)
	ctx := context.Background()

	t.Run("AC-58/a config the caller changes after OpenAppConfig does not open the pool's later connections as another role", func(t *testing.T) {
		cfg := app.Config()
		cfg.MaxConns = 2
		pool, err := db.OpenAppConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		appRole := currentUser(t, pool)

		// The caller goes on to reuse its config for the schema owner's
		// pool, as a program that parses one URL for two pools might.
		owner := admin.Config().ConnConfig
		cfg.ConnConfig.User, cfg.ConnConfig.Password = owner.User, owner.Password

		// Hold the connection the checks ran on, so InOrg needs a new one.
		held, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer held.Release()
		var heldPID int32
		if err := held.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&heldPID); err != nil {
			t.Fatal(err)
		}

		var role string
		var super, bypass bool
		var pid int32
		err = db.InOrg(ctx, pool, testdb.NewID(t, app), func(tx pgx.Tx) error {
			return tx.QueryRow(ctx,
				"SELECT current_user::text, rolsuper, rolbypassrls, pg_backend_pid() FROM pg_roles WHERE rolname = current_user",
			).Scan(&role, &super, &bypass, &pid)
		})
		if err != nil {
			t.Fatal(err)
		}
		if pid == heldPID {
			t.Fatalf("premise: InOrg ran on the held connection (backend %d), want a new one", pid)
		}
		if role != appRole || super || bypass {
			t.Errorf("InOrg on the AppPool ran as %q (superuser %v, BYPASSRLS %v), want only %q, the role OpenAppConfig checked",
				role, super, bypass, appRole)
		}
	})

	t.Run("AC-58/InOrg on the zero AppPool, which no check made, runs nothing", func(t *testing.T) {
		orgID := testdb.NewID(t, app)
		ran := false
		func() {
			// The zero AppPool has no pool: a panic or an error is fine, as
			// long as fn never runs.
			defer func() { _ = recover() }()
			var zero db.AppPool
			_ = db.InOrg(ctx, &zero, orgID, func(pgx.Tx) error { ran = true; return nil })
		}()
		if ran {
			t.Error("InOrg ran fn on the zero AppPool")
		}
	})
}

// AC-58 (VEIN-013): OpenApp refuses a role that owns a table with row-level
// security, forced or not, and not only one that can SET ROLE to its owner.
func TestAC58OpenAppRefusesARoleThatItselfOwnsAForcedTable(t *testing.T) {
	admin := testdb.Admin(t)
	app := testdb.New(t)
	ctx := context.Background()
	adminURL := parseURL(t, admin.Config().ConnString())

	t.Run("AC-58/refuses a login role that itself owns a table that forces row-level security", func(t *testing.T) {
		// The role owns a table in the scratch database, so it is made first
		// and dropped after the database: cleanup runs last-in, first-out.
		role, roleURL := scratchLoginRole(t, admin, adminURL, "")
		scratchAdmin, scratchURL := scratchDatabase(t, admin, adminURL)
		if _, err := scratchAdmin.Exec(ctx, `
			CREATE TABLE tenant_scratch (org_id uuid NOT NULL);
			ALTER TABLE tenant_scratch ENABLE ROW LEVEL SECURITY;
			ALTER TABLE tenant_scratch FORCE ROW LEVEL SECURITY;
			CREATE POLICY tenant_isolation ON tenant_scratch USING (true);
			ALTER TABLE tenant_scratch OWNER TO `+role); err != nil {
			t.Fatal(err)
		}
		ownerURL := parseURL(t, roleURL)
		ownerURL.Path = scratchURL.Path

		// The premise: the app role, which owns nothing there, is accepted.
		appURL := parseURL(t, app.Config().ConnString())
		appURL.Path = scratchURL.Path
		pool, err := db.OpenApp(ctx, appURL.String())
		if err != nil {
			t.Fatalf("premise: OpenApp as the app role on the scratch database: %v", err)
		}
		pool.Close()

		expectRefused(t, ownerURL.String(), fmt.Sprintf("role %q owns a table with row-level security", role))
	})
}

// AC-58 (VEIN-013): the guard tests of the earlier rounds call tenantLeaks,
// so tenantLeaks must run the hardened guard: each check VEIN-013 adds flags
// its leak through it too. And current_org_id() must match migration 0001 in
// volatility and security, not only in body and owner.
func TestAC58TenantLeaksRunsTheHardenedGuard(t *testing.T) {
	admin := testdb.Admin(t)
	appRole := currentUser(t, testdb.New(t))
	ctx := context.Background()

	// In setup, {s} is a scratch name and {app} the app role.
	const isolatedTable = `CREATE TABLE {s} (org_id uuid NOT NULL DEFAULT current_org_id());
		ALTER TABLE {s} ENABLE ROW LEVEL SECURITY;
		CREATE POLICY tenant_isolation ON {s} USING (org_id = current_org_id()) WITH CHECK (org_id = current_org_id());`
	const sameBody = "AS $$ SELECT NULLIF(current_setting('app.org_id', true), '')::uuid $$"
	tests := []struct {
		name, setup string
		want        []string // one leak must contain every one of these
	}{
		{"AC-58/tenantLeaks flags TRUNCATE held through a role the app role can SET ROLE to without inheriting it",
			isolatedTable + `CREATE ROLE {s}_role NOLOGIN;
				GRANT TRUNCATE ON {s} TO {s}_role;
				GRANT {s}_role TO {app} WITH INHERIT FALSE;`,
			[]string{"{s}", "a role it can become", "TRUNCATE"}},
		{"AC-58/tenantLeaks flags a rewrite rule on a tenant table",
			isolatedTable + "CREATE RULE {s}_rule AS ON DELETE TO {s} DO INSTEAD NOTHING;",
			[]string{"{s} rule {s}_rule", "rewrite rule"}},
		{"AC-58/tenantLeaks flags a current_org_id() redefined as IMMUTABLE",
			"CREATE OR REPLACE FUNCTION current_org_id() RETURNS uuid LANGUAGE sql IMMUTABLE " + sameBody,
			[]string{"current_org_id()", "differs from migration 0001", "volatility"}},
		{"AC-58/tenantLeaks flags a unique key on a tenant table without org_id",
			isolatedTable + "ALTER TABLE {s} ADD COLUMN code text, ADD CONSTRAINT {s}_code_unique UNIQUE (code);",
			[]string{"{s}_code_unique", "tenant column"}},
		{"AC-58/tenantLeaks flags a trigger function that does not pin search_path",
			isolatedTable + `CREATE FUNCTION {s}_fn() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END $$;
				CREATE TRIGGER {s}_trigger BEFORE INSERT ON {s} FOR EACH ROW EXECUTE FUNCTION {s}_fn();`,
			[]string{"{s}_fn()", "search_path"}},
		{"AC-58/flags a current_org_id() redefined as VOLATILE",
			"CREATE OR REPLACE FUNCTION current_org_id() RETURNS uuid LANGUAGE sql VOLATILE " + sameBody,
			[]string{"current_org_id()", "differs from migration 0001", "volatility"}},
		{"AC-58/flags a current_org_id() made SECURITY DEFINER",
			"ALTER FUNCTION current_org_id() SECURITY DEFINER",
			[]string{"current_org_id()", "SECURITY DEFINER"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scratch := "guard_scratch_" + randomSuffix(t)
			expand := strings.NewReplacer("{s}", scratch, "{app}", pgx.Identifier{appRole}.Sanitize()).Replace
			err := rolledBack(t, admin, func(tx pgx.Tx) error {
				if leaks, _ := tenantLeaks(t, tx, appRole, nonTenantTables, reviewedRelations); len(leaks) != 0 {
					t.Fatalf("premise: tenantLeaks flags the schema before the setup: %q", leaks)
				}
				if _, err := tx.Exec(ctx, expand(tc.setup)); err != nil {
					return fmt.Errorf("setup: %w", err)
				}
				want := make([]string, len(tc.want))
				for i, w := range tc.want {
					want[i] = expand(w)
				}
				leaks, _ := tenantLeaks(t, tx, appRole, nonTenantTables, reviewedRelations)
				if !slices.ContainsFunc(leaks, func(leak string) bool {
					for _, w := range want {
						if !strings.Contains(leak, w) {
							return false
						}
					}
					return true
				}) {
					t.Errorf("tenantLeaks reported no leak containing all of %q; leaks reported: %q", want, leaks)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// VEIN-013 (design notes): migration 0005 makes every name check call
// name_has_visible_char, which refuses the invisible characters that 0001 to
// 0004 let through. The database itself refuses a name made only of one of
// them, on each of the six name columns, whatever names.Clean does first.
func TestNameChecksRefuseTheCharactersMigration0005Adds(t *testing.T) {
	app := testdb.New(t)
	ctx := context.Background()
	orgID := createOrg(t, app, "Hospital")

	// The characters the ticket lists.
	added := []rune{0x00AD, 0x034F, 0x115F, 0x1160, 0x200C, 0x200D, 0x202A, 0x202B, 0x202C, 0x202D, 0x202E,
		0x2061, 0x2062, 0x2063, 0x2064, 0x2800, 0x3164, 0xFFA0}
	// persons_staff_id_one_word refuses some of them as well; it lets these
	// through, so only persons_staff_id_check can refuse them.
	staffIDAdded := []rune{0x034F, 0x115F, 0x1160, 0x2800, 0x3164, 0xFFA0}

	err := inOrgRolledBack(t, app, orgID, func(tx pgx.Tx) error {
		var root, track, rank string
		if err := tx.QueryRow(ctx,
			"INSERT INTO units (name, is_trading_boundary) VALUES ('Hospital', true) RETURNING id::text").Scan(&root); err != nil {
			t.Fatalf("premise: insert the root unit: %v", err)
		}
		if err := tx.QueryRow(ctx, "INSERT INTO tracks (name) VALUES ('Nursing') RETURNING id::text").Scan(&track); err != nil {
			t.Fatalf("premise: insert a track: %v", err)
		}
		if err := tx.QueryRow(ctx,
			"INSERT INTO ranks (track_id, name, level) VALUES ($1, 'RN', 1) RETURNING id::text", track).Scan(&rank); err != nil {
			t.Fatalf("premise: insert a rank: %v", err)
		}
		targets := []struct {
			check, sql string
			chars      []rune
		}{
			{"orgs_name_check", "UPDATE orgs SET name = $1 WHERE id = '" + orgID + "'", added},
			{"units_name_check", "INSERT INTO units (parent_id, name) VALUES ('" + root + "', $1)", added},
			{"tracks_name_check", "INSERT INTO tracks (name) VALUES ($1)", added},
			{"ranks_name_check", "INSERT INTO ranks (track_id, name, level) VALUES ('" + track + "', $1, 2)", added},
			{"persons_name_check",
				"INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ('qa-1', $1, '" + track + "', '" + rank + "')", added},
			{"persons_staff_id_check",
				"INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ($1, 'QA', '" + track + "', '" + rank + "')", staffIDAdded},
		}
		// try runs sql with value in a savepoint, which it rolls back.
		try := func(sql, value string) error {
			sp, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			// The rollback only undoes the attempt; its error is the result.
			defer func() { _ = sp.Rollback(ctx) }()
			_, err = sp.Exec(ctx, sql, value)
			return err
		}
		for _, tg := range targets {
			// The premise: between visible characters, the same characters
			// are stored, so a refusal below is the visible-character rule.
			if err := try(tg.sql, "a"+string(tg.chars)+"b"); err != nil {
				t.Errorf("premise: %s refuses a value with visible characters around U+%04X..: %v", tg.check, tg.chars[0], err)
			}
			for _, r := range tg.chars {
				err := try(tg.sql, string(r))
				if sqlState(err) != stateCheck || !db.ConstraintViolated(err, tg.check) {
					t.Errorf("%s, a value of only U+%04X: error = %v, want a check violation (23514) of %s", tg.check, r, err, tg.check)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
