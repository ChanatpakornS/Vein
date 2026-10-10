---
id: VEIN-064
title: Report the build version and log as JSON
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 1)
acs: []
deferred: []
depends_on: [VEIN-063]
status: done
---

# VEIN-064 — Report the build version and log as JSON

## Goal

The binary reports its build version, and logs as JSON, so a release and its logs can be traced (enables VEIN-068 and VEIN-072).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| — | Enabler; no AC of its own | — |

## Design notes

- Needs a user answer: No.
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size S. The full steps and verified code are in the plan, Task 1.

## Implementation

### Round 1

**Commit:** `3362746` VEIN-064 feat: report the build version and log as JSON

**Files:**
- `cmd/vein-api/ops.go` and `ops_test.go` (new)
- `cmd/vein-api/main.go`
- `src/server/README.md`

**What it does:**
- `vein-api version` prints the version set at build time with `-ldflags -X main.version=`.
- `VEIN_LOG_FORMAT=json` switches the logs to JSON. Any value other than `text` or `json` exits 1 with a message.
- Serving logs the version and the address when it starts.

**Checks (developer):**
- The new tests failed before the code existed.
- `gofmt` and `go vet` are clean.
- `go test -race ./...` passes.
- The coverage check passes (0 ACs, an enabler).

**Deviations:** none.

### Round 2

**Commit:** `25c8642` VEIN-064 fix: log the fatal error as JSON in JSON mode

**Files:** `main.go`, `ops.go` (adds `jsonLogs`), `ops_test.go` and the server README.

**B1:** with `VEIN_LOG_FORMAT=json`, the error main exits on is one JSON object at level ERROR (`vein-api: exiting`). Text mode keeps the plain `vein-api: <err>` line, and so does an invalid format, where no logger exists. This keeps the text-mode process tests of VEIN-015, VEIN-021 and VEIN-064's QA true. The README and the doc comment say exactly this. The new test, a JSON-mode serve with a bad database URL, failed before the fix and checks that no password leaks.

**Checks (developer):** `gofmt` and `go vet` are clean, and `go test -race ./...` passes, with QA's tests unedited.

## QA

### Round 1 — PASS

- **Go:** `gofmt` and `go vet` are clean. `go test -race ./...` passes, with 0 skipped.
- **Coverage:** the check passes (0 ACs, an enabler).
- **Built binary:**
  - `version` prints the ldflags version.
  - A bad format exits 1 without echoing the value.
  - Serving in JSON logs exactly one start-up object with the version and address.
  - A wrong DB password exits without showing the password or the URL.
- **New QA tests:** QA added them in `cmd/vein-api/vein064_qa_acceptance_test.go` (commit `4b9272a`), running `main` in a child process:
  - **Version command:** `version` in each format, its argument errors, and a URL argument never shown.
  - **Invalid format:** an invalid `VEIN_LOG_FORMAT` (including `JSON` and `Text`) stops main before any command runs; ` json ` with spaces is accepted.
  - **Start-up line:** one start-up line in JSON and in text, with no secret in stderr.
- **Notes:**
  - The README and `ops.go` mention `src/deploy/build-release.sh`, which VEIN-068 creates.
  - With `VEIN_LOG_FORMAT=json`, the fatal error is still a plain text line, though the README says every line is JSON.

### Round 2 — orchestrator verification

Run at `25c8642`: `gofmt -l` printed nothing, `go vet ./...` → exit 0, and `go test -count=1 ./cmd/vein-api/` → ok.

## Feedback

### Round 1

**Blocking:**
- **B1** (code-improver 2, QA note 2): `main.go:83`. In JSON mode the fatal error is written as plain text with `fmt.Fprintln`, while the README and the doc comment promise one JSON object per line. A journal reader expecting JSON (VEIN-072) would miss the one failure it most needs. Once the logger is built, log the fatal error through it. The case where the logger itself could not be built stays plain text.

**Not taken:** code-improver 1 (build the logger only for commands that log) and 3 (accept `JSON` in capitals). QA's tests pin the plan's fail-fast behaviour for both, so it stays.

**Covered by QA:** code-improver 4 (the start-up line and the bad-format exit).

**Non-blocking (left):** the `build-release.sh` reference becomes true in VEIN-068.

### Round 2

B1 is fixed, for JSON mode only, as decided, with no blocking items left.
