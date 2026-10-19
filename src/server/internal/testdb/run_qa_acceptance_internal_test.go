package testdb

import (
	"context"
	"os"
	"testing"
	"time"
)

// QA acceptance test for AC-76 (VEIN-153): a start keeps everything a live
// run made, roles included, and a run that lives alongside another is not
// touched by it; once killed, the next start drops what it left.
func TestAC76QAConcurrentLiveRunsKeepTheirDatabasesAndRoles(t *testing.T) {
	const test = "TestAC76QAConcurrentLiveRunsKeepTheirDatabasesAndRoles"
	if mode := os.Getenv(runChildEnv); mode != "" {
		child(t, mode)
		return
	}
	ctx := context.Background()
	r := started(t)
	myRole := ScratchName(t, "role")
	if _, err := Admin(t).Exec(ctx, "CREATE ROLE "+ident(myRole)+" NOLOGIN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = r.server.Exec(context.Background(), "DROP ROLE IF EXISTS "+ident(myRole)) })

	// A second, independent run that stays alive while another one starts.
	other := launch(t, test, childLingers, nil)
	live := other.left
	if live.database == r.database {
		t.Fatalf("premise: the second run shares this run's database %s", r.database)
	}

	nextStart(t, test)

	t.Run("AC-76/a start keeps a live run's scratch role", func(t *testing.T) {
		if !exists(t, "pg_roles", "rolname", myRole) {
			t.Errorf("the live run's role %s was dropped", myRole)
		}
		if !exists(t, "pg_database", "datname", r.database) {
			t.Errorf("the live run's database %s was dropped", r.database)
		}
	})
	t.Run("AC-76/a start keeps a concurrent live run's database, scratch database and role", func(t *testing.T) {
		for _, name := range []string{live.database, live.scratch} {
			if !exists(t, "pg_database", "datname", name) {
				t.Errorf("the concurrent run's database %s was dropped", name)
			}
		}
		if !exists(t, "pg_roles", "rolname", live.role) {
			t.Errorf("the concurrent run's role %s was dropped", live.role)
		}
	})

	// Kill it; once the server releases its lock, the next start drops it all.
	if err := other.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-other.ended:
		other.ended <- err
	case <-time.After(waitLimit):
		t.Fatalf("the killed child did not end within %v:\n%s", waitLimit, other.out)
	}
	if !eventually(t, func() bool { return !lockHeld(t, other.id(), 0) }) {
		t.Fatalf("the killed run's lock is still held after %v", waitLimit)
	}
	nextStart(t, test)
	t.Run("AC-76/once killed, the next start drops the formerly live run's database, scratch database and role", func(t *testing.T) {
		live.gone(t)
		if !exists(t, "pg_roles", "rolname", myRole) {
			t.Errorf("this live run's role %s was dropped", myRole)
		}
	})
}
