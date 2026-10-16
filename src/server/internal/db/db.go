// Package db connects to PostgreSQL, applies migrations, and scopes work to
// one organisation.
//
// Tenant isolation (AC-58) is enforced by row-level security. Every tenant
// table has an org_id column that defaults to current_org_id() and a policy
// that hides rows of other organisations. Run tenant queries inside InOrg; do
// not filter or insert org_id by hand.
package db

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
)

// ErrNotFound reports a row that does not exist or belongs to another organisation.
var ErrNotFound = errors.New("not found")

// ErrOpenCursor reports a connection that still holds a cursor declared WITH
// HOLD in an earlier transaction, whose rows may be another organisation's.
// InOrg refuses to scope a transaction on it, and closes the cursor.
var ErrOpenCursor = errors.New("the connection holds a cursor from an earlier transaction")

// ErrInvalidOrgID reports an organisation ID that is not a UUID in its
// canonical 36-character form, or is the nil UUID.
var ErrInvalidOrgID = errors.New("invalid organisation ID")

// Open connects to PostgreSQL and checks the connection. Errors never quote
// url, because it may carry a password.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := parseConfig(url)
	if err != nil {
		return nil, err
	}
	return connect(ctx, cfg)
}

// parseConfig parses url for Open and OpenApp. Its errors never quote url.
func parseConfig(url string) (*pgxpool.Config, error) {
	// pgx reads an empty connection string as "use the PG* environment
	// variables", which may name a superuser that row-level security does
	// not apply to.
	if url == "" {
		return nil, errors.New("open database: empty connection string")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// pgx's parse errors quote the connection string and mask its
		// password only on a best-effort basis, so they are not passed on.
		return nil, errors.New("open database: invalid connection string (not shown, because it may contain a password)")
	}
	return cfg, nil
}

// connect opens a pool on cfg and checks that the database answers.
func connect(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// ErrRoleBypassesRLS reports a connection whose session can act as a role
// row-level security does not restrict: a superuser, a role with BYPASSRLS,
// or the owner of a table with row-level security, forced or not.
var ErrRoleBypassesRLS = errors.New("database role bypasses row-level security")

// ErrNotMigrated reports a database with no tenant_isolation policy yet, so
// OpenApp cannot check its role against the tenant tables.
var ErrNotMigrated = errors.New("no tenant_isolation policy exists yet; run Migrate first")

// OpenApp connects like Open, for the application's tenant queries, and
// refuses with ErrRoleBypassesRLS a connection that row-level security would
// not restrict, because tenant isolation rests on it. It returns the pool as
// an AppPool, the only pool InOrg takes. Use Open only for the schema owner,
// to migrate.
//
// Call OpenApp after Migrate. Before migration 0001 has run, no
// tenant_isolation policy exists, so OpenApp cannot tell whether the role
// owns a tenant table, and it refuses with ErrNotMigrated. A table with
// row-level security alone, such as another application's, does not count.
//
// The check covers what pgx adds to url, such as a user taken from PGUSER;
// the role that logged the session in, which SET SESSION AUTHORIZATION
// leaves in place and RESET SESSION AUTHORIZATION returns to; the session
// role, which RESET ROLE returns to; the current role; and every role any of
// these is a member of in any way, a membership granted WITH INHERIT FALSE
// or WITH SET FALSE included, since the session can SET ROLE to most of them
// and the check does not tell which. It refuses the owner of any table with
// row-level security, forced or not, since an owner can turn it off. The
// pool runs the check on every connection it opens, not only the first,
// within 5 seconds, and closes one it refuses or cannot check in time, which
// fails the call that needed the connection: with the refusal, or, if the
// check ran out of time, with an error wrapping context.DeadlineExceeded.
//
// The pool checks each connection released to it, within 2 seconds, and
// destroys one that it cannot check, logging why, or that still holds any
// of these: a cursor declared WITH HOLD; a temporary table or other
// temporary relation, type or function; a LISTEN; a session-level advisory
// lock; a statement prepared with SQL PREPARE, or under any name but the
// one pgx derives from the statement's own text for the statements it
// prepares itself; a current or session role other than the ones the
// connection started with; or app.org_id set for the session. It does not
// see another custom setting set for the session, such as SET app.note = …,
// which PostgreSQL does not list, nor an ordinary setting set for the
// session, such as search_path, application_name or statement_timeout, nor a
// temporary operator, collation or text-search object, which it does not
// look for; each of these reaches the next caller on the connection.
func OpenApp(ctx context.Context, url string) (*AppPool, error) {
	cfg, err := parseConfig(url)
	if err != nil {
		return nil, err
	}
	return openApp(ctx, cfg, releaseCheckTimeout)
}

// OpenAppConfig is OpenApp for a pool configuration, such as one parsed from
// a URL and then given a smaller MaxConns. It makes the same checks, and its
// pool checks released connections as OpenApp's does. cfg's own AfterRelease
// hook, if any, runs first: a connection it refuses is destroyed unchecked,
// and one it would keep is still checked, as the hook left it. The pool
// keeps a copy of cfg, so a change the caller makes to cfg afterwards, such
// as another user, never reaches the connections the pool opens later.
// OpenAppConfig refuses a cfg that sets PrepareConn, BeforeAcquire or
// ShouldPing, or whose ConnConfig.Tracer is a pgxpool.AcquireTracer, each of
// which pgxpool runs on a connection each time it lends it, after the
// release check. A tracer that is only a pgx.QueryTracer or a
// pgxpool.ReleaseTracer is accepted: pgxpool traces a release before the
// release check runs.
//
// The pool checks the role of every connection it opens, after cfg's own
// AfterConnect hook, if any, has run on it. The check refuses a role that
// row-level security would not restrict, but not another server or database,
// nor another role it would restrict, so cfg's hooks, such as BeforeConnect
// and AfterConnect, and its DialFunc and fallbacks, must still not change the
// role or the server a connection reaches. The release check takes the roles
// a connection has once cfg's AfterConnect has run as the ones it started
// with. The pool then checks the new connection for the session state the
// release check looks for, and refuses one cfg's AfterConnect left any on,
// such as a LISTEN, as it refuses a role.
func OpenAppConfig(ctx context.Context, cfg *pgxpool.Config) (*AppPool, error) {
	if cfg == nil {
		return nil, errors.New("open database: no pool configuration")
	}
	if cfg.ConnConfig == nil {
		return nil, errors.New("open database: no connection configuration")
	}
	// pgxpool keeps the configuration it is given and reads it again for
	// every connection it opens, so it gets a copy no caller holds.
	return openApp(ctx, cfg.Copy(), releaseCheckTimeout)
}

// openApp opens a pool on cfg, which no caller may hold, and returns it as an
// AppPool if checkAppRole accepts its first connection; otherwise it closes
// it and returns the refusal. The pool runs checkAppRole on every connection
// it opens, after cfg's own AfterConnect hook, if any (see
// checkEachConnection). The pool destroys each connection released with
// session state, once cfg's own AfterRelease hook, if any, has run, checking
// it within releaseTimeout (see keepIfNoSessionState), which must be
// positive.
func openApp(ctx context.Context, cfg *pgxpool.Config, releaseTimeout time.Duration) (*AppPool, error) {
	// A timeout of zero or less leaves the check no time to run; a pool
	// without it is only for tests (see openAppWithoutReleaseCheck).
	if releaseTimeout <= 0 {
		return nil, fmt.Errorf("open database: the release check's timeout is %v; want a positive one", releaseTimeout)
	}
	return startAppPool(ctx, cfg, keepIfNoSessionState(cfg.AfterRelease, releaseTimeout))
}

// openAppWithoutReleaseCheck is openApp without the release check: the pool
// runs cfg's own AfterRelease hook, if any, alone. Only tests call it, to
// show what the check prevents.
func openAppWithoutReleaseCheck(ctx context.Context, cfg *pgxpool.Config) (*AppPool, error) {
	return startAppPool(ctx, cfg, cfg.AfterRelease)
}

// startAppPool opens a pool on cfg, which no caller may hold, with
// afterRelease as its AfterRelease hook, and returns it as an AppPool as
// openApp does.
func startAppPool(ctx context.Context, cfg *pgxpool.Config, afterRelease func(*pgx.Conn) bool) (*AppPool, error) {
	// pgxpool runs these on a connection each time it is acquired, after the
	// release check and before the caller's statement, so session state they
	// leave would reach the caller unchecked. Its default ShouldPing only
	// pings, which leaves none.
	if cfg.PrepareConn != nil {
		return nil, errors.New("open database: the configuration sets PrepareConn, which would run after the release check")
	}
	if cfg.BeforeAcquire != nil {
		return nil, errors.New("open database: the configuration sets BeforeAcquire, which would run after the release check")
	}
	if cfg.ShouldPing != nil {
		return nil, errors.New("open database: the configuration sets ShouldPing, which would run after the release check")
	}
	// A ReleaseTracer is told of a release before the release check runs,
	// so the check sees what it leaves; an AcquireTracer is handed the
	// connection it lends, after the check.
	if _, ok := cfg.ConnConfig.Tracer.(pgxpool.AcquireTracer); ok {
		return nil, errors.New("open database: the configuration's connection tracer is a pgxpool.AcquireTracer, which would run after the release check")
	}
	app := &AppPool{afterConnect: cfg.AfterConnect, afterRelease: cfg.AfterRelease}
	cfg.AfterConnect = checkEachConnection(app.afterConnect)
	cfg.AfterRelease = afterRelease
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// The pool opens a connection for Ping, unless one it opened in the
	// background is idle by then; either way the check has run on it.
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("open app database: %w", err)
	}
	app.pool = pool
	return app, nil
}

// checkEachConnection returns a pgxpool AfterConnect hook that runs own, the
// configuration's own hook, if any, and then, on the connection own leaves,
// checkAppRole, records the connection's roles for the release check, and
// refuses it with errStateAtConnect if it holds session state (see
// sessionState), all within connectCheckTimeout. pgxpool closes a connection
// the hook returns an error for, and the acquire that needed it fails with
// that error.
func checkEachConnection(own func(context.Context, *pgx.Conn) error) func(context.Context, *pgx.Conn) error {
	return func(ctx context.Context, conn *pgx.Conn) error {
		if own != nil {
			if err := own(ctx, conn); err != nil {
				return err
			}
		}
		// pgxpool goes on opening a connection after the acquire that asked
		// for it gives up, so the checks get a deadline of their own; own
		// keeps the context pgxpool gave it.
		ctx, cancel := context.WithTimeout(ctx, connectCheckTimeout)
		defer cancel()
		if err := checkAppRole(ctx, conn); err != nil {
			return fmt.Errorf("check new connection: %w", err)
		}
		// The release check compares the connection's roles with these, the
		// ones checkAppRole accepted: a configuration may start the session
		// with a current role other than its session role.
		var roles sessionRoles
		if err := conn.QueryRow(ctx, "SELECT current_user::text, session_user::text").Scan(&roles.current, &roles.session); err != nil {
			return fmt.Errorf("check new connection: read its roles: %w", err)
		}
		conn.PgConn().CustomData()[sessionRolesKey] = roles
		// Session state own left, such as app.org_id set for the session,
		// would reach the first caller before any release check ran.
		dirty, err := querySessionState(ctx, conn, roles)
		if err != nil {
			return fmt.Errorf("check new connection: %w", err)
		}
		if dirty {
			return fmt.Errorf("check new connection: %w", errStateAtConnect)
		}
		return nil
	}
}

// errStateAtConnect reports a new connection that holds session state (see
// sessionState) once the configuration's own AfterConnect hook has run.
var errStateAtConnect = errors.New("the connection holds session state once the configuration's AfterConnect has run")

// sessionRoles are a connection's current role and session role.
type sessionRoles struct{ current, session string }

// sessionRolesKey is where checkEachConnection keeps a connection's
// sessionRoles in its pgconn custom data.
const sessionRolesKey = "github.com/ChanatpakornS/Vein/src/server/internal/db.sessionRoles"

// releaseCheckTimeout bounds the query that checks a released connection in
// the pools OpenApp and OpenAppConfig make.
const releaseCheckTimeout = 2 * time.Second

// connectCheckTimeout bounds the queries that check a new connection, once
// the configuration's own AfterConnect hook has run (see
// checkEachConnection).
const connectCheckTimeout = 5 * time.Second

// sessionState selects whether a connection holds any of these, which
// outlive the transaction that made them, given the current role ($1) and
// session role ($2) the connection started with:
//   - a cursor declared WITH HOLD (outside a transaction, only such a cursor
//     is open), which hands out the rows it read;
//   - a relation, type or function in the session's temporary schema, such
//     as a temporary table created ON COMMIT PRESERVE ROWS, an enum type or
//     domain, or a function, which may hold rows or values taken from them;
//   - a channel the session listens on, whose name may be such a value;
//   - a session-level advisory lock of this backend, which would keep other
//     callers waiting;
//   - a prepared statement made by SQL PREPARE, which pgx never sends, or
//     one whose name is not the name pgx v5 derives from the statement's
//     own text, stmtcache_ (its cache) or stmt_ (Prepare with the text as
//     the name) and the first 24 bytes of the text's SHA-256 in hex, such as
//     one made through a transaction under a name of the caller's, however
//     like pgx's it looks; either may return a value taken from rows. A
//     statement pgx names so is kept, and the next caller can read its
//     text, so a value pasted into SQL, rather than passed as a parameter,
//     reaches the next caller;
//   - a current role or session role other than those it started with, as
//     SET ROLE leaves one, under which the next caller would run;
//   - app.org_id set for the session, which row-level security then applies
//     outside InOrg. InOrg sets it for its transaction only, which leaves it
//     empty afterwards.
//
// It does not see a custom setting other than app.org_id set for the
// session, such as SET app.note = …: PostgreSQL leaves custom settings out
// of pg_settings and SHOW ALL, so no query can list them. Nor an ordinary
// setting set for the session, such as search_path, application_name or
// statement_timeout, which it does not look at. Nor a temporary
// operator, collation or text-search object, such as a configuration or
// dictionary, which leaves no relation, type or function in the temporary
// schema and which it does not look for. Nor a row written to a table,
// which is no session state.
//
// Every relation and function name carries its schema: a session that puts
// pg_temp first on its search_path finds a temporary view named pg_class
// before pg_catalog's, and functions in pg_temp are never found unqualified.
// Operators, such as = and <>, resolve through search_path, which is safe
// only while the app role can create nothing outside pg_temp, which
// TestAC58EveryTableHasTheTenantPolicy checks.
const sessionState = `
	SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_cursors WHERE is_holdable)
	    OR (pg_catalog.pg_my_temp_schema() <> 0
	        AND (EXISTS (SELECT 1 FROM pg_catalog.pg_class WHERE relnamespace = pg_catalog.pg_my_temp_schema())
	          OR EXISTS (SELECT 1 FROM pg_catalog.pg_type WHERE typnamespace = pg_catalog.pg_my_temp_schema())
	          OR EXISTS (SELECT 1 FROM pg_catalog.pg_proc WHERE pronamespace = pg_catalog.pg_my_temp_schema())))
	    OR EXISTS (SELECT 1 FROM pg_catalog.pg_listening_channels())
	    OR EXISTS (SELECT 1 FROM pg_catalog.pg_locks WHERE locktype = 'advisory' AND pid = pg_catalog.pg_backend_pid())
	    OR EXISTS (SELECT 1 FROM pg_catalog.pg_prepared_statements s,
	               LATERAL (SELECT pg_catalog.encode(pg_catalog.substring(
	                   pg_catalog.sha256(pg_catalog.convert_to(s.statement, 'UTF8')), 1, 24), 'hex') AS digest) d
	               WHERE s.from_sql OR NOT coalesce(s.name IN ('stmtcache_' || d.digest, 'stmt_' || d.digest), false))
	    OR current_user <> $1 OR session_user <> $2
	    OR coalesce(pg_catalog.current_setting('app.org_id', true), '') <> ''`

// keepIfNoSessionState returns a pgxpool AfterRelease hook that runs own,
// the configuration's own hook, if any, first, and destroys the connection
// if own returns false, without checking it. Otherwise it checks the
// connection as own leaves it, and destroys one holding session state (see
// sessionState), or one it cannot check within timeout; it logs why it
// could not check one. pgxpool keeps the connection from every other caller
// until the hook returns.
func keepIfNoSessionState(own func(*pgx.Conn) bool, timeout time.Duration) func(*pgx.Conn) bool {
	return func(conn *pgx.Conn) bool {
		if own != nil && !own(conn) {
			return false
		}
		dirty, err := hasSessionState(conn, timeout)
		if err != nil {
			// The hook has no context of its own.
			logging.Warn(context.Background(), "db: could not check a released connection for session state, so the pool destroys it",
				"pid", conn.PgConn().PID(), "err", err)
			return false
		}
		return !dirty
	}
}

// hasSessionState reports whether conn holds session state (see
// sessionState), asking within timeout.
func hasSessionState(conn *pgx.Conn, timeout time.Duration) (bool, error) {
	roles, ok := conn.PgConn().CustomData()[sessionRolesKey].(sessionRoles)
	if !ok {
		return false, errors.New("the connection has no record of the roles it started with")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return querySessionState(ctx, conn, roles)
}

// querySessionState reports whether conn holds session state (see
// sessionState), given the roles it started with.
func querySessionState(ctx context.Context, conn *pgx.Conn, roles sessionRoles) (bool, error) {
	var dirty bool
	if err := conn.QueryRow(ctx, sessionState, roles.current, roles.session).Scan(&dirty); err != nil {
		return false, err
	}
	return dirty, nil
}

// appRoleCheck selects every role that the role which logged the session in,
// the session role and the current role are members of, each with whether
// it is a superuser, has BYPASSRLS or owns a table with row-level security,
// and whether the role it is selected for logged the session in. The login
// role is the backend's in pg_stat_activity, which every role can read for
// its own backend and which SET SESSION AUTHORIZATION does not change. Its
// names carry their schema, as the configuration's own AfterConnect hook
// runs on the connection first.
const appRoleCheck = `
	WITH login AS (
	    SELECT a.usesysid FROM pg_catalog.pg_stat_activity a WHERE a.pid = pg_catalog.pg_backend_pid()
	)
	SELECT s.rolname, m.rolname, m.rolsuper, m.rolbypassrls,
	       EXISTS (SELECT 1 FROM pg_catalog.pg_class c WHERE c.relowner = m.oid AND c.relrowsecurity),
	       s.oid IN (SELECT usesysid FROM login)
	FROM pg_catalog.pg_roles s
	JOIN pg_catalog.pg_roles m ON pg_catalog.pg_has_role(s.oid, m.oid, 'MEMBER')
	WHERE s.rolname IN (current_user, session_user) OR s.oid IN (SELECT usesysid FROM login)
	ORDER BY s.oid = m.oid DESC, s.rolname, m.rolname`

// checkAppRole returns an error wrapping ErrRoleBypassesRLS if conn's
// session can act as a role row-level security does not restrict, one
// wrapping ErrNotMigrated if that cannot be told yet, and nil otherwise.
// Each connection answers for itself: the pools OpenApp and OpenAppConfig
// make run it on every connection they open (see checkEachConnection).
func checkAppRole(ctx context.Context, conn *pgx.Conn) error {
	// A session can SET ROLE to most roles its login role is a member of
	// (not one granted WITH SET FALSE), and takes on that role's SUPERUSER
	// and BYPASSRLS attributes, which are never inherited, and its
	// ownership. The owner of a table skips its policies unless the table
	// forces row-level security, and even then can turn it off, so owning
	// any table with row-level security is refused, forced or not.
	// pg_has_role with MEMBER counts every membership, including NOINHERIT
	// and WITH SET FALSE ones and the role itself; a superuser is a member of
	// every role. A session whose login role is a superuser can SET SESSION
	// AUTHORIZATION to any role, so that current_user and session_user both
	// name it, and RESET SESSION AUTHORIZATION returns to the login role at
	// any time; so the login role is checked too.
	rows, err := conn.Query(ctx, appRoleCheck)
	if err != nil {
		return fmt.Errorf("check role: %w", err)
	}
	type role struct {
		session, member              string
		super, bypass, ownsRLSTables bool
		login                        bool
	}
	roles, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (role, error) {
		var r role
		err := row.Scan(&r.session, &r.member, &r.super, &r.bypass, &r.ownsRLSTables, &r.login)
		return r, err
	})
	if err != nil {
		return fmt.Errorf("check role: %w", err)
	}
	if len(roles) == 0 {
		return errors.New("check role: session role not found in pg_roles")
	}
	// Without its login role the check would pass a session it cannot see
	// all of, so it refuses one whose login role it did not find.
	if !slices.ContainsFunc(roles, func(r role) bool { return r.login }) {
		return errors.New("check role: the session's login role not found in pg_stat_activity")
	}
	// describe names the role, and the role it is a member of if that is
	// another one. It does not say the session can become that role: a
	// membership granted WITH SET FALSE cannot, today.
	// When the role is the one that logged the session in, it says so:
	// current_user and session_user may both name another role.
	describe := func(r role, what string) error {
		kind := "role"
		if r.login {
			kind = "login role"
		}
		if r.session == r.member {
			return fmt.Errorf("%s %q %s: %w", kind, r.session, what, ErrRoleBypassesRLS)
		}
		return fmt.Errorf("%s %q is a member of %q, which %s: %w", kind, r.session, r.member, what, ErrRoleBypassesRLS)
	}
	for _, r := range roles {
		if r.super {
			return describe(r, "is a superuser")
		}
	}
	for _, r := range roles {
		if r.bypass {
			return describe(r, "has BYPASSRLS")
		}
	}

	// Migration 0001 creates the first tenant_isolation policy; a table with
	// row-level security alone, such as another application's, does not make
	// the database Vein's.
	var migrated bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_policy WHERE polname = 'tenant_isolation')").Scan(&migrated); err != nil {
		return fmt.Errorf("check role: %w", err)
	}
	if !migrated {
		return fmt.Errorf("cannot check whether the role owns a tenant table: %w", ErrNotMigrated)
	}
	for _, r := range roles {
		if r.ownsRLSTables {
			return describe(r, "owns a table with row-level security")
		}
	}
	return nil
}

// InOrg runs fn in a transaction scoped to one organisation. Row-level
// security limits every statement in fn to that organisation's rows, and new
// rows get its ID by default. The scope ends with the transaction.
//
// orgID must be a UUID in its canonical form other than the nil UUID (see
// ValidOrgID); anything else returns ErrInvalidOrgID without starting a
// transaction. The pool destroys a connection released with a cursor
// declared WITH HOLD; should the connection the pool gives still hold one,
// InOrg closes every such cursor and returns an error wrapping ErrOpenCursor
// before fn runs. If fn returns an error, the transaction is rolled back and
// that error is returned unchanged; otherwise it is committed.
func InOrg(ctx context.Context, pool *AppPool, orgID string, fn func(pgx.Tx) error) error {
	// A missing or malformed ID would leave app.org_id empty or unparsable,
	// so fn would run without an organisation instead of failing here. The
	// error does not quote the ID, because it may be any caller's text.
	if !ValidOrgID(orgID) {
		return fmt.Errorf("organisation transaction: %w", ErrInvalidOrgID)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("organisation transaction: begin: %w", err)
	}
	defer func() {
		// After a commit this is a no-op. On every other path, including a
		// panic in fn, it ends the transaction. If the rollback itself fails,
		// pgx closes the connection, which ends the transaction on the server.
		_ = tx.Rollback(ctx)
	}()
	// A cursor declared WITH HOLD outlives the transaction that read its rows,
	// so on a pooled connection it could hand one organisation's rows to the
	// next. The pool's release check destroys such a connection; in case one
	// gets here anyway, the scoping statement counts holdable cursors in the
	// same round trip and refuses to go on if one is open. It names
	// pg_cursors with its schema, as a session may have put a temporary view
	// of that name ahead of pg_catalog on its search_path.
	var holdable int
	if err := tx.QueryRow(ctx,
		"SELECT (SELECT count(*) FROM pg_catalog.pg_cursors WHERE is_holdable)::int FROM pg_catalog.set_config('app.org_id', $1, true)", orgID,
	).Scan(&holdable); err != nil {
		return fmt.Errorf("organisation transaction: set organisation: %w", err)
	}
	if holdable > 0 {
		// The rollback does not reopen a cursor closed here, so the
		// connection goes back to the pool without it.
		if _, err := tx.Exec(ctx, "CLOSE ALL"); err != nil {
			return fmt.Errorf("organisation transaction: %w; close it: %w", ErrOpenCursor, err)
		}
		return fmt.Errorf("organisation transaction: %w", ErrOpenCursor)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("organisation transaction: commit: %w", err)
	}
	return nil
}

// ConstraintViolated reports whether err was raised by the named constraint or
// unique index. An empty name matches nothing, because many errors, such as a
// row-level security refusal, name no constraint.
func ConstraintViolated(err error, constraint string) bool {
	if constraint == "" {
		return false
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.ConstraintName == constraint
}
