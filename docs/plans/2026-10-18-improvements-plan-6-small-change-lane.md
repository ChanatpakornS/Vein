# Vein Improvements Plan 6 — Small-Change Lane Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after Plan 5's last ticket; the orchestrator assigns the ids. Steps use checkbox (`- [ ]`) syntax for tracking.

**Story:** [`docs/stories/2026-10-18-small-change-lane.md`](../stories/2026-10-18-small-change-lane.md),
AC-84 to AC-86. **Roadmap:** [`2026-10-18-improvements-roadmap.md`](2026-10-18-improvements-roadmap.md), row 6.

**Goal:** a one-off fix costs one ticket, not a story and a plan, and gets
the same tests, QA and review. After this plan:
- when the user asks for a fix outside any story, the `implement` skill's
  **small-change lane** gives it one ticket with `story: none` and runs
  developer → QA → review on it, with no plan document and no design gate;
  the human sees the result as a pull request (AC-84);
- a fix that adds or changes a migration, changes `openapi.json`, adds a
  dependency, or is expected to touch more than ten production files stays
  out of the lane: the orchestrator says which limit applies and proposes
  a story instead; `.claude/scripts/lane_check.py` checks the commits
  against the same four limits after every developer round (AC-85);
- `ac_coverage.py` ignores `story: none` tickets for every story, and CI's
  coverage step checks each story's done tickets with `--done`, so such
  tickets can never fail it; a test of the coverage tool proves both
  (AC-86);
- CI's coverage step also checks this story (the roadmap's rule for every
  plan's last ticket).

**Architecture:**
- **The lane is a section of the `implement` skill**, not a new skill:
  AC-84 names the skill, and the lane reuses steps 3 to 5 as they are.
  Four lane steps wrap them: L1 triage (the four limits, before any
  ticket), L2 ticket and branch, L3 the lane check after each developer
  round, L4 the pull request.
- **One definition of the limits:** `.claude/scripts/lane_check.py`
  compares the ticket's base commit with `HEAD` and names every limit the
  commits break (exit 1), or says `Lane: OK` (exit 0). The triage in the
  skill lists the same four by the same names; a test checks they match.
- **A lane ticket proves its fix without an AC:** its regression test is
  named after the ticket (`t.Run("VEIN-140/…")`, `TestVEIN140…`,
  `it("VEIN-140 …")`, never an AC id), and QA shows it fails at the base
  and passes at the head. The ticket comes from a new template,
  `.claude/schema/docs/05_fix.md`.
- **`ac_coverage.py` drops a `story: none` ticket while parsing it**, before
  any other field is read, and gains `--done` (the story's done tickets).
  CI's coverage step calls it once per story with `--done --check`,
  replacing the `awk` that passed every done ticket's id to M1's run — the
  id of a lane ticket would fail that run with exit 2 (verified below).
- **The harness's tests are Go tests in `cmd/vein-api`** that run the
  Python scripts on fixtures in `t.TempDir()` (decision D1).

**Tech stack:** Python 3 standard library for the scripts; Go 1.25
standard library and `go.yaml.in/yaml/v3` (already in `go.mod`) for the
tests. **No package is added**: `go.mod`, `go.sum`, `package.json` and
`pnpm-lock.yaml` do not change.

**Read first:**
- The story, the roadmap's rules, and `docs/raw/2026-10-18-improvement-stories-request.md` (item 6).
- `.claude/skills/implement/SKILL.md`, `AGENTS.md` (Delivery workflow,
  Document templates, the hook's table-row rule), `CLAUDE.md`.
- `.claude/agents/developer.md`, `qa-tester.md`, `code-improver.md`
  (unchanged: it reviews whatever file list it is given).
- `.claude/schema/docs/index.md` and `03_task.md`.
- `.claude/scripts/ac_coverage.py`, `.github/workflows/ci.yml` (step "AC
  coverage of the done tickets"), and
  `src/server/cmd/vein-api/vein069_qa_acceptance_test.go`, whose tests pin
  parts of `ci.yml`.

**Conventions:**
- Run Go commands in `src/server`. These tests need no database, but they
  need `python3` and `git` on `PATH`, and **fail, never skip,** without
  them: a skipped test is no proof. CI's `ubuntu-24.04` runner has both.
- A test that proves an AC carries `AC-84`, `AC-85` or `AC-86`, and **no
  other AC id anywhere in its name**: a subtest named after a fixture's
  `AC-01` would count as proof of M1's AC-01. Fixture files may hold any
  id; only test names are read.
- No standards skill exists for `*.py` or `*.md` (`AGENTS.md`'s table has
  no row): Python follows `ac_coverage.py` (standard library, `argparse`,
  exit codes 0, 1 and 2, a docstring that is the `--help`).
- `TestVEIN069…` constrains `ci.yml`: the check job keeps the substrings
  `ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md`,
  `--check`, `test-results/go.json`, `src/web/test-results/vitest.json`
  and `src/web/test-results/playwright.json`; `|| status=$?` appears
  exactly once in the job (the Go step's), so the coverage step uses
  `|| status=1`; no `|| true`, `set +e` or `continue-on-error`.
- In `AGENTS.md`, never write a table row whose first two cells are both
  in backticks: the hook reads such a row as a skill mapping.
- `.claude/` files change in every task. The developer edits exactly the
  `.claude/` files the task names (open question 1).
- New files are given in full; changed files as diffs that apply with
  `git apply` from the repository root, task after task, on `095eff6`.
- Commit after every task; the subject starts with the ticket id.

**Branch:** the roadmap's branch, which the session assigns. Never
`main`.

**Re-check before Task 1.** This plan is written against `095eff6`
(`main` at `bd1329d` plus the six stories). Plans 1 to 5 land first: each
adds its story to CI's coverage step, and any of them may touch
`ac_coverage.py`. Before Task 1, the system designer re-checks this plan
against the code, as the roadmap asks for Plan 5:
- if `ac_coverage.py` changed, re-apply Task 1's diff by hand: the four
  edits are independent;
- Task 1 turns **every** story line the step then holds into the
  `--done` form shown, one line per story, keeping the stories;
- if the step was renamed, `ciCoverageStep` follows the new name.

**Verification:** every code block was written and run in a throwaway
copy of `095eff6` (`git archive`), Go 1.25.14, Python 3.13 (CI has 3.12;
the scripts use nothing newer than 3.9), git 2.43, then replayed task by
task in a second fresh copy from the three patches:
- **Red:** each task's test, put on the tree first, fails as its Step 2
  shows (quoted from the replay).
- **Green:** after each task, `gofmt -l ./cmd/vein-api` prints nothing,
  `go vet ./cmd/vein-api` passes, and
  `go test -race -count=1 -run 'TestAC8[456]|TestVEIN069' ./cmd/vein-api`
  passes. After Task 3 the replayed tree is byte-identical to the first
  copy.
- **CI's step, run as bash** (its `run:` block extracted from `ci.yml`) in
  a scratch root with the repository's 131 real tickets, synthetic results
  for AC-01 to AC-62, and one done `story: none` ticket: today's step
  **exits 2** (`ac_coverage: no ticket for this story with id VEIN-900`);
  Task 1's step exits 0 (`Check: PASS`). Without the lane ticket, both
  select the same 114 done tickets and pass.
- **Coverage of this story:** `go test -json -run 'TestAC8[456]'` read by
  `ac_coverage.py` with tickets shaped like the proposed three: while
  Task 3 is in QA, `--done --check` passes (AC-85, AC-86); with all three
  done, the whole-story `--check` gives `pass 3` and `Check: PASS`; M1's
  `--done --check` still passes with them and a lane ticket present.
- `--ticket` and `--plan` runs on the real M1 tickets print the same
  report before and after Task 1.
- `lane_check.py` on real history: `--base d286317 --head 1263cd1`
  (PR #10) exits 1 naming `go.yaml.in/yaml/v3` and 202 production files;
  `--base bd1329d --head 095eff6` gives `Lane: OK`.
- The next-number command (Preflight step 4, without its `git fetch`)
  prints `131` on this repository.
- The skill's front matter parses as YAML (a test checks it).
- **Unverified:** the whole `cmd/vein-api` suite (only the tests above
  were run; the package compiles and vets with the new files); the
  `git fetch` in the next-number command; opening a pull request; the
  re-check against Plans 1 to 5, which do not exist yet; any agent
  following the new instructions (open question 2).

## Decisions

The recommended answers the design assumes; the design gate confirms or
changes them (open questions 1 to 7).

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | How does a test of `ac_coverage.py` reach the coverage tool and CI? | **A Go test in `src/server/cmd/vein-api`** that runs the script with `python3` on fixtures in `t.TempDir()`, named `TestAC86…` with `AC-86/…` subtests. | It runs in CI's existing Go step and lands in `test-results/go.json`, which the tool already reads: no new runner, CI step or dependency. It runs the real script through its command line, as CI does. `cmd/vein-api` already tests `ci.yml` and the deploy scripts this way. Rejected: Python `unittest` (its output is no format the tool reads; it would need an adapter and a new step); pytest (a new dependency, and `TestVEIN069…` bans `pip install`); Vitest (another module, no simpler). |
| D2 | How does CI's coverage step stay green with lane tickets present? | **`--done` in the tool**; the step calls it once per story with `--done --check`. | Today the step passes every done ticket's id to M1's run, and a lane ticket's id fails it (exit 2). With the selection inside the tool, a test can prove it, and a second test pins the step to `--done`. |
| D3 | What makes a ticket a lane ticket for the tool? | **`story: none`**, in any case; it is dropped before any other field is read. | "Ignores them" (AC-86): a lane ticket's stray `acs` value neither counts for an AC nor stops a run as bad input. |
| D4 | How does a lane ticket's QA prove the fix without an AC id? | **A regression test named after the ticket**, shown failing at the base and passing at the head; no AC coverage check. | Failing before the fix is what makes it a regression test. Ticket ids never match the tool's AC pattern, while an AC id in the name would count as proof of that AC. |
| D5 | Where are the limits checked? | **Before the ticket**, by the orchestrator, from the files it expects; **after each developer round**, by `lane_check.py` on the commits. | AC-85 judges the expected change; the script catches a fix that outgrows it, and holds the one definition of the limits. |
| D6 | What is a production file, and what adds a dependency? | **Production file:** under `src/`, not a test (qa-tester's list: `*_test.go`, `*.test.ts`, `*.test.tsx`, `*.spec.ts`, `testdata/`, `e2e/`) and not Markdown; a deleted file counts, a renamed one twice. **Adds a dependency:** a new module path in a `go.mod`'s `require` or `tool` directives (indirect ones too), or a new key in a `package.json`'s four dependency sections; a version bump adds none. | Mechanical, and the same test-file list QA already uses. A bump is still reviewed in the pull request. |
| D7 | Branch, numbering, pull request | **One branch per fix from `main`**; the next number is the highest on **any** branch; the orchestrator **opens the pull request** when the ticket is done; merging stays the user's. | AC-84's pull request. A lane ticket lives off `main` until it merges, so `docs/ticket/` alone can miss numbers in use. |
| D8 | Template | **A new `.claude/schema/docs/05_fix.md`**, outside the 01 to 04 sequence. | A lane ticket's sections differ: Fix, Lane check, a regression-test table instead of an AC table. |

## File structure

| File | Task | Change |
|---|---|---|
| `.claude/scripts/ac_coverage.py` | 1 | ignore `story: none` tickets; add `--done` |
| `.github/workflows/ci.yml` | 1, 3 | the coverage step: one `--done --check` call per story (1); this story's call (3) |
| `src/deploy/README.md` | 1 | CI's item 5 says what the step now does |
| `src/server/cmd/vein-api/ac_coverage_tool_test.go` | 1 | new: `TestAC86…` |
| `.claude/scripts/lane_check.py` | 2 | new: the four limits on a commit range |
| `README.md` | 2, 3 | layout rows for `lane_check.py` (2), the skill and the templates (3) |
| `src/server/cmd/vein-api/lane_check_test.go` | 2 | new: `TestAC85LaneCheck…` |
| `.claude/skills/implement/SKILL.md` | 3 | description, next number, the Small-change lane section, Rules |
| `.claude/schema/docs/05_fix.md` | 3 | new: the small-change ticket |
| `.claude/schema/docs/index.md` | 3 | the template's row; `none` in `story`, `plan`, `acs` |
| `.claude/agents/developer.md`, `qa-tester.md` | 3 | what changes for a `story: none` ticket |
| `AGENTS.md`, `CLAUDE.md` | 3 | the lane in the workflow summary; `--done` in CI |
| `docs/wiki/delivery-workflow.md`, `index.md`, `log.md` | 3 | the lane, per `docs/index.md` |
| `src/server/cmd/vein-api/lane_workflow_test.go` | 3 | new: `TestAC84…`, `TestAC85TheSkill…` |

---

## Task 1: Ignore small-change tickets in the AC coverage check

**Delivers:** AC-86 in full. **Files:** `.claude/scripts/ac_coverage.py`,
`.github/workflows/ci.yml`, `src/deploy/README.md`,
`src/server/cmd/vein-api/ac_coverage_tool_test.go` (new).

- [ ] **Step 1: Write the failing test**

The fixture has two stories and their tickets, and three lane tickets: one
as the template writes it, one that wrongly lists an AC, one whose `acs`
the tool cannot parse. Every report must be the same with and without the
lane tickets; CI's call (`--done --check`) must pass with them; and every
call in CI's step must select tickets through `--done` only.

````go
package main

// AC-86: the AC coverage tool ignores small-change tickets (story: none)
// for every story, and CI's coverage step selects each story's tickets
// only through the tool's --done, so such tickets cannot fail it. The tool
// runs from a copy in a scratch repository root, on fixture stories,
// tickets and results; nothing here reads this repository's own tickets.

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// workflowRepoRoot is the repository root, from this package's directory.
const workflowRepoRoot = "../../../.."

// The scratch root's stories. Alpha's AC-03 belongs to a ticket that is
// not done and has no test, so alpha passes a check of its done tickets
// and fails a check of the whole story.
const (
	acCovAlpha = "docs/stories/2026-01-01-alpha.md"
	acCovBeta  = "docs/stories/2026-01-02-beta.md"
)

var acCovStories = map[string]string{
	acCovAlpha: "# Alpha\n\n## Acceptance Criteria\n\n" +
		"- **AC-01 One.** Given one, then one.\n" +
		"- **AC-02 Two.** Given two, then two.\n" +
		"- **AC-03 Three.** Given three, then three.\n",
	acCovBeta: "# Beta\n\n## Acceptance Criteria\n\n" +
		"- **AC-04 Four.** Given four, then four.\n",
}

// acCovStoryTickets belong to the stories; acCovLaneTickets are
// small-change tickets: one as the template writes it, one that wrongly
// lists an AC, and one whose acs field the tool could not parse.
var (
	acCovStoryTickets = map[string]string{
		"VEIN-001-one.md":   acCovTicket("VEIN-001", acCovAlpha, "[AC-01]", "done"),
		"VEIN-002-two.md":   acCovTicket("VEIN-002", acCovAlpha, "[AC-02]", "done"),
		"VEIN-003-three.md": acCovTicket("VEIN-003", acCovAlpha, "[AC-03]", "todo"),
		"VEIN-004-four.md":  acCovTicket("VEIN-004", acCovBeta, "[AC-04]", "done"),
	}
	acCovLaneTickets = map[string]string{
		"VEIN-005-fix.md":      acCovTicket("VEIN-005", "none", "[]", "done"),
		"VEIN-006-listed.md":   acCovTicket("VEIN-006", "none", "[AC-03]", "done"),
		"VEIN-007-unparsed.md": acCovTicket("VEIN-007", "none", "none", "qa"),
	}
)

// acCovLaneIDs matches the ids of acCovLaneTickets.
var acCovLaneIDs = regexp.MustCompile(`VEIN-00[567]`)

// acCovResults is go test -json output in which every AC test there is
// passes, and so does the small-change ticket's regression test.
const acCovResults = `{"Action":"pass","Package":"example.com/fixture","Test":"TestAC01One"}
{"Action":"pass","Package":"example.com/fixture","Test":"TestAC02Two"}
{"Action":"pass","Package":"example.com/fixture","Test":"TestAC04Four"}
{"Action":"pass","Package":"example.com/fixture","Test":"TestVEIN005KeepsTheFix"}
{"Action":"pass","Package":"example.com/fixture"}
`

// acCovTicket returns a ticket file; a story of "none" makes it a
// small-change ticket, with no plan.
func acCovTicket(id, story, acs, status string) string {
	plan := "docs/plans/2026-01-01-alpha-plan-1.md (Task 1)"
	if story == "none" {
		plan = "none"
	}
	return "---\nid: " + id + "\ntitle: Fixture\nstory: " + story + "\nplan: " + plan +
		"\nacs: " + acs + "\ndeferred: []\ndepends_on: []\nstatus: " + status + "\n---\n\n# " + id + " — Fixture\n"
}

// writeScratchFiles writes each file, by its slash-separated path, under dir.
func writeScratchFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// acCovRoot makes a scratch repository root holding a copy of
// ac_coverage.py, the stories, the results, every ticket in docs/ticket,
// and the story tickets alone in story-tickets.
func acCovRoot(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Fatal("python3 is not on PATH; the workflow's scripts need it")
	}
	script, err := os.ReadFile(filepath.Join(workflowRepoRoot, ".claude", "scripts", "ac_coverage.py"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeScratchFiles(t, root, acCovStories)
	writeScratchFiles(t, root, map[string]string{
		".claude/scripts/ac_coverage.py": string(script),
		"test-results/go.json":           acCovResults,
	})
	writeScratchFiles(t, filepath.Join(root, "story-tickets"), acCovStoryTickets)
	writeScratchFiles(t, filepath.Join(root, "docs", "ticket"), acCovStoryTickets)
	writeScratchFiles(t, filepath.Join(root, "docs", "ticket"), acCovLaneTickets)
	return root
}

// runACCoverage runs the copy of ac_coverage.py in root and returns its
// standard output, its standard error and its exit code.
func runACCoverage(t *testing.T, root string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command("python3", append([]string{".claude/scripts/ac_coverage.py"}, args...)...)
	cmd.Dir = root
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		code = exit.ExitCode()
	default:
		t.Fatalf("run ac_coverage.py: %v", err)
	}
	return out.String(), errOut.String(), code
}

func TestAC86TheCoverageToolIgnoresSmallChangeTickets(t *testing.T) {
	root := acCovRoot(t)
	tests := []struct {
		story string
		mode  []string
		want  int
	}{
		{acCovAlpha, []string{"--check"}, 1},
		{acCovAlpha, []string{"--done", "--check"}, 0},
		{acCovBeta, []string{"--check"}, 0},
		{acCovBeta, []string{"--done", "--check"}, 0},
	}
	for _, tc := range tests {
		name := "AC-86/" + filepath.Base(tc.story) + " " + strings.Join(tc.mode, " ")
		t.Run(name, func(t *testing.T) {
			run := func(tickets string) (string, string, int) {
				args := []string{"--story", tc.story, "--results", "test-results/go.json", "--tickets", tickets}
				return runACCoverage(t, root, append(args, tc.mode...)...)
			}
			with, withErr, withCode := run("docs/ticket")
			without, withoutErr, withoutCode := run("story-tickets")
			if withoutCode != tc.want {
				t.Fatalf("without small-change tickets: exit %d, want %d\n%s%s", withoutCode, tc.want, without, withoutErr)
			}
			if withCode != withoutCode || with != without {
				t.Errorf("small-change tickets changed the report: exit %d, want %d\n%s%s\nwant:\n%s", withCode, withoutCode, with, withErr, without)
			}
			if acCovLaneIDs.MatchString(with) {
				t.Errorf("the report names a small-change ticket:\n%s", with)
			}
		})
	}
}

// ciCoverageStep returns the script of CI's AC coverage step, with every
// line a backslash continues joined to the next.
func ciCoverageStep(t *testing.T) string {
	t.Helper()
	const name = "- name: AC coverage of the done tickets\n"
	wf := readCIWorkflow(t)
	start := strings.Index(wf, name)
	if start < 0 {
		t.Fatalf("ci.yml has no step %q", strings.TrimSpace(name))
	}
	step := wf[start+len(name):]
	if end := strings.Index(step, "\n      - "); end >= 0 {
		step = step[:end]
	}
	return strings.ReplaceAll(step, "\\\n", " ")
}

func TestAC86CIsCoverageStepPassesWithSmallChangeTickets(t *testing.T) {
	t.Run("AC-86/every call in the step checks a story's done tickets, and only them", func(t *testing.T) {
		step := ciCoverageStep(t)
		calls := regexp.MustCompile(`(?m)^.*ac_coverage\.py.*$`).FindAllString(step, -1)
		if len(calls) == 0 {
			t.Fatal("CI's coverage step never runs ac_coverage.py")
		}
		story := regexp.MustCompile(`--story (\S+)`)
		for _, call := range calls {
			for _, want := range []string{"--done", "--check"} {
				if !strings.Contains(call, " "+want) {
					t.Errorf("a call does not pass %s: %s", want, strings.TrimSpace(call))
				}
			}
			m := story.FindStringSubmatch(call)
			if m == nil {
				t.Errorf("a call names no story: %s", strings.TrimSpace(call))
				continue
			}
			if _, err := os.Stat(filepath.Join(workflowRepoRoot, m[1])); err != nil {
				t.Errorf("a call names a story that does not exist: %v", err)
			}
		}
		// A ticket id passed to a story's run that is not that story's
		// ticket, a small-change ticket's included, fails the run.
		for _, unwanted := range []string{"--ticket", "--plan"} {
			if strings.Contains(step, unwanted) {
				t.Errorf("CI's coverage step selects tickets with %s, not --done", unwanted)
			}
		}
	})
	t.Run("AC-86/the step's call passes with done small-change tickets present", func(t *testing.T) {
		root := acCovRoot(t)
		for _, story := range []string{acCovAlpha, acCovBeta} {
			out, errOut, code := runACCoverage(t, root, "--story", story, "--results", "test-results/go.json", "--done", "--check")
			if code != 0 || !strings.Contains(out, "\nCheck: PASS\n") {
				t.Errorf("%s: exit %d, want 0 and Check: PASS\n%s%s", story, code, out, errOut)
			}
		}
	})
}
````

- [ ] **Step 2: Run it and see it fail**

Run: `go test -count=1 -run TestAC86 ./cmd/vein-api/`

Expected: FAIL. Today a lane ticket with `acs: none` stops every run, there
is no `--done`, and CI's step passes ticket ids:

```
--- FAIL: TestAC86TheCoverageToolIgnoresSmallChangeTickets
    --- FAIL: …/AC-86/2026-01-01-alpha.md_--check
        small-change tickets changed the report: exit 2, want 1
        ac_coverage: docs/ticket/VEIN-007-unparsed.md: unrecognised AC id 'none' in 'acs'
    --- FAIL: …/AC-86/2026-01-01-alpha.md_--done_--check
        without small-change tickets: exit 2, want 0
        ac_coverage.py: error: unrecognized arguments: --done
--- FAIL: TestAC86CIsCoverageStepPassesWithSmallChangeTickets
    --- FAIL: …/AC-86/every_call_in_the_step_checks_a_story's_done_tickets,_and_only_them
        a call does not pass --done: python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md …
        CI's coverage step selects tickets with --ticket, not --done
    --- FAIL: …/AC-86/the_step's_call_passes_with_done_small-change_tickets_present
        docs/stories/2026-01-01-alpha.md: exit 2, want 0 and Check: PASS
```

- [ ] **Step 3: Ignore `story: none` tickets and add `--done`**

````diff
--- a/.claude/scripts/ac_coverage.py
+++ b/.claude/scripts/ac_coverage.py
@@ -3,10 +3,12 @@
 
 Reads the ACs from a story (list items such as `- **AC-01 Title.** ...`), the
 tickets in docs/ticket (front matter `id`, `story`, `plan`, `status`, `acs`,
-`deferred`), and test results. A test proves an AC when its own name carries
-the AC id, for example the Go subtest `t.Run("AC-24/Ann books Ward 5A", ...)`
-or the function `TestAC24ReferenceScenarios`. Package and file paths are
-never searched for AC ids.
+`deferred`), and test results. A small-change ticket (`story: none`) belongs
+to no story, so every run ignores it, whatever its other fields say. A test
+proves an AC when its own name carries the AC id, for example the Go subtest
+`t.Run("AC-24/Ann books Ward 5A", ...)` or the function
+`TestAC24ReferenceScenarios`. Package and file paths are never searched for
+AC ids.
 
 Test results come from `--run` (runs `go test -json ./...` in every Go module
 under --src) and from `--results FILE`, which accepts `go test -json` output
@@ -23,10 +25,13 @@
   missing      no tests, though a ticket claims to deliver it in full
   not started  no ticket and no test names it
 
+--done limits the check to the story's tickets whose status is done, as CI
+does for every story; with --ticket or --plan, to the done ones among them.
+
 --check exits 1 when a Go package fails without running its tests (a build
 error), or when the scope is not acceptable:
-  with --ticket or --plan: an AC in a selected ticket is fail or skipped, or
-    has no passing test and is not in that ticket's `deferred` list;
+  with --ticket, --plan or --done: an AC in a selected ticket is fail or
+    skipped, or has no passing test and is not in that ticket's `deferred` list;
   otherwise (whole story): any AC of the story is not `pass`.
 
 Standard library only. Exit codes: 0 ok, 1 check failed, 2 bad input.
@@ -46,6 +51,7 @@
 TEST_AC_RE = re.compile(r"(?:(?<![A-Za-z])|(?<=Test))AC-?(\d{2,3})(?!\d)")
 AC_ID_RE = re.compile(r"AC-(\d+)")
 FRONT_MATTER_RE = re.compile(r"\A---\n(.*?)\n---\n", re.DOTALL)
+NO_STORY = "none"  # the story of a small-change ticket
 
 SEVERITY = {"pass": 0, "skip": 1, "fail": 2}
 STATUS_ORDER = ["pass", "partial", "untracked", "deferred", "fail", "skipped", "missing", "not started"]
@@ -118,6 +124,8 @@
         key, sep, value = line.partition(":")
         if sep:
             fields[key.strip()] = value.strip().strip("'\"")
+    if fields.get("story", "").lower() == NO_STORY:
+        return None  # a small-change ticket: no story's, so none of its fields are read
     return {
         "id": fields.get("id", path.stem),
         "story": fields.get("story", ""),
@@ -273,6 +281,7 @@
     parser.add_argument("--results", type=Path, action="append", default=[], help="test results JSON; repeatable")
     parser.add_argument("--ticket", action="append", default=[], help="limit the check to this ticket id; repeatable")
     parser.add_argument("--plan", help="limit the check to tickets whose plan field starts with this path")
+    parser.add_argument("--done", action="store_true", help="limit the check to tickets whose status is done")
     parser.add_argument("--check", action="store_true", help="exit 1 when the scope is not acceptable")
     parser.add_argument("--list-tests", action="store_true", help="list the tests found for each AC")
     args = parser.parse_args()
@@ -289,9 +298,9 @@
             record(outcome, key, result)
     by_ac = tests_by_ac(outcome)
 
-    scoped = bool(args.ticket or args.plan)
+    scoped = bool(args.ticket or args.plan or args.done)
     selected = tickets
-    if scoped:
+    if args.ticket or args.plan:
         wanted = set(args.ticket)
         unknown = wanted - {t["id"] for t in tickets}
         if unknown:
@@ -299,6 +308,10 @@
         selected = [t for t in tickets if t["id"] in wanted or (args.plan and t["plan"].startswith(args.plan))]
         if not selected:
             fail_input(f"no ticket for this story has a plan starting with {args.plan}")
+    if args.done:
+        selected = [t for t in selected if t["status"] == "done"]
+        if not selected:
+            fail_input("no selected ticket of this story is done")
     scope_acs = sorted({ac for t in selected for ac in t["acs"]}) if scoped else sorted(story_acs)
 
     rows = []
@@ -312,7 +325,7 @@
         test_cell = ", ".join(c for c in counts if not c.startswith("0 ")) or "none"
         rows.append(f"| {ac} | {story_acs.get(ac, '(not in story)')} | {ticket_cell} | {test_cell} | {status_of[ac]} |")
 
-    scope_label = f"tickets {', '.join(t['id'] for t in selected)}" if scoped else "whole story"
+    scope_label = f"{'done ' if args.done else ''}tickets {', '.join(t['id'] for t in selected)}" if scoped else "whole story"
     print(f"# AC coverage — {story_title}\n")
     print(f"Scope: {scope_label} ({len(scope_acs)} ACs). Tests read: {len(outcome)}.\n")
     if rows:
````

- [ ] **Step 4: Check each story's done tickets in CI**

Replace the step's ticket selection with `--done`. On `095eff6` the step
checks one story; after Plans 1 to 5 it checks more: give each the same
one-line form (Re-check before Task 1).

````diff
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -120,21 +120,18 @@
         if: ${{ !cancelled() }}
         shell: bash
         run: |
-          # Only the done tickets: the story's later plans have no tests yet.
-          # A ticket is done where its front matter, between the first two
-          # --- lines, says so.
-          finished=$(awk 'FNR == 1 { fm = 0 } /^---[[:space:]]*$/ { fm++; next }
-            fm == 1 && /^status:[[:space:]]*done[[:space:]]*$/ { print FILENAME }' docs/ticket/VEIN-*.md |
-            sed -E 's|.*/(VEIN-[0-9]+)-.*|\1|')
-          if [ -z "$finished" ]; then echo "::error::no done ticket found in docs/ticket"; exit 1; fi
-          set --
-          for id in $finished; do set -- "$@" --ticket "$id"; done
-          python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md \
-            --results "$PWD/test-results/go.json" \
-            --results "$PWD/test-results/install-sh.json" \
-            --results "$PWD/src/web/test-results/vitest.json" \
-            --results "$PWD/src/web/test-results/playwright.json" \
-            --check "$@"
+          # Each story's done tickets (--done): a story's later plans have no
+          # tests yet. A small-change ticket (story: none) is no story's, so
+          # no run reads it. Every story runs; any failure fails the step.
+          results=(
+            --results "$PWD/test-results/go.json"
+            --results "$PWD/test-results/install-sh.json"
+            --results "$PWD/src/web/test-results/vitest.json"
+            --results "$PWD/src/web/test-results/playwright.json"
+          )
+          status=0
+          python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md "${results[@]}" --done --check || status=1
+          exit "$status"
       - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
         if: ${{ !cancelled() }}
         with:
````

- [ ] **Step 5: Say so in the deployment README**

````diff
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -157,10 +157,11 @@
    `typecheck`, `check:api`, `test:json` and `build`;
 4. Playwright on the build (`pnpm test:e2e`), with Chromium installed by
    `playwright install --with-deps`;
-5. `.claude/scripts/ac_coverage.py --check` over every ticket whose front
-   matter says `status: done`: an AC of a done ticket without a passing
-   test, unless the ticket defers it, fails the run, and so does finding
-   no done ticket.
+5. `.claude/scripts/ac_coverage.py --done --check` for each story, over
+   the story's tickets whose front matter says `status: done`: an AC of a
+   done ticket without a passing test, unless the ticket defers it, fails
+   the run, and so does a story with no done ticket. A small-change
+   ticket (`story: none`) is no story's, so no run reads it.
 
 Each run, but a cancelled one, keeps `test-results/` and
 `src/web/test-results/` as the artifact `test-results` for 14 days.
````

- [ ] **Step 6: Run it and see it pass**

Run: `gofmt -l ./cmd/vein-api` (prints nothing), `go vet ./...`, then
`go test -race -count=1 -run 'TestAC86|TestVEIN069' ./cmd/vein-api/`

Expected: `ok`. Then the whole suite as `developer.md` step 5 says.

- [ ] **Step 7: Commit**

```bash
git add .claude/scripts/ac_coverage.py .github/workflows/ci.yml src/deploy/README.md \
  src/server/cmd/vein-api/ac_coverage_tool_test.go
git commit -m "VEIN-NNN feat(harness): ignore small-change tickets in the AC coverage check"
```

---

## Task 2: Check a change against the lane's limits

**Delivers:** AC-85 in part: the check of the four limits, which names
each one a change breaks. **Deferred:** the orchestrator's refusal and its
story proposal → Task 3. **Files:** `.claude/scripts/lane_check.py` (new),
`README.md`, `src/server/cmd/vein-api/lane_check_test.go` (new).
**Depends on:** Task 1 (`workflowRepoRoot`, `writeScratchFiles`).

- [ ] **Step 1: Write the failing test**

Each case is a scratch git repository: a base commit shaped like Vein's
tree, and one commit on top of it. Git runs with a fixed identity and none
of the user's configuration.

````go
package main

// AC-85: lane_check.py, which the orchestrator runs on a small-change
// ticket after every developer round, names each of the lane's four
// limits a change breaks, and passes a change inside them. Each case is a
// scratch git repository: a base commit shaped like Vein's tree, and one
// commit on top of it.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// laneBase is the base commit's tree.
var laneBase = map[string]string{
	"src/server/go.mod": "module example.com/server\n\ngo 1.25.0\n\nrequire (\n" +
		"\tgithub.com/jackc/pgx/v5 v5.11.0\n\tgolang.org/x/text v0.29.0 // indirect\n)\n",
	"src/web/package.json":                            `{"name": "web", "dependencies": {"react": "19.2.0"}, "devDependencies": {"vitest": "3.2.4"}}` + "\n",
	"src/server/internal/db/migrations/0001_init.sql": "CREATE TABLE t (id int);\n",
	"src/server/internal/httpapi/openapi.json":        "{}\n",
	"src/server/internal/fix/fix.go":                  "package fix\n",
}

// laneGit runs git in dir with a fixed identity and none of the user's
// configuration, and returns its trimmed output.
func laneGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Lane", "GIT_AUTHOR_EMAIL=lane@example.com",
		"GIT_COMMITTER_NAME=Lane", "GIT_COMMITTER_EMAIL=lane@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// laneCommit writes files into dir, deletes removed, commits, and returns
// the commit.
func laneCommit(t *testing.T, dir string, files map[string]string, removed ...string) string {
	t.Helper()
	writeScratchFiles(t, dir, files)
	for _, name := range removed {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	laneGit(t, dir, "add", "-A")
	laneGit(t, dir, "commit", "-q", "--allow-empty", "-m", "change")
	return laneGit(t, dir, "rev-parse", "HEAD")
}

// runLaneCheck commits change on a fresh base and runs lane_check.py from
// the base to that commit; it returns the output and the exit code.
func runLaneCheck(t *testing.T, change map[string]string, removed ...string) (string, int) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Fatal("python3 is not on PATH; the workflow's scripts need it")
	}
	script, err := filepath.Abs(filepath.Join(workflowRepoRoot, ".claude", "scripts", "lane_check.py"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	laneGit(t, dir, "init", "-q", "-b", "main")
	base := laneCommit(t, dir, laneBase)
	head := laneCommit(t, dir, change, removed...)
	cmd := exec.Command("python3", script, "--repo", dir, "--base", base, "--head", head)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return out.String(), 0
	case errors.As(err, &exit):
		return out.String(), exit.ExitCode()
	default:
		t.Fatalf("run lane_check.py: %v", err)
		return "", 0
	}
}

// laneFiles returns n production files of the fix package.
func laneFiles(n int) map[string]string {
	files := map[string]string{}
	for i := 1; i <= n; i++ {
		files[fmt.Sprintf("src/server/internal/fix/f%02d.go", i)] = "package fix\n"
	}
	return files
}

// laneUnion returns one map holding the entries of both.
func laneUnion(files, more map[string]string) map[string]string {
	all := map[string]string{}
	for _, m := range []map[string]string{files, more} {
		for k, v := range m {
			all[k] = v
		}
	}
	return all
}

func TestAC85LaneCheckNamesTheLimitAChangeBreaks(t *testing.T) {
	tests := []struct {
		name    string
		change  map[string]string
		removed []string
		code    int
		want    []string
	}{
		{
			name: "ten production files, with tests and docs beside them, fit",
			change: laneUnion(laneFiles(10), map[string]string{
				"src/server/internal/fix/fix_test.go":          "package fix\n",
				"src/server/internal/fix/testdata/case.json":   "{}\n",
				"src/web/src/features/x/x.test.tsx":            "\n",
				"src/web/e2e/journey.spec.ts":                  "\n",
				"src/web/e2e/helpers.ts":                       "\n",
				"src/server/README.md":                         "# Server\n",
				"docs/ticket/VEIN-900-fix.md":                  "---\n",
				".claude/skills/implement/SKILL.md":            "\n",
				"src/server/internal/fix/fix_internal_test.go": "package fix\n",
			}),
			code: 0,
			want: []string{"Production files changed: 10 of at most 10.", "Lane: OK"},
		},
		{
			name:   "eleven production files break the file limit",
			change: laneFiles(11),
			code:   1,
			want:   []string{"Limit 4, production files: 11 changed, more than 10:", "Lane: OUT"},
		},
		{
			name:    "a deleted production file counts",
			change:  laneFiles(10),
			removed: []string{"src/server/internal/fix/fix.go"},
			code:    1,
			want:    []string{"Limit 4, production files: 11 changed", "src/server/internal/fix/fix.go"},
		},
		{
			name:   "a new migration breaks the migration limit",
			change: map[string]string{"src/server/internal/db/migrations/0002_more.sql": "SELECT 1;\n"},
			code:   1,
			want:   []string{"Limit 1, migration: src/server/internal/db/migrations/0002_more.sql", "Lane: OUT"},
		},
		{
			name:   "a changed migration breaks the migration limit",
			change: map[string]string{"src/server/internal/db/migrations/0001_init.sql": "CREATE TABLE t (id bigint);\n"},
			code:   1,
			want:   []string{"Limit 1, migration: src/server/internal/db/migrations/0001_init.sql"},
		},
		{
			name:   "a changed openapi.json breaks the contract limit",
			change: map[string]string{"src/server/internal/httpapi/openapi.json": "{\"openapi\": \"3.1.0\"}\n"},
			code:   1,
			want:   []string{"Limit 2, openapi.json: src/server/internal/httpapi/openapi.json"},
		},
		{
			name: "a new Go module breaks the dependency limit",
			change: map[string]string{"src/server/go.mod": "module example.com/server\n\ngo 1.25.0\n\nrequire (\n" +
				"\tgithub.com/jackc/pgx/v5 v5.11.0\n\tgithub.com/google/uuid v1.6.0\n\tgolang.org/x/text v0.29.0 // indirect\n)\n"},
			code: 1,
			want: []string{"Limit 3, dependency: github.com/google/uuid (src/server/go.mod)"},
		},
		{
			name: "a new indirect Go module breaks the dependency limit",
			change: map[string]string{"src/server/go.mod": "module example.com/server\n\ngo 1.25.0\n\nrequire (\n" +
				"\tgithub.com/jackc/pgx/v5 v5.11.0\n\tgolang.org/x/text v0.29.0 // indirect\n)\n\nrequire golang.org/x/sync v0.17.0 // indirect\n"},
			code: 1,
			want: []string{"Limit 3, dependency: golang.org/x/sync (src/server/go.mod)"},
		},
		{
			name:   "a new web package breaks the dependency limit",
			change: map[string]string{"src/web/package.json": `{"name": "web", "dependencies": {"react": "19.2.0"}, "devDependencies": {"vitest": "3.2.4", "left-pad": "1.3.0"}}` + "\n"},
			code:   1,
			want:   []string{"Limit 3, dependency: left-pad (src/web/package.json)"},
		},
		{
			name: "a version bump adds no dependency",
			change: map[string]string{
				"src/server/go.mod": "module example.com/server\n\ngo 1.25.0\n\nrequire (\n" +
					"\tgithub.com/jackc/pgx/v5 v5.11.1\n\tgolang.org/x/text v0.29.0 // indirect\n)\n",
				"src/web/package.json": `{"name": "web", "dependencies": {"react": "19.2.1"}, "devDependencies": {"vitest": "3.2.4"}}` + "\n",
			},
			code: 0,
			want: []string{"Production files changed: 2 of at most 10.", "Lane: OK"},
		},
		{
			name: "every limit a change breaks is named",
			change: laneUnion(laneFiles(11), map[string]string{
				"src/server/internal/db/migrations/0002_more.sql": "SELECT 1;\n",
				"src/server/internal/httpapi/openapi.json":        "{\"openapi\": \"3.1.0\"}\n",
				"src/web/package.json":                            `{"name": "web", "dependencies": {"react": "19.2.0", "zod": "4.1.0"}, "devDependencies": {"vitest": "3.2.4"}}` + "\n",
			}),
			code: 1,
			want: []string{"Limit 1, migration:", "Limit 2, openapi.json:", "Limit 3, dependency: zod", "Limit 4, production files: 14 changed", "Lane: OUT"},
		},
	}
	for _, tc := range tests {
		t.Run("AC-85/"+tc.name, func(t *testing.T) {
			out, code := runLaneCheck(t, tc.change, tc.removed...)
			if code != tc.code {
				t.Errorf("exit %d, want %d\n%s", code, tc.code, out)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("the output does not say %q:\n%s", want, out)
				}
			}
		})
	}
}
````

- [ ] **Step 2: Run it and see it fail**

Run: `go test -count=1 -run TestAC85Lane ./cmd/vein-api/`

Expected: FAIL, the script does not exist yet:

```
--- FAIL: TestAC85LaneCheckNamesTheLimitAChangeBreaks
    --- FAIL: …/AC-85/ten_production_files,_with_tests_and_docs_beside_them,_fit
        lane_check_test.go:212: exit 2, want 0
            python3: can't open file '…/.claude/scripts/lane_check.py': [Errno 2] No such file or directory
```

- [ ] **Step 3: Write the check**

Create `.claude/scripts/lane_check.py` and make it executable
(`chmod +x .claude/scripts/lane_check.py`):

````python
#!/usr/bin/env python3
"""Check a small-change ticket's commits against the small-change lane's limits.

The small-change lane (.claude/skills/implement/SKILL.md) takes a one-off fix
outside any story only while the fix stays small. A change is out of the lane
when it breaks any of these limits:

  1 migration         it adds, changes or deletes a file in a `migrations`
                      directory under src/;
  2 openapi.json      it changes a file named openapi.json;
  3 dependency        it adds a dependency: a module to a go.mod's require or
                      tool directives, or a package to a package.json's
                      dependencies, devDependencies, optionalDependencies or
                      peerDependencies (a version bump adds none);
  4 production files  it touches more than ten production files: files under
                      src/ that are neither tests (`*_test.go`, `*.test.ts`,
                      `*.test.tsx`, `*.spec.ts`, or anything under a
                      `testdata` or `e2e` directory) nor Markdown. A deleted
                      file counts, and a renamed file counts twice.

The check compares two commits, so it sees what was committed, never the
working tree. Run it with --base set to the ticket's base commit: HEAD before
the ticket's first developer round.

Standard library only. Exit codes: 0 within the limits, 1 a limit applies,
2 bad input.
"""
import argparse
import json
import subprocess
import sys
from pathlib import Path, PurePosixPath

REPO_ROOT = Path(__file__).resolve().parents[2]

MAX_PRODUCTION_FILES = 10
TEST_SUFFIXES = ("_test.go", ".test.ts", ".test.tsx", ".spec.ts")
TEST_DIRS = {"testdata", "e2e"}
PACKAGE_SECTIONS = ("dependencies", "devDependencies", "optionalDependencies", "peerDependencies")


def fail_input(message):
    print(f"lane_check: {message}", file=sys.stderr)
    sys.exit(2)


def git(repo, *args):
    """Runs git in repo; returns the completed process, whatever its exit code."""
    try:
        return subprocess.run(["git", "-C", str(repo), *args], capture_output=True, text=True, check=False)
    except OSError as err:
        fail_input(f"cannot run git: {err}")


def file_at(repo, rev, path):
    """The text of path at rev, or "" when rev has no such file."""
    proc = git(repo, "show", f"{rev}:{path}")
    return proc.stdout if proc.returncode == 0 else ""


def go_modules(text):
    """The module paths a go.mod names in its require and tool directives."""
    modules, block = set(), None
    for raw in text.splitlines():
        line = raw.split("//", 1)[0].strip()
        if not line:
            continue
        if block:
            if line == ")":
                block = None
            elif block in ("require", "tool"):
                modules.add(line.split()[0])
            continue
        verb, _, rest = line.replace("\t", " ").partition(" ")
        rest = rest.strip()
        if rest == "(":
            block = verb
        elif verb in ("require", "tool") and rest:
            modules.add(rest.split()[0])
    return modules


def package_names(text, path):
    """The package names a package.json lists in its dependency sections."""
    if not text.strip():
        return set()
    try:
        doc = json.loads(text)
    except json.JSONDecodeError as err:
        fail_input(f"{path} is not JSON: {err}")
    if not isinstance(doc, dict):
        fail_input(f"{path} is not a JSON object")
    return {name for section in PACKAGE_SECTIONS for name in (doc.get(section) or {})}


def is_production(path):
    parts = PurePosixPath(path).parts
    if parts[0] != "src" or path.endswith(".md"):
        return False
    return not (path.endswith(TEST_SUFFIXES) or TEST_DIRS & set(parts[:-1]))


def check(repo, base, head):
    """Returns the production files changed and the limits broken, as (number, name, detail)."""
    proc = git(repo, "diff", "-z", "--name-only", "--no-renames", base, head, "--")
    if proc.returncode != 0:
        fail_input(f"git diff {base} {head}: {proc.stderr.strip()}")
    paths = [p for p in proc.stdout.split("\0") if p]
    broken = []

    migrations = [p for p in paths if p.startswith("src/") and "migrations" in PurePosixPath(p).parts[:-1]]
    if migrations:
        broken.append((1, "migration", ", ".join(migrations)))

    contracts = [p for p in paths if PurePosixPath(p).name == "openapi.json"]
    if contracts:
        broken.append((2, "openapi.json", ", ".join(contracts)))

    added = []
    for p in paths:
        name = PurePosixPath(p).name
        if name == "go.mod":
            new = go_modules(file_at(repo, head, p)) - go_modules(file_at(repo, base, p))
        elif name == "package.json":
            new = package_names(file_at(repo, head, p), p) - package_names(file_at(repo, base, p), p)
        else:
            continue
        added += [f"{dep} ({p})" for dep in sorted(new)]
    if added:
        broken.append((3, "dependency", ", ".join(added)))

    production = [p for p in paths if is_production(p)]
    if len(production) > MAX_PRODUCTION_FILES:
        detail = f"{len(production)} changed, more than {MAX_PRODUCTION_FILES}: {', '.join(production)}"
        broken.append((4, "production files", detail))
    return production, broken


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--base", required=True, help="the ticket's base commit")
    parser.add_argument("--head", default="HEAD", help="the commit to check (default HEAD)")
    parser.add_argument("--repo", type=Path, default=REPO_ROOT, help="the repository (default this script's)")
    args = parser.parse_args()
    for rev in (args.base, args.head):
        if git(args.repo, "rev-parse", "--verify", "--quiet", f"{rev}^{{commit}}").returncode != 0:
            fail_input(f"{rev} is not a commit in {args.repo}")

    production, broken = check(args.repo, args.base, args.head)
    print(f"Production files changed: {len(production)} of at most {MAX_PRODUCTION_FILES}.")
    for number, name, detail in broken:
        print(f"Limit {number}, {name}: {detail}")
    if broken:
        print("Lane: OUT — a limit applies; the change needs a story.")
        return 1
    print("Lane: OK")
    return 0


if __name__ == "__main__":
    sys.exit(main())
````

- [ ] **Step 4: List it in the README**

````diff
--- a/README.md
+++ b/README.md
@@ -19,6 +19,7 @@
 | `.claude/settings.json` | Wires the capabilities hook to `Edit` and `Write` |
 | `.claude/hooks/enforce_ai_skills.py` | Injects the matching standards file before an edit |
 | `.claude/scripts/ac_coverage.py` | Reports which acceptance criteria passing tests prove |
+| `.claude/scripts/lane_check.py` | Checks a small-change ticket's commits against the small-change lane's limits |
 | `docs/raw/` | Read-only source material — specs, notes, transcripts |
 | `docs/wiki/` | Synthesized knowledge, plus `index.md` and `log.md` |
 | `docs/stories/` | Approved stories with acceptance criteria, and their reviews |
````

- [ ] **Step 5: Run it and see it pass**

Run: `gofmt -l ./cmd/vein-api`, `go vet ./...`,
`go test -race -count=1 -run 'TestAC85Lane|TestAC86' ./cmd/vein-api/`

Expected: `ok`. Then, from the repository root, on real history:

```
$ python3 .claude/scripts/lane_check.py --base d286317 --head 1263cd1
Production files changed: 202 of at most 10.
Limit 3, dependency: go.yaml.in/yaml/v3 (src/server/go.mod)
Limit 4, production files: 202 changed, more than 10: src/server/cmd/vein-api/main.go, …
Lane: OUT — a limit applies; the change needs a story.
$ python3 .claude/scripts/lane_check.py --base bd1329d --head 095eff6
Production files changed: 0 of at most 10.
Lane: OK
```

- [ ] **Step 6: Commit**

```bash
git add .claude/scripts/lane_check.py README.md src/server/cmd/vein-api/lane_check_test.go
git commit -m "VEIN-NNN feat(harness): check a small change against the lane's limits"
```

---

## Task 3: Run a one-off fix through the small-change lane

**Delivers:** AC-84 in full; AC-85 in full (the triage's refusal, which
names the limit and proposes a story, and the lane check after each
developer round). **Files:** `.claude/skills/implement/SKILL.md`,
`.claude/schema/docs/05_fix.md` (new), `.claude/schema/docs/index.md`,
`.claude/agents/developer.md`, `.claude/agents/qa-tester.md`, `AGENTS.md`,
`CLAUDE.md`, `docs/wiki/delivery-workflow.md`, `docs/wiki/index.md`,
`docs/wiki/log.md`, `README.md`, `.github/workflows/ci.yml`,
`src/server/cmd/vein-api/lane_workflow_test.go` (new). **Depends on:**
Tasks 1 and 2.

These tests read the instructions; no test can watch an agent follow them
(open question 2). They pin what AC-84 and AC-85 require the instructions
to say, so that a later edit cannot drop it unnoticed.

- [ ] **Step 1: Write the failing test**

````go
package main

// AC-84, AC-85: the small-change lane is in the instructions the agents
// follow. The implement skill gives a one-off fix one ticket with
// story: none and runs developer, QA and review on it, with no plan and no
// design gate, ending in a pull request; it refuses a fix over a limit,
// says which, and proposes a story. The roles and AGENTS.md say the same.
// These tests read the instructions; they cannot watch an agent follow
// them.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// laneDoc returns the text of a file of the repository.
func laneDoc(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(workflowRepoRoot, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// laneSection returns text from the line heading to the next heading of
// the same or a higher level, with its lines joined by single spaces.
func laneSection(t *testing.T, text, heading string) string {
	t.Helper()
	start := strings.Index(text, "\n"+heading+"\n")
	if start < 0 {
		t.Fatalf("no heading %q", heading)
	}
	rest := text[start+1+len(heading):]
	level := heading[:strings.Index(heading, " ")+1]
	for _, h := range []string{"\n# ", "\n## ", "\n### "} {
		if len(h)-1 > len(level) {
			break
		}
		if end := strings.Index(rest, h); end >= 0 {
			rest = rest[:end]
		}
	}
	return flat(rest)
}

// laneFrontMatter returns the lines between a file's first two --- lines.
func laneFrontMatter(t *testing.T, text string) string {
	t.Helper()
	parts := strings.SplitN(text, "---\n", 3)
	if len(parts) < 3 || parts[0] != "" {
		t.Fatal("no front matter")
	}
	return parts[1]
}

// laneSays fails the test for each of wants that text does not contain.
func laneSays(t *testing.T, where, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s does not say %q", where, want)
		}
	}
}

func TestAC84TheImplementSkillRunsAOneOffFixInTheSmallChangeLane(t *testing.T) {
	skill := laneDoc(t, ".claude/skills/implement/SKILL.md")
	lane := laneSection(t, skill, "## Small-change lane")

	t.Run("AC-84/the skill's description takes a one-off fix into the lane", func(t *testing.T) {
		// Claude Code registers the skill from this YAML; text that breaks
		// it (a colon and a space, say) would unregister it silently.
		var front struct{ Name, Description string }
		if err := yaml.Unmarshal([]byte(laneFrontMatter(t, skill)), &front); err != nil || front.Name != "implement" {
			t.Fatalf("the skill's front matter is not YAML naming implement: %v %+v", err, front)
		}
		description := front.Description
		laneSays(t, "the skill's description", description, "one-off fix outside any story", "small-change lane",
			"one ticket with no story", "no plan and no design gate", "pull request")
		if strings.Contains(description, "Do NOT use for a one-off fix") {
			t.Error("the skill's description still turns a one-off fix away")
		}
	})
	t.Run("AC-84/one ticket with story: none, from the small-change template", func(t *testing.T) {
		laneSays(t, "the lane", lane, "`.claude/schema/docs/05_fix.md`", "`story: none`", "`plan: none`", "`acs: []`")
		template := laneDoc(t, ".claude/schema/docs/05_fix.md")
		for _, field := range []string{"story: none\n", "plan: none\n", "acs: []\n", "deferred: []\n", "status: todo\n"} {
			if !strings.Contains(laneFrontMatter(t, template), field) {
				t.Errorf("the template's front matter has no %q", strings.TrimSpace(field))
			}
		}
		for _, h := range []string{"## Goal", "## Fix", "## Lane check", "## Implementation", "## QA", "## Feedback"} {
			if !strings.Contains(template, "\n"+h+"\n") {
				t.Errorf("the template has no %q", h)
			}
		}
		laneSays(t, "the schema index", laneDoc(t, ".claude/schema/docs/index.md"), "[05_fix.md](05_fix.md)", "`none` for a small-change ticket")
	})
	t.Run("AC-84/developer, QA and review run on it, with no plan document and no design gate", func(t *testing.T) {
		laneSays(t, "the lane", lane, "no plan document", "no design gate",
			"[3] developer → [L3] lane check → [4] qa-tester → [5] code-improver", "Run steps 3, 4 and 5")
		for _, role := range []string{"system-designer", "business-analyst"} {
			if strings.Contains(lane, role) {
				t.Errorf("the lane dispatches %s", role)
			}
		}
	})
	t.Run("AC-84/the human sees the result as a pull request to review", func(t *testing.T) {
		pr := laneSection(t, skill, "### L4 — Pull request")
		laneSays(t, "the lane's last step", pr, "open a pull request", "to `main`", "Merging is the user's")
	})
	t.Run("AC-84/QA and the developer prove the fix with a regression test named after the ticket", func(t *testing.T) {
		qa := laneSection(t, laneDoc(t, ".claude/agents/qa-tester.md"), "## Small-change ticket (`story: none`)")
		laneSays(t, "qa-tester's small-change section", qa, "`t.Run(\"VEIN-NNN/", "never an AC id", "fails at the base", "passes at the head")
		laneSays(t, "the developer's definition", flat(laneDoc(t, ".claude/agents/developer.md")),
			"small-change ticket", "`t.Run(\"VEIN-NNN/", "never an AC id")
	})
	t.Run("AC-84/AGENTS.md and CLAUDE.md send a one-off fix to the lane", func(t *testing.T) {
		agents := laneSection(t, laneDoc(t, "AGENTS.md"), "## Delivery workflow")
		laneSays(t, "AGENTS.md's delivery workflow", agents, "**Small-change lane.**", "`story: none`", "no plan document and no design gate", "pull request")
		laneSays(t, "CLAUDE.md", flat(laneDoc(t, "CLAUDE.md")), "small-change lane")
	})
}

func TestAC85TheSkillSendsAFixOverALimitToAStory(t *testing.T) {
	skill := laneDoc(t, ".claude/skills/implement/SKILL.md")
	triage := laneSection(t, skill, "### L1 — Triage")

	t.Run("AC-85/the triage names the four limits lane_check.py checks", func(t *testing.T) {
		laneSays(t, "the triage", triage, "1. **migration**", "2. **openapi.json**", "3. **dependency**", "4. **production files**",
			"adds or changes a migration", "changes `openapi.json`", "adds a dependency", "more than ten production files")
		laneSays(t, "lane_check.py", laneDoc(t, ".claude/scripts/lane_check.py"),
			"1 migration ", "2 openapi.json ", "3 dependency ", "4 production files ", "MAX_PRODUCTION_FILES = 10\n")
	})
	t.Run("AC-85/a fix over a limit gets no ticket; the user is told which limit and offered a story", func(t *testing.T) {
		laneSays(t, "the triage", triage, "open no ticket", "which limit applies", "`Limit N, <name>: <files or dependency>`", "propose a story instead")
	})
	t.Run("AC-85/the lane check runs after every developer round and stops a fix that outgrew the lane", func(t *testing.T) {
		laneSays(t, "the lane", laneSection(t, skill, "## Small-change lane"),
			"After each developer round, run `python3 .claude/scripts/lane_check.py --base <base>`", "set `status: blocked`", "propose a story as in L1")
	})
}
````

- [ ] **Step 2: Run it and see it fail**

Run: `go test -count=1 -run 'TestAC84|TestAC85TheSkill' ./cmd/vein-api/`

Expected: FAIL:

```
--- FAIL: TestAC84TheImplementSkillRunsAOneOffFixInTheSmallChangeLane
    lane_workflow_test.go:73: no heading "## Small-change lane"
--- FAIL: TestAC85TheSkillSendsAFixOverALimitToAStory
    lane_workflow_test.go:132: no heading "### L1 — Triage"
```

- [ ] **Step 3: Add the lane to the `implement` skill**

The description takes a one-off fix into the skill, with no `: ` that
would break its YAML; Preflight step 4 counts numbers on every branch; the
new section runs the lane; the Rules say why the lane has no design gate.

````diff
--- a/.claude/skills/implement/SKILL.md
+++ b/.claude/skills/implement/SKILL.md
@@ -1,6 +1,6 @@
 ---
 name: implement
-description: Runs this repository's delivery workflow. Use when the user says "start implementing", "implement plan N", "continue implementing" or "resume VEIN-NNN", or invokes /implement. Takes a story's plans through system design, a human design gate per plan, then developer → QA → feedback per ticket, and finally the business-analyst review and the human story gate. Do NOT use for a one-off fix outside a story.
+description: Runs this repository's delivery workflow. Use when the user says "start implementing", "implement plan N", "continue implementing" or "resume VEIN-NNN", or invokes /implement. Takes a story's plans through system design, a human design gate per plan, then developer → QA → feedback per ticket, and finally the business-analyst review and the human story gate. Also use when the user asks for a one-off fix outside any story. That runs the small-change lane, which gives the fix one ticket with no story and runs developer → QA → feedback on it with no plan and no design gate, ending in a pull request the human reviews; a fix over the lane's limits goes to a story instead.
 ---
 
 # Delivery workflow
@@ -32,10 +32,13 @@
 | 4 | `sql-tester` (migrations only), then `qa-tester` | test files and their commit |
 | 5 | `code-improver` | nothing |
 | 6 | `business-analyst` | nothing; returns the review as text |
-| all | you | ticket numbers, ticket files, every `status` change, the story review file, roadmap status, every push |
+| all | you | ticket numbers, ticket files, every `status` change, the story review file, roadmap status, every push, a small-change ticket's pull request |
 
 ## Preflight
 
+A one-off fix outside any story skips this preflight and the plan: go to
+[Small-change lane](#small-change-lane).
+
 1. **Scope.** Take the story and plan the user names. Otherwise take the
    story in `docs/stories/` that has no accepted review yet, and its roadmap
    (`docs/plans/*-roadmap.md`). The current plan is the first one in the
@@ -47,8 +50,17 @@
    `feat/<story-key>` (for the M1 story, `feat/vein-m1`), created from `main`
    once per story; every plan of the story lands on it. Never commit to
    `main`. Start from a clean working tree.
-4. **Next ticket number.** The highest `VEIN-NNN` in `docs/ticket/` plus one,
-   or `VEIN-001`. Numbers are never reused, not even a dropped ticket's.
+4. **Next ticket number.** The highest `VEIN-NNN` on any branch plus one,
+   or `VEIN-001`. A small-change ticket lives on its own branch until its
+   pull request merges, so `docs/ticket/` alone can miss a number in use.
+   Numbers are never reused, not even a dropped ticket's.
+
+   ```sh
+   git fetch --quiet origin
+   { ls docs/ticket; git for-each-ref --format='%(refname)' refs/heads refs/remotes |
+       while read -r ref; do git ls-tree --name-only "$ref" docs/ticket/; done; } |
+     sed -nE 's|^(docs/ticket/)?VEIN-([0-9]+)-.*|\2|p' | sort -n | tail -1
+   ```
 5. Read `AGENTS.md`, the story, the roadmap and the current plan.
 
 ## Step 1 — System design
@@ -126,6 +138,79 @@
 and give the user its Summary line. Then start step 1 for the next plan; its
 design gate stops you again.
 
+## Small-change lane
+
+A one-off fix the user asks for outside any story. It keeps a story
+ticket's tests, QA and review, and drops the rest: no story, no plan
+document, no design gate, no business analysis and no story gate. Its gate
+is the pull request the human reviews.
+
+```
+[L1] triage ──────── within the four limits? no → propose a story, stop
+[L2] ticket ──────── VEIN-NNN with story: none, on its own branch
+for the ticket:
+  [3] developer → [L3] lane check → [4] qa-tester → [5] code-improver
+      blocking findings? → back to [3]   (3 rounds at most, then the human)
+[L4] pull request ── the human reviews it and merges it
+```
+
+### L1 — Triage
+
+Read the code the fix touches and list the files you expect it to change.
+The fix takes the lane only when none of the four limits applies, the same
+four `.claude/scripts/lane_check.py` checks:
+
+1. **migration** — it adds or changes a migration;
+2. **openapi.json** — it changes `openapi.json`;
+3. **dependency** — it adds a dependency: a Go module or an npm package
+   (a version bump adds none);
+4. **production files** — it is expected to touch more than ten production
+   files: files under `src/` that are neither tests nor Markdown.
+
+When one applies, open no ticket and write no code. Tell the user which
+limit applies and why, one line per limit, as
+`Limit N, <name>: <files or dependency>`, and propose a story instead:
+offer to draft it from `.claude/schema/docs/01_story.md`, and write it only
+when the user agrees.
+
+### L2 — Ticket and branch
+
+1. **Number and branch.** Allocate the next number (Preflight, step 4).
+   One fix per branch, from an up-to-date `main`: the branch the session
+   assigns when it holds nothing `main` lacks, otherwise
+   `fix/VEIN-NNN-<slug>`. Never commit to `main` or to a story's branch,
+   whose pull request would swallow the fix. Start from a clean working
+   tree.
+2. **Ticket.** Write `docs/ticket/VEIN-NNN-<slug>.md` from
+   `.claude/schema/docs/05_fix.md`:
+   `story: none`, `plan: none`, `acs: []`, `status: todo`, the user's
+   request in its Fix section, and the files you expect in its Lane check.
+3. Commit it (`VEIN-NNN docs: small-change ticket`) and push.
+
+### L3 — Steps 3 to 5 for a small-change ticket
+
+Run steps 3, 4 and 5 above on the ticket, with these differences:
+
+- **Step 3.** After each developer round, run
+  `python3 .claude/scripts/lane_check.py --base <base>` and append its
+  output to the Implementation section. Exit 1 means the fix outgrew the
+  lane: set `status: blocked`, commit, push, give the user its `Limit`
+  lines, and propose a story as in L1. Exit 2 is a bad call; fix it.
+- **Step 4.** No `sql-tester`: a fix in the lane has no migration. QA
+  proves the fix with a regression test named after the ticket, as its
+  definition says, and runs no AC coverage check: the ticket has no AC.
+- **Step 5.** Unchanged. When the ticket is done, tell the user in one
+  line: `VEIN-NNN done in round N — <regression test> fails at the base, passes now`.
+
+### L4 — Pull request
+
+When the ticket is `done` and pushed, open a pull request from its branch
+to `main` (`gh pr create`, or the GitHub tools the session has): the title
+`VEIN-NNN <title>`; the description the ticket's Goal and Fix, the lane
+check's last output, the QA report, and every non-blocking finding. Give
+the user its URL. The human reviews it. Merging is the user's. A
+small-change ticket never goes into a story review.
+
 ## Step 6 — Business analysis
 
 Starts when every plan in the roadmap is done, or when the user asks for the
@@ -156,7 +241,9 @@
 
 ## Rules
 
-- Never skip a gate. Silence is not approval.
+- Never skip a gate. Silence is not approval. The small-change lane has no
+  design gate by design: its gate is the pull request, and a fix over one
+  of its limits never runs in it.
 - Never mark a ticket `done` while QA's verdict is FAIL or its coverage check
   fails.
 - Only you change a ticket's `status` or write ticket files; subagents return
````

- [ ] **Step 4: Add the small-change ticket template**

Create `.claude/schema/docs/05_fix.md`:

````markdown
---
id: VEIN-NNN
title: $Title - short imperative phrase, e.g. Keep the month when a listing expires
story: none
plan: none
acs: []
deferred: []
depends_on: []
status: todo
---

# VEIN-NNN — $Title

A small-change ticket: one fix outside any story, run through the
small-change lane of `.claude/skills/implement/SKILL.md`. It has no story,
no plan and no AC; a regression test named after this ticket proves it.

## Goal

one or two sentences: the working software that exists when this fix is done

## Fix

- **Asked:** ...who asked, when, and the request in their words
- **Now:** ...what happens today, and the steps that make it happen
- **Expected:** ...what must happen instead; QA proves exactly this
- **Regression test:** ...where it goes and its name: `t.Run("VEIN-NNN/...")`, `TestVEINNNN...` or `it("VEIN-NNN ...")`, never an AC id

## Lane check

| # | Limit | Applies? |
|---|---|---|
| 1 | migration: adds or changes a migration | no |
| 2 | openapi.json: changes `openapi.json` | no |
| 3 | dependency: adds a Go module or an npm package | no |
| 4 | production files: more than ten, tests and Markdown aside | no — expected: ...the files |

## Design notes

...approach, files to change, risks (5 lines at most)

## Implementation

...from the developer: commits (SHA and subject), files changed, checks run with their results; then the output of `lane_check.py --base <base>`

## QA

...from QA: commands run with exit codes, the table below, verdict PASS or FAIL

| Regression test | At the base | At the head |
|---|---|---|
| TestVEINNNNName | fail | pass |

## Feedback

### Round 1 — YYYY-MM-DD

- **Blocking:** ...failing tests, a fix without a regression test, error-handling or correctness findings
- **Non-blocking:** ...other review findings, and whether they were applied
````

and list it, with `none` in the field meanings:

````diff
--- a/.claude/schema/docs/index.md
+++ b/.claude/schema/docs/index.md
@@ -10,15 +10,19 @@
 | [02_feature.md](02_feature.md) | System design: stack, knowledge, technical impact | system-designer | `docs/plans/` (roadmap); plans keep the step-by-step plan format |
 | [03_task.md](03_task.md) | Ticket: one plan task, its ACs and its history | orchestrator, from the design | `docs/ticket/VEIN-NNN-<slug>.md` |
 | [04_review.md](04_review.md) | Story review: AC coverage, business fit, human decision | business-analyst, then the human gate | `docs/stories/<story-file>-review.md` |
+| [05_fix.md](05_fix.md) | Small-change ticket: one fix outside any story, its regression test and its history | orchestrator, in the small-change lane | `docs/ticket/VEIN-NNN-<slug>.md` |
+
+`05_fix.md` stands outside the story's sequence: the implement skill's
+small-change lane writes it for a one-off fix, with no story and no plan.
 
 ## Ticket front matter
 
 | Field | Meaning |
 |---|---|
 | id | `VEIN-` plus a three-digit running number, starting at 001. Never reused, even for a dropped ticket |
-| story | Path of the story the ticket delivers |
-| plan | Path of the plan, and the task number the ticket implements |
-| acs | Every AC the ticket delivers in whole or in part, as `[AC-01, AC-02]`; `[]` for an enabler |
+| story | Path of the story the ticket delivers; `none` for a small-change ticket, which `ac_coverage.py` ignores |
+| plan | Path of the plan, and the task number the ticket implements; `none` for a small-change ticket |
+| acs | Every AC the ticket delivers in whole or in part, as `[AC-01, AC-02]`; `[]` for an enabler or a small-change ticket |
 | deferred | The subset of `acs` this ticket leaves unfinished; the AC table names who finishes each |
 | depends_on | Tickets that must be `done` first |
 | status | `todo` → `dev` → `qa` → `feedback` → `done`; or `blocked` (needs the human) or `dropped` |
````

- [ ] **Step 5: Tell the developer and QA what changes for a `story: none` ticket**

````diff
--- a/.claude/agents/developer.md
+++ b/.claude/agents/developer.md
@@ -10,21 +10,29 @@
 
 ## Input
 
-- One ticket path, `docs/ticket/VEIN-NNN-<slug>.md`.
+- One ticket path, `docs/ticket/VEIN-NNN-<slug>.md`. A small-change
+  ticket (`story: none`) has no plan task and no AC: its Fix section is
+  what you implement.
 - On a feedback round: the blocking findings and the round number.
 
 ## Procedure
 
 1. Read the ticket, its plan task, and the full text of every AC it lists in
-   the story. Read `AGENTS.md` and load the standards file for every file type
-   you will touch. In Claude Code the hook injects it on the first `Edit` or
+   the story; for a small-change ticket, its Fix and Lane check sections.
+   Read `AGENTS.md` and load the standards file for every file type you
+   will touch. In Claude Code the hook injects it on the first `Edit` or
    `Write`; an edit made through `Bash` bypasses the hook, so read it yourself.
 2. Follow the plan task's steps in order. For each behaviour: write the
    failing test, run it and see it fail for the expected reason, write the
    least code that passes, run it again.
 3. Name every test that proves an AC with the AC id — a subtest
    `t.Run("AC-24/Ann books Ward 5A", ...)` or a function `TestAC24...` — so
-   `.claude/scripts/ac_coverage.py` can find it.
+   `.claude/scripts/ac_coverage.py` can find it. On a small-change ticket,
+   the test that proves the fix is its regression test: write it first,
+   see it fail, and name it after the ticket —
+   `t.Run("VEIN-NNN/<expected behaviour>", ...)`, `TestVEINNNN...` or a
+   Vitest `it("VEIN-NNN ...")`, never an AC id, which would count it as
+   proof of that AC.
 4. Where the plan and the current code disagree, keep the ticket's intent,
    follow the code as it is, and report the difference.
 5. Run the checks for every module you changed. For Go, from the module root:
@@ -50,8 +58,13 @@
 
 ## Refusals
 
-- Never edit outside `src/`, except a file the ticket's plan task names.
+- Never edit outside `src/`, except a file the ticket's plan task, or a
+  small-change ticket's Fix section, names.
   Ticket files, stories, plans and `.claude/` belong to the orchestrator.
+- On a small-change ticket, never add or change a migration, change
+  `openapi.json`, add a dependency, or touch more than ten production
+  files. When the fix needs one of those, stop and say which under Not
+  done: the fix needs a story.
 - Never go beyond the ticket's scope. Put follow-ups under Not done.
 - Never skip, disable or weaken a test, and never change a test QA wrote to
   make it pass. If you believe a QA test contradicts the story, say so under
````

````diff
--- a/.claude/agents/qa-tester.md
+++ b/.claude/agents/qa-tester.md
@@ -41,6 +41,29 @@
 **Verdict:** PASS only when the full suite passes, no test is skipped, and the
 coverage check passes. Anything else is FAIL.
 
+## Small-change ticket (`story: none`)
+
+A small-change ticket has no story and no AC. Its Fix section's Expected
+line is the behaviour you prove, and the proof is a regression test named
+after the ticket: `t.Run("VEIN-NNN/<expected behaviour>", ...)`,
+`TestVEINNNN...` or a Vitest `it("VEIN-NNN ...")` — never an AC id, which
+would count it as proof of that AC. Steps 1 to 4 and 6 stay, with that
+behaviour and that name; write the test where the developer's does not
+prove the Expected line. Step 5 changes:
+
+5. Show each regression test is one: it fails at the base and passes at
+   the head. Export the base to a new temporary directory
+   (`git archive <base> | tar -x -C <dir>`), copy the regression test files
+   from the head over it, run only those tests there (for a web test, run
+   `pnpm install --frozen-lockfile --offline` in its `src/web` first), and
+   delete the directory. A test that does not compile at the base counts
+   as failing only when the fix adds what it calls; say so.
+
+**Verdict:** PASS only when the full suite passes, no test is skipped, and
+every regression test fails at the base and passes at the head. In the
+report, the AC table becomes `| Regression test | At the base | At the head |`,
+and the Coverage check line reads `none: small-change ticket`.
+
 ## Output
 
     ## QA — VEIN-NNN
````

- [ ] **Step 6: Summarise the lane in `AGENTS.md` and `CLAUDE.md`**

````diff
--- a/AGENTS.md
+++ b/AGENTS.md
@@ -109,7 +109,8 @@
 `.claude/schema/docs/` holds the shape of the documents the delivery workflow
 writes, numbered in the order they are produced: story (`01_story.md`),
 system design (`02_feature.md`), ticket (`03_task.md`), and story review
-(`04_review.md`). Read the matching template before writing one of those
+(`04_review.md`); the small-change ticket (`05_fix.md`) stands outside that
+sequence. Read the matching template before writing one of those
 documents and follow its headings. `.claude/schema/docs/index.md` says where
 each lands and defines the ticket fields.
 
@@ -135,11 +136,24 @@
 6. **Story gate (human), once per story.** The human accepts or rejects the
    story.
 
+**Small-change lane.** A one-off fix the user asks for outside any story
+runs the lane in the same skill: one ticket with `story: none` from
+`.claude/schema/docs/05_fix.md`, then step 4's developer → QA → review,
+with no plan document and no design gate, ending in a pull request the
+human reviews. The orchestrator keeps a fix out of the lane, names the
+limit and proposes a story instead when the fix adds or changes a
+migration, changes `openapi.json`, adds a dependency, or is expected to
+touch more than ten production files; after every developer round,
+`.claude/scripts/lane_check.py` checks the commits against the same four
+limits. A regression test named after the ticket (`TestVEIN140...`, never
+an AC id) proves the fix, and `ac_coverage.py` ignores these tickets.
+
 AC coverage is the test gate. A test proves an AC when its name carries the AC
 id (`t.Run("AC-24/...")` or `TestAC24...`).
 `python3 .claude/scripts/ac_coverage.py --story <story> --run --check` reports
 each AC as pass, partial, untracked, deferred, fail, skipped, missing or not
-started.
+started. CI runs it with `--done --check` for every story, over each
+story's done tickets.
 Line coverage is reported, but it is not the gate.
 
 ## Documentation pipeline
````

````diff
--- a/CLAUDE.md
+++ b/CLAUDE.md
@@ -17,6 +17,10 @@
   because subagents cannot start subagents or ask the user anything, and it
   stops at the design gate (once per plan) and the story gate (once per
   story).
+- A one-off fix outside any story runs the same skill's small-change lane:
+  one ticket with `story: none`, developer → QA → review, no plan and no
+  design gate, and a pull request at the end. A fix over one of the lane's
+  limits goes to a story instead.
 - Skills live in `.claude/skills/<name>/SKILL.md` and register under their
   frontmatter `name`, so `go-standards` is invocable with the `Skill` tool. You
   rarely need to invoke it — the hook already injects it on the first `.go`
````

Check that the hook still finds exactly its five rows:

```bash
python3 -c "import re; print(re.findall(r'\|\s*\`([^\`]+)\`\s*\|\s*\`([^\`]+)\`\s*\|', open('AGENTS.md').read()))"
```

Expected: the `*.go`, `*.sql`, `*.ts`, `*.tsx` and `*.css` rows only.

- [ ] **Step 7: Record the lane in the wiki**

As `docs/index.md` requires: the page, the index line, and a log entry at
the end of `log.md`, dated the day of the commit.

````diff
--- a/docs/wiki/delivery-workflow.md
+++ b/docs/wiki/delivery-workflow.md
@@ -2,7 +2,7 @@
 
 How a story becomes working software: system design, a human design gate
 per plan, developer → QA → feedback per ticket, then a business-analyst
-review and a human gate per story.
+review and a human gate per story. A one-off fix takes a lighter lane.
 
 **Trigger.** The product owner says "start implementing". The main session
 orchestrates; subagents do each step but cannot start other subagents or ask
@@ -31,6 +31,19 @@
 A ticket is done only when its ACs are proven or explicitly deferred. The
 story passes only when every AC is `pass`.
 
+**Small-change lane.** A one-off fix outside any story gets one ticket
+with `story: none` (template `.claude/schema/docs/05_fix.md`) and runs
+develop → QA → feedback with no plan, no design gate and no story gate;
+the human reviews it as a pull request and merges it. The tests stay: a
+regression test named after the ticket (`TestVEIN140...`, never an AC id)
+must fail before the fix and pass after it. Four limits keep the lane
+small — no migration, no change to `openapi.json`, no new dependency, ten
+production files at most. The orchestrator checks them before opening the
+ticket and `.claude/scripts/lane_check.py` checks the commits after every
+developer round; a fix over a limit becomes a story. `ac_coverage.py`
+ignores these tickets, and CI checks each story's done tickets
+(`--done`), so they never fail its coverage step.
+
 **For M1.** M1 is one story ([M1 scope](m1-scope.md)), so its story gate
 comes once, after Plan 9. The design gate is the checkpoint for each of the
 nine plans. On 2026-10-04 the product owner waived the design gates and the
@@ -40,3 +53,4 @@
 
 - [2026-10-03-delivery-workflow-session.md](../raw/2026-10-03-delivery-workflow-session.md)
 - [2026-10-04-m1-gate-waiver.md](../raw/2026-10-04-m1-gate-waiver.md)
+- [2026-10-18-improvement-stories-request.md](../raw/2026-10-18-improvement-stories-request.md)
````

````diff
--- a/docs/wiki/index.md
+++ b/docs/wiki/index.md
@@ -30,4 +30,4 @@
 - [Trade lifecycle](trade-lifecycle.md) — release → requests → holder pick → checks → approval.
 - [Roster lifecycle](roster-lifecycle.md) — Excel import → draft → publish → export.
 - [Staff journey](staff-journey.md) — dashboard → calendar → vein list → vein detail → actions.
-- [Delivery workflow](delivery-workflow.md) — design gate per plan, developer → QA → feedback per ticket, story gate per story.
+- [Delivery workflow](delivery-workflow.md) — design gate per plan, developer → QA → feedback per ticket, story gate per story; a small-change lane for one-off fixes.
````

````diff
--- a/docs/wiki/log.md
+++ b/docs/wiki/log.md
@@ -135,3 +135,14 @@
 - Changed wiki page: `architecture.md` (the target structure, marked in
   progress; the raw decision added to its Sources).
 - Index: no change.
+
+## 2026-10-18 — Small-change lane
+
+- Ingested: `docs/raw/2026-10-18-improvement-stories-request.md`, item 6
+  (a lighter delivery lane for small, one-off fixes), as the story
+  `docs/stories/2026-10-18-small-change-lane.md` and its Plan 6 deliver it.
+- Changed wiki page: `delivery-workflow.md` (the small-change lane: one
+  `story: none` ticket, the four limits and `lane_check.py`, the regression
+  test named after the ticket, the pull request, and `ac_coverage.py`
+  ignoring these tickets; the raw request added to its Sources).
+- Index: `delivery-workflow.md`'s line names the lane.
````

- [ ] **Step 8: Update the README and check this story in CI**

````diff
--- a/README.md
+++ b/README.md
@@ -14,8 +14,8 @@
 | `CLAUDE.md` | Claude Code entry point; imports `AGENTS.md`, adds Claude-only notes |
 | `.claude/skills/` | Language standards as registered skills, loaded on demand |
 | `.claude/agents/` | Role definitions, registered as subagents |
-| `.claude/skills/implement/` | The delivery workflow: design, gates, developer → QA → feedback per ticket |
-| `.claude/schema/docs/` | Templates for story, feature, task, and review documents |
+| `.claude/skills/implement/` | The delivery workflow: design, gates, developer → QA → feedback per ticket, and the small-change lane for one-off fixes |
+| `.claude/schema/docs/` | Templates for story, feature, task, review, and small-change fix documents |
 | `.claude/settings.json` | Wires the capabilities hook to `Edit` and `Write` |
 | `.claude/hooks/enforce_ai_skills.py` | Injects the matching standards file before an edit |
 | `.claude/scripts/ac_coverage.py` | Reports which acceptance criteria passing tests prove |
````

````diff
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -131,6 +131,7 @@
           )
           status=0
           python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md "${results[@]}" --done --check || status=1
+          python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-18-small-change-lane.md "${results[@]}" --done --check || status=1
           exit "$status"
       - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
         if: ${{ !cancelled() }}
````

- [ ] **Step 9: Run it and see it pass**

Run: `gofmt -l ./cmd/vein-api`, `go vet ./...`,
`go test -race -count=1 -run 'TestAC8[456]|TestVEIN069' ./cmd/vein-api/`

Expected: `ok`. Then, from the repository root, with Tasks 1 and 2 done:

```bash
python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-18-small-change-lane.md --run --done --check
```

Expected: AC-85 and AC-86 `pass`, `Check: PASS`.

- [ ] **Step 10: Commit**

```bash
git add .claude/skills/implement/SKILL.md .claude/schema/docs/05_fix.md .claude/schema/docs/index.md \
  .claude/agents/developer.md .claude/agents/qa-tester.md AGENTS.md CLAUDE.md \
  docs/wiki/delivery-workflow.md docs/wiki/index.md docs/wiki/log.md README.md \
  .github/workflows/ci.yml src/server/cmd/vein-api/lane_workflow_test.go
git commit -m "VEIN-NNN feat(workflow): run a one-off fix through the small-change lane"
```

---

## AC coverage

| AC | Finished by | Proved by |
|---|---|---|
| AC-84 | Task 3 | `TestAC84TheImplementSkillRunsAOneOffFixInTheSmallChangeLane` (6 subtests) |
| AC-85 | Task 3 (Task 2 delivers the check) | `TestAC85LaneCheckNamesTheLimitAChangeBreaks` (11), `TestAC85TheSkillSendsAFixOverALimitToAStory` (3) |
| AC-86 | Task 1 | `TestAC86TheCoverageToolIgnoresSmallChangeTickets` (4), `TestAC86CIsCoverageStepPassesWithSmallChangeTickets` (2) |

## Not in this plan

- **A live run of the lane** on a real fix (open question 3).
- **Two sessions allocating a number at the same moment:** the any-branch
  count closes the gap between a lane branch and a story branch, not a
  race between two sessions.
- **A Python standards skill:** `AGENTS.md` has no row for `*.py`; this
  plan follows `ac_coverage.py`'s style.
- **`code-improver`:** unchanged; the lane gives it the ticket's changed
  files as step 5 does.

## Open questions

1. **Who edits `.claude/` in this plan?** `developer.md` says `.claude/`
   belongs to the orchestrator, and `AGENTS.md` changes `.claude/schema/`
   "by decision only". **Recommended:** the design gate's approval is that
   decision; the developer edits exactly the `.claude/` files each task
   names, so the test-first developer → QA → review loop applies to them;
   the orchestrator records this in `docs/raw/` with the gate's other
   answers, as earlier plans did.
2. **AC-84 and AC-85 are proved at the level of the instructions.**
   **Recommended:** accept it for the story gate, as VEIN-072's and
   VEIN-112's runbook tests were; the first real use of the lane is the
   live check (question 3).
3. **A live trial before the story gate?** **Recommended:** no plan
   ticket. After Task 3, the product owner names the first real small fix
   (one of the non-blocking findings recorded on earlier tickets would
   do); it runs through the lane and its pull request is the business
   analyst's evidence.
4. **Does a version bump fit the lane?** AC-85 says "adds a dependency".
   **Recommended:** yes, as D6 has it; the bump is reviewed in the pull
   request. The stricter alternative refuses any change to `go.mod`,
   `go.sum`, `package.json` or `pnpm-lock.yaml`.
5. **What counts as a production file?** **Recommended:** D6: under
   `src/`, neither a test by qa-tester's list nor Markdown; a deletion
   counts, a rename twice.
6. **Does the orchestrator open the lane's pull request without asking?**
   A story's pull request is only offered. **Recommended:** yes, open it
   when the ticket is done: AC-84 promises the human a pull request, and
   the user asked for the fix; merging stays the user's.
7. **A fix with nothing to test** (wording in a Markdown file, say).
   **Recommended:** the lane always requires a regression test that fails
   at the base; a change with nothing to test touches no production file
   and needs no lane: the user makes it directly in a pull request.
