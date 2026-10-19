package testdb

import (
	"bufio"
	"context"
	"io"
	"os"
	"strings"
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
	other := startChild(t, test, childLingers)
	stdout, err := other.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Process.Kill(); _ = other.Wait() })
	lines := make(chan []string, 1)
	go func() {
		scan := bufio.NewScanner(stdout)
		for scan.Scan() {
			if m := childLine.FindStringSubmatch(scan.Text()); m != nil {
				lines <- m
				_, _ = io.Copy(io.Discard, stdout)
				return
			}
		}
		close(lines)
	}()
	var m []string
	select {
	case m = <-lines:
	case <-time.After(waitLimit):
		t.Fatalf("the live child did not say what it made within %v", waitLimit)
	}
	if m == nil {
		t.Fatal("the live child ended without saying what it made")
	}
	live := leftovers{database: m[1], scratch: m[4], role: m[5]}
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
	if err := other.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = other.Wait()
	id := strings.TrimPrefix(live.database, "vein_test_")
	deadline := time.Now().Add(waitLimit)
	for {
		var held bool
		if err := r.server.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND granted
			AND classid::int8 = $1 AND objid::int8 = $2 AND objsubid = 2)`,
			int64(uint32(runLock)), int64(uint32(runKey(id)))).Scan(&held); err != nil {
			t.Fatal(err)
		}
		if !held {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the killed run's lock is still held after %v", waitLimit)
		}
		time.Sleep(20 * time.Millisecond)
	}
	nextStart(t, test)
	t.Run("AC-76/once killed, the next start drops the formerly live run's database, scratch database and role", func(t *testing.T) {
		live.gone(t)
		if !exists(t, "pg_roles", "rolname", myRole) {
			t.Errorf("this live run's role %s was dropped", myRole)
		}
	})
}
