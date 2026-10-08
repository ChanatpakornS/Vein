package db_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// The cases below run the migrator on the shared test database with files
// that always fail, so they leave no trace: each migration's transaction is
// rolled back and never recorded.
func TestMigrateReleasesTheLock(t *testing.T) {
	admin := testdb.Admin(t)
	ctx := context.Background()

	t.Run("after a successful run", func(t *testing.T) {
		if err := db.Migrate(ctx, admin); err != nil {
			t.Fatalf("Migrate: %v", err)
		}
		waitForLockRelease(t, admin)
	})

	t.Run("after a failing migration, which it rolls back", func(t *testing.T) {
		suffix := randomSuffix(t)
		version := "9999_fails_" + suffix
		table := "migrate_rolled_back_" + suffix
		fsys := migrationFS(version, "CREATE TABLE "+table+" (id int);\nSELECT 1/0;")

		err := db.MigrateFS(ctx, admin, fsys)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "22012" || !strings.Contains(err.Error(), version) {
			t.Errorf("error = %v, want division by zero (22012) naming %s", err, version)
		}
		var recorded, created bool
		if err := admin.QueryRow(ctx,
			"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1), to_regclass($2) IS NOT NULL",
			version, table,
		).Scan(&recorded, &created); err != nil {
			t.Fatal(err)
		}
		if recorded || created {
			t.Errorf("failed migration: recorded = %v, table created = %v; want neither", recorded, created)
		}
		waitForLockRelease(t, admin)
	})

	t.Run("after its context ends during a migration", func(t *testing.T) {
		fsys := migrationFS("9999_sleeps_"+randomSuffix(t), "SELECT pg_sleep(30);\nSELECT 1/0;")
		short, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancel()

		start := time.Now()
		if err := db.MigrateFS(short, admin, fsys); err == nil {
			t.Error("Migrate succeeded, want the context's error")
		}
		if elapsed := time.Since(start); elapsed > 10*time.Second {
			t.Errorf("Migrate returned after %v, want it to stop with its context", elapsed)
		}
		waitForLockRelease(t, admin)
	})

	t.Run("after giving up waiting for another session's lock", func(t *testing.T) {
		holder, err := admin.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer holder.Release()
		if _, err := holder.Exec(ctx, "SELECT pg_advisory_lock($1)", db.MigrateLockID); err != nil {
			t.Fatal(err)
		}
		short, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()

		err = db.MigrateFS(short, admin, migrationFS("9999_waits_"+randomSuffix(t), "SELECT 1/0;"))
		if err == nil || !strings.Contains(err.Error(), "lock") {
			t.Errorf("error = %v, want a failure to take the lock", err)
		}
		var released bool
		if err := holder.QueryRow(ctx, "SELECT pg_advisory_unlock($1)", db.MigrateLockID).Scan(&released); err != nil || !released {
			t.Fatalf("holder unlock = %v, err %v", released, err)
		}
		waitForLockRelease(t, admin)
	})
}

func migrationFS(version, sql string) fstest.MapFS {
	return fstest.MapFS{"migrations/" + version + ".sql": &fstest.MapFile{Data: []byte(sql)}}
}

func randomSuffix(t *testing.T) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// waitForLockRelease fails the test unless another session can take the
// migration lock within a few seconds. It retries because a migrator in
// another test binary may hold the lock briefly; a lock leaked to a pooled
// connection would be held until the test ends.
func waitForLockRelease(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !tryMigrationLock(t, pool) {
		if time.Now().After(deadline) {
			t.Fatal("migration lock still held 10s after Migrate returned")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// tryMigrationLock reports whether a new session could take the migration
// lock, releasing it again at once.
func tryMigrationLock(t *testing.T, pool *pgxpool.Pool) bool {
	t.Helper()
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", db.MigrateLockID).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	if !locked {
		return false
	}
	var released bool
	if err := conn.QueryRow(ctx, "SELECT pg_advisory_unlock($1)", db.MigrateLockID).Scan(&released); err != nil || !released {
		t.Fatalf("release test lock = %v, err %v", released, err)
	}
	return true
}
