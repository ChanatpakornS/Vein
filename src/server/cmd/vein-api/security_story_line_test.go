package main

import (
	"regexp"
	"testing"
)

// VEIN-144: the security-hardening plan's last ticket checks its story
// whole in CI: one "coverage all" line for it, and no "coverage done" line
// left.
func TestVEIN144TheCheckJobChecksTheWholeSecurityHardeningStory(t *testing.T) {
	check := ciJob(t, readCIWorkflow(t), "check")
	const story = `docs/stories/2026-10-18-security-hardening\.md`
	if n := len(regexp.MustCompile(`(?m)^\s*coverage all `+story+` \|\| status=1$`).FindAllString(check, -1)); n != 1 {
		t.Errorf("VEIN-144/%d coverage all lines for the security-hardening story, want 1", n)
	}
	if regexp.MustCompile(`(?m)^\s*coverage done ` + story).MatchString(check) {
		t.Error("VEIN-144/the security-hardening story still has a coverage done line")
	}
}
