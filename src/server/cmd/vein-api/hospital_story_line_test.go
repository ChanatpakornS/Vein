package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// VEIN-151: the hospital-scale plan's last ticket checks its story whole
// in CI: one "coverage all" line for it, no "coverage done" line left, and
// the load test's results among what that line reads (AC-75).
func TestVEIN151TheCheckJobChecksTheWholeHospitalScaleStory(t *testing.T) {
	check := ciJob(t, readCIWorkflow(t), "check")
	const story = `docs/stories/2026-10-18-hospital-scale\.md`
	if n := len(regexp.MustCompile(`(?m)^\s*coverage all `+story+` \|\| status=1$`).FindAllString(check, -1)); n != 1 {
		t.Errorf("VEIN-151/%d coverage all lines for the hospital-scale story, want 1", n)
	}
	if regexp.MustCompile(`(?m)^\s*coverage done ` + story).MatchString(check) {
		t.Error("VEIN-151/the hospital-scale story still has a coverage done line")
	}
	if !strings.Contains(coverageStepScript(t), `--results "$PWD/test-results/load.json"`) {
		t.Error("VEIN-151/the AC coverage step does not read the load test's results")
	}
}

// vein151Step returns the whole text of the check job's step name, from
// its "- name:" line to the next step.
func vein151Step(t *testing.T, name string) string {
	t.Helper()
	job := ciJob(t, readCIWorkflow(t), "check")
	start := strings.Index(job, "\n      - name: "+name+"\n")
	if start < 0 {
		t.Fatalf("VEIN-151/the check job has no step named %q", name)
	}
	step := job[start+1:]
	if next := strings.Index(step[1:], "\n      - "); next >= 0 {
		step = step[:next+1]
	}
	return vein151WithoutComments(step)
}

// vein151WithoutComments drops the lines that are only a comment, so a
// commented-out command does not count as one.
func vein151WithoutComments(text string) string {
	var kept []string
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// vein151SkipPattern returns the Go tests step's -skip pattern, compiled
// as go test compiles it.
func vein151SkipPattern(t *testing.T) *regexp.Regexp {
	t.Helper()
	m := regexp.MustCompile(`go test [^\n]* -skip '([^']*)'`).FindAllStringSubmatch(vein151Step(t, "Go tests"), -1)
	if len(m) != 1 {
		t.Fatalf("VEIN-151/the Go tests step has %d go test -skip patterns, want 1", len(m))
	}
	if strings.Contains(m[0][1], "/") {
		t.Fatalf("VEIN-151/the -skip pattern %q reaches into subtests", m[0][1])
	}
	re, err := regexp.Compile(m[0][1])
	if err != nil {
		t.Fatalf("VEIN-151/the -skip pattern %q does not compile: %v", m[0][1], err)
	}
	return re
}

// vein151TestNames returns the names of the top-level tests declared in
// the Go files of dir whose names match prefix.
func vein151TestNames(t *testing.T, dir, prefix string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("VEIN-151/no test files in %s: %v", dir, err)
	}
	decl := regexp.MustCompile(`(?m)^func (` + prefix + `\w*)\(t \*testing\.T\)`)
	var names []string
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range decl.FindAllStringSubmatch(string(src), -1) {
			names = append(names, m[1])
		}
	}
	return names
}

// VEIN-151: the Go tests step's -skip leaves out every install.sh test,
// which skip unless root and run in a step of their own, and the two load
// tests, which run in theirs; no other test (AC-75).
func TestVEIN151TheGoTestsStepSkipsEveryInstallShTestAndOnlyTheLoadTests(t *testing.T) {
	skip := vein151SkipPattern(t)
	install := vein151TestNames(t, ".", "TestAC60InstallSh")
	if len(install) < 5 {
		t.Fatalf("VEIN-151/found %d install.sh tests, want at least 5: %v", len(install), install)
	}
	load := vein151TestNames(t, filepath.Join("..", "..", "internal", "loadtest"), "TestAC75")
	for _, want := range []string{"TestAC75LoadAtHospitalScale", "TestAC75TheTimedReadsAnswerHospitalScaleData"} {
		found := false
		for _, name := range load {
			found = found || name == want
		}
		if !found {
			t.Errorf("VEIN-151/internal/loadtest declares no %s", want)
		}
	}
	for _, name := range append(install, load...) {
		if !skip.MatchString(name) {
			t.Errorf("VEIN-151/the Go tests step's -skip %q does not leave out %s", skip, name)
		}
	}
	for _, name := range []string{
		"TestAC75Other",
		"TestAC75LoadAtHospitalScaleToo",
		"TestAC60InstallsSomething",
		"TestAC60",
		"TestVEIN151TheLoadStepRunsTheLoadTestsAndKeepsTheirResults",
	} {
		if skip.MatchString(name) {
			t.Errorf("VEIN-151/the Go tests step's -skip %q also leaves out %s", skip, name)
		}
	}
}

// VEIN-151: the Go tests step leaves out exactly the two load tests, and
// the load step runs them with VEIN_LOAD_TEST, without -race, writes
// load.json before it fails, and fails on a skip or on either test not
// passing (AC-75).
func TestVEIN151TheLoadStepRunsTheLoadTestsAndKeepsTheirResults(t *testing.T) {
	const loadTests = `TestAC75LoadAtHospitalScale|TestAC75TheTimedReadsAnswerHospitalScaleData`
	if !strings.Contains(vein151Step(t, "Go tests"), `-skip '^(TestAC60InstallSh.*|`+loadTests+`)$'`) {
		t.Error("VEIN-151/the Go tests step does not skip exactly install.sh's tests and the two load tests")
	}
	load := vein151Step(t, "Go load test at hospital scale (AC-75)")
	for _, want := range []string{
		`VEIN_LOAD_TEST: '1'`,
		`-run '^(` + loadTests + `)$'`,
		`if grep -q -- '--- SKIP' "$out"; then echo "::error::the load test skipped"; exit 1; fi`,
		`if ! grep -q '^--- PASS: TestAC75LoadAtHospitalScale ' "$out"; then echo "::error::the timed load test did not run"; exit 1; fi`,
		`if ! grep -q '^--- PASS: TestAC75TheTimedReadsAnswerHospitalScaleData ' "$out"; then echo "::error::the load test's answers were not checked"; exit 1; fi`,
	} {
		if !strings.Contains(load, want) {
			t.Errorf("VEIN-151/the load step lacks %s", want)
		}
	}
	for _, line := range strings.Split(load, "\n") {
		if strings.Contains(line, "go test") && strings.Contains(line, "-race") {
			t.Error("VEIN-151/the load step runs with -race, which would time the race detector")
		}
	}
	convert := strings.Index(load, "go tool test2json")
	fail := strings.Index(load, `if [ "$status" -ne 0 ]; then exit "$status"; fi`)
	if convert < 0 || fail < 0 || convert > fail {
		t.Error("VEIN-151/the load step does not write load.json before it fails on the tests' status")
	}
}
