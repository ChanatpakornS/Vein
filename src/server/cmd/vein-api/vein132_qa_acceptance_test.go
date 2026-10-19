package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The stories the scratch repository holds: the path the step names for
// M1, and the data-safety story whose tickets M1's check must not see.
const (
	vein132M1Story   = "docs/stories/2026-10-03-vein-m1-design.md"
	vein132SafeStory = "docs/stories/2026-10-18-data-safety.md"
)

// coverageStepScript returns the run: block of the check job's "AC
// coverage" step, dedented, as GitHub Actions hands it to bash.
func coverageStepScript(t *testing.T) string {
	t.Helper()
	job := ciJob(t, readCIWorkflow(t), "check")
	start := strings.Index(job, "\n      - name: AC coverage\n")
	if start < 0 {
		t.Fatal("VEIN-132/the check job has no step named \"AC coverage\"")
	}
	step := job[start+1:]
	run := strings.Index(step, "\n        run: |\n")
	if run < 0 {
		t.Fatal("VEIN-132/the AC coverage step has no run: | block")
	}
	const indent = "          "
	var script []string
	for _, line := range strings.Split(step[run+len("\n        run: |\n"):], "\n") {
		if strings.TrimSpace(line) == "" {
			script = append(script, "")
			continue
		}
		if !strings.HasPrefix(line, indent) {
			break
		}
		script = append(script, strings.TrimPrefix(line, indent))
	}
	return strings.Join(script, "\n") + "\n"
}

// scratchStepScript returns the coverage step's script with only the
// coverage lines of the two stories vein132Repo writes, M1 and data
// safety: a later story's line would find no story file, or no done ticket
// of its own, in the scratch repository and fail every run.
func scratchStepScript(t *testing.T) string {
	t.Helper()
	line := regexp.MustCompile(`(?m)^coverage (?:done|all) (\S+) \|\| status=1\n`)
	return line.ReplaceAllStringFunc(coverageStepScript(t), func(l string) string {
		if story := line.FindStringSubmatch(l)[1]; story == vein132M1Story || story == vein132SafeStory {
			return l
		}
		return ""
	})
}

type vein132Ticket struct{ id, story, status, acs string }

// vein132Repo builds a scratch repository root: the real ac_coverage.py,
// two small stories, the given tickets and the four result files the step
// reads, with go.json passing the given Go tests.
func vein132Repo(t *testing.T, tickets []vein132Ticket, goPasses []string) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script, err := os.ReadFile("../../../../.claude/scripts/ac_coverage.py")
	if err != nil {
		t.Fatal(err)
	}
	write(".claude/scripts/ac_coverage.py", string(script))
	write(vein132M1Story, "# M1\n\n- **AC-01 One.** x\n- **AC-02 Two.** y\n")
	write(vein132SafeStory, "# Data safety\n\n- **AC-63 Keep.** z\n")
	for _, tk := range tickets {
		write("docs/ticket/"+tk.id+"-scratch.md", "---\nid: "+tk.id+"\ntitle: scratch\nstory: "+tk.story+
			"\nplan: docs/plans/scratch.md (Task 1)\nacs: ["+tk.acs+"]\ndeferred: []\ndepends_on: []\nstatus: "+tk.status+
			"\n---\n\n# "+tk.id+"\n\n---\n\nstatus: done\n")
	}
	goJSON := `{"Action":"pass","Package":"p","Test":"TestPlumbing"}` + "\n"
	for _, name := range goPasses {
		goJSON += `{"Action":"pass","Package":"p","Test":"` + name + `"}` + "\n"
	}
	write("test-results/go.json", goJSON)
	write("test-results/install-sh.json", `{"Action":"pass","Package":"q","Test":"TestInstall"}`+"\n")
	write("src/web/test-results/vitest.json", `{"testResults":[{"name":"a.test.ts","assertionResults":[{"fullName":"renders","status":"passed"}]}]}`)
	write("src/web/test-results/playwright.json", `{"suites":[{"file":"e2e/a.spec.ts","specs":[{"title":"loads","ok":true,"tests":[{"status":"expected"}]}]}]}`)
	return root
}

// withCoverageLine returns script with "line || status=1" before its exit,
// unless the step already has that line (the real data-safety line).
func withCoverageLine(t *testing.T, script, line string) string {
	t.Helper()
	if strings.Contains(script, "\n"+line+" || status=1\n") {
		return script
	}
	s := strings.Replace(script, "exit \"$status\"\n", line+" || status=1\nexit \"$status\"\n", 1)
	if s == script {
		t.Fatal("VEIN-132/the step does not end with exit \"$status\"")
	}
	return s
}

// runCoverageStep runs the step's script with bash in root, as GitHub
// Actions does (bash -e, from the repository root), and returns its exit
// code and combined output.
func runCoverageStep(t *testing.T, root, script string) (int, string) {
	t.Helper()
	for _, tool := range []string{"bash", "python3"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("VEIN-132/the AC coverage step needs %s: %v", tool, err)
		}
	}
	path := filepath.Join(t.TempDir(), "step.sh")
	if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", path)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode(), string(out)
		}
		t.Fatal(err)
	}
	return 0, string(out)
}

// VEIN-132 (enabler): CI's AC coverage step checks each story on its own
// tickets. M1 keeps today's check (its own done tickets), and a done
// ticket of another story no longer makes ac_coverage.py exit 2.
func TestVEIN132QATheCoverageStepChecksEachStoryOnItsOwnTickets(t *testing.T) {
	script := scratchStepScript(t)
	tickets := []vein132Ticket{
		{"VEIN-001", vein132M1Story, "done", "AC-01"},
		{"VEIN-002", vein132M1Story, "qa", "AC-02"},
		{"VEIN-132", vein132SafeStory, "done", ""},
		{"VEIN-133", vein132SafeStory, "done", "AC-63"},
	}

	// Round 2 feedback: every story with a done ticket has its own line, so
	// data safety's done tickets pass their own check here.
	t.Run("a done ticket of another story does not break M1's check", func(t *testing.T) {
		code, out := runCoverageStep(t, vein132Repo(t, tickets, []string{"TestAC01Works", "TestAC63Kept"}), script)
		if code != 0 {
			t.Fatalf("VEIN-132/exit %d, want 0; output:\n%s", code, out)
		}
		if strings.Contains(out, "no ticket for this story") {
			t.Errorf("VEIN-132/ac_coverage.py was given another story's ticket:\n%s", out)
		}
		// Only M1's own done ticket: not its ticket in qa, not data safety's.
		if !strings.Contains(out, "Scope: tickets VEIN-001 (1 ACs)") {
			t.Errorf("VEIN-132/M1's scope is not its one done ticket VEIN-001:\n%s", out)
		}
		if !strings.Contains(out, "Check: PASS") {
			t.Errorf("VEIN-132/no Check: PASS:\n%s", out)
		}
	})

	// The done form of the data-safety line is pinned here: VEIN-139 moved
	// ci.yml's own line to "all", which other subtests cover.
	t.Run("a done data-safety ticket with a failing AC fails the step", func(t *testing.T) {
		done := withCoverageLine(t, script, "coverage done "+vein132SafeStory)
		code, out := runCoverageStep(t, vein132Repo(t, tickets, []string{"TestAC01Works"}), done)
		if code != 1 {
			t.Fatalf("VEIN-132/exit %d, want 1; output:\n%s", code, out)
		}
		if !strings.Contains(out, "Scope: tickets VEIN-001 (1 ACs)") || !strings.Contains(out, "Check: PASS") {
			t.Errorf("VEIN-132/M1 was not still checked and passing on its own:\n%s", out)
		}
		if !strings.Contains(out, "Check: FAIL (VEIN-133 AC-63 missing)") {
			t.Errorf("VEIN-132/no FAIL naming VEIN-133 AC-63:\n%s", out)
		}
	})

	t.Run("an AC of M1's done ticket without a passing test fails the step", func(t *testing.T) {
		code, out := runCoverageStep(t, vein132Repo(t, tickets, nil), script)
		if code != 1 {
			t.Fatalf("VEIN-132/exit %d, want 1; output:\n%s", code, out)
		}
		if !strings.Contains(out, "Check: FAIL (VEIN-001 AC-01 missing)") {
			t.Errorf("VEIN-132/no FAIL naming VEIN-001 AC-01:\n%s", out)
		}
	})

	t.Run("no done ticket of M1 fails the step", func(t *testing.T) {
		none := []vein132Ticket{
			{"VEIN-001", vein132M1Story, "qa", "AC-01"},
			{"VEIN-132", vein132SafeStory, "done", ""},
		}
		code, out := runCoverageStep(t, vein132Repo(t, none, []string{"TestAC01Works"}), script)
		if code != 1 {
			t.Fatalf("VEIN-132/exit %d, want 1; output:\n%s", code, out)
		}
		if !strings.Contains(out, "::error::no done ticket of "+vein132M1Story) {
			t.Errorf("VEIN-132/no error naming M1's story:\n%s", out)
		}
	})

	// Plans 2-4 add one "coverage" line each before the exit; each
	// story's result counts, whichever order they fail in.
	added := func(t *testing.T, line string) string {
		t.Helper()
		return withCoverageLine(t, script, line)
	}

	t.Run("a story's done line checks only its own done tickets", func(t *testing.T) {
		root := vein132Repo(t, tickets, []string{"TestAC01Works", "TestAC63Kept"})
		code, out := runCoverageStep(t, root, added(t, "coverage done "+vein132SafeStory))
		if code != 0 {
			t.Fatalf("VEIN-132/exit %d, want 0; output:\n%s", code, out)
		}
		if !strings.Contains(out, "Scope: tickets VEIN-132, VEIN-133 (1 ACs)") {
			t.Errorf("VEIN-132/data safety's scope is not VEIN-132, VEIN-133:\n%s", out)
		}
	})

	t.Run("a failing whole-story check fails the step after M1 passes", func(t *testing.T) {
		root := vein132Repo(t, tickets, []string{"TestAC01Works"})
		code, out := runCoverageStep(t, root, added(t, "coverage all "+vein132SafeStory))
		if code != 1 {
			t.Fatalf("VEIN-132/exit %d, want 1; output:\n%s", code, out)
		}
		if !strings.Contains(out, "Check: PASS") || !strings.Contains(out, "Check: FAIL (missing: AC-63)") {
			t.Errorf("VEIN-132/want M1 PASS then data safety FAIL (missing: AC-63):\n%s", out)
		}
	})

	t.Run("M1 failing is not hidden by a later story passing", func(t *testing.T) {
		root := vein132Repo(t, tickets, []string{"TestAC63Kept"})
		code, out := runCoverageStep(t, root, added(t, "coverage all "+vein132SafeStory))
		if code != 1 {
			t.Fatalf("VEIN-132/exit %d, want 1; output:\n%s", code, out)
		}
		if !strings.Contains(out, "Scope: whole story") {
			t.Errorf("VEIN-132/the all line did not check the whole story:\n%s", out)
		}
	})
}

// VEIN-132 round 2: no done ticket goes unchecked without a word. A ticket
// that cannot be read stops the step, a done ticket whose story is not
// literally a docs/stories file fails naming it, a body that looks like
// front matter is ignored, and a done ticket's quoted, \r-ended and
// commented values reach its own story's line.
func TestVEIN132QARound2NoDoneTicketIsDroppedSilently(t *testing.T) {
	script := scratchStepScript(t)
	m1Done := []vein132Ticket{{"VEIN-001", vein132M1Story, "done", "AC-01"}}
	put := func(t *testing.T, root, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "docs/ticket", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("one unreadable ticket among readable ones stops the step", func(t *testing.T) {
		root := vein132Repo(t, m1Done, []string{"TestAC01Works"})
		if err := os.Symlink(filepath.Join(root, "nowhere.md"), filepath.Join(root, "docs/ticket/VEIN-150-lost.md")); err != nil {
			t.Fatal(err)
		}
		code, out := runCoverageStep(t, root, script)
		if code != 1 {
			t.Fatalf("VEIN-132/exit %d, want 1; output:\n%s", code, out)
		}
		if !strings.Contains(out, "::error::cannot read the tickets in docs/ticket") {
			t.Errorf("VEIN-132/no read error:\n%s", out)
		}
		if strings.Contains(out, "Check: PASS") {
			t.Errorf("VEIN-132/coverage was checked without every ticket:\n%s", out)
		}
	})

	for _, story := range []string{"./" + vein132SafeStory, "docs/plans/scratch.md", "docs/stories"} {
		t.Run("a done ticket of story "+story+" fails naming the ticket", func(t *testing.T) {
			root := vein132Repo(t, m1Done, []string{"TestAC01Works"})
			if err := os.MkdirAll(filepath.Join(root, "docs/plans"), 0o755); err != nil {
				t.Fatal(err)
			}
			put(t, root, "../plans/scratch.md", "# plan\n")
			put(t, root, "VEIN-150-odd.md", "---\nid: VEIN-150\nstory: "+story+"\nacs: []\ndeferred: []\nstatus: done\n---\n")
			code, out := runCoverageStep(t, root, script)
			if code != 1 {
				t.Fatalf("VEIN-132/exit %d, want 1; output:\n%s", code, out)
			}
			if !strings.Contains(out, "::error::VEIN-150 is done but its story "+story+" is no file in docs/stories") {
				t.Errorf("VEIN-132/no error naming VEIN-150:\n%s", out)
			}
			if !strings.Contains(out, "Scope: tickets VEIN-001 (1 ACs)") || !strings.Contains(out, "Check: PASS") {
				t.Errorf("VEIN-132/M1 was not still checked on its own:\n%s", out)
			}
		})
	}

	// Data safety has a passing done ticket, so the step passes whether or
	// not ci.yml has its line yet.
	t.Run("front matter-like text in a todo ticket's body is ignored", func(t *testing.T) {
		both := append([]vein132Ticket{{"VEIN-134", vein132SafeStory, "done", "AC-63"}}, m1Done...)
		root := vein132Repo(t, both, []string{"TestAC01Works", "TestAC63Kept"})
		put(t, root, "VEIN-150-odd.md", "---\nid: VEIN-150\nstory: "+vein132M1Story+"\nacs: [AC-02]\nstatus: todo\n---\n\n"+
			"---\nid: VEIN-150\nstory: docs/stories/gone.md\nstatus: done\n---\n")
		code, out := runCoverageStep(t, root, script)
		if code != 0 {
			t.Fatalf("VEIN-132/exit %d, want 0; output:\n%s", code, out)
		}
		if strings.Contains(out, "VEIN-150") {
			t.Errorf("VEIN-132/the todo ticket's body was read as front matter:\n%s", out)
		}
	})

	withSafety := withCoverageLine(t, script, "coverage done "+vein132SafeStory)

	t.Run("a done ticket's odd values reach its own story's line", func(t *testing.T) {
		root := vein132Repo(t, m1Done, []string{"TestAC01Works", "TestAC63Kept"})
		put(t, root, "VEIN-133-odd.md", "---\r\nid: 'VEIN-133'\r\nstory: \""+vein132SafeStory+"\"\r\n"+
			"acs: [AC-63]\r\ndeferred: []\r\nstatus: done # finished\r\n---\r\n")
		code, out := runCoverageStep(t, root, withSafety)
		if code != 0 {
			t.Fatalf("VEIN-132/exit %d, want 0; output:\n%s", code, out)
		}
		if !strings.Contains(out, "Scope: tickets VEIN-001 (1 ACs)") || !strings.Contains(out, "Scope: tickets VEIN-133 (1 ACs)") {
			t.Errorf("VEIN-132/each story was not checked on its own done ticket:\n%s", out)
		}
	})

	// ac_coverage.py keeps a "# comment" in a value (the ticket's Not
	// done), so such a ticket must fail the step, never pass unchecked.
	t.Run("a done ticket's commented id fails the step, not silently", func(t *testing.T) {
		root := vein132Repo(t, m1Done, []string{"TestAC01Works", "TestAC63Kept"})
		put(t, root, "VEIN-133-odd.md", "---\nid: VEIN-133 # data safety\nstory: "+vein132SafeStory+"\n"+
			"acs: [AC-63]\ndeferred: []\nstatus: done\n---\n")
		code, out := runCoverageStep(t, root, withSafety)
		if code != 1 {
			t.Fatalf("VEIN-132/exit %d, want 1; output:\n%s", code, out)
		}
		if !strings.Contains(out, "VEIN-133") {
			t.Errorf("VEIN-132/the failure does not name VEIN-133:\n%s", out)
		}
	})
}
