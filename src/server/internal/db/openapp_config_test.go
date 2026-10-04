package db_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013): pgxpool runs a configuration's PrepareConn, or its
// deprecated BeforeAcquire, on a connection each time a caller acquires it:
// after the release check has passed the connection, and before the
// caller's statement. Session state either leaves would reach that caller
// unchecked, so OpenAppConfig refuses a configuration that sets either, and
// never runs it.
func TestAC58OpenAppConfigRefusesHooksThatRunAfterTheReleaseCheck(t *testing.T) {
	ctx := context.Background()
	app := testdb.New(t)
	tests := []struct {
		name string
		hook string // the field, which the error names
		set  func(cfg *pgxpool.Config, ran *atomic.Int64)
	}{
		{name: "AC-58/refuses a configuration with PrepareConn", hook: "PrepareConn",
			set: func(cfg *pgxpool.Config, ran *atomic.Int64) {
				cfg.PrepareConn = func(context.Context, *pgx.Conn) (bool, error) {
					ran.Add(1)
					return true, nil
				}
			}},
		{name: "AC-58/refuses a configuration with BeforeAcquire", hook: "BeforeAcquire",
			set: func(cfg *pgxpool.Config, ran *atomic.Int64) {
				cfg.BeforeAcquire = func(context.Context, *pgx.Conn) bool {
					ran.Add(1)
					return true
				}
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var ran atomic.Int64
			cfg := app.Config()
			tc.set(cfg, &ran)
			pool, err := db.OpenAppConfig(ctx, cfg)
			if err == nil {
				// Show what the hook could reach before failing.
				_, execErr := pool.Exec(ctx, "SELECT 1")
				pool.Close()
				t.Fatalf("OpenAppConfig accepted a configuration with %s, which then ran %d times (a statement's error: %v); want an error",
					tc.hook, ran.Load(), execErr)
			}
			if !strings.Contains(err.Error(), tc.hook) {
				t.Errorf("OpenAppConfig = %v, want an error naming %s", err, tc.hook)
			}
			if n := ran.Load(); n != 0 {
				t.Errorf("the configuration's %s ran %d times, want never", tc.hook, n)
			}
		})
	}
}
