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

// ErrRoleBypassesRLS reports a connection whose role row-level security does
// not restrict: a superuser, a role with BYPASSRLS, or a role with the
// privileges of a table's owner.
var ErrRoleBypassesRLS = errors.New("database role bypasses row-level security")

// OpenApp connects like Open, for the application's tenant queries, and
// refuses with ErrRoleBypassesRLS a connection that row-level security would
// not restrict, because tenant isolation rests on it. Use Open only for the
// schema owner, to migrate.
//
// The check covers what pgx adds to url, such as a user taken from PGUSER,
// and both the session's login role and its current role, since RESET ROLE
// returns to the login role.
func OpenApp(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := Open(ctx, url)
	if err != nil {
		return nil, err
	}
	reason, err := rlsBypass(ctx, pool)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("open app database: check role: %w", err)
	}
	if reason != "" {
		pool.Close()
		return nil, fmt.Errorf("open app database: %s: %w", reason, ErrRoleBypassesRLS)
	}
	return pool, nil
}

// rlsBypass returns why row-level security would not restrict pool's
// sessions, or "" if it would. Every connection in a pool uses the same
// settings, so one connection answers for all.
func rlsBypass(ctx context.Context, pool *pgxpool.Pool) (string, error) {
	// The owner of a table skips its policies unless the table forces row
	// security, and so does any role with the owner's privileges.
	rows, err := pool.Query(ctx, `
		SELECT r.rolname, r.rolsuper, r.rolbypassrls,
		       EXISTS (SELECT 1 FROM pg_class c
		               WHERE c.relrowsecurity AND NOT c.relforcerowsecurity
		                 AND pg_has_role(r.oid, c.relowner, 'USAGE'))
		FROM pg_roles r
		WHERE r.rolname IN (current_user, session_user)
		ORDER BY r.rolname`)
	if err != nil {
		return "", err
	}
	type role struct {
		name                   string
		super, bypass, isOwner bool
	}
	roles, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (role, error) {
		var r role
		err := row.Scan(&r.name, &r.super, &r.bypass, &r.isOwner)
		return r, err
	})
	if err != nil {
		return "", err
	}
	if len(roles) == 0 {
		return "", errors.New("session role not found in pg_roles")
	}
	for _, r := range roles {
		switch {
		case r.super:
			return fmt.Sprintf("role %q is a superuser", r.name), nil
		case r.bypass:
			return fmt.Sprintf("role %q has BYPASSRLS", r.name), nil
		case r.isOwner:
			return fmt.Sprintf("role %q has the privileges of the owner of a table with row-level security", r.name), nil
		}
	}
	return "", nil
}

// InOrg runs fn in a transaction scoped to one organisation. Row-level
// security limits every statement in fn to that organisation's rows, and new
// rows get its ID by default. The scope ends with the transaction.
//
// orgID must be a UUID in its canonical form; anything else returns
// ErrInvalidOrgID without starting a transaction. If fn returns an error, the
// transaction is rolled back and that error is returned unchanged; otherwise
// it is committed.
func InOrg(ctx context.Context, pool *pgxpool.Pool, orgID string, fn func(pgx.Tx) error) error {
	// A missing or malformed ID would leave app.org_id empty or unparsable,
	// so fn would run without an organisation instead of failing here. The
	// error does not quote the ID, because it may be any caller's text.
	if !validOrgID(orgID) {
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

// validOrgID reports whether id is a UUID in canonical text form, 8-4-4-4-12
// hex digits in either case, other than the nil UUID. The nil UUID is the
// zero value of a UUID: it marks an ID that was never set, not an
// organisation.
func validOrgID(id string) bool {
	if len(id) != 36 {
		return false
	}
	nonZero := false
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case c == '0':
		case '1' <= c && c <= '9', 'a' <= c && c <= 'f', 'A' <= c && c <= 'F':
			nonZero = true
		default:
			return false
		}
	}
	return nonZero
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
