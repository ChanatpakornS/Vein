package db_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013): a transaction can leave state on its connection that
// outlives COMMIT: a cursor declared WITH HOLD, a temporary table that keeps
// its rows, app.org_id set for the session instead of the transaction, a
// temporary function or type, a LISTEN, a statement prepared under a name
// pgx did not give it, a role set for the session, or an advisory lock held
// for it. Through most of these, the next caller on a pooled connection,
// scoped or not, would read the organisation's rows, or its ID; through the
// role, act as another role; through the lock, keep another caller waiting.
// An AppPool destroys such a connection when it is released, so the next
// caller gets a new one.
//
// Each case uses a pool of one connection: the next caller's backend can
// differ only if the pool destroyed the connection the state was left on.
// Its premise runs the same steps on a pool without the release check, and
// shows that the state then survives and hands over what it carries.
func TestAC58ThePoolDestroysAConnectionLeftWithSessionState(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)

	// memberRole is a role the app role can SET ROLE to, which owns nothing
	// and has no attributes, so OpenApp accepts the app role as before.
	memberRole := scratchRole(t, admin, "NOLOGIN")
	if _, err := admin.Exec(ctx, "GRANT "+memberRole+" TO "+pgx.Identifier{currentUser(t, app)}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	// lockKeys are random, so that no other test holds the same lock.
	lockKeys := []int32{rand.Int32(), rand.Int32()}
	// pgxLikeName has the shape of the names pgx gives the statements it
	// caches, but is the name of none: no SHA-256 starts with 24 zero bytes.
	pgxLikeName := "stmtcache_" + strings.Repeat("0", 48)
	// otherTextsName is the name pgx's Prepare gives a statement whose name
	// is its text, for the text SELECT 1.
	otherTextsName := pgxStatementName("stmt_", "SELECT 1")

	carriers := []struct {
		name string
		// leave runs in organisation A's transaction, after A's row is
		// inserted, and leaves the state on the connection.
		leave func(tx pgx.Tx, orgID string) error
		// read runs outside any organisation's transaction, as the next
		// caller, and returns left through the state.
		read string
		// left is what read returns while the state is on the connection;
		// "" means organisation A's ID.
		left string
		// gone is the SQLSTATE read fails with once the state is gone, or
		// "" if it then finds no row.
		gone string
	}{
		{name: "AC-58/a cursor declared WITH HOLD",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, "DECLARE leak CURSOR WITH HOLD FOR SELECT id::text FROM orgs")
				return err
			},
			read: "FETCH NEXT FROM leak",
			gone: "34000"}, // invalid_cursor_name
		{name: "AC-58/a temporary table that keeps its rows past COMMIT",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, "CREATE TEMP TABLE leak ON COMMIT PRESERVE ROWS AS SELECT id::text AS id FROM orgs")
				return err
			},
			read: "SELECT id FROM pg_temp.leak",
			gone: "42P01"}, // undefined_table
		// The session's temporary schema comes first on a search_path that
		// names it first, even before pg_catalog, so the check must name the
		// catalogs it reads with their schema.
		{name: "AC-58/a temporary table behind temporary views named like the catalogs the check reads",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, `SET search_path = pg_temp, pg_catalog, public;
					CREATE TEMP VIEW pg_cursors AS SELECT false AS is_holdable WHERE false;
					CREATE TEMP VIEW pg_class AS SELECT 0::oid AS relnamespace WHERE false;
					CREATE TEMP TABLE leak ON COMMIT PRESERVE ROWS AS SELECT id::text AS id FROM public.orgs;`)
				return err
			},
			read: "SELECT id FROM pg_temp.leak",
			gone: "42P01"}, // undefined_table
		{name: "AC-58/app.org_id set for the session",
			leave: func(tx pgx.Tx, orgID string) error {
				_, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, false)", orgID)
				return err
			},
			read: "SELECT id::text FROM orgs"},
		// In A's transaction, row-level security shows only A's row, which
		// each of these bakes into what it leaves.
		{name: "AC-58/a temporary function that returns A's ID",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, `DO $$ BEGIN
					EXECUTE format('CREATE FUNCTION pg_temp.leak() RETURNS text LANGUAGE sql AS %L',
					               format('SELECT %L::text', (SELECT id::text FROM public.orgs)));
					END $$`)
				return err
			},
			read: "SELECT pg_temp.leak()",
			gone: "3F000"}, // invalid_schema_name: a new session has no temporary schema
		{name: "AC-58/a temporary enum type whose label is A's ID",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, `DO $$ BEGIN
					EXECUTE format('CREATE TYPE pg_temp.leak AS ENUM (%L)', (SELECT id::text FROM public.orgs));
					END $$`)
				return err
			},
			read: "SELECT pg_catalog.enum_first(NULL::pg_temp.leak)::text",
			gone: "3F000"}, // invalid_schema_name
		{name: "AC-58/a LISTEN on a channel named by A's ID",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, `DO $$ BEGIN
					EXECUTE format('LISTEN %I', (SELECT id::text FROM public.orgs));
					END $$`)
				return err
			},
			read: "SELECT c FROM pg_catalog.pg_listening_channels() AS c"},
		{name: "AC-58/a statement prepared with SQL PREPARE that returns A's ID",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, `DO $$ BEGIN
					EXECUTE format('PREPARE leak AS SELECT %L::text', (SELECT id::text FROM public.orgs));
					END $$`)
				return err
			},
			read: "EXECUTE leak",
			gone: "26000"}, // invalid_sql_statement_name
		// pgx names the statements it caches stmtcache_ and 48 hex digits;
		// SQL PREPARE can take such a name too.
		{name: "AC-58/a statement prepared with SQL PREPARE under a name like those pgx gives its own",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, `DO $$ BEGIN
					EXECUTE format('PREPARE `+pgxLikeName+` AS SELECT %L::text', (SELECT id::text FROM public.orgs));
					END $$`)
				return err
			},
			read: "EXECUTE " + pgxLikeName,
			gone: "26000"}, // invalid_sql_statement_name
		// pgx runs a statement it has prepared under a name when it is given
		// that name in place of SQL.
		{name: "AC-58/a statement prepared through the transaction's connection under a name pgx did not give it",
			leave: func(tx pgx.Tx, orgID string) error {
				_, err := tx.Conn().Prepare(ctx, "leak", "SELECT '"+orgID+"'::text")
				return err
			},
			read: "leak",
			gone: "42601"}, // syntax_error: a new connection takes "leak" as SQL
		// The check keeps a prepared statement only under the name pgx
		// derives from the statement's own text: a name of that shape, or
		// the name pgx gives another text, is not enough.
		{name: "AC-58/a statement prepared through the transaction under a name shaped like pgx's own, which pgx would not give its text",
			leave: func(tx pgx.Tx, orgID string) error {
				_, err := tx.Prepare(ctx, pgxLikeName, "SELECT '"+orgID+"'::text")
				return err
			},
			read: pgxLikeName,
			gone: "42601"}, // syntax_error
		{name: "AC-58/a statement prepared through the transaction under the name pgx gives another text",
			leave: func(tx pgx.Tx, orgID string) error {
				_, err := tx.Prepare(ctx, otherTextsName, "SELECT '"+orgID+"'::text")
				return err
			},
			read: otherTextsName,
			gone: "42601"}, // syntax_error
		{name: "AC-58/a role set for the session, other than the one the connection had",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, "SET ROLE "+memberRole)
				return err
			},
			read: "SELECT current_user::text WHERE current_user <> session_user",
			left: memberRole},
		{name: "AC-58/an advisory lock held for the session",
			leave: func(tx pgx.Tx, _ string) error {
				_, err := tx.Exec(ctx, "SELECT pg_catalog.pg_advisory_lock($1, $2)", lockKeys[0], lockKeys[1])
				return err
			},
			read: "SELECT 'held' FROM pg_catalog.pg_locks WHERE locktype = 'advisory' AND pid = pg_catalog.pg_backend_pid()",
			left: "held"},
	}

	type outcome struct {
		orgA             string
		leftPID, nextPID int32
		read             string
		err              error
	}
	// run opens a pool of one connection with open, leaves the state in
	// organisation A's transaction, and then reads as the next caller.
	run := func(t *testing.T, open func(context.Context, *pgxpool.Config) (*db.AppPool, error),
		leave func(pgx.Tx, string) error, read string) outcome {
		t.Helper()
		cfg := app.Config()
		cfg.MaxConns = 1
		pool, err := open(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		var o outcome
		o.orgA = testdb.NewID(t, pool)
		deleteOrgWhenDone(t, admin, o.orgA)
		testdb.InOrg(t, pool, o.orgA, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", o.orgA); err != nil {
				return err
			}
			o.leftPID = testdb.BackendPID(t, tx)
			return leave(tx, o.orgA)
		})
		if err := pool.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&o.nextPID); err != nil {
			t.Fatal(err)
		}
		o.err = pool.QueryRow(ctx, read).Scan(&o.read)
		return o
	}

	// Both ways to make an AppPool add the check.
	openers := appOpeners(t, app)

	for _, c := range carriers {
		t.Run(c.name, func(t *testing.T) {
			premise := run(t, db.OpenAppConfigWithoutReleaseCheck, c.leave, c.read)
			left := c.left
			if left == "" {
				left = premise.orgA
			}
			if premise.nextPID != premise.leftPID || premise.err != nil || premise.read != left {
				t.Fatalf("premise: without the release check, the next caller ran on backend %d (the state was left on %d) "+
					"and read %q (error %v); want the same backend, reading %q through the state (organisation A is %s)",
					premise.nextPID, premise.leftPID, premise.read, premise.err, left, premise.orgA)
			}

			for _, o := range openers {
				t.Run(o.name, func(t *testing.T) {
					got := run(t, o.open, c.leave, c.read)
					left := c.left
					if left == "" {
						left = got.orgA
					}
					if got.nextPID == got.leftPID {
						t.Errorf("the next caller ran on backend %d, the connection the state was left on; want it destroyed", got.nextPID)
					}
					if got.err == nil && got.read == left {
						t.Fatalf("the next caller read %q through the state (organisation A is %s)", left, got.orgA)
					}
					// The read fails only because the state is gone.
					var pgErr *pgconn.PgError
					switch {
					case c.gone == "" && !errors.Is(got.err, pgx.ErrNoRows):
						t.Errorf("the next caller's read = %q, error %v; want no row", got.read, got.err)
					case c.gone != "" && (!errors.As(got.err, &pgErr) || pgErr.Code != c.gone):
						t.Errorf("the next caller's read = %q, error %v; want SQLSTATE %s, as the state is gone", got.read, got.err, c.gone)
					}
				})
			}
		})
	}
}

// AC-58 (VEIN-013): the release check keeps a connection only when it can
// tell the connection is clean, and runs after the configuration's own
// AfterRelease hook, which can refuse a connection but not keep one the
// check refuses.
func TestAC58TheReleaseCheckKeepsOnlyAConnectionItFindsClean(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)

	t.Run("AC-58/a connection the check cannot read is destroyed", func(t *testing.T) {
		// next ends the backend of the pool's one connection while it is out
		// of the pool, releases it, and returns the next caller's backend.
		next := func(t *testing.T, open func(context.Context, *pgxpool.Config) (*db.AppPool, error)) (endedPID, nextPID int32, err error) {
			t.Helper()
			cfg := app.Config()
			cfg.MaxConns = 1
			pool, err := open(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			conn, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := conn.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&endedPID); err != nil {
				t.Fatal(err)
			}
			// pg_terminate_backend waits, up to the timeout, for the backend
			// to exit.
			var ended bool
			if err := admin.QueryRow(ctx, "SELECT pg_terminate_backend($1, 10000)", endedPID).Scan(&ended); err != nil || !ended {
				t.Fatalf("end backend %d: %v, %v", endedPID, ended, err)
			}
			conn.Release()
			err = pool.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&nextPID)
			return endedPID, nextPID, err
		}

		// The premise: without the check, the pool keeps the connection, and
		// the next caller gets it.
		if _, _, err := next(t, db.OpenAppConfigWithoutReleaseCheck); err == nil {
			t.Fatal("premise: without the release check, the next caller's query succeeded; want it to fail on the ended connection")
		}

		endedPID, nextPID, err := next(t, db.OpenAppConfig)
		if err != nil || nextPID == endedPID {
			t.Errorf("the next caller ran on backend %d (error %v), want a new connection in place of the ended %d", nextPID, err, endedPID)
		}
	})

	// The configuration's own hook runs first, and the check after it, on the
	// connection as the hook leaves it; a connection the hook refuses is
	// destroyed without the check. Each case has a pool of one connection: the
	// statement under test holds it, so every earlier release has returned
	// when it reads the counter, and the barrier after it can take the
	// connection, or a new one in its place, only once the hooks of that one
	// release have returned.
	const ownHook = "the configuration's own AfterRelease"
	ownHookCases := []struct {
		name string
		own  bool   // what the configuration's own hook returns
		stmt string // the statement under test, which leaves the connection clean or not
		// check is whether the check runs after the own hook, and kept
		// whether the connection is lent again.
		check, kept bool
	}{
		{name: "AC-58/an own hook that returns true on a connection left with app.org_id set for the session is overruled, and the connection destroyed",
			own: true, stmt: "SELECT pg_catalog.set_config('app.org_id', pg_catalog.gen_random_uuid()::text, false)", check: true},
		{name: "AC-58/an own hook that returns false has the connection destroyed, and the check does not run",
			own: false, stmt: "SELECT 1"},
		{name: "AC-58/an own hook that returns true on a clean connection has it kept, on the same backend across two statements",
			own: true, stmt: "SELECT 1", check: true, kept: true},
	}
	for _, tc := range ownHookCases {
		t.Run(tc.name, func(t *testing.T) {
			var log eventLog
			var calls atomic.Int64
			var verdict atomic.Bool
			verdict.Store(true)
			cfg := app.Config()
			cfg.MaxConns = 1
			cfg.ConnConfig.Tracer = &log
			cfg.AfterRelease = func(conn *pgx.Conn) bool {
				calls.Add(1)
				log.add(conn, ownHook)
				return verdict.Load()
			}
			pool, err := db.OpenAppConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()

			conn, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			before := calls.Load()
			var pid int32
			if err := conn.QueryRow(ctx, "SELECT pg_catalog.pg_backend_pid()").Scan(&pid); err != nil {
				t.Fatal(err)
			}
			verdict.Store(tc.own)
			if _, err := conn.Exec(ctx, tc.stmt); err != nil {
				t.Fatal(err)
			}
			conn.Release()

			barrier, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer barrier.Release()
			released := calls.Load() - before
			events, ok := after(log.of(uint32(pid)), tc.stmt)
			verdict.Store(true)
			var nextPID int32
			if err := barrier.QueryRow(ctx, "SELECT pg_catalog.pg_backend_pid()").Scan(&nextPID); err != nil {
				t.Fatal(err)
			}

			if !ok {
				t.Fatalf("premise: the statement under test is not among those backend %d ran", pid)
			}
			if released != 1 {
				t.Errorf("the configuration's own hook ran %d times for the one release, want once", released)
			}
			want := []string{ownHook}
			if tc.check {
				want = append(want, db.SessionState)
			}
			if !slices.Equal(events, want) {
				t.Errorf("after the statement, backend %d ran %q, want %q", pid, events, want)
			}
			switch {
			case tc.kept && nextPID != pid:
				t.Errorf("the next statement ran on backend %d, want %d, the connection the release kept", nextPID, pid)
			case !tc.kept && nextPID == pid:
				t.Errorf("the next statement ran on backend %d, the connection released; want it destroyed", nextPID)
			}
		})
	}

	t.Run("AC-58/Config leaves the release check out, so a pool opened from it checks once", func(t *testing.T) {
		// testdb.New opens its pool from a URL, whose configuration has no
		// AfterRelease hook of its own.
		if app.Config().AfterRelease != nil {
			t.Error("AppPool.Config returns an AfterRelease hook for a pool opened with none: the release check, " +
				"which OpenAppConfig would then add a second time")
		}
	})
}

// AC-58 (VEIN-013): the release check finds nothing to destroy a connection
// for in what ordinary use leaves on it: InOrg's committed transaction, whose
// app.org_id ended with it, and the statements pgx prepares and caches on its
// own for the queries it runs. So a pool of one connection keeps it, on the
// same backend, across an InOrg and two ordinary queries.
func TestAC58TheReleaseCheckKeepsAConnectionOrdinaryUseLeaves(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	for _, o := range appOpeners(t, app) {
		t.Run("AC-58/"+o.name+" keeps the connection after an InOrg commit and ordinary queries", func(t *testing.T) {
			cfg := app.Config()
			cfg.MaxConns = 1
			pool, err := o.open(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()

			orgID := testdb.NewID(t, pool)
			deleteOrgWhenDone(t, admin, orgID)
			var inOrgPID int32
			testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
				inOrgPID = testdb.BackendPID(t, tx)
				_, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", orgID)
				return err
			})
			// pgx prepares a query under a name of its own on first use, and
			// keeps it for the next.
			const query = "SELECT pg_catalog.pg_backend_pid(), (SELECT count(*) FROM pg_catalog.pg_prepared_statements WHERE NOT from_sql)::int"
			var pids [2]int32
			var cached int
			for i := range pids {
				if err := pool.QueryRow(ctx, query).Scan(&pids[i], &cached); err != nil {
					t.Fatal(err)
				}
			}
			if cached == 0 {
				t.Fatal("premise: the connection holds no statement pgx prepared, so this shows nothing about its statement cache")
			}
			if pids[0] != inOrgPID || pids[1] != inOrgPID {
				t.Errorf("after InOrg on backend %d, the two queries ran on backends %d and %d; want the same connection kept throughout",
					inOrgPID, pids[0], pids[1])
			}
		})
	}
}

// AC-58 (VEIN-013): pgx's Prepare names a statement whose name is its own
// text stmt_ and the first 24 bytes of the text's SHA-256 in hex, as its
// cache names one stmtcache_ and the same digits. The release check keeps a
// statement under either name when the name is the one pgx derives from the
// statement's text, also for a text that is not ASCII: a pool of one
// connection keeps it, on the same backend, across an InOrg that prepares
// such statements and two ordinary queries.
func TestAC58TheReleaseCheckKeepsAStatementUnderTheNamePgxDerivesFromItsText(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	// Each text is new to every connection, and not ASCII.
	byText := "SELECT count(*)::int FROM orgs WHERE name <> 'Ward é " + randomSuffix(t) + "'"
	cached := "SELECT count(*)::int FROM orgs WHERE name <> 'Station ü " + randomSuffix(t) + "'"
	for _, o := range appOpeners(t, app) {
		t.Run("AC-58/"+o.name+" keeps a connection holding a statement prepared with its text as its name, and a cached one", func(t *testing.T) {
			cfg := app.Config()
			cfg.MaxConns = 1
			pool, err := o.open(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()

			orgID := testdb.NewID(t, pool)
			deleteOrgWhenDone(t, admin, orgID)
			var inOrgPID int32
			testdb.InOrg(t, pool, orgID, func(tx pgx.Tx) error {
				inOrgPID = testdb.BackendPID(t, tx)
				if _, err := tx.Exec(ctx, "INSERT INTO orgs (id, name) VALUES ($1, 'A')", orgID); err != nil {
					return err
				}
				if _, err := tx.Prepare(ctx, byText, byText); err != nil {
					return err
				}
				for _, q := range []string{byText, cached} {
					var n int
					if err := tx.QueryRow(ctx, q).Scan(&n); err != nil {
						return err
					}
				}
				return nil
			})
			// COLLATE "C" sorts by byte, as slices.Sort does, whatever the
			// database's collation.
			const query = `SELECT pg_catalog.pg_backend_pid(), ARRAY(SELECT s.name::text FROM pg_catalog.pg_prepared_statements s
				WHERE NOT s.from_sql AND s.statement IN ($1, $2) ORDER BY s.name::text COLLATE "C")`
			want := []string{pgxStatementName("stmt_", byText), pgxStatementName("stmtcache_", cached)}
			slices.Sort(want)
			var pids [2]int32
			var names []string
			for i := range pids {
				if err := pool.QueryRow(ctx, query, byText, cached).Scan(&pids[i], &names); err != nil {
					t.Fatal(err)
				}
			}
			if !slices.Equal(names, want) {
				t.Fatalf("premise: the connection holds the statements %q for the two texts, want %q", names, want)
			}
			if pids[0] != inOrgPID || pids[1] != inOrgPID {
				t.Errorf("after InOrg on backend %d, the two queries ran on backends %d and %d; want the same connection kept throughout",
					inOrgPID, pids[0], pids[1])
			}
		})
	}
}

// pgxStatementName returns the name pgx v5 gives a statement whose text is
// sql: prefix, stmt_ from Prepare with the text as the name, or stmtcache_
// from its statement cache, and the first 24 bytes of the text's SHA-256 in
// hex.
func pgxStatementName(prefix, sql string) string {
	digest := sha256.Sum256([]byte(sql))
	return prefix + hex.EncodeToString(digest[:24])
}

// deleteOrgWhenDone deletes the organisation row orgID through admin, the
// schema owner's pool, when the test ends, so that a test's committed row
// does not stay in the shared test database.
func deleteOrgWhenDone(t *testing.T, admin *pgxpool.Pool, orgID string) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM public.orgs WHERE id = $1", orgID); err != nil {
			t.Errorf("delete organisation %s: %v", orgID, err)
		}
	})
}

// AC-58 (VEIN-013): a configuration may set the role a connection starts
// with, as options=-c role=… does, and OpenApp checks that role too. The
// release check compares the role a released connection has with the one it
// started with, not with its login role: it keeps such a connection while it
// keeps that role, and destroys it once it leaves it.
func TestAC58TheReleaseCheckComparesTheRoleWithTheOneTheConnectionStartedWith(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	startRole := scratchRole(t, admin, "NOLOGIN")
	if _, err := admin.Exec(ctx, "GRANT "+startRole+" TO "+pgx.Identifier{currentUser(t, app)}.Sanitize()); err != nil {
		t.Fatal(err)
	}

	for _, o := range appOpeners(t, app) {
		t.Run("AC-58/"+o.name+" keeps a connection on the role it started with, and destroys it once it leaves that role", func(t *testing.T) {
			cfg := app.Config()
			cfg.MaxConns = 1
			if cfg.ConnConfig.RuntimeParams == nil {
				cfg.ConnConfig.RuntimeParams = map[string]string{}
			}
			cfg.ConnConfig.RuntimeParams["options"] = "-c role=" + startRole
			pool, err := o.open(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()

			state := func() (pid int32, role string) {
				t.Helper()
				if err := pool.QueryRow(ctx, "SELECT pg_catalog.pg_backend_pid(), current_user::text").Scan(&pid, &role); err != nil {
					t.Fatal(err)
				}
				return pid, role
			}
			firstPID, role := state()
			if role != startRole {
				t.Fatalf("premise: the connection runs as %q, want %q, the role its configuration starts it with", role, startRole)
			}
			if pid, _ := state(); pid != firstPID {
				t.Errorf("the next statement ran on backend %d, want %d: the connection kept the role it started with", pid, firstPID)
			}
			if _, err := pool.Exec(ctx, "SET ROLE NONE"); err != nil {
				t.Fatal(err)
			}
			if pid, role := state(); pid == firstPID || role != startRole {
				t.Errorf("after SET ROLE NONE on backend %d, the next statement ran on backend %d as %q; want a new connection, as %q",
					firstPID, pid, role, startRole)
			}
		})
	}
}

// AC-58 (VEIN-013): the release check takes the roles a connection has once
// the configuration's own AfterConnect has run as the ones it started with,
// so a hook that runs SET ROLE starts each connection on that role, and the
// pool keeps the connection while it stays on it.
func TestAC58TheReleaseCheckTakesTheRolesTheConfigurationsAfterConnectLeaves(t *testing.T) {
	ctx := context.Background()
	admin := testdb.Admin(t)
	app := testdb.New(t)
	startRole := scratchRole(t, admin, "NOLOGIN")
	if _, err := admin.Exec(ctx, "GRANT "+startRole+" TO "+pgx.Identifier{currentUser(t, app)}.Sanitize()); err != nil {
		t.Fatal(err)
	}

	t.Run("AC-58/an AfterConnect that runs SET ROLE has the connection kept on that role, on the same backend across two statements", func(t *testing.T) {
		cfg := app.Config()
		cfg.MaxConns = 1
		cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
			_, err := conn.Exec(ctx, "SET ROLE "+startRole)
			return err
		}
		pool, err := db.OpenAppConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()

		var pids [2]int32
		var roles [2]string
		for i := range pids {
			if err := pool.QueryRow(ctx, "SELECT pg_catalog.pg_backend_pid(), current_user::text").Scan(&pids[i], &roles[i]); err != nil {
				t.Fatal(err)
			}
		}
		if roles[0] != startRole || roles[1] != startRole {
			t.Fatalf("premise: the statements ran as %q and %q, want %q, the role the AfterConnect set", roles[0], roles[1], startRole)
		}
		if pids[0] != pids[1] {
			t.Errorf("the two statements ran on backends %d and %d; want the connection kept, on one backend", pids[0], pids[1])
		}
	})
}

// AC-58 (VEIN-013): a release check that fails, such as one that does not
// finish within its timeout, destroys the connection and is logged, with the
// connection's backend PID and the error; a check that finds the connection
// dirty destroys it without a log entry, as that is no failure.
func TestAC58AFailedReleaseCheckIsLogged(t *testing.T) {
	ctx := context.Background()
	app := testdb.New(t)
	logs := recordLogs(t)

	tests := []struct {
		name string
		open func(context.Context, *pgxpool.Config) (*db.AppPool, error)
		stmt string // run on the connection before it is released
		// logged is whether the release is logged.
		logged bool
	}{
		{name: "AC-58/a check that does not finish within its timeout destroys the connection, and is logged",
			open: func(ctx context.Context, cfg *pgxpool.Config) (*db.AppPool, error) {
				return db.OpenAppConfigWithReleaseTimeout(ctx, cfg, time.Nanosecond)
			},
			stmt: "SELECT 1", logged: true},
		{name: "AC-58/a check that finds the connection dirty destroys it, with no log entry",
			open: db.OpenAppConfig,
			stmt: "SELECT pg_catalog.set_config('app.org_id', pg_catalog.gen_random_uuid()::text, false)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := app.Config()
			cfg.MaxConns = 1
			pool, err := tc.open(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()

			// The pool's one connection: every earlier release has returned.
			conn, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			pid := conn.Conn().PgConn().PID()
			if _, err := conn.Exec(ctx, tc.stmt); err != nil {
				t.Fatal(err)
			}
			conn.Release()
			// The barrier: the release of pid has returned.
			barrier, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			nextPID := barrier.Conn().PgConn().PID()
			barrier.Release()

			if nextPID == pid {
				t.Errorf("the next caller got backend %d, the connection released; want it destroyed", pid)
			}
			records := logs.of(pid)
			if !tc.logged {
				for _, r := range records {
					t.Errorf("the release of backend %d was logged: %s %q", pid, r.Level, r.Message)
				}
				return
			}
			if len(records) != 1 {
				t.Fatalf("the release of backend %d was logged %d times, want once", pid, len(records))
			}
			r := records[0]
			var logged error
			r.Attrs(func(a slog.Attr) bool {
				if err, ok := a.Value.Any().(error); ok && a.Key == "err" {
					logged = err
				}
				return true
			})
			if r.Level != slog.LevelWarn || !errors.Is(logged, context.DeadlineExceeded) {
				t.Errorf("the release of backend %d was logged at %s, %q, error %v; want a warning with an error wrapping %v",
					pid, r.Level, r.Message, logged, context.DeadlineExceeded)
			}
		})
	}
}

// appOpener is one way to make an AppPool from a pool configuration.
type appOpener struct {
	name string
	open func(context.Context, *pgxpool.Config) (*db.AppPool, error)
}

// appOpeners returns both ways to make an AppPool: OpenAppConfig, and OpenApp
// on app's URL, with the configuration's pool size and its options parameter,
// if any, in the URL.
func appOpeners(t *testing.T, app *db.AppPool) []appOpener {
	t.Helper()
	appURL := parseURL(t, app.Config().ConnString())
	return []appOpener{
		{"OpenAppConfig", db.OpenAppConfig},
		{"OpenApp", func(ctx context.Context, cfg *pgxpool.Config) (*db.AppPool, error) {
			u := *appURL
			q := u.Query()
			q.Set("pool_max_conns", strconv.Itoa(int(cfg.MaxConns)))
			if options, ok := cfg.ConnConfig.RuntimeParams["options"]; ok {
				q.Set("options", options)
			}
			// pgx does not read "+" in a query value as a space.
			u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
			return db.OpenApp(ctx, u.String())
		}},
	}
}

// logRecords holds what slog's default logger logs while a test runs.
type logRecords struct {
	mu      sync.Mutex
	records []slog.Record
}

// recordLogs makes slog's default logger record what it logs in the
// returned logRecords until the test ends.
func recordLogs(t *testing.T) *logRecords {
	t.Helper()
	l := &logRecords{}
	old := slog.Default()
	slog.SetDefault(slog.New(l))
	t.Cleanup(func() { slog.SetDefault(old) })
	return l
}

// of returns the records whose pid attribute is pid.
func (l *logRecords) of(pid uint32) []slog.Record {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []slog.Record
	for _, r := range l.records {
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == "pid" && a.Value.Kind() == slog.KindUint64 && a.Value.Uint64() == uint64(pid) {
				out = append(out, r)
				return false
			}
			return true
		})
	}
	return out
}

// Enabled records every level.
func (l *logRecords) Enabled(context.Context, slog.Level) bool { return true }

// Handle records r.
func (l *logRecords) Handle(_ context.Context, r slog.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.records = append(l.records, r.Clone())
	return nil
}

// WithAttrs drops attrs: no code under test adds any.
func (l *logRecords) WithAttrs([]slog.Attr) slog.Handler { return l }

// WithGroup drops the group: no code under test opens one.
func (l *logRecords) WithGroup(string) slog.Handler { return l }
