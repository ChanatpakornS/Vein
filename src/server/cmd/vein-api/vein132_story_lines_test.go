package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// vein132FrontMatterValue reads a front-matter value as the AC coverage
// step does: quotes, a trailing \r and a " # comment" are not part of it.
func vein132FrontMatterValue(line string) string {
	_, v, _ := strings.Cut(line, ":")
	v = strings.TrimSpace(v)
	if v != "" && (v[0] == '"' || v[0] == '\'') {
		q := v[0]
		v = v[1:]
		if e := strings.IndexByte(v, q); e >= 0 {
			v = v[:e]
		}
		return v
	}
	if i := regexp.MustCompile(`\s+#`).FindStringIndex(v); i != nil {
		v = v[:i[0]]
	}
	return strings.TrimSpace(v)
}

// vein132UncoveredDoneTickets returns "<id> (<story>)" for each done ticket
// in ticketDir whose story has no coverage line in the AC coverage step.
func vein132UncoveredDoneTickets(t *testing.T, ticketDir, step string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(ticketDir, "VEIN-*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatalf("VEIN-132/no ticket in %s", ticketDir)
	}
	covered := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^\s*coverage (?:done|all) (\S+) \|\| status=1$`).FindAllStringSubmatch(step, -1) {
		covered[m[1]] = true
	}
	var gaps []string
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
		if strings.TrimSpace(lines[0]) != "---" {
			continue
		}
		id, story, done := filepath.Base(p), "", false
		for _, l := range lines[1:] {
			if strings.TrimSpace(l) == "---" {
				break
			}
			switch {
			case strings.HasPrefix(l, "id:"):
				id = vein132FrontMatterValue(l)
			case strings.HasPrefix(l, "story:"):
				story = vein132FrontMatterValue(l)
			case strings.HasPrefix(l, "status:"):
				done = vein132FrontMatterValue(l) == "done"
			}
		}
		if done && !covered[story] {
			gaps = append(gaps, id+" ("+story+")")
		}
	}
	return gaps
}

// VEIN-132 round 3: every story with a done ticket has its own coverage
// line in CI's AC coverage step, so no done ticket's ACs go unchecked.
func TestVEIN132EveryDoneTicketsStoryHasACoverageLine(t *testing.T) {
	t.Run("the repository's done tickets", func(t *testing.T) {
		step := coverageStepScript(t)
		for _, gap := range vein132UncoveredDoneTickets(t, "../../../../docs/ticket", step) {
			t.Errorf("VEIN-132/%s is done, but .github/workflows/ci.yml has no coverage line for its story", gap)
		}
	})

	t.Run("a done ticket of a story with no line is found", func(t *testing.T) {
		dir := t.TempDir()
		for name, body := range map[string]string{
			"VEIN-001-a.md": "---\nid: VEIN-001\nstory: docs/stories/m1.md\nstatus: done\n---\n",
			"VEIN-002-b.md": "---\r\nid: 'VEIN-002'\r\nstory: \"docs/stories/safe.md\"\r\nstatus: done # finished\r\n---\r\n",
			"VEIN-003-c.md": "---\nid: VEIN-003\nstory: docs/stories/later.md\nstatus: todo\n---\n\n---\nstatus: done\n---\n",
		} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		step := "coverage done docs/stories/m1.md || status=1\nexit \"$status\"\n"
		got := vein132UncoveredDoneTickets(t, dir, step)
		if len(got) != 1 || got[0] != "VEIN-002 (docs/stories/safe.md)" {
			t.Fatalf("VEIN-132/uncovered %q, want only VEIN-002 (docs/stories/safe.md)", got)
		}
		if got := vein132UncoveredDoneTickets(t, dir, step+"coverage all docs/stories/safe.md || status=1\n"); len(got) != 0 {
			t.Fatalf("VEIN-132/uncovered %q once safe.md has a line", got)
		}
	})
}
