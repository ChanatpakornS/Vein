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
// or the owner of a table with row-level security.
var ErrRoleBypassesRLS = errors.New("database role bypasses row-level security")

// ErrNotMigrated reports a database where no table has row-level security
// yet, so OpenApp cannot check its role.
var ErrNotMigrated = errors.New("no table has row-level security yet; run Migrate first")

// OpenApp connects like Open, for the application's tenant queries, and
// refuses with ErrRoleBypassesRLS a connection that row-level security would
// not restrict, because tenant isolation rests on it. It returns the pool as
// an AppPool, the only pool InOrg takes. Use Open only for the schema owner,
// to migrate.
//
// Call OpenApp after Migrate. Before the migrations have run, no table has
// row-level security, so OpenApp cannot tell whether the role owns a tenant
// table, and it refuses with ErrNotMigrated.
//
// The check covers what pgx adds to url, such as a user taken from PGUSER;
// both the session's login role and its current role, since RESET ROLE
// returns to the login role; and every role either is a member of, with or
// without inheritance, since the session can SET ROLE to any of them.
func OpenApp(ctx context.Context, url string) (*AppPool, error) {
	pool, err := Open(ctx, url)
	if err != nil {
		return nil, err
	}
	return checked(ctx, pool)
}

// OpenAppConfig is OpenApp for a pool configuration, such as one parsed from
// a URL and then given a smaller MaxConns. It makes the same checks.
func OpenAppConfig(ctx context.Context, cfg *pgxpool.Config) (*AppPool, error) {
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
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
// Every connection in a pool uses the same settings, so one connection
// answers for all.
func checkAppRole(ctx context.Context, pool *pgxpool.Pool) error {
	// A session can SET ROLE to every role its login role is a member of,
	// and takes on that role's SUPERUSER and BYPASSRLS attributes, which are
	// never inherited, and its ownership. The owner of a table skips its
	// policies unless the table forces row-level security. pg_has_role with
	// MEMBER counts every membership, including NOINHERIT ones and the role
	// itself; a superuser is a member of every role.
	rows, err := pool.Query(ctx, `
		SELECT s.rolname, m.rolname, m.rolsuper, m.rolbypassrls,
		       EXISTS (SELECT 1 FROM pg_class c
		               WHERE c.relowner = m.oid AND c.relrowsecurity AND NOT c.relforcerowsecurity)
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

	var anyRLSTable bool
	if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_class WHERE relrowsecurity)").Scan(&anyRLSTable); err != nil {
		return fmt.Errorf("check role: %w", err)
	}
	if !anyRLSTable {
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
// transaction. If fn returns an error, the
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
	if _, err := tx.Exec(ctx, "SELECT set_config('app.org_id', $1, true)", orgID); err != nil {
		return fmt.Errorf("organisation transaction: set organisation: %w", err)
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
