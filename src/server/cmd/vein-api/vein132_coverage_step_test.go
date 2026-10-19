package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// VEIN-132 round 2: the AC coverage step reads a done ticket's front
// matter whatever its quoting or line ends, fails naming a done ticket
// whose story is no file, never takes a body --- for front matter, and
// says when it cannot read the tickets.
func TestVEIN132TheCoverageStepReadsEveryDoneTicket(t *testing.T) {
	script := coverageStepScript(t)
	m1Done := vein132Ticket{"VEIN-001", vein132M1Story, "done", "AC-01"}
	// Every story with a done ticket has its own line in the step, so a
	// case that wants exit 0 needs data safety's done ticket passing too.
	safeDone := vein132Ticket{"VEIN-133", vein132SafeStory, "done", "AC-63"}
	put := func(t *testing.T, root, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "docs/ticket", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name     string
		ticket   string // a further ticket file, VEIN-150-odd.md
		goPasses []string
		safeDone bool // add a done data-safety ticket whose AC passes
		code     int
		want     []string
		notWant  []string
	}{
		{
			name: "a quoted, \\r-terminated or commented value is read",
			ticket: "---\r\nid: \"VEIN-150\"\r\nstory: '" + vein132M1Story + "'\r\n" +
				"acs: [AC-02]\r\ndeferred: []\r\nstatus: \"done\"   # finished\r\n---\r\n\r\n# VEIN-150\r\n",
			goPasses: []string{"TestAC01Works"},
			code:     1,
			want:     []string{"Scope: tickets VEIN-001, VEIN-150 (2 ACs)", "Check: FAIL (VEIN-150 AC-02 missing)"},
		},
		{
			name: "a done ticket naming no story file fails naming the ticket",
			ticket: "---\nid: VEIN-150\nstory: docs/stories/2026-10-18-gone.md\nacs: [AC-02]\n" +
				"deferred: []\nstatus: done\n---\n",
			goPasses: []string{"TestAC01Works"},
			code:     1,
			want: []string{
				"::error::VEIN-150 is done but its story docs/stories/2026-10-18-gone.md is no file in docs/stories",
				"Check: PASS",
			},
		},
		{
			name:     "a done ticket naming no story at all fails naming the ticket",
			ticket:   "---\nid: VEIN-150\nacs: [AC-02]\ndeferred: []\nstatus: done\n---\n",
			goPasses: []string{"TestAC01Works"},
			code:     1,
			want:     []string{"::error::VEIN-150 is done but its story (none) is no file in docs/stories"},
		},
		{
			name: "a --- in the body does not open front matter",
			ticket: "# VEIN-150\n\n---\nid: VEIN-150\nstory: " + vein132M1Story + "\nacs: [AC-02]\n" +
				"deferred: []\nstatus: done\n---\n",
			goPasses: []string{"TestAC01Works", "TestAC63Kept"},
			safeDone: true,
			code:     0,
			want: []string{
				"Scope: tickets VEIN-001 (1 ACs)",
				"Scope: whole story", // data safety's line checks it whole (VEIN-139)
				"Check: PASS",
			},
			notWant: []string{"VEIN-150 AC-02", "Check: FAIL"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tickets := []vein132Ticket{m1Done}
			if tc.safeDone {
				tickets = append(tickets, safeDone)
			}
			root := vein132Repo(t, tickets, tc.goPasses)
			put(t, root, "VEIN-150-odd.md", tc.ticket)
			code, out := runCoverageStep(t, root, script)
			if code != tc.code {
				t.Fatalf("VEIN-132/exit %d, want %d; output:\n%s", code, tc.code, out)
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("VEIN-132/no %q in:\n%s", w, out)
				}
			}
			for _, w := range tc.notWant {
				if strings.Contains(out, w) {
					t.Errorf("VEIN-132/%q in:\n%s", w, out)
				}
			}
		})
	}

	t.Run("unreadable tickets are reported as such, not as no done ticket", func(t *testing.T) {
		code, out := runCoverageStep(t, vein132Repo(t, nil, nil), script)
		if code != 1 {
			t.Fatalf("VEIN-132/exit %d, want 1; output:\n%s", code, out)
		}
		if !strings.Contains(out, "::error::cannot read the tickets in docs/ticket") {
			t.Errorf("VEIN-132/no read error:\n%s", out)
		}
		if strings.Contains(out, "no done ticket") {
			t.Errorf("VEIN-132/a read failure is reported as no done ticket:\n%s", out)
		}
	})
}
