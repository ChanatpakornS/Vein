package main

import (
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
		return step[:next+1]
	}
	return step
}

// VEIN-151: the Go tests step leaves out exactly the two load tests, and
// the load step runs them with VEIN_LOAD_TEST, without -race, writes
// load.json before it fails, and fails on a skip or on either test not
// passing (AC-75).
func TestVEIN151TheLoadStepRunsTheLoadTestsAndKeepsTheirResults(t *testing.T) {
	const loadTests = `TestAC75LoadAtHospitalScale|TestAC75TheTimedReadsAnswerHospitalScaleData`
	if !strings.Contains(vein151Step(t, "Go tests"), `-skip '^(TestAC60InstallSh|`+loadTests+`)$'`) {
		t.Error("VEIN-151/the Go tests step does not skip exactly install.sh's tests and the two load tests")
	}
	load := vein151Step(t, "Go load test at hospital scale (AC-75)")
	for _, want := range []string{
		`VEIN_LOAD_TEST: '1'`,
		`-run '^(` + loadTests + `)$'`,
		`if grep -q -- '--- SKIP' "$out"; then`,
		`if ! grep -q '^--- PASS: TestAC75LoadAtHospitalScale ' "$out"; then`,
		`if ! grep -q '^--- PASS: TestAC75TheTimedReadsAnswerHospitalScaleData ' "$out"; then`,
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
