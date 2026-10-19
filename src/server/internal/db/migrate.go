package db

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

// migrateLockID is the advisory lock key that serialises concurrent Migrate calls.
const migrateLockID = 5_830_241

// cleanupTimeout bounds the unlock and close that end a migration run. They
// run even after ctx has ended, so they need a limit of their own.
const cleanupTimeout = 5 * time.Second

// Migrate applies the embedded migrations that have not run yet, in file-name
// order, each in its own transaction. Migrations are forward-only. Connect as
// the schema owner, not the application role. Concurrent calls, from this
// process or another, take turns on a PostgreSQL advisory lock.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	return migrate(ctx, pool, migrations)
}

// Versions returns the versions of the embedded migrations, in the order
// Migrate applies them: each file's name without .sql, as schema_migrations
// records it.
func Versions() []string {
	// The pattern is a constant and well formed, so Glob cannot fail.
	names, _ := fs.Glob(migrations, "migrations/*.sql")
	sort.Strings(names)
	versions := make([]string, len(names))
	for i, name := range names {
		versions[i] = strings.TrimSuffix(path.Base(name), ".sql")
	}
	return versions
}

// MigrationsSum returns the SHA-256, in hex, of the embedded migrations'
// names and contents, in the order Migrate applies them: two builds with the
// same sum migrate a database to the same schema. The tests name their
// migrated template database for it (see internal/testdb).
func MigrationsSum() string {
	return migrationsSum(migrations)
}

// migrationsSum is MigrationsSum for the files matching migrations/*.sql in
// fsys. Each name and length goes in before the file, so no two lists of
// files give the same input.
func migrationsSum(fsys fs.FS) string {
	// The pattern is a constant and well formed, so Glob cannot fail.
	names, _ := fs.Glob(fsys, "migrations/*.sql")
	sort.Strings(names)
	h := sha256.New()
	for _, name := range names {
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			// Unreadable, which an embedded file never is: the error's text
			// stands in, so the sum still differs from a readable file's.
			body = []byte(err.Error())
		}
		fmt.Fprintf(h, "%s\x00%d\x00", path.Base(name), len(body))
		h.Write(body)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// migrate applies the files matching migrations/*.sql in fsys, holding the
// migration lock on a session of its own.
func migrate(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS) error {
	pooled, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrate: acquire connection: %w", err)
	}
	// The session never goes back to the pool. Closing it releases the
	// advisory lock on every path: when the unlock below fails, when a
	// failed or cancelled lock call was granted on the server anyway, and
	// when a migration took the lock again. It also discards any session
	// state a migration changed.
	conn := pooled.Hijack()
	locked := false
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		if locked {
			// Unlock first, so a waiting migrator goes ahead at once instead
			// of when the server notices the closed session. If the unlock
			// fails, the close below still releases the lock.
			_, _ = conn.Exec(cleanupCtx, "SELECT pg_advisory_unlock($1)", migrateLockID)
		}
		// Close always closes the network connection, even when it returns an
		// error, and the server drops the session's locks when it ends.
		_ = conn.Close(cleanupCtx)
	}()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrateLockID); err != nil {
		return fmt.Errorf("migrate: acquire lock: %w", err)
	}
	locked = true
	return applyPending(ctx, conn, fsys)
}

// applyPending runs, in name order, each migration in fsys that
// schema_migrations does not list. The caller holds the migration lock.
func applyPending(ctx context.Context, conn *pgx.Conn, fsys fs.FS) error {
	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    text PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`); err != nil {
		return fmt.Errorf("migrate: create schema_migrations: %w", err)
	}

	names, err := fs.Glob(fsys, "migrations/*.sql")
	if err != nil {
		return fmt.Errorf("migrate: list files: %w", err)
	}
	sort.Strings(names)

	for _, name := range names {
		version := strings.TrimSuffix(path.Base(name), ".sql")
		var applied bool
		if err := conn.QueryRow(ctx,
			"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", version,
		).Scan(&applied); err != nil {
			return fmt.Errorf("migrate: check %s: %w", version, err)
		}
		if applied {
			continue
		}
		sql, err := fs.ReadFile(fsys, name)
		if err != nil {
			return fmt.Errorf("migrate: read %s: %w", name, err)
		}
		err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			var xid string
			if err := tx.QueryRow(ctx, "SELECT pg_current_xact_id()::text").Scan(&xid); err != nil {
				return fmt.Errorf("read transaction ID: %w", err)
			}
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return err
			}
			if err := sameTransaction(ctx, tx, xid); err != nil {
				return fmt.Errorf("%s %w; it may be partly applied, and is not recorded", name, err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version) VALUES ($1)", version); err != nil {
				return fmt.Errorf("record version: %w", err)
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("migrate: apply %s: %w", version, err)
		}
	}
	return nil
}

// sameTransaction returns an error unless tx is still open as the
// transaction whose ID was xid. A migration file that runs COMMIT or ROLLBACK
// ends it, and one that then runs BEGIN leaves another open in its place.
func sameTransaction(ctx context.Context, tx pgx.Tx, xid string) error {
	const msg = "ended the migration's transaction (a migration must not contain COMMIT, ROLLBACK, BEGIN or similar)"
	// 'T' is PostgreSQL's ready-for-query status for an open transaction.
	// Check it first: outside a transaction the query below would start one.
	if tx.Conn().PgConn().TxStatus() != 'T' {
		return errors.New(msg)
	}
	var now string
	if err := tx.QueryRow(ctx, "SELECT pg_current_xact_id()::text").Scan(&now); err != nil {
		return fmt.Errorf("left its transaction unreadable: %w", err)
	}
	if now != xid {
		return errors.New(msg)
	}
	return nil
}
