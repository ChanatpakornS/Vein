# Vein Data Safety — Keep Trade Records, Erase Free Text, Check Time Zones and Clear Expired Sign-ins — Story Review

## Overview

The story closes the four data gaps M1 left open:
- A shift that changed hands can no longer be removed.
- A roster-change cancellation now says the roster changed.
- Erasure turns every reason the person wrote into "(erased)".
- Time zones are checked when written, and unloadable ones are logged.
- Expired sign-ins are cleared every hour.

All 8 tickets (VEIN-132 to VEIN-139) are done, all 5 ACs pass, and CI now checks the whole story. **Recommendation: Accept.** Before accepting, the product owner should look at the decisions made during delivery, listed under Deviations, that widen or narrow what the story says. None of them blocks.

## Acceptance criteria coverage

```
ac_coverage: go test -json ./... in /home/user/Vein/src/server
# AC coverage — Vein Data Safety — Keep Trade Records, Erase Free Text, Check Time Zones and Clear Expired Sign-ins

Scope: tickets VEIN-132, VEIN-133, VEIN-134, VEIN-135, VEIN-136, VEIN-137, VEIN-138, VEIN-139 (5 ACs). Tests read: 11688.

| AC | Title | Tickets | Tests | Status |
|---|---|---|---|---|
| AC-63 | Removing a traded shift | VEIN-133 | 58 pass | pass |
| AC-64 | Removal notice | VEIN-134 (deferred), VEIN-135 | 56 pass | pass |
| AC-65 | Erasure clears free text | VEIN-136 | 61 pass | pass |
| AC-66 | Organisation time zone | VEIN-137 (deferred), VEIN-138 | 636 pass | pass |
| AC-67 | Expired sign-in data | VEIN-139 | 72 pass | pass |

Summary: pass 5 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0

Warning: tests name ACs that are not in the story: AC-01 … AC-62
Check: PASS
```

Notes on the report:
- The warning only lists M1's ACs, whose tests the same run also reads. It is expected.
- "(deferred)" next to a ticket means that ticket handed part of the AC to the next ticket. It does not mean the AC is deferred.
- The header shows only the Go run, but AC-64's count of 56 matches 53 Go tests plus VEIN-135's 3 vitest tests, so the web tests are included.

## Tickets

| Ticket | Title | Status | ACs |
|---|---|---|---|
| VEIN-132 | Check AC coverage per story in CI | done | — (enabler) |
| VEIN-133 | Refuse removing a shift that changed hands | done | AC-63 |
| VEIN-134 | Say the roster changed in a cancellation notice | done | AC-64 (server and LINE side) |
| VEIN-135 | Show the roster change in the app's notices | done | AC-64 |
| VEIN-136 | Clear every reason an erased person wrote | done | AC-65 |
| VEIN-137 | Refuse a time zone that is not an IANA zone | done | AC-66 (refusing writes) |
| VEIN-138 | Warn about a time zone the server cannot load | done | AC-66 |
| VEIN-139 | Clear expired sign-ins every hour and check the story in CI | done | AC-67 |

## Business fit

| User story | Verdict | Evidence |
|---|---|---|
| As the hospital, I want a trade's record to survive any later roster edit, so that the audit trail and the trade quotas stay true. | met | AC-63 pass (58 tests): `TestAC63AShiftTakenInATradeIsNotRemoved/*`, `TestAC63AReassignedShiftIsNotRemoved`, `TestAC63AShiftThatNeverChangedHandsIsRemoved/*`, `TestAC63Migration0023Cases` (29 cases), `TestAC63AnImportListsAShiftThatChangedHandsAsAConflict/*`, `TestAC63AnImportApplyAfterADecisionRecordedSincePreviewIsRefused`. AC-64 pass (56 tests): `TestAC64*`, `TestAC64Migration0024Cases`, `RosterChangeNotice.test.tsx`. |
| As a staff member, I want my erasure to remove what I wrote, so that PDPA erasure means what it says. | met | AC-65 pass (61 tests): `TestAC65Migration0025Cases` (40 subtests) and the pdpa and httpapi erase-reason tests. AC-61 still passes. |
| As an org admin, I want Vein to refuse a time zone it cannot use, so that the digest and the calendars never silently stop. | met | AC-66 pass (636 tests): `TestAC66Migration0026Cases`, `TestAC66CreateOrgRefusesAZoneinfoFileThatIsNotAZone/*`, `TestAC66EveryZoneTheDatabaseAcceptsLoadsInTheServer`, `TestAC66Migration0027Cases`, `TestAC66TheDigestWarnsAboutAZoneOnceADayWhenTheOrganisationIsMetAgain`, `TestAC66DigestDueReturnsAZoneErrorOnceASpentDay`. |
| As the hospital, I want expired sign-in data removed, so that Vein keeps no more personal data than it needs. | met | AC-67 pass (72 tests): `TestAC67Migration0028Cases` (48 cases), `TestAC67DueOrgsMergesLapsedAndExpiredOnce`, `TestAC67EachOrganisationIsClearedInItsOwnTransaction`, `TestAC67AnonymiseIntervalZeroTurnsClearingOff`. |

The story has no In-scope or Out-of-scope lists, so the scope check was made against the user stories and ACs. Nothing was built outside them except the widenings listed below, and nothing they ask for is missing.

## Deviations and open items

**Decisions that widen or narrow the story (for the product owner to confirm)**

1. **VEIN-136 clears more reasons than AC-65 lists.** Erasure also sets the reason to "(erased)" in `listing.approved`, `listing.rejected` and `shift.reassigned` audit events and in the person's trade decisions (approved at the design gate). To allow it, the audit log's append-only rule has one narrow exception (migration 0025): only `after.reason`, only for an erased person, only within the same organisation.
2. **VEIN-136: people erased before migration 0025 keep their text.** No backfill (approved at the gate; the pilot holds no real data yet).
3. **VEIN-137 refuses `localtime` and `posixrules`, and the accepted list depends on the image's tzdata.** These two names are refused in the database and by `create-org`; the server also refuses `""` and `Local`. The accepted zones are whatever the database image's `pg_timezone_names` lists. Debian 13 moved backward-compatible names (`Asia/Calcutta`, `Asia/Saigon`, `US/Eastern`, `EST5EDT`) into `tzdata-legacy`, so those aliases are refused today while canonical names such as `Asia/Bangkok` work.
4. **VEIN-133: an import keeps a traded shift instead of refusing the whole import.** The design gate accepted "refused whole". After round 1 feedback this changed: a traded shift the import would drop is listed as a conflict and kept, and a decision recorded between preview and apply answers 409 `roster_stale`. The conflicts list shows such a shift as `"traded": false`, so the web cannot say why it was kept.
5. **VEIN-134: back-to-draft cancellations also get the roster-changed wording** (approved at the gate).
6. **VEIN-139: turning anonymising off also turns off sign-in clearing.** Clearing runs inside the anonymiser's round, so `VEIN_ANONYMISE_INTERVAL=0` stops both. If the `SignInOrgs` read fails, that round's anonymise step is skipped too.

**ACs whose evidence is weaker than their wording**

- **AC-64.** The back-to-draft path has no AC-64 test. A changed shift's LINE wording is only checked through `messageText`, not the push path. The Thai text has no space before `{{label}}` ("เวรMorning"); a Thai speaker has not confirmed the wording.
- **AC-66.** "A valid IANA zone" means "a name in the image's `pg_timezone_names`, minus two" (item 3). A zone that Go can load but PostgreSQL does not know is reached once per UTC day at an arbitrary hour, so its digest can be missed that day; only zones stored before 0026 can hit this. An org with an unloadable zone and no digest subscribers gets only the sweep's warning. The Go load check lives only in `create-org`.
- **VEIN-132 / CI.** The coverage step was run locally as bash and passed; a GitHub Actions run has not been seen.

**Risks for the pilot**

- Migration 0026 was edited in place. That is safe only because it has not reached `main`.
- The first clearing round after deploy deletes the whole backlog of expired sign-ins in one transaction per organisation; its cost is unmeasured.

**Non-blocking follow-ups for the small-change lane**

- VEIN-132: hoist the comment regexp in `vein132_story_lines_test.go`; allow trailing space after `status=1`; the guard and the CI step parse front matter separately and could drift.
- VEIN-133: share one scan helper between `roster.Shifts` and `scanShift`; mark a kept shift as traded in the import conflicts (changes the API field's meaning, needs a decision); name the rule, not the migration, in the `ChangedHands` comment.
- VEIN-134: even out the `closeListing` doc comment; add an AC-64 test for back-to-draft; test a changed shift's LINE wording through the push path.
- VEIN-135: flatten the nested ternary in `Notices.tsx`; fix the Thai spacing and confirm it with a Thai speaker; find the link in tests by its description.
- VEIN-136: tie `'(erased)'` in the SQL to `pdpa.ErasedReason` with a comment.
- VEIN-137: test that the server refuses `""`; measure the per-insert cost; write the tzdata-legacy deployment note.
- VEIN-138: say "once per newly spent subscription" in the doc comment; zone validity is decided in SQL and in Go, make them agree.
- VEIN-139: stop a `SignInOrgs` failure from skipping the anonymise step; measure the first backlog clear.
- Carried from earlier work: VEIN-115's boundary follow-ups, `vein081_qa_acceptance_test.go`'s unguarded `[0]`, and the flaky `TestWasteCostsAWrongPasswordsVerify`.

## Recommendation

Accept. All five ACs pass with Check: PASS, every user story is met, and no ticket has an open blocking finding. Before accepting, confirm two things: that refusing IANA backward-compatible names under Debian 13 tzdata is acceptable (or ask for a deployment note or a `tzdata-legacy` install), and that keeping a traded shift on import, instead of refusing the import, is the behaviour you want.

## Decision (human gate)

- **Decision:** Accepted
- **By:** csap
- **Date:** 2026-10-19
- **Notes:** Accepted as delivered on the story-gate card, with the deviations above (an import keeps a traded shift; backward-compatible IANA aliases are refused under Debian 13 tzdata). The non-blocking follow-ups go to the small-change lane.
