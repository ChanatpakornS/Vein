---
id: VEIN-132
title: Check AC coverage per story in CI
story: docs/stories/2026-10-18-data-safety.md
plan: docs/plans/2026-10-18-improvements-plan-1-data-safety.md (Task 1)
acs: []
deferred: []
depends_on: []
status: qa
---

# VEIN-132 — Check AC coverage per story in CI

## Goal

`ci.yml`'s AC coverage step checks each story on its own tickets: M1 keeps today's check, and a done ticket of another story no longer makes `ac_coverage.py` exit 2.

## Acceptance criteria in scope

None — enabler for VEIN-133 to VEIN-139.

## Design notes

- `ci.yml` gets a bash function `coverage <done|all> <story>`; `done` picks the story's own done tickets from their front matter, `all` checks every AC of the story.
- Each call ends with `|| status=1`, since `TestVEIN069…` keeps `|| status=$?` for the Go step only.
- `vein069_qa_acceptance_test.go` and CI item 5 of `src/deploy/README.md` change to match. Plans 2–4 add one line each in this form.
- Full steps and verified code: the plan, Task 1.

## Implementation

### Round 1

- **Commits:** `ad0e8e8` VEIN-132 ci: check each story's AC coverage on its own tickets
- **Files:** `.github/workflows/ci.yml`, `src/deploy/README.md`, `src/server/cmd/vein-api/vein069_qa_acceptance_test.go`
- **Checks:** `TestVEIN069…` red before the `ci.yml` change (missing `ac_coverage.py --story "$story"` and `coverage done … || status=1`), green after; gofmt clean, `go vet` exit 0; `go test -race -count=1 ./...` on PostgreSQL 17 exit 0; `ci.yml` parses as YAML; the new ticket selection picks M1's same 115 done tickets, and a done VEIN-132 only for the data-safety story; `ac_coverage.py` accepts M1's 115 ids.
- **Plan deviations:** none; the three Task 1 diffs applied as written.
- **Not done:** none. The GitHub Actions run itself is unverified, as the plan says.

### Round 2

- **Commits:** `fbe864f` VEIN-132 fix: read every done ticket's front matter and fail loudly on one of no story
- **Files:** `.github/workflows/ci.yml`, `src/deploy/README.md`, `src/server/cmd/vein-api/vein069_qa_acceptance_test.go`, `src/server/cmd/vein-api/vein132_coverage_step_test.go` (new)
- **Checks:** `TestVEIN132TheCoverageStepReadsEveryDoneTicket` (5 subtests) fails on the round 1 step for each expected reason, passes after; QA's 6 subtests and `TestVEIN069*` pass; mutating `ci.yml` with a missing story and a malformed call fails the VEIN-069 shape check; the real step on the repository selects the same 115 M1 tickets; gofmt clean, vet exit 0; `go test -race -count=1 ./...` exit 0.
- **Plan deviations:** tickets are read once at the top of the step into `finished` (id and story of each done ticket); POSIX awk only.
- **Feedback addressed:** values lose quotes, `\r` and `# comment`, and a done ticket naming no story file fails the step with `::error::<id> is done but its story … is no file in docs/stories`; front matter opens only at line 1; a read failure is reported as such; VEIN-069 checks the call shape and that each named story exists; the call-site comment on `status` and on `done` → `all`.
- **Not done:** `ac_coverage.py` does not strip a `# comment` from a front-matter value, so a commented `story:` line now fails loudly there (exit 2) instead of silently; outside `src/`.

## QA

### Round 1 — PASS

- **Commands:** gofmt clean, `go vet` exit 0; `go test -race -count=1 -cover -json ./...` with install.sh as root, 9,209 pass, 0 fail, 0 skip; `pnpm test:json` 1,578 pass, `build`, `test:e2e` 46; `ac_coverage.py --story docs/stories/2026-10-18-data-safety.md --run --ticket VEIN-132 --check` exit 0.
- **The CI step run as bash** (old and new `run:` blocks, real tickets and four real result files): today's repository, both exit 0 with byte-identical M1 output (62 pass); VEIN-132 set done, old step exit 2, new exit 0; a `done` and an `all` line for data safety behave as designed; no done ticket of a story, exit 1 with the error; M1 failing is not hidden by a later story passing.
- **Tests added:** commit `058b18e`, `TestVEIN132QATheCoverageStepChecksEachStoryOnItsOwnTickets` (6 subtests, runs the real step in a temporary root); its first subtest fails with exit 2 on the old step.

| AC | Tests | Result |
|---|---|---|
| — (enabler) | `TestVEIN132QATheCoverageStepChecksEachStoryOnItsOwnTickets/*`, `TestVEIN069QATheCheckJobRunsEveryContributorCheck` | pass |

## Feedback

### Round 1 — 2026-10-18

- **Blocking (code-improver, correctness and error handling):**
  1. A done ticket whose `story:` or `status:` value is quoted, has a trailing `\r` or comment, or names no known story file is dropped silently, so its ACs go unchecked while CI stays green. Normalise the values, and fail naming the ticket when a done ticket's story matches no file in `docs/stories/`.
  2. Front matter must start on line 1; a body `---` must never open it.
  3. If reading the tickets fails, say so, rather than reporting "no done ticket".
  4. `vein069_qa_acceptance_test.go` pins the exact M1 call text; assert the `coverage (done|all) docs/stories/<file>.md || status=1` shape and that the named story exists.
- **Non-blocking:** say at the call site that a finished story's line is switched from `done` to `all` by its plan's last ticket (VEIN-139 does this for data safety), and why `status` accumulates. Not taken: dropping `all`, which VEIN-139 uses and QA proved.

