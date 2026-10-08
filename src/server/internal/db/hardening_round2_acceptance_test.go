package db_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013, QA round 2): OpenAppConfig checks the role on one
// connection, so every connection its pool lends must be that role's, even
// after the caller reuses its configuration for another role. The pool here
// is held at its full size, so it must open new connections after the
// change, whichever connection the release check still holds.
func TestAC58EveryConnectionAnAppPoolLendsIsTheCheckedRole(t *testing.T) {
	admin := testdb.Admin(t)
	app := testdb.New(t)
	ctx := context.Background()

	t.Run("AC-58/every connection a pool from OpenAppConfig lends is the checked role's after the caller reuses its config for the schema owner", func(t *testing.T) {
		const size = 4
		cfg := app.Config()
		cfg.MaxConns = size
		// The tag finds the pool's backends in pg_stat_activity.
		tag := "qa_ac58_" + randomSuffix(t)
		if cfg.ConnConfig.RuntimeParams == nil {
			cfg.ConnConfig.RuntimeParams = map[string]string{}
		}
		cfg.ConnConfig.RuntimeParams["application_name"] = tag
		pool, err := db.OpenAppConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		appRole := currentUser(t, pool)
		backends := func() int {
			t.Helper()
			var n int
			if err := admin.QueryRow(ctx, "SELECT count(*)::int FROM pg_stat_activity WHERE application_name = $1", tag).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		before := backends()
		if before >= size {
			t.Fatalf("premise: the pool already has %d connections, want fewer than %d, so that holding %d makes it open more", before, size, size)
		}

		// The caller goes on to reuse its config for the schema owner's pool.
		owner := admin.Config().ConnConfig
		cfg.ConnConfig.User, cfg.ConnConfig.Password = owner.User, owner.Password

		conns := make([]*pgxpool.Conn, 0, size)
		defer func() {
			for _, c := range conns {
				c.Release()
			}
		}()
		for range size {
			c, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			conns = append(conns, c)
		}
		pids := map[int32]bool{}
		for _, c := range conns {
			var current, session string
			var super, bypass bool
			var pid int32
			if err := c.QueryRow(ctx, `
				SELECT current_user::text, session_user::text, r.rolsuper, r.rolbypassrls, pg_backend_pid()
				FROM pg_roles r WHERE r.rolname = current_user`).Scan(&current, &session, &super, &bypass, &pid); err != nil {
				t.Fatal(err)
			}
			pids[pid] = true
			if current != appRole || session != appRole || super || bypass {
				t.Errorf("backend %d of the AppPool is %q (session %q, superuser %v, BYPASSRLS %v), want only %q, the role OpenAppConfig checked",
					pid, current, session, super, bypass, appRole)
			}
		}
		if len(pids) != size {
			t.Fatalf("premise: the %d connections held are %d backends, want %d", size, len(pids), size)
		}
		if after := backends(); after != size || after-before < 1 {
			t.Fatalf("premise: the pool has %d connections after holding %d (it had %d before the change), want %d, some opened after the change",
				after, size, before, size)
		}
	})
}

// AC-58 (VEIN-013, QA round 2): a user of organisation B whose request runs
// next on a pooled connection sees nothing organisation A's request left on
// it: not A's rows through a temporary table that hides orgs from B's own
// queries, not a cursor A held, and not A's scope through app.org_id set for
// the session, which would come back after B's transaction for whatever runs
// next unscoped.
//
// Each pool has one connection, so B's callers run on A's connection unless
// the pool destroyed it. The premise runs the same steps on a pool without
// the release check and shows that the state then reaches B's callers.
func TestAC58TheNextOrganisationOnAPooledConnectionSeesNothingTheLastOneLeft(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)

	// visibleOrgs selects the IDs of the rows the unqualified name orgs
	// shows, which a temporary table named orgs hides from public.orgs.
	const visibleOrgs = "SELECT coalesce(string_agg(id::text, ',' ORDER BY id), '') FROM orgs"

	// readInB returns what sql selects in an InOrg for orgB on pool.
	readInB := func(pool *db.AppPool, orgB, sql string) (string, error) {
		var got string
		err := db.InOrg(ctx, pool, orgB, func(tx pgx.Tx) error { return tx.QueryRow(ctx, sql).Scan(&got) })
		return got, err
	}

	carriers := []struct {
		name string
		// leave runs in A's transaction, after A's row is inserted.
		leave func(tx pgx.Tx, orgA string) error
		// next runs as the callers after A and returns what they saw.
		next func(t *testing.T, pool *db.AppPool, orgB string) string
		// clean is what next returns when nothing of A's reached it.
		clean func(orgB string) string
	}{
		{name: "AC-58/a temporary table named orgs, which hides orgs from the next organisation's queries",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, "CREATE TEMP TABLE orgs ON COMMIT PRESERVE ROWS AS SELECT * FROM public.orgs")
				return err
			},
			next: func(t *testing.T, pool *db.AppPool, orgB string) string {
				got, err := readInB(pool, orgB, visibleOrgs)
				if err != nil {
					t.Fatalf("B's InOrg: %v", err)
				}
				return got
			},
			clean: func(orgB string) string { return orgB }},
		// The session's temporary schema comes first on a search_path that
		// names it first, even before pg_catalog.
		{name: "AC-58/a temporary table named orgs behind temporary views named like the catalogs the release check reads",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, `SET search_path = pg_temp, pg_catalog, public;
					CREATE TEMP VIEW pg_cursors AS SELECT false AS is_holdable WHERE false;
					CREATE TEMP VIEW pg_class AS SELECT 0::oid AS relnamespace WHERE false;
					CREATE TEMP TABLE orgs ON COMMIT PRESERVE ROWS AS SELECT * FROM public.orgs;`)
				return err
			},
			next: func(t *testing.T, pool *db.AppPool, orgB string) string {
				got, err := readInB(pool, orgB, visibleOrgs)
				if err != nil {
					t.Fatalf("B's InOrg: %v", err)
				}
				return got
			},
			clean: func(orgB string) string { return orgB }},
		// Without the release check InOrg's own defence refuses B's
		// transaction; with it, B's transaction runs and finds no cursor.
		{name: "AC-58/a cursor declared WITH HOLD over A's rows",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, "DECLARE leak CURSOR WITH HOLD FOR SELECT id::text FROM public.orgs")
				return err
			},
			next: func(t *testing.T, pool *db.AppPool, orgB string) string {
				got, err := readInB(pool, orgB, "SELECT 'cursors named leak: ' || count(*) FROM pg_catalog.pg_cursors WHERE name = 'leak'")
				if errors.Is(err, db.ErrOpenCursor) {
					return "B's InOrg was refused: the cursor was still on the connection"
				}
				if err != nil {
					t.Fatalf("B's InOrg: %v", err)
				}
				return got
			},
			clean: func(string) string { return "cursors named leak: 0" }},
		{name: "AC-58/app.org_id set for the session, which comes back after the next organisation's transaction",
			leave: func(tx pgx.Tx, orgA string) error {
				_, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, false)", orgA)
				return err
			},
			next: func(t *testing.T, pool *db.AppPool, orgB string) string {
				inB, err := readInB(pool, orgB, visibleOrgs)
				if err != nil {
					t.Fatalf("B's InOrg: %v", err)
				}
				var unscoped string
				if err := pool.QueryRow(ctx, visibleOrgs).Scan(&unscoped); err != nil {
					t.Fatalf("the unscoped read after B: %v", err)
				}
				return fmt.Sprintf("in B's InOrg: %q; unscoped after it: %q", inB, unscoped)
			},
			clean: func(orgB string) string { return fmt.Sprintf("in B's InOrg: %q; unscoped after it: %q", orgB, "") }},
	}

	// run opens a pool of one connection with open, inserts A's row and
	// leaves the state in A's transaction, and returns what B's callers saw.
	run := func(t *testing.T, open func(context.Context, *pgxpool.Config) (*db.AppPool, error),
		leave func(pgx.Tx, string) error, next func(*testing.T, *db.AppPool, string) string) (orgA, orgB, got string) {
		t.Helper()
		cfg := app.Config()
		cfg.MaxConns = 1
		pool, err := open(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		orgA, orgB = testdb.NewID(t, app), testdb.NewID(t, app)
		// Both rows are committed, so the test deletes them when it ends.
		deleteOrgWhenDone(t, admin, orgA)
		deleteOrgWhenDone(t, admin, orgB)
		// B's row is made on another pool, so that a table hiding orgs on
		// this one cannot take it.
		testdb.InOrg(t, app, orgB, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'B')", orgB)
			return err
		})
		testdb.InOrg(t, pool, orgA, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", orgA); err != nil {
				return err
			}
			return leave(tx, orgA)
		})
		return orgA, orgB, next(t, pool, orgB)
	}

	appURL := parseURL(t, app.Config().ConnString())
	openers := []struct {
		name string
		open func(context.Context, *pgxpool.Config) (*db.AppPool, error)
	}{
		{"OpenAppConfig", db.OpenAppConfig},
		{"OpenApp", func(ctx context.Context, cfg *pgxpool.Config) (*db.AppPool, error) {
			u := *appURL
			q := u.Query()
			q.Set("pool_max_conns", strconv.Itoa(int(cfg.MaxConns)))
			u.RawQuery = q.Encode()
			return db.OpenApp(ctx, u.String())
		}},
	}

	for _, c := range carriers {
		t.Run(c.name, func(t *testing.T) {
			orgA, orgB, got := run(t, db.OpenAppConfigWithoutReleaseCheck, c.leave, c.next)
			if got == c.clean(orgB) {
				t.Fatalf("premise: without the release check, B's callers saw %q, as if nothing of A's (%s) were left; want the state to reach them", got, orgA)
			}
			t.Logf("premise: without the release check, B's callers saw %q (A is %s, B is %s)", got, orgA, orgB)

			for _, o := range openers {
				t.Run(o.name, func(t *testing.T) {
					orgA, orgB, got := run(t, o.open, c.leave, c.next)
					if strings.Contains(got, orgA) {
						t.Errorf("B's callers saw organisation A's ID %s through what A's transaction left: %q", orgA, got)
					}
					if want := c.clean(orgB); got != want {
						t.Errorf("B's callers saw %q, want %q, as on a connection nothing of A's reached", got, want)
					}
				})
			}
		})
	}
}

// AC-58 (VEIN-013, QA round 2): a statement organisation A's request
// prepares outlives its transaction on the connection (the release check
// does not look for one), but it carries no organisation: row-level security
// evaluates current_org_id() each time it runs, with a generic plan as with
// a custom one, so organisation B's request sees only B's rows through it.
// The pool has no release check, so the statement certainly survives.
func TestAC58AStatementPreparedForOneOrganisationShowsTheNextOnlyItsOwnRows(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	cfg := app.Config()
	cfg.MaxConns = 1
	pool, err := db.OpenAppConfigWithoutReleaseCheck(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	const prepare = "PREPARE qa_ac58_orgs AS SELECT coalesce(string_agg(id::text, ','), '') FROM orgs"
	orgA, orgB := testdb.NewID(t, app), testdb.NewID(t, app)
	// Both rows are committed, so the test deletes them when it ends.
	deleteOrgWhenDone(t, admin, orgA)
	deleteOrgWhenDone(t, admin, orgB)
	var leftPID int32
	testdb.InOrg(t, pool, orgA, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", orgA); err != nil {
			return err
		}
		leftPID = testdb.BackendPID(t, tx)
		if _, err := tx.Exec(ctx, prepare); err != nil {
			return err
		}
		var got string
		if err := tx.QueryRow(ctx, "EXECUTE qa_ac58_orgs").Scan(&got); err != nil {
			return err
		}
		if got != orgA {
			t.Fatalf("premise: in A's transaction the statement shows %q, want A's row %s", got, orgA)
		}
		return nil
	})

	t.Run("AC-58/B's request sees only B's row through A's prepared statement, with every plan", func(t *testing.T) {
		testdb.InOrg(t, pool, orgB, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'B')", orgB); err != nil {
				return err
			}
			var pid int32
			var prepared int
			if err := tx.QueryRow(ctx,
				"SELECT pg_backend_pid(), (SELECT count(*) FROM pg_catalog.pg_prepared_statements WHERE name = 'qa_ac58_orgs')::int",
			).Scan(&pid, &prepared); err != nil {
				return err
			}
			if pid != leftPID || prepared != 1 {
				t.Fatalf("premise: B's transaction runs on backend %d with %d statement(s) named qa_ac58_orgs; want backend %d, where A prepared it", pid, prepared, leftPID)
			}
			for _, mode := range []string{"force_generic_plan", "force_custom_plan", "auto"} {
				if _, err := tx.Exec(ctx, "SELECT pg_catalog.set_config('plan_cache_mode', $1, true)", mode); err != nil {
					return err
				}
				// auto turns to a generic plan after five runs.
				for i := range 7 {
					var got string
					if err := tx.QueryRow(ctx, "EXECUTE qa_ac58_orgs").Scan(&got); err != nil {
						return err
					}
					if got != orgB {
						t.Errorf("plan_cache_mode %s, run %d: B's request saw %q through the statement A prepared, want only B's row %s (A is %s)",
							mode, i+1, got, orgB, orgA)
					}
				}
			}
			return nil
		})
	})

	t.Run("AC-58/an unscoped caller after them sees no row through it", func(t *testing.T) {
		var got string
		if err := pool.QueryRow(ctx, "EXECUTE qa_ac58_orgs").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != "" {
			t.Errorf("an unscoped EXECUTE saw %q, want no row", got)
		}
	})
}
