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
