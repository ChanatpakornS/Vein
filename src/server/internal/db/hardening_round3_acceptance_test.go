package db_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013, QA round 3): a session the schema owner logged in can
// take on another role with SET SESSION AUTHORIZATION, and then
// current_user and session_user both name that role, while RESET SESSION
// AUTHORIZATION returns to the owner at any time. So a configuration whose
// hooks log a connection in as the owner and then set its session
// authorization to the app role puts a connection on the owner that row-level
// security does not restrict: the pool must refuse it, on the first
// connection and on every later one.
func TestAC58AnAppPoolRefusesAConnectionTheOwnerLoggedIn(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	appRole := currentUser(t, app)
	owner := admin.Config().ConnConfig
	setAuthorization := "SET SESSION AUTHORIZATION " + pgx.Identifier{appRole}.Sanitize()
	// login selects the role that logged the session in, which
	// pg_stat_activity keeps whatever session authorization it sets later.
	const login = "SELECT usename::text FROM pg_catalog.pg_stat_activity WHERE pid = pg_catalog.pg_backend_pid()"
	// escape returns to the role that logged in, and selects who the session
	// is then and how many organisations' rows it sees.
	const escape = "RESET SESSION AUTHORIZATION"
	const afterEscape = `SELECT current_user::text, r.rolsuper, (SELECT count(*) FROM public.orgs)::int
		FROM pg_catalog.pg_roles r WHERE r.rolname = current_user`
	asAppRole := func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, setAuthorization)
		return err
	}

	// The premise: such a configuration gives a plain pool a connection that
	// names only the app role, yet returns to the owner, a superuser who sees
	// every organisation's rows.
	cfg := app.Config()
	cfg.ConnConfig.User, cfg.ConnConfig.Password = owner.User, owner.Password
	cfg.AfterConnect = asAppRole
	plain, err := pgxpool.NewWithConfig(ctx, cfg.Copy())
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer plain.Close()
		conn, err := plain.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		var current, session, loggedIn, after string
		var super bool
		var orgs int
		if err := conn.QueryRow(ctx, "SELECT current_user::text, session_user::text, ("+login+")").Scan(&current, &session, &loggedIn); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, escape); err != nil {
			t.Fatal(err)
		}
		if err := conn.QueryRow(ctx, afterEscape).Scan(&after, &super, &orgs); err != nil {
			t.Fatal(err)
		}
		if current != appRole || session != appRole || loggedIn != owner.User || after != owner.User || !super || orgs < 2 {
			t.Fatalf("premise: the connection is %q (session %q, logged in as %q), and after %s %q (superuser %v) seeing %d organisations; "+
				"want %q throughout, logged in as %q, and then %q, a superuser seeing them all",
				current, session, loggedIn, escape, after, super, orgs, appRole, owner.User, owner.User)
		}
	}()

	// escapes runs, in an InOrg on pool, what a caller would to return to the
	// role that logged the connection in, and reports what it got, or "" if
	// fn never ran.
	escapes := func(t *testing.T, pool *db.AppPool) (string, error) {
		t.Helper()
		var got string
		err := db.InOrg(ctx, pool, testdb.NewID(t, app), func(tx pgx.Tx) error {
			var loggedIn, after string
			var super bool
			var orgs int
			if err := tx.QueryRow(ctx, login).Scan(&loggedIn); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, escape); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, afterEscape).Scan(&after, &super, &orgs); err != nil {
				return err
			}
			got = fmt.Sprintf("fn ran on a connection logged in as %q, and after %s ran as %q (superuser %v), seeing %d organisations' rows",
				loggedIn, escape, after, super, orgs)
			return nil
		})
		return got, err
	}

	t.Run("AC-58/OpenAppConfig refuses the schema owner's login behind an AfterConnect that sets the session authorization to the app role", func(t *testing.T) {
		pool, err := db.OpenAppConfig(ctx, cfg)
		if errors.Is(err, db.ErrRoleBypassesRLS) {
			return
		}
		if err != nil {
			t.Fatalf("OpenAppConfig = %v, want ErrRoleBypassesRLS", err)
		}
		defer pool.Close()
		got, err := escapes(t, pool)
		t.Errorf("OpenAppConfig accepted a connection the schema owner %q logged in, want ErrRoleBypassesRLS; InOrg then: %s (error %v)",
			owner.User, got, err)
	})

	t.Run("AC-58/a later connection a BeforeConnect logs in as the schema owner and an AfterConnect sets to the app role fails the next acquire, and InOrg never runs on it", func(t *testing.T) {
		// The tag finds the pool's backends in pg_stat_activity.
		tag := "qa_ac58_" + randomSuffix(t)
		var toOwner atomic.Bool
		cfg := app.Config()
		cfg.MaxConns = 1
		if cfg.ConnConfig.RuntimeParams == nil {
			cfg.ConnConfig.RuntimeParams = map[string]string{}
		}
		cfg.ConnConfig.RuntimeParams["application_name"] = tag
		cfg.BeforeConnect = func(_ context.Context, cc *pgx.ConnConfig) error {
			if toOwner.Load() {
				cc.User, cc.Password = owner.User, owner.Password
			}
			return nil
		}
		// For the app role's own login this sets the authorization it has.
		cfg.AfterConnect = asAppRole
		pool, err := db.OpenAppConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		// The pool's one connection is the app role's login. Close it, so
		// that the next caller needs a new one, which the hooks now log in as
		// the owner.
		conn, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var loggedIn string
		if err := conn.QueryRow(ctx, login).Scan(&loggedIn); err != nil || loggedIn != appRole {
			t.Fatalf("premise: the pool's first connection is logged in as %q (error %v), want %q", loggedIn, err, appRole)
		}
		if err := conn.Conn().Close(ctx); err != nil {
			t.Fatal(err)
		}
		conn.Release()
		toOwner.Store(true)

		if _, err := pool.Exec(ctx, "SELECT 1"); !errors.Is(err, db.ErrRoleBypassesRLS) {
			t.Errorf("a statement on a new connection the hooks logged in as the owner: error = %v, want ErrRoleBypassesRLS", err)
		}
		got, err := escapes(t, pool)
		if got != "" {
			t.Errorf("InOrg ran on a new connection the hooks logged in as the owner: %s", got)
		}
		if !errors.Is(err, db.ErrRoleBypassesRLS) {
			t.Errorf("InOrg on a new connection the hooks logged in as the owner: error = %v, want ErrRoleBypassesRLS", err)
		}

		// Whatever it refused, the pool keeps no backend the owner logged in.
		toOwner.Store(false)
		deadline := time.Now().Add(10 * time.Second)
		for {
			var n int
			if err := admin.QueryRow(ctx,
				"SELECT count(*)::int FROM pg_catalog.pg_stat_activity WHERE application_name = $1 AND usename = $2", tag, owner.User,
			).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%d of the pool's backends are still logged in as the owner 10s on; want none", n)
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
}

// sessionView selects, as one line, what a caller can see of the session
// state the release check looks for: the source of each temporary function,
// the labels and defaults of temporary types, the channels listened on, the
// prepared statements with their text, the roles, and this backend's
// advisory locks.
const sessionView = `
	SELECT concat_ws(' | ',
		'temporary functions: ' || coalesce((SELECT string_agg(p.prosrc, ',') FROM pg_catalog.pg_proc p
			WHERE p.pronamespace = pg_catalog.pg_my_temp_schema()), ''),
		'temporary enum labels: ' || coalesce((SELECT string_agg(e.enumlabel::text, ',') FROM pg_catalog.pg_enum e
			JOIN pg_catalog.pg_type ty ON ty.oid = e.enumtypid WHERE ty.typnamespace = pg_catalog.pg_my_temp_schema()), ''),
		'temporary type defaults: ' || coalesce((SELECT string_agg(ty.typdefault, ',') FROM pg_catalog.pg_type ty
			WHERE ty.typnamespace = pg_catalog.pg_my_temp_schema()), ''),
		'channels: ' || coalesce((SELECT string_agg(c, ',') FROM pg_catalog.pg_listening_channels() AS c), ''),
		'prepared statements: ' || coalesce((SELECT string_agg(s.name || ' = ' || s.statement, ',') FROM pg_catalog.pg_prepared_statements s), ''),
		'roles: ' || current_user || '/' || session_user,
		'advisory locks: ' || coalesce((SELECT string_agg(l.classid::text || ':' || l.objid::text, ',') FROM pg_catalog.pg_locks l
			WHERE l.locktype = 'advisory' AND l.pid = pg_catalog.pg_backend_pid()), ''))`

// AC-58 (VEIN-013, QA round 3): a user of organisation B whose request runs
// next on a pooled connection sees nothing organisation A's request left on
// it through the state the release check now looks for: not A's ID in a
// temporary function, enum or domain, a channel name or a prepared
// statement's text, not the role A's transaction set, and not an advisory
// lock A took; nor does an unscoped caller after B.
//
// Each pool has one connection, so B's callers run on A's connection unless
// the pool destroyed it. The premise runs the same steps on a pool without
// the release check and shows that the state then reaches B.
func TestAC58TheNextOrganisationSeesNoSessionStateTheLastOneLeft(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)

	memberRole := scratchRole(t, admin, "NOLOGIN")
	if _, err := admin.Exec(ctx, "GRANT "+memberRole+" TO "+pgx.Identifier{currentUser(t, app)}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	// Random keys, so that no other test holds the same lock; pg_locks shows
	// them as oids, so they are kept positive.
	lockKeys := [2]int32{rand.Int32N(1<<30) + 1, rand.Int32N(1<<30) + 1}

	// inA runs body in a DO block in A's transaction, where row-level
	// security shows only A's row, so A's ID is the only one it can bake in.
	inA := func(body string) func(pgx.Tx, string) error {
		return func(tx pgx.Tx, _ string) error {
			_, err := tx.Exec(ctx, "DO $$ BEGIN EXECUTE "+body+"; END $$")
			return err
		}
	}
	// prepareAs prepares, through the transaction's connection, a statement
	// named name whose text is A's ID.
	prepareAs := func(name string) func(pgx.Tx, string) error {
		return func(tx pgx.Tx, orgA string) error {
			_, err := tx.Conn().Prepare(ctx, name, "SELECT '"+orgA+"'::text")
			return err
		}
	}
	carriers := []struct {
		name  string
		leave func(tx pgx.Tx, orgA string) error
		// mark is what B must not see; "" means A's ID.
		mark string
	}{
		{name: "AC-58/a temporary function whose body is A's ID",
			leave: inA(`format('CREATE FUNCTION pg_temp.leak() RETURNS text LANGUAGE sql AS %L', format('SELECT %L::text', (SELECT id::text FROM public.orgs)))`)},
		{name: "AC-58/a temporary enum type whose label is A's ID",
			leave: inA(`format('CREATE TYPE pg_temp.leak AS ENUM (%L)', (SELECT id::text FROM public.orgs))`)},
		{name: "AC-58/a temporary domain whose default is A's ID",
			leave: inA(`format('CREATE DOMAIN pg_temp.leak AS text DEFAULT %L', (SELECT id::text FROM public.orgs))`)},
		{name: "AC-58/a LISTEN on a channel named by A's ID",
			leave: inA(`format('LISTEN %I', (SELECT id::text FROM public.orgs))`)},
		{name: "AC-58/a statement prepared with SQL PREPARE whose text is A's ID",
			leave: inA(`format('PREPARE leak AS SELECT %L::text', (SELECT id::text FROM public.orgs))`)},
		{name: "AC-58/a statement prepared with SQL PREPARE under a name like pgx's own, whose text is A's ID",
			leave: inA(`format('PREPARE stmtcache_` + strings.Repeat("0", 48) + ` AS SELECT %L::text', (SELECT id::text FROM public.orgs))`)},
		{name: "AC-58/a statement prepared through the transaction's connection under the caller's name, whose text is A's ID",
			leave: prepareAs("leak")},
		// The release check keeps only the exact names pgx gives its own
		// statements, not names that merely start or end like them.
		{name: "AC-58/a statement prepared through the transaction's connection under a name that starts like pgx's, whose text is A's ID",
			leave: prepareAs("stmt_orgs")},
		{name: "AC-58/a statement prepared through the transaction's connection under a pgx-like name with a suffix, whose text is A's ID",
			leave: prepareAs("stmtcache_" + strings.Repeat("0", 48) + "_x")},
		{name: "AC-58/a statement prepared through the transaction's connection under a pgx-like name with a prefix, whose text is A's ID",
			leave: prepareAs("x_stmt_" + strings.Repeat("0", 48))},
		{name: "AC-58/a role set for the session",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, "SET ROLE "+memberRole)
				return err
			},
			mark: "roles: " + memberRole},
		{name: "AC-58/an advisory lock held for the session",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, "SELECT pg_catalog.pg_advisory_lock($1, $2)", lockKeys[0], lockKeys[1])
				return err
			},
			mark: fmt.Sprintf("%d:%d", lockKeys[0], lockKeys[1])},
	}

	type seen struct {
		orgA, orgB    string
		leftPID, bPID int32
		inB, after    string
	}
	run := func(t *testing.T, open func(context.Context, *pgxpool.Config) (*db.AppPool, error), leave func(pgx.Tx, string) error) seen {
		t.Helper()
		cfg := app.Config()
		cfg.MaxConns = 1
		pool, err := open(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		var s seen
		s.orgA, s.orgB = testdb.NewID(t, app), testdb.NewID(t, app)
		// Both rows are committed, so the test deletes them when it ends.
		deleteOrgWhenDone(t, admin, s.orgA)
		deleteOrgWhenDone(t, admin, s.orgB)
		testdb.InOrg(t, app, s.orgB, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'B')", s.orgB)
			return err
		})
		testdb.InOrg(t, pool, s.orgA, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", s.orgA); err != nil {
				return err
			}
			s.leftPID = testdb.BackendPID(t, tx)
			return leave(tx, s.orgA)
		})
		if err := db.InOrg(ctx, pool, s.orgB, func(tx pgx.Tx) error {
			s.bPID = testdb.BackendPID(t, tx)
			return tx.QueryRow(ctx, sessionView).Scan(&s.inB)
		}); err != nil {
			t.Fatalf("B's InOrg: %v", err)
		}
		if err := pool.QueryRow(ctx, sessionView).Scan(&s.after); err != nil {
			t.Fatalf("the unscoped call after B: %v", err)
		}
		return s
	}

	for _, c := range carriers {
		t.Run(c.name, func(t *testing.T) {
			mark := func(s seen) string {
				if c.mark != "" {
					return c.mark
				}
				return s.orgA
			}
			premise := run(t, db.OpenAppConfigWithoutReleaseCheck, c.leave)
			if premise.bPID != premise.leftPID || !strings.Contains(premise.inB, mark(premise)) {
				t.Fatalf("premise: without the release check, B ran on backend %d (A left the state on %d) and saw %q; want the same backend, seeing %q",
					premise.bPID, premise.leftPID, premise.inB, mark(premise))
			}
			for _, o := range appOpeners(t, app) {
				t.Run(o.name, func(t *testing.T) {
					s := run(t, o.open, c.leave)
					if strings.Contains(s.inB, mark(s)) {
						t.Errorf("B's InOrg on backend %d (A left the state on %d) saw %q: %q", s.bPID, s.leftPID, mark(s), s.inB)
					}
					if strings.Contains(s.after, mark(s)) {
						t.Errorf("the unscoped call after B saw %q: %q", mark(s), s.after)
					}
					if strings.Contains(s.inB, s.orgA) || strings.Contains(s.after, s.orgA) {
						t.Errorf("B's callers saw organisation A's ID %s: %q, then %q", s.orgA, s.inB, s.after)
					}
				})
			}
		})
	}
}

// AC-58 (VEIN-013, QA round 3): the statements pgx prepares on its own, in
// any of its query modes, with a statement cache that overflows, or under the
// name pgx gives a statement prepared by its SQL, are no reason to destroy a
// connection, nor is an advisory lock another session holds: a pool of one
// connection keeps the same backend across InOrg commits and ordinary
// queries, through both constructors.
func TestAC58PgxOwnStatementsDoNotChurnTheConnection(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	appURL := parseURL(t, app.Config().ConnString())

	modes := []struct {
		name string
		// params are added to the configuration, as a URL query would add
		// them.
		params url.Values
		// prepareBySQL prepares each InOrg's query through the transaction's
		// connection with the query as its name, as pgx's Prepare allows.
		prepareBySQL bool
		// otherLock has another session hold an advisory lock throughout.
		otherLock bool
		// wantOwn is whether pgx leaves statements of its own on the
		// connection, which the premise checks.
		wantOwn bool
	}{
		{name: "the default mode while another session holds an advisory lock", otherLock: true, wantOwn: true},
		{name: "the default mode, which caches prepared statements", wantOwn: true},
		{name: "a statement cache of two, which overflows", params: url.Values{"statement_cache_capacity": {"2"}}, wantOwn: true},
		{name: "cache_describe", params: url.Values{"default_query_exec_mode": {"cache_describe"}}},
		{name: "describe_exec", params: url.Values{"default_query_exec_mode": {"describe_exec"}}},
		{name: "exec", params: url.Values{"default_query_exec_mode": {"exec"}}},
		{name: "simple_protocol", params: url.Values{"default_query_exec_mode": {"simple_protocol"}}},
		{name: "statements prepared by their SQL through the transaction's connection", prepareBySQL: true, wantOwn: true},
	}
	openers := []struct {
		name string
		open func(params url.Values) (*db.AppPool, error)
	}{
		{"OpenAppConfig", func(params url.Values) (*db.AppPool, error) {
			u := *appURL
			q := u.Query()
			for k, v := range params {
				q[k] = v
			}
			cfg, err := pgxpool.ParseConfig(withQuery(u, q))
			if err != nil {
				return nil, err
			}
			cfg.MaxConns = 1
			return db.OpenAppConfig(ctx, cfg)
		}},
		{"OpenApp", func(params url.Values) (*db.AppPool, error) {
			u := *appURL
			q := u.Query()
			for k, v := range params {
				q[k] = v
			}
			q.Set("pool_max_conns", "1")
			return db.OpenApp(ctx, withQuery(u, q))
		}},
	}

	for _, m := range modes {
		for _, o := range openers {
			t.Run("AC-58/"+o.name+" with "+m.name+" keeps the connection", func(t *testing.T) {
				if m.otherLock {
					holder, err := admin.Acquire(ctx)
					if err != nil {
						t.Fatal(err)
					}
					keys := [2]int32{rand.Int32N(1<<30) + 1, rand.Int32N(1<<30) + 1}
					if _, err := holder.Exec(ctx, "SELECT pg_catalog.pg_advisory_lock($1, $2)", keys[0], keys[1]); err != nil {
						holder.Release()
						t.Fatal(err)
					}
					defer func() {
						if _, err := holder.Exec(ctx, "SELECT pg_catalog.pg_advisory_unlock($1, $2)", keys[0], keys[1]); err != nil {
							t.Error(err)
						}
						holder.Release()
					}()
				}
				pool, err := o.open(m.params)
				if err != nil {
					t.Fatal(err)
				}
				defer pool.Close()

				var pids []int32
				own := 0
				for round := range 3 {
					orgID := testdb.NewID(t, pool)
					// The row is committed, so the test deletes it when it ends.
					deleteOrgWhenDone(t, admin, orgID)
					testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
						pids = append(pids, testdb.BackendPID(t, tx))
						if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", orgID); err != nil {
							return err
						}
						// A different statement each round, so that a small
						// cache must drop some.
						q := "SELECT count(*)::int + " + strconv.Itoa(round) + " FROM orgs WHERE id = $1"
						if m.prepareBySQL {
							if _, err := tx.Conn().Prepare(ctx, q, q); err != nil {
								return err
							}
						}
						var n int
						if err := tx.QueryRow(ctx, q, orgID).Scan(&n); err != nil {
							return err
						}
						if n != 1+round {
							t.Errorf("round %d: InOrg saw %d of its organisation's rows, want 1", round, n-round)
						}
						return nil
					})
					for i := range 2 {
						var pid int32
						var query int
						q := fmt.Sprintf("SELECT pg_catalog.pg_backend_pid(), (SELECT count(*) FROM pg_catalog.pg_prepared_statements WHERE NOT from_sql)::int, %d", round*2+i)
						if err := pool.QueryRow(ctx, q).Scan(&pid, &own, &query); err != nil {
							t.Fatal(err)
						}
						pids = append(pids, pid)
					}
				}
				if m.wantOwn && own == 0 {
					t.Fatal("premise: the connection holds no statement pgx prepared, so this shows nothing about them")
				}
				for _, pid := range pids {
					if pid != pids[0] {
						t.Errorf("the pool's one connection ran on backends %v; want one backend throughout", pids)
						break
					}
				}
			})
		}
	}
}

// AC-58 (VEIN-013, QA round 3): the configuration's own AfterConnect runs on
// every connection the pool opens, and a connection it fails is never lent:
// opening fails with its error, and so does a call that needs a new
// connection later, and InOrg never runs fn on one.
func TestAC58AConnectionTheConfigurationsAfterConnectFailsIsNeverLent(t *testing.T) {
	ctx := context.Background()
	app := testdb.New(t)
	errHook := errors.New("the configuration's own AfterConnect failed")
	var failing atomic.Bool
	cfg := app.Config()
	cfg.MaxConns = 1
	cfg.AfterConnect = func(context.Context, *pgx.Conn) error {
		if failing.Load() {
			return errHook
		}
		return nil
	}

	t.Run("AC-58/OpenAppConfig fails with the error of an AfterConnect that fails on its first connection", func(t *testing.T) {
		failing.Store(true)
		defer failing.Store(false)
		pool, err := db.OpenAppConfig(ctx, cfg)
		if err == nil {
			pool.Close()
		}
		if !errors.Is(err, errHook) {
			t.Errorf("OpenAppConfig = %v, want an error wrapping %q", err, errHook)
		}
	})

	t.Run("AC-58/a later connection the AfterConnect fails fails the call that needed it, and InOrg never runs fn on it", func(t *testing.T) {
		pool, err := db.OpenAppConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		conn, err := pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.Conn().Close(ctx); err != nil {
			t.Fatal(err)
		}
		conn.Release()
		failing.Store(true)
		defer failing.Store(false)

		if _, err := pool.Exec(ctx, "SELECT 1"); !errors.Is(err, errHook) {
			t.Errorf("a statement on a new connection the AfterConnect failed: error = %v, want one wrapping %q", err, errHook)
		}
		ran := false
		err = db.InOrg(ctx, pool, testdb.NewID(t, app), func(pgx.Tx) error {
			ran = true
			return nil
		})
		if ran || !errors.Is(err, errHook) {
			t.Errorf("InOrg on a new connection the AfterConnect failed: fn ran %v, error %v; want fn not run, and an error wrapping %q", ran, err, errHook)
		}
	})
}

// withQuery returns u with q as its query, written so that pgx reads it.
func withQuery(u url.URL, q url.Values) string {
	// pgx does not read "+" in a query value as a space.
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	return u.String()
}
