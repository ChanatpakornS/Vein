package db_test

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-58 (VEIN-013): the release check runs within a timeout, and a timeout
// of zero or less would leave it out silently, so the pool is refused
// rather than opened without it.
func TestAC58AnAppPoolRefusesAReleaseCheckTimeoutThatIsNotPositive(t *testing.T) {
	ctx := context.Background()
	app := testdb.New(t)
	for _, timeout := range []time.Duration{0, -time.Second} {
		t.Run(fmt.Sprintf("AC-58/refuses a release check timeout of %v", timeout), func(t *testing.T) {
			cfg := app.Config()
			cfg.MaxConns = 1
			pool, err := db.OpenAppConfigWithReleaseTimeout(ctx, cfg, timeout)
			if err == nil {
				// Show whether the pool checks a released connection: a
				// session app.org_id would then get it destroyed.
				var first, next int32
				if err := pool.QueryRow(ctx, "SELECT pg_catalog.pg_backend_pid() FROM pg_catalog.set_config('app.org_id', pg_catalog.gen_random_uuid()::text, false)").Scan(&first); err != nil {
					t.Error(err)
				}
				if err := pool.QueryRow(ctx, "SELECT pg_catalog.pg_backend_pid()").Scan(&next); err != nil {
					t.Error(err)
				}
				pool.Close()
				t.Fatalf("a pool with a release check timeout of %v opened (it kept a connection left with app.org_id: %v); want an error",
					timeout, first == next)
			}
			// The refusal, not some other failure to open, names the timeout.
			want := fmt.Sprintf("the release check's timeout is %v; want a positive one", timeout)
			if !strings.Contains(err.Error(), want) {
				t.Errorf("OpenAppConfigWithReleaseTimeout(%v) = %v, want the refusal %q", timeout, err, want)
			}
		})
	}
}

// AC-58 (VEIN-013, VEIN-016): pgxpool runs a configuration's PrepareConn,
// its deprecated BeforeAcquire, its ShouldPing, and the TraceAcquireEnd of a
// connection tracer that is also a pgxpool.AcquireTracer, on a connection
// each time a caller acquires it: after the release check has passed the
// connection, and before the caller's statement. Session state any of them
// leaves would reach that caller unchecked, so OpenAppConfig refuses a
// configuration that sets one, and never runs it.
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
		{name: "AC-58/refuses a configuration with ShouldPing", hook: "ShouldPing",
			set: func(cfg *pgxpool.Config, ran *atomic.Int64) {
				cfg.ShouldPing = func(context.Context, pgxpool.ShouldPingParams) bool {
					ran.Add(1)
					return false
				}
			}},
		{name: "AC-58/refuses a configuration whose connection tracer is a pgxpool.AcquireTracer", hook: "AcquireTracer",
			set: func(cfg *pgxpool.Config, ran *atomic.Int64) {
				cfg.ConnConfig.Tracer = acquireTracer{ran: ran}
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

// acquireTracer is a connection tracer that is also a pgxpool.AcquireTracer,
// counting each acquire it is told of in ran.
type acquireTracer struct{ ran *atomic.Int64 }

// TraceQueryStart does nothing.
func (acquireTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

// TraceQueryEnd does nothing.
func (acquireTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// TraceAcquireStart counts the acquire.
func (a acquireTracer) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	a.ran.Add(1)
	return ctx
}

// TraceAcquireEnd does nothing.
func (acquireTracer) TraceAcquireEnd(context.Context, *pgxpool.Pool, pgxpool.TraceAcquireEndData) {}
