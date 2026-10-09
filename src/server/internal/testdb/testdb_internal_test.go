package testdb

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/db"
)

// limitEnv makes the test binary, run again by the test below, run the
// helper it names with a short limit instead of the test as usual.
const limitEnv = "VEIN_TESTDB_LIMIT_CASE"

// The wait helpers poll on the pool they are given. When the pool has no
// connection to spare, as when the call under test holds its only one, a poll
// waits for one; the helper's limit must end that wait too, so the test fails
// instead of hanging. The limit is cut to 300ms for this test.
func TestTheWaitHelpersGiveUpAtTheirLimitWhenThePoolIsExhausted(t *testing.T) {
	helpers := map[string]func(t *testing.T, pool *db.AppPool, pid int32, done <-chan error){
		"WaitUntilBlocked": func(t *testing.T, pool *db.AppPool, pid int32, done <-chan error) {
			WaitUntilBlocked(t, pool, pid, done)
		},
		"WaitUntilBlockedBy": func(t *testing.T, pool *db.AppPool, pid int32, done <-chan error) {
			WaitUntilBlockedBy(t, pool, pid, pid+1, done)
		},
		"WaitUntilWaitingOn": func(t *testing.T, pool *db.AppPool, pid int32, done <-chan error) {
			WaitUntilWaitingOn(t, pool, pid, pid+1, done)
		},
	}
	if name := os.Getenv(limitEnv); name != "" {
		waitLimit = 300 * time.Millisecond
		cfg := New(t).Config()
		cfg.MaxConns = 1
		single, err := db.OpenAppConfig(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(single.Close)
		tx := BeginInOrg(t, single, NewID(t, single), pgx.ReadCommitted) // holds the only connection
		helpers[name](t, single, BackendPID(t, tx), make(chan error))    // fails this run of the test
		t.Log("testdb: the helper returned")
		return
	}

	for name := range helpers {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestTheWaitHelpersGiveUpAtTheirLimitWhenThePoolIsExhausted$", "-test.count=1", "-test.v")
			cmd.Env = append(os.Environ(), limitEnv+"="+name)
			out, err := cmd.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("%s did not give up within 20 seconds, with a limit of 300ms:\n%s", name, out)
			}
			if err == nil {
				t.Fatalf("%s passed a test whose call never waited:\n%s", name, out)
			}
			if !strings.Contains(string(out), "within 300ms") {
				t.Errorf("%s failed the test for another reason, want its limit of 300ms:\n%s", name, out)
			}
			if strings.Contains(string(out), "testdb: the helper returned") {
				t.Errorf("%s returned:\n%s", name, out)
			}
		})
	}
}
