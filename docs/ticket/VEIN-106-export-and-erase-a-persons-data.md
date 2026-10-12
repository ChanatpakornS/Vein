---
id: VEIN-106
title: Export and erase a person's data
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 8)
acs: [AC-61]
deferred: []
depends_on: [VEIN-105]
status: done
---

# VEIN-106 — Export and erase a person's data

## Goal

A person's rights under PDPA (D11, D12, D13): their data exported, or erased but for the names the audit log holds.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-61 | Task 8 of plan 9 | AC-61 anonymising → Task 9; browser → Tasks 10, 12; procedure → Task 14 |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size M. The full steps and verified code are in the plan, Task 8.

- **Migration 0022** adds `persons.deactivated_at`, kept by the trigger
  `persons_deactivated_at` whatever writes `active`, and `erased_at`; an
  erased person stays inactive. A person inactive before it counts from
  their last `person.deactivated` event. `orgs_with_lapsed_people`, a
  reviewed definer, finds the organisations with someone deactivated a
  year ago.
- **`pdpa.Export`** gathers everything Vein holds about a person, as JSON:
  their row, units, roles, LINE link, digest, shifts, listings, requests,
  notices and the audit events they made; no secret.
- **`pdpa.Erase`** needs an inactive person (`person_active` otherwise).
  It deletes their password and codes, sessions, LINE link and requests,
  digest, roles and notices, clears the reasons they wrote on listings,
  and anonymises the row (`(erased)`, `erased-<hex>`), so rosters and
  trades keep their shape; it records `person.erased`. The audit log
  keeps their name. An erased person is not reactivated (`person_erased`).
- **`pdpa.AnonymiseLapsed`** erases, as Vein, the people deactivated a
  year ago or more; Task 9 runs it.
- **Routes:** `GET /api/v1/my-data` (`member`); `GET
  /api/v1/people/{id}/data`, audited as `person.data_exported`, and `POST
  /api/v1/people/{id}/erase` (`people.manage` at the home unit). The people
  list says who is `erased`.

## Implementation

### Round 1

All the ticket's code is committed and every check passes. One small piece is held back and not committed: making `erased` a required field of `PersonDetail` in the API. Making it required breaks two QA test files, which I may not edit.

**Commits:** `a025b4e` VEIN-106 feat: export and erase a person's data

**Files:**
- New: `/home/user/Vein/src/server/internal/db/migrations/0022_pdpa.sql`, `/home/user/Vein/src/server/internal/pdpa/pdpa.go`, `/home/user/Vein/src/server/internal/pdpa/pdpa_test.go`, `/home/user/Vein/src/server/internal/httpapi/pdpa.go`, `/home/user/Vein/src/server/internal/httpapi/pdpa_test.go`
- Changed, server: `/home/user/Vein/src/server/README.md`, `/home/user/Vein/src/server/internal/db/db_test.go`, `/home/user/Vein/src/server/internal/db/migration_pins_test.go`, `/home/user/Vein/src/server/internal/httpapi/errors.go`, `/home/user/Vein/src/server/internal/httpapi/openapi.json`, `/home/user/Vein/src/server/internal/httpapi/people.go`, `/home/user/Vein/src/server/internal/httpapi/routes.go`, `/home/user/Vein/src/server/internal/httpapi/vein023_acceptance_test.go`, `/home/user/Vein/src/server/internal/people/manage.go`, `/home/user/Vein/src/server/internal/people/people.go`
- Changed, web: `/home/user/Vein/src/web/src/api/schema.ts` (generated), `/home/user/Vein/src/web/src/i18n/en.json`, `/home/user/Vein/src/web/src/i18n/th.json`, `/home/user/Vein/src/web/src/screens/PeopleScreen.test.tsx`, `/home/user/Vein/src/web/src/screens/RolesScreen.test.tsx`

**Checks:** all run this round, before the commit, on the tree as committed.
- Before the code, the new tests failed as expected: `pdpa` had no non-Go-test files, and the guard flagged `orgs_with_lapsed_people`.
- `gofmt -l .` (src/server) → printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, every package ok, including `pdpa`, `people`, `httpapi` and `db`
- `pnpm gen:api` → exit 0
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0 (55 files, 826 tests passed)
- `pnpm build` → exit 0

**Plan deviations:**
1. **`erased` is optional in `PersonDetail` for now.** The plan adds it to the `required` list in `openapi.json`. With that, `pnpm typecheck` fails on two QA files: `src/web/src/screens/People.qa.test.tsx` (fixtures `somchai` at line 22 and `malee` at line 32) and `src/web/src/screens/Roles.qa.test.tsx` (`somchai` at line 20). The plan's file list names them, but they are QA files.
   - So the commit has the `erased` property with its description, but not in `required`. The server always sends `erased`, and no Go test ties `required` to the struct.
   - The held change is saved to `/tmp/claude-0/-home-user-Vein/7106330e-5570-5329-9fb0-e141f6421103/scratchpad/vein106_held.diff`. It adds `"erased"` to `PersonDetail.required` and makes `erased: boolean` required in the generated `schema.ts`. `git apply --check` passes on HEAD.
   - I took it out of the working tree so the tree matches the green commit, rather than leaving it applied and failing typecheck. It is not lost: the diff file holds it.
   - **QA needs to add `erased: false`** to those three fixtures, exactly as the plan's diffs for those files show. After that, apply the held diff and rerun `pnpm check:api` and `pnpm typecheck`.
   - The two non-QA fixtures (`PeopleScreen.test.tsx`, `RolesScreen.test.tsx`) already have `erased: false` in this commit.
2. **Migration 0022 is unchanged.** It is byte-identical to the plan, and its pin is the plan's `429ead27d4c500bd61188bb999bcc747ac92fd28593b462333208507ce67e0ba`.
3. **Merging onto HEAD (d110bf8) needed no code changes.** The changes made since 6d52adc (VEIN-103 to VEIN-105) only moved line numbers: `errors.go`, `routes.go` and `openapi.json` merged by context; `listWhere` (now shared with `ByIDs`) takes the `erased` column as planned; and `notice.Subscribe`, `line.Link` and the other APIs the fixtures call still match.

**Not done:** Three things are outside this ticket.
- Applying the held `required: erased` change; it waits on QA's fixture update above.
- Running `pdpa.AnonymiseLapsed` on a schedule, which is Task 9.
- The browser screens, which are Tasks 10 and 12.

The docs/ticket files modified in the working tree (VEIN-106, 108, 109, 110) are not mine. I left them unstaged.


### Round 2

All four blocking items and the four ride-along items are fixed in one commit. Every server and web check passes, no QA test broke, and nothing is held back.

**Commits:** `e41f00f` VEIN-106 fix: erase decider reasons, lock order, cover check and per-person anonymiser savepoints

**Files:**
- /home/user/Vein/src/server/internal/pdpa/pdpa.go
- /home/user/Vein/src/server/internal/pdpa/pdpa_round2_test.go (new)
- /home/user/Vein/src/server/internal/httpapi/pdpa.go
- /home/user/Vein/src/server/internal/httpapi/pdpa_test.go
- /home/user/Vein/src/server/internal/httpapi/people.go
- /home/user/Vein/src/server/internal/rbac/store.go
- /home/user/Vein/src/server/internal/rbac/store_test.go
- /home/user/Vein/src/server/internal/httpapi/openapi.json
- /home/user/Vein/src/server/README.md
- /home/user/Vein/src/web/src/api/schema.ts (made by `pnpm gen:api`)

**Feedback addressed:**
- **Blocking 1 (review 1):**
  - Erase now sets the reasons a person wrote as a decider to the new constant `pdpa.ErasedReason` ("(erased)"). Reasons other deciders wrote are left alone.
  - The export has a new `decisions` section (`DecisionData`): date, unit, outcome, `asDecider`, `asHolder`, `asTaker`, the decider's reason, override and `decidedAt`. It covers decisions where the person is the decider, the holder or the taker.
  - Tests: `TestAC61ErasureReplacesTheReasonsTheDeciderWrote`, and `TestAC61TheExportHoldsTheDecisionsAndTheEventsAboutThePerson` ("AC-61/the decisions she took, gave or took a shift in").
- **Blocking 2 + review 5:**
  - Erase now runs in this order: lock the person row (FOR NO KEY UPDATE, as deactivation does), take `org.LockOrg`, run the `persons` UPDATE with `ErasedName` passed as `$2`, then do the deletes and the reason updates. The lock order is written in the Erase comment.
  - Regression test: `TestAC61AnErasureDeletesANoticeCommittedWhileItWaits`. A second transaction holds an uncommitted notice for the person, which key-share locks their row. Erase must wait for it (checked with `WaitUntilBlockedBy`) and then delete the notice.
  - Against the old order this test failed with "1 notices outlive the erasure". So the race the review called unverified is real.
- **Blocking 3 (review 3):**
  - There is a new `rbac.AssignedGrantsOf`, which reads the stored assignments whether or not the person is active. `GrantsOf` and the new function share a private `grantsOf`.
  - There is a new `call.checkCoversAssigned`, called after `managedPerson` in both `erasePerson` and `getPersonData`.
  - Export gets the check too, because it would otherwise let a lesser admin read an Org Admin's data, including their LINE ID and roles.
  - Tests:
    - `TestAC06AnInactiveOrgAdminsDataNeedsCoverToExportOrErase`: a ward admin gets 403 on erase and on export of an inactive Org Admin homed in their ward, with no events recorded, and an Org Admin can still erase her.
    - A new subtest in rbac `store_test.go`: "AC-06/an inactive person's assignments still give their grants".
  - QA's "a ward admin erases a deactivated person of their subtree" still passes, because Ann holds no roles.
- **Blocking 4 (review 6):**
  - `AnonymiseLapsed` now erases each person inside `db.InSavepoint`. It joins the errors, each naming the person, carries on, and returns the count with the joined error. It stops early only if ctx has ended.
  - The doc comment says the caller should commit what was erased anyway.
  - Test: `TestAC61OneFailingErasureLeavesTheRunGoing`. Cat holds the staff ID Ann's erasure would give her, so Ann's erasure fails. Ben is still erased, the result is n=1 with Ann's error, and Ann's credentials are still there.
- **Review 4:** a repeat erase still answers 200 and records no event. The `erasePerson` doc comment and the openapi summary now say so.
- **Review 9:** the `getPersonData` and `getMyData` openapi summaries, the handler doc and the README `internal/pdpa` row say a deactivated person can only get their export through a manager until they are erased.
- **Review 10:**
  - The actions query now also includes events whose `target_type = 'person'` and whose target is the person.
  - `ActionData.Made` (`made`) says whether the person made the event. Who made an event about them is left out, because that is another person's data. The scope is stated in the `ActionData` comment and in the openapi description.
  - Tested in the "events about her as well as hers" subtest.
- **Not taken (reviews 7 and 8):** not changed, and migration 0022 is untouched.

**Checks:**
- `gofmt -l .` (src/server) → exit 0, no output
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all packages ok, including the QA pdpa and httpapi acceptance tests and the migration0022 tests
- `pnpm gen:api` → exit 0; it updated `schema.ts`
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0
- `pnpm build` → exit 0

**Held change:** None. No QA-owned file needed a change, and `vein106_held.diff` was not overwritten.

**Plan deviations:**
- Erase now takes the organisation lock after the person's row lock, not before. That is the same order deactivation already uses (`setPersonActive` locks the person, then `trade.Deactivated` takes `LockOrg`), and it is also the order in `AnonymiseLapsed`, whose SELECT locks the rows first.
- The OpenAPI `PersonalData` schema now requires `decisions` and `actions[].made`. No web code reads that type, so nothing else in the app changed.

**Not done:** None. The uncommitted changes in docs/ticket/VEIN-106, 108, 109 and 110 are the orchestrator's; I did not stage or touch them.

## QA

### Round 1

**Verdict:** PASS

The full server and web suites pass with no skipped tests, the coverage check passes, and the migration 0022 case list passes all 75 cases. The case script needed one fix to its own fixtures; it found no defect in the migration.

**Commands:**
- `gofmt -l .` (src/server) → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, every package ok
- `pnpm format:check` → exit 0
- `pnpm lint` → exit 0
- `pnpm typecheck` → exit 0
- `pnpm check:api` → exit 0
- `pnpm test:json` → exit 0 (826 tests, 826 passed, 0 failed, 0 skipped or todo)
- `pnpm build` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-106 --check --list-tests` → exit 0
- Leftover check (`vein_scratch_%` databases and roles in `pg_database` and `pg_roles`) → 0 rows. There are also no `c0220000-` or `a0220000-` rows in vein_test.
- Held-diff check: `git apply --check` passed. With the diff applied over the new fixtures, `pnpm typecheck` and `pnpm check:api` both exited 0. I reverted it with `git apply -R`; the tree is clean apart from the docs/ticket files, which were already modified and which I did not touch.

**Tests added:** two commits.
- `ad8ed81` — `VEIN-106 test: erased: false in the People and Roles QA fixtures (AC-61)`. Only these two files:
  - `/home/user/Vein/src/web/src/screens/People.qa.test.tsx` (`somchai`, `malee`)
  - `/home/user/Vein/src/web/src/screens/Roles.qa.test.tsx` (`somchai`)
  - The held diff can be applied on top of this commit.
- `dfbac64` — `VEIN-106 test: acceptance tests for AC-61`:
  - `/home/user/Vein/src/server/internal/db/testdata/migration0022_cases.sql`: the sql-tester's script.
  - `/home/user/Vein/src/server/internal/db/migration0022_qa_acceptance_test.go`: `TestAC61Migration0022Cases`, modelled on the 0021 runner.
    - It runs in `testdb.Scratch`, expects exactly 75 cases, and requires every case name to start with AC-61 and every case to be reported once.
    - After the ROLLBACK it checks there are no `c0220000-` organisations or persons left and that the role is not vein_app.
  - `/home/user/Vein/src/server/internal/db/migration0022_backfill_qa_acceptance_test.go`: `TestAC61Migration0022CountsFromTheLastDeactivation`. It applies 0022 through the migrator to a scratch database migrated to 0021.
  - `/home/user/Vein/src/server/internal/pdpa/pdpa_qa_acceptance_test.go`: `TestAC61ErasureTakesOnlyThePersonsData`, `TestAC61AnonymisingStaysInItsOrganisation`, `TestAC61TheExportListsTheRequestsSent`.
  - `/home/user/Vein/src/server/internal/httpapi/pdpa_qa_acceptance_test.go`: `TestAC61ExportAndErasureBoundariesOverTheAPI`.

**Migration 0022 script fix:** when first run, 72 of the 75 cases passed. Cases 42, 43 and 49 gave `ERR 42883` (undefined operator): `uuid[] @> ARRAY['…']` puts a `text[]` on the right-hand side. That is a mistake in the script, not in the migration. I cast the three literals to `ARRAY[#00xx]::uuid[]` and left every expectation unchanged. After that, all 75 pass.

| AC | Tests | Result |
|---|---|---|
| AC-61 | `TestAC61Migration0022Cases/AC-61/0022 case 1…75`: columns, trigger, checks, index, how `deactivated_at` is kept, `erased_at` checks, the `orgs_with_lapsed_people` boundaries at P, P-1s and P+1s, the definer's settings, tenancy | pass (75/75) |
| AC-61 | `TestAC61Migration0022CountsFromTheLastDeactivation/AC-61/*`: an active person has no date; an inactive person counts from the last `person.deactivated` event; with no event, from the migration; another organisation's log does not set the date; only the right organisation is due a year on; the audit log is unchanged | pass |
| AC-61 | `TestAC61ErasureTakesOnlyThePersonsData/AC-61/*`: another organisation's person is not found; other people keep their rows; another organisation's person keeps everything; every earlier audit event is kept byte-identical, plus one `person.erased` | pass |
| AC-61 | `TestAC61AnonymisingStaysInItsOrganisation/AC-61/*`: another organisation's lapsed person is left for that organisation's own run; an active person is never anonymised; after reactivating and deactivating again, the year counts from the later date | pass |
| AC-61 | `TestAC61TheExportListsTheRequestsSent` | pass |
| AC-61 | `TestAC61ExportAndErasureBoundariesOverTheAPI/AC-61/*`: no password hash, code or session in a download; 404 for another organisation's person; 403 without people.manage at the home unit; a ward admin can erase within their subtree; erasing twice gives 200 with no second event; the people list marks who is erased; an erased person's export keeps only the audit log's name; another organisation is untouched | pass |
| AC-61 | Developer's tests: `TestAC61APersonsDataIsExported`, `TestAC61ErasingAPersonKeepsOnlyTheAuditLogsNames`, `TestAC61DeactivatedStaffAreAnonymisedAfterAYear`, `TestAC61APersonsDataIsExportedAndErasedOverTheAPI` | pass |

**Regressions:** None.
**Coverage check:** `Check: PASS` (AC-61: 123 pass; Summary: pass 1, partial 0, fail 0, skipped 0, missing 0)
**Line coverage:** db 90.5%, httpapi 87.0%, pdpa 76.1%, people 90.9%.

**Not blocking:** case 29 shows the database accepts `active = true, erased_at = NULL` in a single write. Only `people.SetActive` stops an erased person being reactivated (`ErrErased` / `person_erased`), and that refusal is tested. This matches the ticket's design, but any direct SQL path could reactivate an erased person.


## Feedback

### Round 1

QA verdict: PASS. `ad8ed81` adds `erased: false` to the QA fixtures, and `dfbac64` adds the 75 migration-0022 cases, a backfill test and AC-61 acceptance tests. The orchestrator then applied the held `PersonDetail.erased` required change as `e650d7f`; typecheck, check:api and the web tests pass. The code review found 10 items: 4 block this ticket, 4 ride along and 2 are not taken.

**Blocking**
1. Review 1: erasure leaves the decider's `trade_decisions.reason`, and the export has no decisions section. Replace a decider's reason with a fixed marker; it cannot be NULL, because of `trade_decisions_reason_required`. Export the decisions where the person is the decider, the holder or the taker.
2. Review 2: Erase deletes first and updates `persons` last. A trade action can commit a new notice after the delete, and there is a deadlock risk against trade actions that hold a listing and then key-share the person. Run the `persons` UPDATE first, with the erased name as a parameter, as review 5 asks, then the deletes. Follow the lock order documented in trade/state.go.
3. Review 3: the manager routes for export and erase skip the cover check (AC-06) that deactivation does. Someone with `people.manage` at an inactive Org Admin's home unit could erase that admin's role assignments. Check cover before erasing, using the stored role assignments if `GrantsOf` returns nothing for an inactive person, and test it. For export, apply the same check, or say why not.
4. Review 6: one failing erasure aborts the organisation's whole anonymiser run, and rolls back every earlier erasure in it. Erase each person in a savepoint, collect the errors and carry on.

**Ride along**
- Review 4: keep "erasing twice is 200 with no event", which QA tests, and document it in openapi.
- Review 5: pass `ErasedName` as a parameter. It goes with Blocking 2.
- Review 9: state in the openapi summary and the README that a deactivated person reaches their export only through a manager.
- Review 10: include audit events about the person (`target_id`) in the export, and state the scope.

**Not taken**
- Review 7: the migration's locks. `persons` is small, and changing the trigger so a write cannot move `deactivated_at` while inactive would break the 0022 case fixtures, which set it on purpose. No app path moves it. Recorded for the story review.
- Review 8: the backfill falls back to the migration time when no deactivation event exists. That is deliberate, so no one is anonymised early. Recorded for the story review.

### Round 2 — verification

QA's round-1 verdict was PASS, and every QA file passes unchanged, so QA was not re-run. The orchestrator checked commit `e41f00f`:
- `gofmt -l .` printed nothing, and `go vet` passed on `pdpa`, `httpapi` and `rbac`.
- `go test -race -count=1` passed on `pdpa`, `rbac`, `httpapi` and `db`.
- The VEIN-106 coverage check passes.
- The developer's full Go and web runs passed.

For the story review:
- The race between erasure and a concurrent notice was real. A test now proves erasure waits for the notice and deletes it.
- Export and erase both need cover of the person's stored roles (AC-06).
- An erased decider's reasons read "(erased)".
- The database alone would accept reactivating an erased person together with clearing `erased_at`. Only `people.SetActive` refuses it.
