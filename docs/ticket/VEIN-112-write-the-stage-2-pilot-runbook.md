---
id: VEIN-112
title: Write the Stage 2 pilot runbook
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-11-vein-m1-plan-9-notifications-audit-export-pdpa.md (Task 14)
acs: [AC-47, AC-49, AC-61]
deferred: []
depends_on: [VEIN-111]
status: done
---

# VEIN-112 — Write the Stage 2 pilot runbook

## Goal

The Stage 2 pilot's **(human)** steps, after go-live's step 10, in `src/deploy/README.md`: the hospital's Messaging API channel and its plan (open question 2), connecting it in Settings, one test push before `VEIN_LINE_PUSH=on`, telling the ward, how PDPA requests are taken and recorded, and erasure against backups (open question 5 of Plan 6). `vein.env.example` lists the three new settings, commented out. No agent runs any step: each touches LINE, a secret, the server or a person's data.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-47 | Task 14 of plan 9 | — |
| AC-49 | Task 14 of plan 9 | — |
| AC-61 | Task 14 of plan 9 | — |

## Design notes

- Needs a user answer: No (defaults in docs/raw/2026-10-11-plan-9-open-questions-defaults.md; the M1 design gate is waived).
- Size S. The full steps and verified code are in the plan, Task 14.



## Implementation

### Round 1

The Stage 2 pilot runbook is written and committed, and the full Go suite passes with the change. I ran no step, called no external service and touched no account. The ticket file was already modified in the working tree when I started; I left it alone and did not commit it.

**Commits:** `19ddec7` VEIN-112 docs: write the Stage 2 pilot runbook
**Files:** /home/user/Vein/src/deploy/README.md, /home/user/Vein/src/deploy/vein.env.example
**Checks:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all packages ok. This includes the tests in `cmd/vein-api` that read the README and env example (the go-live steps test, the no-secret test, the test that the files the runbook names exist, and the env-file KEY=VALUE test).
- `git diff --check` → nothing printed. All 6 new steps say "(human, ...)" or "(human)".

**Plan deviations:**
- **Open questions 2 and 5 are labelled as decisions.**
  - Step 1 is marked **Decision (open question 2, LINE plan and cost)**: the hospital, with the product owner, decides it, and `VEIN_LINE_PUSH` stays off until it is recorded.
  - Steps 5 and 6 are marked **Decision (open question 5)**: the hospital names who receives PDPA requests, and backup retention is decided through Backup retention (Before go live).
  - The section intro says the defaults are recommendations, not answers.
- **Checked against the code and corrected or made more precise:**
  - The env example comment in the plan said "Go live's LINE step turns on" `VEIN_LINE_PUSH`. It is actually Stage 2's test-push step, so I changed that.
  - The env example now also says that 0 turns the notifier off, and that `VEIN_ANONYMISE_INTERVAL` is at least 1s or 0 for off.
  - The app URL has no setting of its own: `appURLFor` builds `https://<slug>.<base domain>` from `VEIN_BASE_DOMAIN`. Step 3 says so.
  - LINE links are cleared only when the Login channel ID differs from the one in use, which is the server's env channel when none is connected (settings.go). Step 2 says so.
  - The first round after turning pushing on counts notices older than a day as `failed`, because `MaxAge` is 24h. Step 3 says this, so a `failed` count is not mistaken for a bad token.
  - Pushing is server-wide, so step 3 warns about that. It also gives how to stop pushing (comment the line out and restart).
  - Step 5 uses the code's own names: Erase deletes "password, sessions" (not "sign-in"). It names `people.manage`, `person.data_exported` and `person.erased`. It adds that an erased person cannot be reactivated.
  - The UI labels in the runbook (Connect LINE, Link LINE, Send me the daily digest, Download my data) were checked against `en.json`.
  - Step 4 says staff link LINE from the app's notices, not "from the dashboard".
- **Added beyond the plan text (general LINE facts, not checked against LINE's current docs):**
  - Step 1: the Messaging API channel must be under the same LINE provider as the Login channel, because LINE user IDs differ per provider.
  - Steps 3 and 4: staff must add the Official Account as a friend, because LINE delivers a push only to a friend who has not blocked the account.
- **`VEIN_SWEEP_INTERVAL` is not in the env example.** It is from Plan 8; the plan asks for the three Plan 9 settings only. The server README already documents it.
- **No new doc test.** The plan's Step 2 asks for none, and the existing runbook tests pass.

**Not done:** None.


### Round 2

I fixed all 7 blocking findings and both ride-along items, and committed the fix. QA's test file passes unchanged, so there is no held diff. I made no production code change, ran no runbook step and touched no real account.

**Commits:** `1f69c5a` VEIN-112 docs: isolate the Stage 2 test push and correct its outcome, erasure and restore steps
**Files:** /home/user/Vein/src/deploy/README.md, /home/user/Vein/src/deploy/vein.env.example
**Checks:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all packages ok, including `cmd/vein-api` with `vein112_qa_acceptance_test.go` unchanged
- I ran the three SQL queries the runbook gives against the local `vein_test` database with `PGOPTIONS='-c default_transaction_read_only=on'`. All three run, and an `UPDATE` or `CREATE` in that session is refused as a read-only transaction.
- `git diff --check` flags only the ticket file, which is not mine: it has a blank line at the end of the file.

**Feedback addressed:**
- **B1, isolation:**
  - Step 3 now has a check marked (human, read-only). The Org Admin first confirms with the operator that no one else has linked LINE.
  - The operator then runs a read-only query: `sudo -u vein-owner env PGPASSFILE=/etc/vein/owner.pgpass PGOPTIONS='-c default_transaction_read_only=on' psql …/vein`. For each organisation it prints the slug, whether LINE is connected, and the number of links. It prints no token or user ID.
  - The step goes on only if every connected organisation has 0 links, except the pilot organisation with exactly 1, the tester's. Otherwise it stops and records what the check showed. This works because the owner role bypasses row-level security (it is enabled, not forced).
- **B2, test notice:**
  - The test uses a unit named `Stage 2 LINE test`, created under Unit tree, Add a unit, whose only member is the tester (added as a secondary unit under People). It gets one shift for the tester and is then published.
  - `notice.RosterPublished` notifies only the members of exactly that unit, so the app must say "Published: 1 member was notified."
  - If the tester's track has no shift type there, the step adds one under Shift types for that unit only.
  - Cleanup removes the shift and the membership. Vein has no way to delete a unit, so the step says the unit stays with no member.
  - I did not use the tester's own digest: `trade.digestOf` gives one only when there are new listings the person can request, so it depends on real members' listings.
- **B3, restart check:** after the restart the step runs `sleep 10`, `systemctl is-active vein-api` (must print `active`) and `journalctl … | grep 'vein-api: exiting'` (must print nothing). It explains the restart loop every 2 seconds, and states the accepted values from main.go:
  - `VEIN_LINE_PUSH` takes exactly on or off.
  - `VEIN_NOTIFY_INTERVAL` takes a duration with its unit, or 0; with 0 nothing is pushed.
  - `VEIN_ANONYMISE_INTERVAL` takes at least 1s, or 0.
  - The same values are in vein.env.example.
- **B4, reading the counts:**
  - The journal line is now explained as a server-wide sum that is written only when a round did something. It lists all seven counts and the `err` line, and says why the first round's `failed` cannot show that the test failed.
  - The test notice's outcome now comes from a read-only query of its own `push_state` and `push_tries`. The runbook says what each state means: `failed` is any 4xx except 408, 409 and 429, or a redirect (for example a bad token or a user ID from another provider), or five tries, or older than a day; `retrying` is 408, 429, 5xx or the network, retried after 1, 5 and 15 minutes and then an hour.
  - It says a `failed` notice is final and is not sent again after a fix, so a new test notice is made: the next month's roster of the test unit, published.
- **B5, labels:** the step uses "Switch off {{name}}", "Units and invite for {{name}}", Personal data, "Download this person’s data" (with the curly apostrophe as in en.json) and the "I understand erasing cannot be undone. The audit log keeps their name." tick box. A 403 ("You are not allowed to do this.") means the caller lacks `people.manage` at the person's home unit, or does not cover every role the person is assigned; then ask an Org Admin.
- **B6, reasons:** Erase clears the reasons on the listings the person made and replaces their trade-decision reasons with "(erased)". The reason a trade request was closed with stays as written. This matches `pdpa.Erase`, `trade/request.go:361` and `trade/release.go:330`.
- **B7, restore:** step 6 now goes in this order:
  - Stop vein-api, comment out `VEIN_LINE_PUSH`, restore, start vein-api and check it is active.
  - The anonymiser runs at start, unless its interval is 0, and repeats its own erasures.
  - For each erasure done in the app, find the person with a read-only query and erase them again in the app.
  - Then turn pushing back on and check vein-api again.
  - Step 5's record must now list every erasure done in the app by the staff ID People shows afterwards, `erased-` and 32 hex characters, which names no one.
- **Ride-along R5:** step 3 starts "Only once step 1's decision is recorded and step 2 is done." Step 2 gives its undo: Disconnect LINE clears every link unless the channel is the server's own, and notices then count `noChannel`.
- **Ride-along R9:** the anonymiser runs at start and then every interval, cannot be undone, and is paused with `VEIN_ANONYMISE_INTERVAL=0` and a restart. This is in step 5 and in the env example.

**Plan deviations:**
- I added one sentence outside the Stage 2 section, in "When it goes wrong", "The database is lost or damaged". It says that once Stage 2 has begun, any restore into the live database follows Stage 2 step 6. Without it, an operator following that bullet would never reach step 6.
- The read-only checks connect as `vein_owner`, through the live database's line of `owner.pgpass`. `vein_app` cannot be used because row-level security shows it nothing without an organisation. Read-only is enforced by `default_transaction_read_only=on`.
- Step 3's title is now "(human, the operator and the Org Admin)".

**Not done:** None. The question in the Feedback for the story review is still open: a decline reason written by a person who is later erased stays on `trade_requests.reason`, and the story gate decides whether Erase must replace it. The runbook states the current behaviour only.

## QA

### Round 1

**Verdict:** PASS. The full suite passes, no test is skipped, and the coverage check passes. Step 3 has two statements that are not quite accurate. They do not block the ticket under the verdict rule, but you may want them fixed (see "Inaccurate runbook statements" below).

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, printed nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 25 packages ok (Postgres was already up at 127.0.0.1:55432)
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-112 --check --list-tests` → exit 0

**Tests added:** commit `0fa66d3`, in `/home/user/Vein/src/server/cmd/vein-api/vein112_qa_acceptance_test.go`. They are in package main, next to the other runbook tests, and add no packages. No existing test checked these claims; the old env-template test only checks that each name appears somewhere in the Go source.
- `TestAC47QA112TheStage2StepsAreHumanAndLeaveTheDecisionsOpen`
- `TestAC47QA112TheStage2RunbookStatesWhatTheCodeDoes`
- `TestAC49QA112TheStage2LabelsAreTheApps`
- `TestAC47QA112TheEnvExamplesPlan9SettingsAreServesDefaults`

| AC | Tests | Result |
|---|---|---|
| AC-47 | `TestAC47QA112TheStage2StepsAreHumanAndLeaveTheDecisionsOpen/AC-47/six numbered steps, every one (human)` | pass |
| AC-47 | `.../AC-47/open question 2 is a decision, and pushing waits on it` (also checks the default "the hospital holds and pays" is not stated as the answer) | pass |
| AC-47 | `TestAC47QA112TheStage2RunbookStatesWhatTheCodeDoes/AC-47/*`: `VEIN_NOTIFY_INTERVAL` default 30s = `notify.Every`; "less than a day old" = `notify.MaxAge` 24h; `notify: round` and its `sent`/`unlinked`/`noChannel`/`failed` keys are in notify.go; `appURLFor` builds `https://<slug>.<base domain>`; `linePush` on/unset | pass |
| AC-47 | `TestAC47QA112TheEnvExamplesPlan9SettingsAreServesDefaults/AC-47/VEIN_NOTIFY_INTERVAL` and `/AC-47/VEIN_LINE_PUSH, off unless set` | pass |
| AC-49 | `TestAC49QA112TheStage2LabelsAreTheApps/AC-49/*`: Settings, Connect LINE, Link LINE, My account, Send me the daily digest, Download my data, People, Erase their data, each the same as the key in en.json | pass |
| AC-61 | `.../AC-61/open question 5 is a decision for who takes requests and for backups` | pass |
| AC-61 | `TestAC47QA112TheStage2RunbookStatesWhatTheCodeDoes/AC-61/*`: `VEIN_ANONYMISE_INTERVAL` default 1h = `pdpa.Every`, 0 turns it off, `pdpa.Lapse` = "1 year"; `person.data_exported`, `person.erased` and `people.manage` are in the code | pass |
| AC-61 | `TestAC47QA112TheEnvExamplesPlan9SettingsAreServesDefaults/AC-61/VEIN_ANONYMISE_INTERVAL` (default 1h; 500ms is refused, matching "at least 1s") | pass |

**What I checked by reading the code:**
- **(human) steps:** the intro and all 6 steps say (human). Each step touches LINE, a secret, the server or a person's data.
- **Open questions 2 and 5:** both are left as decisions.
  - Step 1 marks question 2 as a decision, and step 3 waits for it to be recorded.
  - Steps 5 and 6 mark question 5 as a decision.
  - The intro says the defaults are "recommendations, not answers".
- **No secrets:** the runbook contains no secret value, and `TestAC60QATheRunbookHoldsNoSecret` passes.
- **Step 2:** links are cleared only when the Login channel in use changes. When nothing is connected, the one in use is the server's env channel (`internal/httpapi/settings.go` connectLine). The audit event records only channel IDs.
- **Notices from before migration 0021:** they are never sent, because 0021 sets `push_state` to `'none'` by default.
- **Erase (`internal/pdpa/pdpa.go` Erase):**
  - deletes the person's password, sessions, LINE link, digest, roles and notices;
  - anonymises their name and staff ID;
  - records `person.erased`;
  - an erased person cannot be reactivated (`people.ErrErased`);
  - the anonymiser calls the same Erase for staff deactivated a year ago or more.
- **Export:** it needs `people.manage` at the person's home unit and records `person.data_exported` (`internal/httpapi/pdpa.go`).
- **Cross-references:** Credentials and Backup retention exist under "Before go live", and go-live step 7 is the LINE step.

**Inaccurate runbook statements (src/deploy/README.md, Stage 2 step 3; not blocking):**
1. "If the test notice does not arrive and the line counts it `failed`, LINE refused the token" is too narrow.
   - In `internal/line/messaging.go:109-114`, every 4xx except 408, 409 and 429 becomes `ErrPushRefused`, which `record` counts as `failed`.
   - So a 400 for a bad user ID also shows as `failed`, not only a 401 for a bad token. A user ID from a Messaging channel under a different provider (the case step 1 warns about) gives exactly that.
   - The token fix the runbook gives would not help in that case.
2. The same round's `failed` count also includes notices more than a day old, which the same paragraph says "count as `failed` in the first round".
   - In the first round after turning pushing on, a `failed` count therefore does not show that the test notice failed.
   - Also, an organisation with no channel connected counts its old notices as `noChannel`, not `failed`: `claim` settles no_channel before MaxAge.
3. Smaller gaps:
   - The journal line also has a `retrying` count, which LINE 429/5xx and network errors produce. The runbook does not say what the operator should do then.
   - "deletes … the reasons they wrote": the code clears the reasons on their listings but replaces the reasons on their trade decisions with `ErasedReason`, so those are overwritten, not deleted.

**Regressions:** None.
**Coverage check:** Check: PASS (AC-47 397 pass, AC-49 271 pass, AC-61 193 pass; skipped 0, fail 0)
**Line coverage:**
- cmd/vein-api 98.1%, audit 84.5%, auth 84.3%, datefmt 100%, db 90.5%, eligibility 96.1%, httpapi 86.9%
- line 85.5%, line/linetest 0.0%, names 100%, notice 54.8%, notify 90.0%, org 94.0%, pdpa 84.4%, people 90.9%
- rbac 75.0%, roster 83.5%, rosterexport 76.6%, rosterimport 90.1%, rules 92.6%, sheet 80.6%, shifttype 86.4%
- staffimport 100%, testdb 74.9%, track 95.2%, trade 80.6%

I did not touch the uncommitted change to `docs/ticket/VEIN-112-write-the-stage-2-pilot-runbook.md`. Nothing was pushed, and no external service was called.


## Feedback

### Round 1

QA verdict: PASS. `0fa66d3` adds `vein112_qa_acceptance_test.go`, which checks the Stage 2 steps are (human), the open questions stay open, the stated defaults and log keys are the code's, and the UI labels are the app's. QA listed three inaccurate statements in step 3, and the runbook review found 9 items. A runbook step that is wrong or unsafe if followed blocks this ticket, so 7 items block, 2 ride along.

**Blocking**
1. Review 1: the test push is not isolated. If staff linked LINE through the server's channel at go-live, turning pushing on sends them up to a day of real notices at once. Before step 3's edit, require the operator to confirm, with the Org Admin, that only the tester has a LINE link (or give a read-only way to count links per organisation), and stop until that holds.
2. Review 2: the test notice comes from "publishing a one-shift test roster" in the live organisation, with no clear unit and no cleanup. Name a test notice that touches no real member (the tester's own digest, if that is the simplest), or say exactly how to make and remove a test unit and roster for the tester alone.
3. Review 3: no check that vein-api came back after the restart. `VEIN_LINE_PUSH` takes exactly `on` or `off` and anything else stops serve; durations need a unit; `VEIN_NOTIFY_INTERVAL=0` makes pushing do nothing. Add `systemctl is-active` and what to read if it fails, and state the accepted values in the runbook and vein.env.example.
4. Review 4 with QA 1–3: the reading of the round counts is wrong. `failed` is final and covers any 4xx refusal except 408/409/429 (a bad token, or a user ID from another provider), five tries used, or older than a day; in the first round it also counts the day-old notices, so it does not show the test failed. `retrying` is LINE 429/5xx or the network. A failed notice is not resent after a fix. Say how to tell the test notice's outcome, what each count means, and to make a new test notice after a fix.
5. Review 6: the labels and the permission check for erasure are not the app's. Use "Switch off {{name}}", "Download this person's data" and the "I understand erasing cannot be undone" tick box from en.json, and say a refusal (403) means the caller does not cover all the person's roles, so ask an Org Admin.
6. Review 7 with QA 3: "deletes … the reasons they wrote" overclaims. Erase clears the reasons on their own listings and replaces their trade-decision reasons with "(erased)". A reason written when closing a trade request (`trade/request.go:361`, `trade/release.go:330`) is not touched. Say exactly what happens to each.
7. Review 8: the restore steps can push restored notices to erased people. Restore with vein-api stopped and `VEIN_LINE_PUSH` off, erase everyone on the step 5 record, start vein-api, wait for the anonymiser's round, then turn pushing back on. Say the step 5 record must list every manual erasure, because the anonymiser only repeats its own.

**Ride along**
- Review 5: start step 3 with "only once step 1's decision is recorded and step 2 is done"; give step 2's undo (Disconnect LINE in Settings, which clears every link unless the server's own channel is the same one).
- Review 9: say the anonymiser runs at start and then every interval, cannot be undone, and is paused with `VEIN_ANONYMISE_INTERVAL=0` and a restart.

For the story review: a decline reason written by a person who is later erased stays on the trade request (`trade_requests.reason`). Whether Erase must replace it as it does a decision's reason is a question for the story gate.

### Round 2 — verification

QA's round-1 verdict was PASS, and QA's file passes unchanged, so QA was not re-run. The orchestrator checked commit `1f69c5a`:
- `go test -race -count=1 ./cmd/vein-api` passed, with the runbook tests and QA's file; the developer's full Go run passed.
- The VEIN-112 coverage check passes.
- The developer ran the runbook's three read-only queries against the local test database in a read-only session; each runs, and a write in that session is refused.

For the story review:
- Stage 2's test push now waits on a read-only count showing only the tester has a LINE link, and uses a one-member test unit that stays, empty, afterwards (Vein cannot delete a unit).
- The read-only checks connect as the owner role, which bypasses row-level security.
- A restore after Stage 2 begins runs with pushing off until the recorded erasures are repeated.
- Q2 (LINE plan and cost) and Q5 (PDPA contact and backup retention) remain the hospital's decisions at those steps.
