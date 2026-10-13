# Vein Milestone 1 — Internal Shift Marketplace for Hospitals: Setup, Roster, Listing and Trading — Story Review

## Overview

M1 delivers everything in scope: admin setup, roster import, publish and export, sign-in with LINE linking, the listing views, release, requests, holder pick, vacancies, the rule engine, approval and override, emergency reassignment, notifications, the audit log and PDPA tooling. 112 of 113 tickets are done; VEIN-069 (CI) is still pending. All 62 ACs pass. The first draft of this review found AC-22 `partial`, because no test traced check 4 to booking; VEIN-113 added that test, and the coverage check now passes. The recommendation is Accept with follow-ups, after the product owner rules on the deviations listed below.

## Acceptance criteria coverage

```
ac_coverage: go test -json ./... in src/server
# AC coverage — Vein Milestone 1 — Internal Shift Marketplace for Hospitals: Setup, Roster, Listing and Trading

Scope: whole story (62 ACs). Tests read: 10060.

| AC | Title | Tickets | Tests | Status |
|---|---|---|---|---|
| AC-01 | Unit tree | VEIN-002 (deferred), VEIN-006 (deferred), VEIN-007 (deferred), VEIN-029 (deferred), VEIN-037 | 790 pass | pass |
| AC-02 | Trading boundary | VEIN-002 (deferred), VEIN-006 (deferred), VEIN-007 (deferred), VEIN-029 (deferred), VEIN-037 | 97 pass | pass |
| AC-03 | Tracks and ranks | VEIN-003 (deferred), VEIN-008 (deferred), VEIN-009 (deferred), VEIN-029 (deferred), VEIN-037 | 353 pass | pass |
| AC-04 | Shift types | VEIN-030 (deferred), VEIN-037 | 225 pass | pass |
| AC-05 | People | VEIN-009 (deferred), VEIN-028 (deferred), VEIN-031 (deferred), VEIN-032 (deferred), VEIN-033 (deferred), VEIN-038 | 433 pass | pass |
| AC-06 | Roles | VEIN-020 (deferred), VEIN-021 (deferred), VEIN-023 (deferred), VEIN-029 (deferred), VEIN-032 (deferred), VEIN-033 (deferred), VEIN-039, VEIN-078 | 476 pass | pass |
| AC-07 | Setup checklist | VEIN-035 (deferred), VEIN-036 (deferred), VEIN-040 (deferred), VEIN-041, VEIN-079, VEIN-081 | 191 pass | pass |
| AC-08 | Settings | VEIN-034 (deferred), VEIN-036 (deferred), VEIN-040 | 263 pass | pass |
| AC-09 | First sign-in | VEIN-017 (deferred), VEIN-018 (deferred), VEIN-021 (deferred), VEIN-022 (deferred), VEIN-024 (deferred), VEIN-026 | 352 pass | pass |
| AC-10 | No LINE linked | VEIN-056, VEIN-061, VEIN-062, VEIN-101 | 31 pass | pass |
| AC-11 | Language and dates | VEIN-057, VEIN-058, VEIN-059, VEIN-063, VEIN-101 | 48 pass | pass |
| AC-12 | Responsive web | VEIN-063 | 46 pass | pass |
| AC-13 | Import validation | VEIN-042 (deferred), VEIN-043 (deferred), VEIN-044 (deferred), VEIN-046 (deferred), VEIN-047 (deferred), VEIN-050, VEIN-052 | 502 pass | pass |
| AC-14 | Draft and publish | VEIN-043 (deferred), VEIN-045 (deferred), VEIN-048 (deferred), VEIN-049 (deferred), VEIN-051, VEIN-052, VEIN-085 | 302 pass | pass |
| AC-15 | Shift rank | VEIN-042 (deferred), VEIN-043 (deferred), VEIN-049, VEIN-052, VEIN-087 | 189 pass | pass |
| AC-16 | Re-import after publish | VEIN-046 (deferred), VEIN-050, VEIN-052, VEIN-090 | 37 pass | pass |
| AC-17 | Editing a listed shift | VEIN-090 | 33 pass | pass |
| AC-18 | Dashboard | VEIN-053, VEIN-060, VEIN-062, VEIN-093, VEIN-096, VEIN-097 | 93 pass | pass |
| AC-19 | Calendar | VEIN-053, VEIN-059, VEIN-062, VEIN-093, VEIN-096 | 55 pass | pass |
| AC-20 | Vein list | VEIN-054, VEIN-058, VEIN-062, VEIN-093, VEIN-096, VEIN-097 | 77 pass | pass |
| AC-21 | Vein detail | VEIN-055, VEIN-057, VEIN-062, VEIN-093, VEIN-094, VEIN-098 | 94 pass | pass |
| AC-22 | Eligibility | VEIN-003 (deferred), VEIN-113 | 34 pass | pass |
| AC-23 | Memberships | VEIN-003, VEIN-010 | 22 pass | pass |
| AC-24 | Reference scenarios | VEIN-003, VEIN-010 | 27 pass | pass |
| AC-25 | Ineligible shown with reason | VEIN-091, VEIN-093, VEIN-094, VEIN-096, VEIN-097 | 78 pass | pass |
| AC-26 | Release | VEIN-085, VEIN-091, VEIN-094, VEIN-097 | 127 pass | pass |
| AC-27 | One listing | VEIN-082, VEIN-085, VEIN-091, VEIN-094 | 320 pass | pass |
| AC-28 | Request | VEIN-086, VEIN-091, VEIN-094, VEIN-097 | 127 pass | pass |
| AC-29 | Holder pick | VEIN-086, VEIN-091, VEIN-094, VEIN-097 | 65 pass | pass |
| AC-30 | Cancel | VEIN-085, VEIN-091, VEIN-094 | 82 pass | pass |
| AC-31 | Cutoff expiry | VEIN-089 | 63 pass | pass |
| AC-32 | Vacancy | VEIN-088, VEIN-092, VEIN-095 | 42 pass | pass |
| AC-33 | Who approves | VEIN-083, VEIN-092, VEIN-095, VEIN-097 | 64 pass | pass |
| AC-34 | Conflict rule | VEIN-083 | 36 pass | pass |
| AC-35 | Cross-unit notice | VEIN-087 | 5 pass | pass |
| AC-36 | Approve | VEIN-087, VEIN-092, VEIN-095, VEIN-097 | 112 pass | pass |
| AC-37 | Override | VEIN-087, VEIN-092, VEIN-095 | 27 pass | pass |
| AC-38 | Block at approval | VEIN-087, VEIN-092, VEIN-095 | 15 pass | pass |
| AC-39 | Reject | VEIN-087, VEIN-092, VEIN-095 | 46 pass | pass |
| AC-40 | Emergency reassignment | VEIN-088, VEIN-092, VEIN-095 | 84 pass | pass |
| AC-41 | Severities | VEIN-074, VEIN-086, VEIN-091, VEIN-094 | 87 pass | pass |
| AC-42 | When rules run | VEIN-074, VEIN-077, VEIN-084 | 96 pass | pass |
| AC-43 | Settings resolution | VEIN-075, VEIN-076, VEIN-077, VEIN-078, VEIN-079, VEIN-080, VEIN-081 | 335 pass | pass |
| AC-44 | M1 rules and defaults | VEIN-074, VEIN-076, VEIN-078, VEIN-079, VEIN-081 | 116 pass | pass |
| AC-45 | Measurement | VEIN-073, VEIN-074, VEIN-084 | 327 pass | pass |
| AC-46 | Exact limits | VEIN-073, VEIN-074 | 78 pass | pass |
| AC-47 | Events | VEIN-099, VEIN-100, VEIN-101, VEIN-102, VEIN-108, VEIN-111, VEIN-112 | 397 pass | pass |
| AC-48 | In-app only | VEIN-099, VEIN-101 | 207 pass | pass |
| AC-49 | Daily digest | VEIN-099, VEIN-103, VEIN-108, VEIN-112 | 272 pass | pass |
| AC-50 | Audit log | VEIN-019 (deferred), VEIN-021 (deferred), VEIN-023 (deferred), VEIN-024 (deferred), VEIN-078, VEIN-104, VEIN-109, VEIN-111 | 163 pass | pass |
| AC-51 | Export | VEIN-105, VEIN-110, VEIN-111 | 50 pass | pass |
| AC-52 | Simultaneous actions | VEIN-082, VEIN-086, VEIN-087, VEIN-091, VEIN-094 | 412 pass | pass |
| AC-53 | Changes mid-trade | VEIN-086 | 36 pass | pass |
| AC-54 | Deactivation | VEIN-090 | 23 pass | pass |
| AC-55 | Cutoff during decision | VEIN-087, VEIN-092, VEIN-095 | 46 pass | pass |
| AC-56 | Empty vacancy | VEIN-089 | 37 pass | pass |
| AC-57 | Time zone | VEIN-042 (deferred), VEIN-043 (deferred), VEIN-048, VEIN-052, VEIN-057, VEIN-058, VEIN-059 | 220 pass | pass |
| AC-58 | Tenant isolation | VEIN-005 (deferred), VEIN-006 (deferred), VEIN-007 (deferred), VEIN-008 (deferred), VEIN-009 (deferred), VEIN-013 (deferred), VEIN-016 (deferred), VEIN-018 (deferred), VEIN-020 (deferred), VEIN-022 (deferred), VEIN-023, VEIN-065, VEIN-076, VEIN-078, VEIN-082, VEIN-091, VEIN-092, VEIN-099, VEIN-101 | 2676 pass | pass |
| AC-59 | Performance | VEIN-084, VEIN-093 | 3 pass | pass |
| AC-60 | Availability | VEIN-066, VEIN-068, VEIN-070, VEIN-071, VEIN-072 | 246 pass | pass |
| AC-61 | PDPA | VEIN-106, VEIN-107, VEIN-108, VEIN-110, VEIN-111, VEIN-112 | 195 pass | pass |
| AC-62 | Hosting | VEIN-070, VEIN-071, VEIN-072 | 72 pass | pass |

Summary: pass 62 · partial 0 · untracked 0 · deferred 0 · fail 0 · skipped 0 · missing 0 · not started 0

Check: PASS
```

**Per-AC verdicts.** All 62 ACs marked `pass` above are met. Their tests are the ones listed in the coverage report. Their tickets' QA sections are PASS, after a second round where round 1 failed (VEIN-031, 066, 070, 072, 076, 092, 093, 094).

**AC-22: met, after VEIN-113.** The first draft found it `partial`; the history is kept below. `TestAC22RuleChecksGateBooking` (`src/server/internal/httpapi/vein113_acceptance_test.go`) now shows checks 1–3 pass for the person, then a duty rule failing at Block refuses the request (409 `trade_blocked`), while the same failure at Override or Warn lets it through (201).
- **Where the gap came from.** VEIN-003 delivered checks 1–3 and deferred check 4 ("the rule checks allow it") to Plan 7. None of VEIN-073 to VEIN-081, and none of the trade tickets, lists AC-22 in its `acs`. So nothing closed the deferral.
- **What Plan 7 delivered.** VEIN-073 to VEIN-081 build and prove the rule checks themselves:
  - `rules.Evaluate` and `rules.Check`. Eligibility, overlap and the cutoff are always on at Block (`AC-44/eligibility, overlap and the cutoff are always on at Block`, `src/server/internal/rules/evaluate_test.go`).
  - Severity outcomes are covered in `src/server/internal/rules/vein074_qa_acceptance_test.go`.
  - Plan 7 does not connect the checks to booking.
- **Where booking is connected.** Plan 8 does that. `trade.MakeRequest` (`src/server/internal/trade/request.go:103-108`, VEIN-086) runs the checker and refuses with `ErrBlocked` unless `report.CanRequest()`.
- **Is check 4 proven when booking? Yes, in substance.**
  - `TestAC41ABlockedRequestShowsItsChecks` (`src/server/internal/httpapi/trades_test.go:201`, VEIN-091): Cat can request Ann's shift in the other tests on the same fixture. Here her night shift breaks the Nursing duty default (Block above 12h), so her request gets 409 `trade_blocked`, with duty at 1200 of 720.
  - `TestAC25AFailingHolderCheckIsShownToTheRequester` (`trades_round2_test.go:196`): the holder's trade quota at Block refuses the request.
  - Pick: `TestAC29APickRechecksTheRequest` and `TestAC41QABlockOnRecheckDoesNotDecline`, where a rest rule at Block refuses the pick and Off lets it through.
  - Approval: `decide_test.go` "AC-38/a check failing at Block refuses even an override".
- **What was missing (closed by VEIN-113).**
  1. No test is named for AC-22.
  2. The booking test never asserts that checks 1–3 pass, so the "rules alone refuse an otherwise eligible person" case rests on the fixture.
  3. The only test that an Override or Warn failure still allows booking is a pure `Evaluate` test (VEIN-074), not one that books.

## Tickets

| Ticket | Title | Status | ACs |
|---|---|---|---|
| VEIN-001 | Add the Go module and health endpoint | done | — |
| VEIN-002 | Add the unit tree | done | AC-01, AC-02 |
| VEIN-003 | Add structural eligibility | done | AC-03, AC-22 (check 4 deferred), AC-23, AC-24 |
| VEIN-004 | Add local PostgreSQL | done | — |
| VEIN-005 | Add the migrator and tenant scoping | done | AC-58 |
| VEIN-006 | Store organisations and units | done | AC-01, AC-02, AC-58 |
| VEIN-007 | Add, rename and move units | done | AC-01, AC-02, AC-58 |
| VEIN-008 | Store tracks and ranks | done | AC-03, AC-58 |
| VEIN-009 | Store people and memberships | done | AC-03, AC-05, AC-58 |
| VEIN-010 | Run the eligibility scenarios on PostgreSQL | done | AC-23, AC-24 |
| VEIN-011 | Add the vein-api command | done | — |
| VEIN-012 | Write the server README and verify the plan | done | — |
| VEIN-013 | Harden the tenant guard | done | AC-58 |
| VEIN-014 | Add the SQL and TypeScript standards | done | — |
| VEIN-015 | Tidy the vein-api command | done | — |
| VEIN-016 | Address organisations by subdomain | done | AC-58 |
| VEIN-017 | Hash passwords and one-time codes | done | AC-09 |
| VEIN-018 | Store credentials and sessions | done | AC-09, AC-58 |
| VEIN-019 | Write the audit log | done | AC-50 |
| VEIN-020 | Store roles and check permissions | done | AC-06, AC-58 |
| VEIN-021 | Bootstrap an organisation from the command line | done | AC-06, AC-09, AC-50 |
| VEIN-022 | Sign in over the JSON API | done | AC-09, AC-58 |
| VEIN-023 | Check roles on every endpoint | done | AC-06, AC-50, AC-58 |
| VEIN-024 | Link LINE with explicit consent | done | AC-09, AC-50 |
| VEIN-025 | Serve the Next.js app from vein-api | done | — |
| VEIN-026 | Sign in in the browser | done | AC-09 |
| VEIN-027 | Write the READMEs and verify the plan | done | — |
| VEIN-028 | Match staff IDs ignoring case | done | AC-05 |
| VEIN-029 | Edit units and tracks over the API | done | AC-01, AC-02, AC-03, AC-06 |
| VEIN-030 | Define shift types | done | AC-04 |
| VEIN-031 | Read staff lists from Excel | done | AC-05 |
| VEIN-032 | Import people over the API | done | AC-05, AC-06 |
| VEIN-033 | Manage people and list role assignments | done | AC-05, AC-06 |
| VEIN-034 | Store the settings and the LINE channel | done | AC-08 |
| VEIN-035 | Track the setup checklist | done | AC-07 |
| VEIN-036 | Open admin home with the checklist | done | AC-07, AC-08 |
| VEIN-037 | Edit the tree, tracks and shift types in the browser | done | AC-01, AC-02, AC-03, AC-04 |
| VEIN-038 | Import and manage people in the browser | done | AC-05 |
| VEIN-039 | Assign roles in the browser | done | AC-06 |
| VEIN-040 | Show the rules and edit settings in the browser | done | AC-07, AC-08 |
| VEIN-041 | Prove the setup journey end to end | done | AC-07 |
| VEIN-042 | Store rosters and shifts | done | AC-13, AC-15, AC-57 |
| VEIN-043 | Read rosters and edit single shifts over the API | done | AC-13, AC-14, AC-15, AC-57 |
| VEIN-044 | Read roster workbooks | done | AC-13 |
| VEIN-045 | Publish a roster and notify its members | done | AC-14 |
| VEIN-046 | Import a roster with a preview | done | AC-13, AC-16 |
| VEIN-047 | Download the roster template | done | AC-13 |
| VEIN-048 | Open a unit's roster in the browser | done | AC-14, AC-57 |
| VEIN-049 | Edit shifts and publish in the browser | done | AC-14, AC-15 |
| VEIN-050 | Import a roster and download its template in the browser | done | AC-13, AC-16 |
| VEIN-051 | Show in-app notices | done | AC-14 |
| VEIN-052 | Prove the roster journey end to end | done | AC-13, AC-14, AC-15, AC-16, AC-57 |
| VEIN-053 | List a person's own shifts over the API | done | AC-18, AC-19 |
| VEIN-054 | List a day's shifts of the person's units over the API | done | AC-20 |
| VEIN-055 | Open a shift with its history over the API | done | AC-21 |
| VEIN-056 | Say whether LINE can be linked and list unread first | done | AC-10 |
| VEIN-057 | Open a shift's detail in the browser | done | AC-11, AC-21, AC-57 |
| VEIN-058 | Show a day's vein list | done | AC-11, AC-20, AC-57 |
| VEIN-059 | Show the calendar | done | AC-11, AC-19, AC-57 |
| VEIN-060 | List the next seven days on the dashboard | done | AC-18 |
| VEIN-061 | Prompt to link LINE and reach every unread notice | done | AC-10 |
| VEIN-062 | Prove the listing journey end to end | done | AC-10, AC-18, AC-19, AC-20, AC-21 |
| VEIN-063 | Check the staff screens on a 360 px phone | done | AC-11, AC-12 |
| VEIN-064 | Report the build version and log as JSON | done | — |
| VEIN-065 | Create the production database roles without a superuser | done | AC-58 |
| VEIN-066 | Back up the database and prove a restore | done | AC-60 |
| VEIN-067 | Serve HTTPS with automatic certificates | done | — |
| VEIN-068 | Package a release and run it under systemd | done | AC-60 |
| VEIN-069 | Run every check on every push | **pending (todo)**: waits on the user's approval of four GitHub Actions and PostgreSQL's apt repository (Plan 6 questions 6 and 7) | — |
| VEIN-070 | Define the pilot's hosting in Bangkok | done | AC-60, AC-62 |
| VEIN-071 | Watch the pilot from outside and report its monthly availability | done | AC-60, AC-62 |
| VEIN-072 | Write the pilot's go-live runbook | done | AC-60, AC-62 |
| VEIN-073 | Measure a schedule | done | AC-45, AC-46 |
| VEIN-074 | Evaluate the M1 rules | done | AC-41, AC-42, AC-44, AC-45, AC-46 |
| VEIN-075 | Resolve settings with inheritance, locks and the stricter value | done | AC-43 |
| VEIN-076 | Store rule settings | done | AC-43, AC-44, AC-58 |
| VEIN-077 | Check a trade on PostgreSQL | done | AC-42, AC-43 |
| VEIN-078 | Edit rules over the API | done | AC-06, AC-43, AC-44, AC-50, AC-58 |
| VEIN-079 | Show a track's rules in the browser | done | AC-07, AC-43, AC-44 |
| VEIN-080 | Change, lock and clear rules in the browser | done | AC-43 |
| VEIN-081 | Prove the rules step end to end | done | AC-07, AC-43, AC-44 |
| VEIN-082 | Store listings, requests and decisions | done | AC-27, AC-52, AC-58 |
| VEIN-083 | Route a trade to its approvers | done | AC-33, AC-34 |
| VEIN-084 | Check trades with pending trades and counts | done | AC-42, AC-45, AC-59 |
| VEIN-085 | Release and cancel a shift | done | AC-14, AC-26, AC-27, AC-30 |
| VEIN-086 | Request, withdraw and pick | done | AC-28, AC-29, AC-41, AC-52, AC-53 |
| VEIN-087 | Approve, override and reject | done | AC-15, AC-35, AC-36, AC-37, AC-38, AC-39, AC-52, AC-55 |
| VEIN-088 | Post vacancies and reassign in an emergency | done | AC-32, AC-40 |
| VEIN-089 | Expire listings at the cutoff | done | AC-31, AC-56 |
| VEIN-090 | Cancel listings on roster changes and deactivation | done | AC-16, AC-17, AC-54 |
| VEIN-091 | Release, request and pick over the API | done | AC-25–AC-30, AC-41, AC-52, AC-58 |
| VEIN-092 | Decide trades over the API | done | AC-32, AC-33, AC-36–AC-40, AC-55, AC-58 |
| VEIN-093 | List open shifts and trades over the API | done | AC-18–AC-21, AC-25, AC-59 |
| VEIN-094 | Trade a shift from its page | done | AC-21, AC-25–AC-30, AC-41, AC-52 |
| VEIN-095 | Decide trades in the browser | done | AC-32, AC-33, AC-36–AC-40, AC-55 |
| VEIN-096 | Show open shifts and trades in the listing views | done | AC-18, AC-19, AC-20, AC-25 |
| VEIN-097 | Prove a trade end to end | done | AC-18, AC-20, AC-25, AC-26, AC-28, AC-29, AC-33, AC-36 |
| VEIN-098 | Steady the audit index planner test | done | AC-21 |
| VEIN-099 | Store the LINE outbox, reminders and digests | done | AC-47, AC-48, AC-49, AC-58 |
| VEIN-100 | Send a text through LINE's Messaging API | done | AC-47 |
| VEIN-101 | Push notices through LINE | done | AC-10, AC-11, AC-47, AC-48, AC-58 |
| VEIN-102 | Remind 12 hours before the cutoff | done | AC-47 |
| VEIN-103 | Send the daily digest | done | AC-49 |
| VEIN-104 | Read the audit log in scope | done | AC-50 |
| VEIN-105 | Export a published month to Excel | done | AC-51 |
| VEIN-106 | Export and erase a person's data | done | AC-61 |
| VEIN-107 | Anonymise deactivated staff after a year | done | AC-61 |
| VEIN-108 | Choose the digest and download my data in the browser | done | AC-47, AC-49, AC-61 |
| VEIN-109 | Read the audit log in the browser | done | AC-50 |
| VEIN-110 | Export the roster and a person's data, and erase, in the browser | done | AC-51, AC-61 |
| VEIN-111 | Prove notifications, audit and export end to end | done | AC-47, AC-50, AC-51, AC-61 |
| VEIN-112 | Write the Stage 2 pilot runbook | done | AC-47, AC-49, AC-61 |
| VEIN-113 | Prove the rule checks gate booking | done | AC-22 |

## Business fit

| User story | Verdict | Evidence |
|---|---|---|
| As a staff member, I want to release a shift I cannot work and pick who takes it | met | AC-26, AC-27, AC-29, AC-30, AC-31 pass. Journey test `TestAC36*` (VEIN-097: release, request, pick, approve) |
| As a staff member, I want to see the open shifts I can book, and why I cannot book the others | met | AC-18–AC-25, AC-28 pass, AC-22 through `TestAC22RuleChecksGateBooking` (VEIN-113); also `TestAC41ABlockedRequestShowsItsChecks` and `TestAC25QAThePanelShowsEveryFailingCheck` show rule failures blocking a booking, with their limit and actual value |
| As an approver, I want only rule-checked requests in one queue | met | AC-33, AC-34, AC-36–AC-39, AC-41–AC-46 pass. `decide_test.go` AC-38, `TestAC37OnlyARuleOverrideHolderOverrides` |
| As an approver, I want to post vacancies and reassign shifts in an emergency | met (see the AC-40 deviation below) | AC-32, AC-40, AC-56 pass. `reassign_test.go` AC-40 |
| As a roster manager, I want to import the Excel roster I already build | met | AC-13–AC-17, AC-51 pass. Roster journey (VEIN-052) |
| As an org admin, I want to model my organisation's units, boundaries, ranks, shift types, roles and rules | met | AC-01–AC-08, AC-43, AC-44 pass. Setup and rules journeys (VEIN-041, VEIN-081) |
| As the hospital, I want every trade visible and auditable | met | AC-21, AC-50, AC-51, AC-61 pass. `notify_journey_qa_test.go` (VEIN-111) |

## Deviations and open items

### Behaviour that differs from the story (product owner to confirm or reverse)

- **AC-40, overlap (VEIN-088, plan decision D13).** In an emergency reassignment an overlap can never be overridden, even with Rule Override (`AC-40/an overlap is refused, even with an override`). The story says any failing check, including Block, can pass with that permission.
- **AC-40, Warn (VEIN-088, D13).** A Warn failure lets a reassignment through without an override. The story says any failing check needs the Rule Override permission.
- **AC-21 (VEIN-093).** Someone who sees a shift only through Open for me gets its detail with an empty history. History reasons follow the reason rules, not the plan's AC-21 test.
- **AC-61, listing reasons (VEIN-111).** After erasure, the person's `listing.released` audit event still holds the listing's free-text reason (for example "Family"). Should erasure blank it?
- **AC-61, decline reasons (VEIN-112).** A decline reason written by someone later erased stays on `trade_requests.reason`. Erasure replaces decision reasons with "(erased)" but not these.
- **AC-42 / AC-45 (VEIN-084, D5).** A shift the taker is giving away in a pending release still counts in their own schedule.
- **AC-28 (VEIN-086).** A request declined as no longer eligible may be made again. The story is silent on this.
- **AC-25 (VEIN-091).** A requester sees the holder's failing checks but not the holder's passing ones.
- **AC-49 (VEIN-103).** The digest lists newly listed shifts only. A listing that becomes bookable later never reaches a digest, and a test pins this.
- **AC-11 (Plan 9 Q7, D5).** LINE messages use the organisation's default language. There is no per-person language for LINE.
- **AC-55 / AC-50 (VEIN-089).** A decision that expires at the cutoff writes no per-request `request.declined` audit rows. The sweep and Reassign do write them.
- **AC-50 / AC-45 (VEIN-090).** `removeShift` has no traded-shift guard. Removing a traded shift cascades away its `trade_decisions` rows. That lowers the month's trade-quota count and drops the decision record.
- **AC-17 (VEIN-090).** After a removal, the `trade.cancelled` notice has no shift or date, and reads like the holder cancelled it.
- **AC-47 (VEIN-086, VEIN-088, VEIN-087).**
  - Approvers of a reopened listing get a `trade.withdrawn` or `trade.declined` notice, because there is no "reopened" kind.
  - The old holder of a reassigned shift that had an active listing gets both `trade.expired` and `shift.reassigned`.
  - Reject and Approve notify slightly different approver sets.

### Pending

- **VEIN-069 (CI).** Status `todo`, with no ACs of its own. It waits on the user's approval of the four GitHub Actions (`checkout`, `setup-go`, `setup-node`, `upload-artifact`) and PostgreSQL's apt repository (Plan 6 Q6, Q7).
  - Until then no check runs on push, and the release that VEIN-072 installs is built by hand.
  - The AC-59 load test (Plan 9 Q9) is planned to run after it.
  - Plan 6 stays "In progress" in the roadmap.

### Decisions the hospital or user holds

- **Plan 9 Q2:** which LINE Official Account plan, and who pays. `VEIN_LINE_PUSH` stays off until this is recorded.
- **Plan 9 Q5:** who receives PDPA requests, and backup retention for erased data. The default is immediate erasure in the database, with dumps ageing out.
- **Plan 6 Q2–Q5, Q8, Q9:** budget, domain, credentials, retention, Let's Encrypt and the AWS services. The go-live runbook (VEIN-072) can't run until these are answered.
- **Earlier open product questions:**
  - Unicode (NFKC) normalisation of passwords (VEIN-017).
  - Whether to clear expired sessions and LINE link requests (VEIN-018, Plan 9 Q8).
  - Whether to keep `trade.BackToDraft`, which has no caller (VEIN-090, Plan 9 Q6).

### Pilot risks

- **Theme CSS (VEIN-108, VEIN-109, VEIN-110, VEIN-096).** The browser screens use theme role classes that have no CSS until the separate UI PR #7 lands. For example, the account and audit screens' buttons have no fill. Raw palette classes in shared components (`Notices`, `HomeScreen`, `ErrorMessage`, the Reactivate button) are mapped at that merge, and `HomeScreen.tsx` needs merging with PR #7's dashboard rebuild. Until then AC-12 and AC-25's "greyed" look rest on the Tailwind palette classes alone.
- **AC-59 scale.** The 5,000 staff and 200 units figures are not load-tested (Plan 9 Q9). Several reads have no paging or limit:
  - the approvals queue (VEIN-092);
  - the people and role lists (VEIN-033);
  - the dashboard's 42-day `/open-shifts`, not timed against a running API (VEIN-096).
- **AC-60.** Availability can only be measured during the pilot, recorded monthly in `docs/raw/<YYYY-MM>-pilot-availability.md`. Monitoring gaps:
  - The Route 53 HTTPS check does not validate the certificate.
  - Detection takes about 4 minutes.
  - The alert email subscription must be confirmed by hand (VEIN-071).
- **AC-62.** Hosting is defined for AWS Bangkok `ap-southeast-7`, but every go-live step is a human step and none has been run (VEIN-072).
- **LINE (VEIN-100, VEIN-101, VEIN-112).**
  - LINE's own character-counting rule for its 5,000-character limit was not checked; text is cut by UTF-16 units, which is safe either way.
  - A push that fails during shutdown is retried after 5 minutes with the same retry key.
  - A record failure during shutdown is not logged.
  - The Stage 2 test push depends on a read-only count showing only the tester has LINE linked.
- **Time zone (VEIN-099, VEIN-077).** The app never validates `orgs.time_zone` on write. The digest skips an organisation whose zone is unknown, and the zone is fixed only in code.
- **Locking (VEIN-090, VEIN-092).**
  - Updating a `persons` row takes a strong row lock, because of the trigger and generated column. Future code that does this and then waits on listings risks deadlock.
  - Role assign and unassign don't take the organisation lock.
- **Background jobs (VEIN-089).** The expiry sweep handles an organisation's whole due set in one transaction. A sweep that panics reports a count of 0.
- **Runbook read-only checks (VEIN-112).** They connect as the owner role, which bypasses row-level security. The Stage 2 test unit stays afterwards, empty, because units can't be deleted.
- **Security, low (VEIN-023, VEIN-092, VEIN-032).**
  - 403 versus 404 lets a caller with no grant tell whether an ID exists in their own organisation (UUIDs).
  - A refused import row reveals that a staff ID exists.
  - An unexpected `migrate` argument is echoed and could print a pasted URL's password (VEIN-011).

### Engineering follow-ups (non-blocking, gathered from Feedback "For the story review" and Not taken)

- **Tests and CI**
  - Share one journey-setup helper across the five journey files (VEIN-097 review 7, VEIN-111 review 6).
  - Unguarded `[0]` on `/units` in `listing_journey_test.go` and `roster_journey_test.go` (VEIN-062, VEIN-052, VEIN-097).
  - Journeys can fail if a run straddles Bangkok midnight at month end (VEIN-052, VEIN-097).
  - The shared `vein_test` database is never cleaned: about 4.2M `persons` rows (VEIN-092, VEIN-111).
  - `EXPLAIN (GENERIC_PLAN)` needs PostgreSQL 16 or later (VEIN-098).
  - Loose read-backs in the rules journey (VEIN-081, not taken).
  - Playwright must run Chromium under a UTF-8 locale for Thai download names (VEIN-110).
  - The root boundary's stored mark is unchecked (VEIN-010).
- **Schema (not taken because migrations are pinned)**
  - Tighten `rule_settings_shape` (VEIN-076).
  - Database constraints tying a decision to its listing and request, and requiring a decline reason (VEIN-082).
  - Notifications checks `NOT VALID` / `VALIDATE` (VEIN-099).
  - The `deactivated_at` trigger; the database alone would accept reactivating an erased person (VEIN-106).
  - The backfill falls back to the migration time (VEIN-106).
- **Trade internals**
  - Approve and Reassign change the holder without touching the roster revision (VEIN-088).
  - `roster.Hand` re-stamps `traded_at` and has no overlap check of its own (VEIN-087).
  - Batch the sweep (VEIN-089).
  - The pick handler's keep-on-error has no regression test (VEIN-091).
  - N+1 people reads on the holder panel (VEIN-091, not taken).
  - Reassign shares the `not_eligible` and `approver_conflict` codes with approval (VEIN-092).
- **UI and accessibility**
  - `rule_field_invalid` shows the raw field name, even in Thai; quota days are bounded at 31 on the client only (VEIN-080).
  - An Org Admin below the root sees the root's refusal first on `/admin/rules` (VEIN-079).
  - The decision page's bad-zone text mentions the roster (VEIN-095).
  - English audit field labels are lowercase (VEIN-109).
  - The digest save status may be read twice by screen readers; a failed GET `/digest` has no retry (VEIN-108).
  - An export in flight when the month is switched saves the earlier month (VEIN-110).
  - Today is shown by colour alone and not refreshed at midnight (VEIN-059, VEIN-060).
  - The hospital name is truncated on narrow screens (VEIN-063).
  - A missing person shows as an empty name that reads like a vacancy (VEIN-055).
  - Raw unknown change keys on the detail screen (VEIN-057).
  - The notice-list items from VEIN-051, VEIN-056 and VEIN-061.
- **Plan 1–2 nits recorded for the story review** (all code tidiness, no behaviour):
  - VEIN-001: health doc comment and test folding.
  - VEIN-002: dead branch in `CheckMove`, test helpers.
  - VEIN-003: `CheckLevel` comment, `BenchmarkEvaluate`, constant names.
  - VEIN-004: compose project `name: vein`.
  - VEIN-006: `IS DISTINCT FROM` and `search_path` on triggers.
  - VEIN-009: test premises.
  - VEIN-011: listener injection, SIGINT skip.
  - VEIN-015: a shared migration-files helper.
- **Ops**
  - Reproducible release archive, and refusing a `-dirty` tree (VEIN-072).
  - `availability.sh` should refuse an unfinished month (VEIN-072).
  - The RDS maintenance window sits next to the 02:30 dump (VEIN-072).
  - The admin keeps its `SET ROLE` membership in the owner (VEIN-065).
  - Backup URLs that carry a password are not refused, and same-second dumps share a name (VEIN-066).
  - The HSTS max-age is two years from the first go-live, and there is no negative cache for unknown slugs (VEIN-067).
  - The logger choices that were not taken (VEIN-064).
  - LINE login nonce and `iss`/`exp` checks, deferred to the live LINE check (VEIN-024).
  - The `__Host-` cookie prefix (VEIN-022).

### Candidates for a later story (not findings)

- Unpublishing a roster (would need `BackToDraft`).
- A per-person LINE language.
- A "reopened" notice kind.
- Translated rule field names.
- Clearing expired sessions.

## Recommendation

Accept, with the follow-ups above. Every AC passes (`Check: PASS`, 62 of 62) and every user story is met. The one item the first draft rejected on, AC-22's traceability, was closed by VEIN-113 with no production change.

Before accepting, the product owner should rule on:
- the AC-40 deviations (an overlap is never overridable; a Warn failure passes without an override);
- the AC-21 empty history for an Open-for-me viewer;
- the two AC-61 reason questions (a listing's reason kept in the audit log; a decline reason kept on a trade request).

VEIN-069 stays pending until the user approves the CI dependencies. It carries no AC and does not change this recommendation.

## Decision (human gate)

- **Decision:** Accepted
- **By:** csap (user_01WdkjTZmKTUfhRwibGMpvTL), replying "Approve" to the recommendation in the project thread
- **Date:** 2026-10-12
- **Notes:** Accepted with the follow-ups above. The deviations the recommendation asked about stand as built, recorded for a later story: an emergency reassignment never overrides an overlap and passes a Warn without an override (AC-40); an Open-for-me viewer sees an empty history (AC-21); a listing's reason in the audit log and a decline reason on a trade request survive erasure (AC-61). VEIN-069 (CI) stays pending on the user's approval of its GitHub Actions and PostgreSQL's apt repository. The Stage 2 decisions (Plan 9 Q2, Q5) and Plan 6's go-live questions remain the hospital's.

Recommendation: Accept with follow-ups
