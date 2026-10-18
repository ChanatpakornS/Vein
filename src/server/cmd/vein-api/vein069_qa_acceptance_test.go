package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// ciWorkflow is .github/workflows/ci.yml, from this package's directory.
const ciWorkflow = "../../../../.github/workflows/ci.yml"

func readCIWorkflow(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(ciWorkflow)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// ciJob returns the text of the job name in the workflow: from its
// two-space-indented key to the next one or the end.
func ciJob(t *testing.T, wf, name string) string {
	t.Helper()
	start := strings.Index(wf, "\n  "+name+":\n")
	if start < 0 {
		t.Fatalf("ci.yml has no job %q", name)
	}
	rest := wf[start+1:]
	if next := regexp.MustCompile(`\n  [a-z][a-z0-9_-]*:\n`).FindStringIndex(rest[1:]); next != nil {
		return rest[:next[0]+1]
	}
	return rest
}

// VEIN-069 (enabler): CI uses only the four GitHub Actions the user
// approved (open question 6), each pinned to the full commit SHA of its
// approved tag, and no other action, reusable workflow or container.
func TestVEIN069QATheWorkflowUsesOnlyTheApprovedActions(t *testing.T) {
	wf := readCIWorkflow(t)
	approved := map[string]string{
		"actions/checkout":        "3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1",
		"actions/setup-go":        "b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0",
		"actions/setup-node":      "949feb2413d6458794dcd2491c4babbbce0c15c1 # v7.1.0",
		"actions/upload-artifact": "cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2",
	}
	uses := regexp.MustCompile(`(?m)^\s*(?:-\s*)?uses:\s*(.*?)\s*$`).FindAllStringSubmatch(wf, -1)
	if len(uses) == 0 {
		t.Fatal("ci.yml has no uses:")
	}
	seen := map[string]bool{}
	for _, m := range uses {
		ref := m[1]
		name, pin, ok := strings.Cut(ref, "@")
		want, approvedName := approved[name]
		switch {
		case !ok || !approvedName:
			t.Errorf("VEIN-069/ci.yml uses %q, not one of the four approved actions", ref)
		case pin != want:
			t.Errorf("VEIN-069/ci.yml pins %s as %q, want %q", name, pin, want)
		default:
			seen[name] = true
		}
	}
	for name := range approved {
		if !seen[name] {
			t.Errorf("VEIN-069/ci.yml never uses %s", name)
		}
	}
	for _, banned := range []string{"container:", "services:", "docker://"} {
		if strings.Contains(wf, banned) {
			t.Errorf("VEIN-069/ci.yml has %q: an image outside the approved list", banned)
		}
	}
	// The only third-party source fetched at run time is the PostgreSQL
	// project's apt repository (open question 7).
	for _, fetch := range []string{"curl ", "wget ", "add-apt-repository", "pip install", "npm install -g", "go install"} {
		if strings.Contains(wf, fetch) {
			t.Errorf("VEIN-069/ci.yml fetches with %q, outside the approved sources", fetch)
		}
	}
	if !strings.Contains(wf, "/usr/share/postgresql-common/pgdg/apt.postgresql.org.sh -y") {
		t.Error("VEIN-069/ci.yml does not install the PostgreSQL apt repository with postgresql-common's script")
	}
}

// VEIN-069: the workflow reads the repository only and holds no secret.
func TestVEIN069QATheWorkflowHoldsNoSecret(t *testing.T) {
	wf := readCIWorkflow(t)
	if !strings.Contains(wf, "\npermissions:\n  contents: read\n") {
		t.Error("VEIN-069/ci.yml does not limit the token to contents: read")
	}
	if n, want := strings.Count(wf, "persist-credentials: false"), strings.Count(wf, "uses: actions/checkout@"); n != want {
		t.Errorf("VEIN-069/%d checkouts, %d with persist-credentials: false", want, n)
	}
	for _, m := range regexp.MustCompile(`\$\{\{\s*(.*?)\s*\}\}`).FindAllStringSubmatch(wf, -1) {
		if e := strings.ToLower(m[1]); strings.Contains(e, "secrets") || strings.Contains(e, "token") || strings.Contains(e, "vars.") {
			t.Errorf("VEIN-069/ci.yml reads the expression %q", m[1])
		}
	}
	for _, s := range []string{"secrets.", "GITHUB_TOKEN", "AWS_", "password", "PGPASSWORD"} {
		if strings.Contains(wf, s) {
			t.Errorf("VEIN-069/ci.yml names %q", s)
		}
	}
}

// VEIN-069: every push runs every check a contributor runs, in steps
// that stop at the first failure.
func TestVEIN069QATheCheckJobRunsEveryContributorCheck(t *testing.T) {
	wf := readCIWorkflow(t)
	if !regexp.MustCompile(`(?m)^on:\n  push:\n    branches: \['\*\*'\]\n`).MatchString(wf) {
		t.Error("VEIN-069/ci.yml does not run on a push to every branch")
	}
	check := ciJob(t, wf, "check")
	if strings.Contains(check, "\n    if:") {
		t.Error("VEIN-069/the check job is conditional")
	}
	for _, want := range []string{
		"docker compose up -d --wait",
		"postgresql-client-17",
		"unformatted=$(gofmt -l .)",
		`if [ -n "$unformatted" ]; then`,
		"go vet ./...",
		"VEIN_TEST_REQUIRE_PG_TOOLS: '1'",
		"VEIN_PG_BIN: /usr/lib/postgresql/17/bin",
		"go test -race -count=1 -json ./...",
		"go test -count=1 -v -run '^TestAC60InstallSh' ./cmd/vein-api/",
		"if grep -q -- '--- SKIP' \"$out\"; then",
		`exit "$status"`,
		"pnpm install --frozen-lockfile",
		"pnpm format:check",
		"pnpm lint",
		"pnpm typecheck",
		"pnpm check:api",
		"pnpm test:json",
		"pnpm build",
		"pnpm test:e2e",
		`ac_coverage.py --story "$story"`,
		"--check",
		"src/web/test-results/vitest.json",
		"src/web/test-results/playwright.json",
		"test-results/go.json",
	} {
		if !strings.Contains(check, want) {
			t.Errorf("VEIN-069/the check job does not run %q", want)
		}
	}
	// Each story's coverage line has one shape, names a story that exists,
	// and M1 is among them.
	lines := regexp.MustCompile(`(?m)^\s*coverage (done|all) (docs/stories/[^\s/]+\.md) \|\| status=1$`).FindAllStringSubmatch(check, -1)
	m1 := false
	for _, m := range lines {
		if _, err := os.Stat("../../../../" + m[2]); err != nil {
			t.Errorf("VEIN-069/the AC coverage step checks %s, which does not exist", m[2])
		}
		m1 = m1 || m[2] == "docs/stories/2026-10-03-vein-m1-design.md"
	}
	if !m1 {
		t.Error("VEIN-069/the AC coverage step has no coverage (done|all) line for M1's story")
	}
	if n := strings.Count(check, "\n          coverage "); n != len(lines) {
		t.Errorf("VEIN-069/%d coverage calls, %d of the shape coverage (done|all) docs/stories/<file>.md || status=1", n, len(lines))
	}
	// No step swallows a failure, and a step's shell, if set, is bash.
	for _, s := range []string{"continue-on-error", "|| true", "set +e"} {
		if strings.Contains(wf, s) {
			t.Errorf("VEIN-069/ci.yml has %q, which can hide a failed check", s)
		}
	}
	for _, m := range regexp.MustCompile(`(?m)^\s*shell:\s*(.*?)\s*$`).FindAllStringSubmatch(wf, -1) {
		if m[1] != "bash" {
			t.Errorf("VEIN-069/ci.yml sets shell: %s, not bash", m[1])
		}
	}
	// Main's runs are never cancelled: each one that passes is a release.
	if !strings.Contains(wf, "cancel-in-progress: ${{ github.ref != 'refs/heads/main' }}") {
		t.Error("VEIN-069/ci.yml may cancel a run on main")
	}
	// Go's failure is kept for the step's exit, not lost to jq.
	if strings.Count(check, "|| status=$?") != 1 {
		t.Error("VEIN-069/the Go step does not keep go test's exit status")
	}
}

// VEIN-069: only on main or a v* tag, after check passes, the release job
// builds both architectures with build-release.sh, the archive VEIN-072's
// runbook installs; never on another branch.
func TestVEIN069QATheReleaseIsBuiltOnlyOnMainOrAVTag(t *testing.T) {
	release := ciJob(t, readCIWorkflow(t), "release")
	for _, want := range []string{
		"needs: check",
		"\n    if: github.ref == 'refs/heads/main' || startsWith(github.ref, 'refs/tags/v')\n",
		"fetch-depth: 0",
		"src/deploy/build-release.sh arm64",
		"src/deploy/build-release.sh amd64",
		"name: vein-release",
		"path: dist/vein-*.tar.gz*",
		"if-no-files-found: error",
		"retention-days: 90",
	} {
		if !strings.Contains(release, want) {
			t.Errorf("VEIN-069/the release job does not carry %q", want)
		}
	}
}
