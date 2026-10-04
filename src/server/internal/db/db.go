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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound reports a row that does not exist or belongs to another organisation.
var ErrNotFound = errors.New("not found")

// ErrOpenCursor reports a connection that still holds a cursor declared WITH
// HOLD in an earlier transaction, whose rows may be another organisation's.
// InOrg refuses to scope a transaction on it.
var ErrOpenCursor = errors.New("the connection holds a cursor from an earlier transaction")

// ErrInvalidOrgID reports an organisation ID that is not a UUID in its
// canonical 36-character form, or is the nil UUID.
var ErrInvalidOrgID = errors.New("invalid organisation ID")

// Open connects to PostgreSQL and checks the connection. Errors never quote
// url, because it may carry a password.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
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
// both the session's login role and its current role, since RESET ROLE
// returns to the login role; and every role either is a member of in any
// way, a membership granted WITH INHERIT FALSE or WITH SET FALSE included,
// since the session can SET ROLE to most of them and the check does not
// tell which. It refuses the owner of any table with row-level security,
// forced or not, since an owner can turn it off.
func OpenApp(ctx context.Context, url string) (*AppPool, error) {
	pool, err := Open(ctx, url)
	if err != nil {
		return nil, err
	}
	return checked(ctx, pool)
}

// OpenAppConfig is OpenApp for a pool configuration, such as one parsed from
// a URL and then given a smaller MaxConns. It makes the same checks. The pool
// keeps a copy of cfg, so a change the caller makes to cfg afterwards, such
// as another user, never reaches the connections the pool opens later.
//
// The checks run on one connection, so the configuration's hooks, which run
// for every connection, such as BeforeConnect and AfterConnect, must not
// change the role or the server a connection reaches.
func OpenAppConfig(ctx context.Context, cfg *pgxpool.Config) (*AppPool, error) {
	if cfg == nil {
		return nil, errors.New("open database: no pool configuration")
	}
	// pgxpool keeps the configuration it is given and reads it again for
	// every connection it opens, so it gets a copy no caller holds.
	pool, err := pgxpool.NewWithConfig(ctx, cfg.Copy())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return checked(ctx, pool)
}

// checked returns pool as an AppPool if checkAppRole accepts it, and
// otherwise closes it and returns the refusal.
func checked(ctx context.Context, pool *pgxpool.Pool) (*AppPool, error) {
	if err := checkAppRole(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("open app database: %w", err)
	}
	return &AppPool{pool: pool}, nil
}

// checkAppRole returns an error wrapping ErrRoleBypassesRLS if pool's
// sessions can act as a role row-level security does not restrict, one
// wrapping ErrNotMigrated if that cannot be told yet, and nil otherwise.
// One connection answers for all: the pools OpenApp and OpenAppConfig make
// hold a configuration no caller can change (OpenApp parses its own, and
// OpenAppConfig copies the caller's), so every connection such a pool opens
// uses the settings this one did, as long as the configuration's own hooks
// do not change them (see OpenAppConfig).
func checkAppRole(ctx context.Context, pool *pgxpool.Pool) error {
	// A session can SET ROLE to every role its login role is a member of,
	// and takes on that role's SUPERUSER and BYPASSRLS attributes, which are
	// never inherited, and its ownership. The owner of a table skips its
	// policies unless the table forces row-level security, and even then can
	// turn it off, so owning any table with row-level security is refused,
	// forced or not. pg_has_role with MEMBER counts every membership,
	// including NOINHERIT and WITH SET FALSE ones and the role itself; a
	// superuser is a member of every role.
	rows, err := pool.Query(ctx, `
		SELECT s.rolname, m.rolname, m.rolsuper, m.rolbypassrls,
		       EXISTS (SELECT 1 FROM pg_class c WHERE c.relowner = m.oid AND c.relrowsecurity)
		FROM pg_roles s
		JOIN pg_roles m ON pg_has_role(s.oid, m.oid, 'MEMBER')
		WHERE s.rolname IN (current_user, session_user)
		ORDER BY s.oid = m.oid DESC, s.rolname, m.rolname`)
	if err != nil {
		return fmt.Errorf("check role: %w", err)
	}
	type role struct {
		session, member              string
		super, bypass, ownsRLSTables bool
	}
	roles, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (role, error) {
		var r role
		err := row.Scan(&r.session, &r.member, &r.super, &r.bypass, &r.ownsRLSTables)
		return r, err
	})
	if err != nil {
		return fmt.Errorf("check role: %w", err)
	}
	if len(roles) == 0 {
		return errors.New("check role: session role not found in pg_roles")
	}
	// describe names the role, and the role the session can become if that
	// is another one.
	describe := func(r role, what string) error {
		if r.session == r.member {
			return fmt.Errorf("role %q %s: %w", r.session, what, ErrRoleBypassesRLS)
		}
		return fmt.Errorf("role %q can SET ROLE to %q, which %s: %w", r.session, r.member, what, ErrRoleBypassesRLS)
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
	if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_policy WHERE polname = 'tenant_isolation')").Scan(&migrated); err != nil {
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
// transaction. If the connection the pool gives still holds a cursor declared
// WITH HOLD in an earlier transaction, InOrg returns an error wrapping
// ErrOpenCursor before fn runs. If fn returns an error, the
// transaction is rolled back and that error is returned unchanged; otherwise
// it is committed.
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
	// next. Only such a cursor is holdable, so the scoping statement counts
	// them in the same round trip and refuses to go on if one is open.
	var holdable int
	if err := tx.QueryRow(ctx,
		"SELECT (SELECT count(*) FROM pg_cursors WHERE is_holdable)::int FROM set_config('app.org_id', $1, true)", orgID,
	).Scan(&holdable); err != nil {
		return fmt.Errorf("organisation transaction: set organisation: %w", err)
	}
	if holdable > 0 {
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
