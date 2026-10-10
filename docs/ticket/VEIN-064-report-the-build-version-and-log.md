---
id: VEIN-064
title: Report the build version and log as JSON
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 1)
acs: []
deferred: []
depends_on: [VEIN-063]
status: qa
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


## QA

Pending.

## Feedback

None yet.
