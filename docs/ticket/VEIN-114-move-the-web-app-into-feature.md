---
id: VEIN-114
title: Move the web app into feature folders
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md (Task 1)
acs: []
deferred: []
depends_on: []
status: done
---

# VEIN-114 — Move the web app into feature folders

## Goal

Every web file sits in its feature folder, `components/ui` or `lib`, imported through the `@/` alias, with every check green and every test title unchanged.

## Acceptance criteria in scope

None — enabler for VEIN-115 and VEIN-131. A structure refactor: no AC changes status; every AC keeps the same passing tests, with the per-AC table equal to the baseline taken on main `d286317` (Go 9,126, Vitest 898, Playwright 46; 62 of 62 ACs pass).

## Design notes

- The plan's codemod and file map move the files, split the `src/api` modules by declaration and rewrite imports; it also edits tsconfig, vitest, eslint, `scripts/api-types.mjs`, the two Go tests that read the i18n files, and the READMEs.
- 13 features: `auth`, `home`, `account`, `shifts`, `approvals`, `roster`, `audit`, `setup`, `structure`, `people`, `roles`, `rules`, `settings`; ten tests that render two features move to `src/journeys/`; no feature `index.ts`.
- Risk: a large mechanical diff. Proof: typecheck, identical Vitest and Playwright titles, and the per-AC table equal to the baseline.
- Full steps and verified code: the plan, Task 1.

## Implementation

### Round 1

- **Commits:** `cd77c97` VEIN-114 refactor(web): move the app into feature folders
- **Files:** 126 files moved with `git mv` from `src/{api,screens,components,i18n,browser*}` into `src/features/<13 features>/`, `src/components/ui/`, `src/lib/` and `src/journeys/`; the eight `src/api` modules split into twelve features' `api.ts` and `lib/api/{types,keys,mutations,reference,veins,trades,permissions,files}.ts`; imports rewritten to `@/` in 26 `app/` route files and 8 `src/test` helpers; `tsconfig.json`, `vitest.config.mts`, `eslint.config.mjs`, `scripts/api-types.mjs`; the i18n path in `internal/httpapi/texts_test.go` and `cmd/vein-api/vein112_qa_acceptance_test.go`; `src/web/README.md`, `src/deploy/README.md`.
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0; `pnpm test:json` 898 passed, sorted titles and statuses identical to the baseline; `pnpm build` the same 25 static pages; `pnpm test:e2e` 46 passed, titles identical; `gofmt -l .` empty, `go vet ./...` exit 0, `go test -race -count=1 ./...` 9,126 passed, equal to the baseline per `gocmp.py`; `ac_coverage.py … --check` PASS, 62 of 62, every AC row equal to the baseline; no feature imports another, no `../` imports, `lib`/`ui`/`test` import no feature, no feature `index.ts`; moved tests changed only their imports; `git diff -M --stat`: 190 files, 132 renames, 14 added, 2 deleted, 42 modified.
- **Plan deviations:** 190 files against the plan's 189 (the two README edits); the codemod's delete-and-write turned into `git mv` plus content so git records the moves; README layout text written by the developer.
- **Not done:** the ESLint boundary rule (VEIN-115); stale `src/screens/` and `src/api/` paths in the `typescript-standards` and `frontend-design` skills (VEIN-131).

### Round 2

- **Commits:** `0938dcb` test(web): shots of the three confirm boxes and an invalid release reason; `906d615` refactor(web): one import per module; `487cca1` refactor(web): feature-owned query keys; clearer trade key names; `db56e24` refactor(web): shared reason limit, xlsx type and personal-data save; `882bbf9` refactor(web): link builders own the shift-list and roster queries; `4839626` refactor(web): one FieldError in components/ui; `b86b1af` refactor(web): one Confirm box in components/ui; `3eb8d65` refactor(web): TradePanel's fields use controlClass; `0b0565d` test(web): state shots without motion or hover (all prefixed `VEIN-114`)
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0; `pnpm test:json` 902 passed (all 898 baseline titles pass; 4 new, without AC ids: the Confirm box, FieldError, the link builders, and a journey from a roster notice into the roster); `pnpm build` 25 pages, CSS byte-identical; `pnpm test:e2e` 46 passed, titles identical; layout check `LAYOUT: OK`; `ac_coverage.py … --check` PASS, every AC row equal to the baseline (no count changed).
- **Feedback addressed:** `lib/api/veins.ts` has `veinListParams`, `openLink()`, `rosterParams`, `rosterLink()`, and the shifts and roster screens read their query through the same parameter maps (renaming one side no longer compiles); duplicate imports merged (21 plus 5 more found by a parser); `setupKey` and `roleKeys` moved into their features; `lib/api/limits.ts` `maxReason` and `xlsxType` replace six copies; `components/ui/Confirm.tsx` replaces three boxes; `components/ui/FieldError.tsx` replaces 23 paragraphs; `savePersonalData` and an unexported `exportZone`; `HomeScreen` uses `holds`; `tradeStaleMs` and `reloadedByTrade: readonly QueryKey[]`; `TradePanel` uses `outlineButton` and `controlClass`; `lib/i18n/index.test.ts` imports `'.'`.
- **Look changes** (before and after shots at 360 and 1280 px, 26 screens): only `rules-confirm` (the question 8 px above the buttons instead of 12, like the other two boxes) and `shift-detail-invalid` (a reason of only spaces shows the 2 px danger border). Every other screen identical, apart from known anti-aliasing noise at 1280 on `shifts-mine` and `shifts-unit`. State shots run with reduced motion and the pointer moved away (`0b0565d`).

### Round 3

- **Commits:** `6172efc` test(web): state shots set reduced motion before loading, disable animations, match names exactly; `43fc87f` fix: the Open-for-me link writes its tab as a VeinTab; a digest leads to Open for me; `c65d3b1` refactor(web): one lib/routes.ts for the routes features share; `383ac59` refactor(web): useTradeChange for the nine trade mutations; `927730b` refactor(web): one BadZone for the eleven bad-time-zone alerts; `4defc37` refactor(web): TradePanel's card uses cardClass and cardTitleClass; `68fc14d` test(web): the link test compares queries by name; one title per thing it pins; `a1e55c7` test(web): the rules form holds Yes to clearing while a change is sent (all prefixed `VEIN-114`)
- **Checks:** `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0; `pnpm test:json` 909 passed (all 898 baseline titles pass); `pnpm test:e2e` 46 passed; `pnpm shots` 52 shots, 52 of 52 pixel-identical to a build of `423dcba` (a second before run was identical, so no run-to-run noise); built HTML identical once build ids are masked, CSS byte-identical; `LAYOUT: OK`; `ac_coverage.py … --check` PASS, 62 of 62, every AC row equal to the baseline (`Tests read` 10069 → 10080, the 11 new tests carry no AC id); the two Go tests that read the i18n files pass.
- **New titles:** "a daily digest leads to the vein list with Open for me selected"; "a trade's change reloads every trade query, the listing views and the notices, whether it goes through or not"; "a time zone the browser cannot read is said in place of what needs it, as the field error alert, in Thai and English"; "the question before clearing a value the unit locked holds Yes while a change is sent, and still takes No". Round 2's link test split into "the routes features share are each exactly this path and query, with the values escaped" and "the routes features share write each value under the name its screen reads it by".
- **Feedback addressed:** `openShiftsLink` writes its tab as a `VeinTab` and `journeys/DigestNotice.test.tsx` follows a `digest.daily` notice into the vein list with "Open for me" selected; renaming either side or the `VeinTab` value now fails typecheck and the journey (scratch renames, reverted). `lib/routes.ts` holds the eight shared routes and maps and imports nothing; `approvalsPath` replaces the hand-written `/approvals` in `DecisionScreen`, `VacancyScreen` and home; `decisionLink` stays in `approvals/api.ts` (one user); URLs checked identical against the old builders before the move. `useTradeChange` in all nine trade mutations, same keys in the same order. `BadZone` replaces the 11 alerts; `roster.badZone` → `app.badZone` with the same text in both languages. `TradePanel` uses `cardClass`/`cardTitleClass` (same strings). Shots: reduced motion before `goto`, `animations: 'disabled'`, `exact: true` on every string name.
- **Plan deviations:** `VeinTab` moved into `lib/routes.ts` so it imports nothing; the query type is keyed by parameter name, not position (a reorder compiles, a rename fails); the rules test holds Yes during a save, since pressing Yes closes the question before a clear starts; two tests beyond the list (`BadZone`, `useTradeChange`'s reloads); the README's `src/lib` row names `routes.ts` and `limits.ts`; `src/lib/routes.test.ts` is `git mv`'d from `lib/api/veins.test.ts`.
- **Not done:** none; the follow-ups outside this refactor stay recorded below.

## QA

### Round 1 — PASS

- **Commands:** `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0; `pnpm test:json` 898 passed, 0 skipped; `pnpm build` 25 pages; `pnpm test:e2e` 46 passed; a base build of `c436fb4` in a scratch worktree; `gofmt -l .` empty, `go vet ./...` exit 0, `go test -count=1 -json ./...` 9,126 pass, `-race -cover` all 25 packages ok; the three Go tests that read the i18n files pass; `ac_coverage.py … --check` PASS for the story (62 of 62) and the ticket.
- **Tests added:** none (only import lines changed, so every behaviour keeps its proof).

| Check | Result |
|---|---|
| Story AC table equal to the baseline, row for row (62 of 62; `Tests read: 10069` both) | pass |
| Vitest titles and statuses equal (898 = 898; each of 64 files holds the same titles) | pass |
| Playwright titles and statuses equal (46 = 46) | pass |
| Go equal to the baseline (9,126; only random host slugs in 9 subtest names differ) | pass |

- **Built output against `c436fb4`:** the same 121 HTML/RSC files, CSS and fonts byte-identical; HTML identical after normalising build and chunk ids except `/shifts` and `/shifts/detail`, which load one page chunk instead of two; JS string literals identical but one minified export name; five property names new where `adminKeys`/`tradeKeys` are now read across modules; 38 → 36 chunks, less code duplicated across chunks. Bundling only.
- **Layout script** (`scratchpad/qa114/tools/layout-check.cjs`): no feature imports another; `components/ui`, `lib`, `test` import no feature or journey; no feature `index.ts`; no `../` imports in `src` or `app`; all 26 `app/` files thin and rendering their B1 screen. It caught 5 of 5 planted violations.
- **Split modules:** each of 162 declarations of the old `src/api` modules exists exactly once where the plan puts it, byte-identical; all 292 named imports of the 69 old importers and all 2,058 imports of moved files resolve to the new home; no value-import cycles.
- **Tests changed only in imports:** 158 of 158 files identical with import lines removed; `en.json`, `th.json`, `schema.ts` byte-identical.
- **Notes:** `lib/i18n/index.test.ts` imports `'./'` where it had `'.'`; plan B2's per-folder test count table is off by one for roster and lib (the code matches the file map); old paths remain only in the two skills (VEIN-131).

### Round 2 — PASS

- **Commands:** `pnpm format:check`, `lint`, `typecheck`, `check:api` exit 0; `pnpm test:json` 904 passed, 0 skipped; `pnpm build` 25 pages; `pnpm test:e2e` 46 passed; `pnpm shots` 52 shots at HEAD and on a build of `0938dcb`; `LAYOUT: OK`; `ac_coverage.py … --check` PASS (story 62 of 62; ticket 0 ACs); `go test -race -count=1 -cover ./...` 9,126 pass.
- **Tests added:** commit `05bc83b`: `lib/api/files.qa.test.ts` (the saved JSON's indentation, name and Bangkok day) and `components/ui/FieldError.qa.test.tsx` (the exact markup the screens wrote by hand); both breaks, dropping `text-danger` and the two-space indentation, passed the whole suite before.

| Check | Result |
|---|---|
| All 898 baseline Vitest titles pass; 6 new titles, none with an AC id; Playwright 46 = 46 | pass |
| Per-AC table equal to the baseline, 62 of 62 (with the baseline and a live Go run) | pass |
| Layout and shared files: `Confirm`, `FieldError`, `limits.ts`, `files.ts`, `veins.ts` carry no feature knowledge | pass |
| Confirm keeps focus-on-open and both answers in roles, settings and rules (mutations caught) | pass |
| FieldError: the old `<p>` restored in all 27 places equals `0938dcb`; every DOM state of the suite identical apart from TradePanel (`controlClass`), one RuleForm test (wrapper) and clock times; changing `role="alert"` fails 32 tests | pass |
| Link builders: URLs byte-identical; a renamed parameter fails typecheck on every side; query keys, staleTime, gcTime and every invalidation identical for all 898 tests | pass |
| Looks: all 48 other shots byte-identical; `rules-confirm` 4 rows shorter, `shift-detail-invalid` 2 rows taller (the border); built HTML and CSS identical | pass |
| Shots spec: the screen list and per-screen loop unchanged; reduced motion only in state shots | pass |

- **Notes:** Confirm's `busy` holding yes is pinned only by `Confirm.test.tsx` (no rules test checks it); `rosterLink` sits in a module named for shifts; home links to other screens by plain path where no query parameter is involved.

### Round 3 — PASS

- **Commands:** `pnpm install --frozen-lockfile`, `format:check`, `lint`, `typecheck`, `check:api` exit 0; `pnpm test:json` 909 passed, 921 with QA's tests, none skipped; `pnpm build` 25 pages; `pnpm test:e2e` 46 passed; `pnpm shots` 52 passed (three runs at HEAD, one on a build of `423dcba` with HEAD's spec); `gofmt -l .` empty, `go vet ./...` exit 0; the three Go tests that read the i18n files pass; `go test -count=1 -json ./...` 9,126 passed, equal to the baseline once 14 random host names in subtest titles are masked; CI's two Go steps (`-race -cover` without the install tests, 9,099; the install tests as root, 27) exit 0; `ac_coverage.py` the CI way (113 done tickets), for the story, and for VEIN-114, all `--check` PASS.
- **Tests added:** commit `2f22c71`: `features/shifts/api.qa.test.ts` (5) and `features/approvals/api.qa.test.ts` (4), one per trade hook, each run once accepted and once refused with `already_decided`, pinning the request and the reloads (trades, veins, notifications, in that order); `features/shifts/VeinListZone.qa.test.tsx` (3), the exact bad-zone alert in each vein-list tab in Thai and English. Before them, dropping the listing and notice reloads from eight of the nine hooks, or removing the Mine/unit or Open for me alert, left all 909 tests green. All 12 pass on `423dcba` too; none carries an AC id.

| Check | Result |
|---|---|
| All 898 baseline Vitest titles pass; Playwright 46 = 46; 23 new titles since the baseline, none with an AC id | pass |
| Per-AC table equal to the baseline, 62 of 62 (`Tests read` 10069 → 10092) | pass |
| Go 9,126 equal to the baseline; i18n tests pass | pass |
| Shared routes byte-identical to `423dcba`'s builders over 726 inputs (escaping, Thai, emoji, empty); 25 call sites unchanged but the two hand-written `/approvals` | pass |
| Nine trade mutations: same call, keys and reloads; a trace of the 903 common tests shows identical query keys, invalidations and page states | pass |
| `BadZone` matches the 11 old alerts one for one; `app.badZone` byte-equal to the old `roster.badZone` in both files, the rest of each file unchanged | pass |
| TradePanel classes identical; 58 rendered states equal | pass |
| Shots: all 52 base shots byte-identical to at least one HEAD run; built HTML identical with build ids masked, CSS and fonts byte-identical | pass |
| Mutations: 7 one-sided `VeinTab` renames each fail typecheck, the journey or both; dropping or reordering any reload fails a test; RuleForm's Confirm without `busy` fails the new rules test | pass |
| Layout rules (2 of 2 planted violations caught); `lib/routes.ts` imports nothing | pass |

- **Notes:** the shots have small run-to-run noise after all (`shifts-mine`, `shifts-unit`, `people` at 1280 px: 12 to 21 pixels, colour off by at most 2), so each single run matched the base on 50 or 51 of 52; git records `lib/routes.test.ts` as added and `lib/api/veins.test.ts` as deleted, not a rename (history only); the README's `components/ui` row omits `BadZone`, `Confirm` and `FieldError`.

## Feedback

### Round 3 — 2026-10-15

- **Blocking:** none. QA PASS; the review confirmed round 2's blocking finding closed for the links the web app builds (a one-sided `VeinTab` or vein-list parameter rename fails typecheck and the digest journey).
- **Decision (orchestrator, under the product owner's escalation rule):** done. The non-blocking findings below are behaviour-free and carried forward.
- **Carried to VEIN-115** (review):
  1. `lib/routes.ts:1`: the header claims every screen reads its query through the map its builders write, but `veinLink` and `reassignLink` write `id` as a literal their screens read as a literal (as the server does in LINE messages). Narrow the comment to `veinListParams` and `rosterParams` and say the `id` literal is pinned by tests on each side only.
  2. `lib/api/keys.ts:48`: `reloadedByTrade` now has one reader, `useTradeChange`; move it into `lib/api/trades.ts` unexported so a feature cannot bypass the hook, and drop the then-unused `QueryKey` import from `keys.ts`.
  3. `src/web/README.md:57`: the `components/ui` row should name `FieldError`, `BadZone` and `Confirm`.
- **Follow-ups, outside this ticket** (review, not raised as findings): `components/ui/SessionGate.tsx:26` hand-writes `/sign-in?next=` and `Frame.tsx:21` names `/admin` and `/roster`, the kind of route `lib/routes.ts` now holds; the server writes `/shifts?tab=open` and `/shifts/detail?id=` into LINE messages (`internal/notify/text.go:126,132`) and no check ties them to the web routes. Recorded for VEIN-131's review of the layout.

### Round 2 — 2026-10-15

- **Blocking:**
  1. `lib/api/veins.ts:66`: `openLink` writes the tab value as a bare string, so renaming a `VeinTab` value breaks the digest link with every suite green (round 2's headline guarantee has a gap). Type it as `VeinTab` and add a journey: a `digest.daily` notice's link opens `VeinListScreen` with the "Open for me" tab selected. (review)
- **Applied in round 3** (non-blocking; shared code, no behaviour change; review, QA):
  - One `lib/routes.ts` for the routes and parameter maps features share (`veinLink`, `dayLink`, `openShiftsLink` renamed from `openLink`, `rosterLink`, `rosterParams`, `veinListParams`, `reassignLink`, `approvalsPath`), replacing the hand-written `/approvals` in `DecisionScreen.tsx:117` and `VacancyScreen.tsx:70`.
  - `useTradeChange` in `lib/api/trades.ts` for the nine mutations that pass `tradeKeys.all` with `reloadedByTrade`.
  - `components/ui/BadZone.tsx` for the 11 identical bad-time-zone alerts, with the key moved from `roster.badZone` to `app.badZone` in both languages (the Go tests that read the i18n files must pass).
  - `TradePanel.tsx:149,151`: `cardClass` and `cardTitleClass` instead of copies (no look change).
  - `veins.test.ts`: compare queries by name, and name the test for what it pins.
  - Shots: reduced motion before `goto`, `animations: 'disabled'`, `exact: true` on short button names.
  - A rules test that Yes is held while clearing (QA note).
- **Follow-ups, outside this refactor** (behaviour changes, recorded for a later UI ticket): Settings' disconnect confirm does not hold Yes while another settings request is in flight (it did not before either); Roles does not return focus to the row's Remove button after No, and its Yes/No labels are bare; Reassign's "choose a person" error is not linked to its fieldset and a failed submit does not move focus. (review)

### Round 1 — 2026-10-15

- **Blocking:** none. QA PASS; the review found no correctness risk.
- **Applied in round 2** (non-blocking, but the product owner asked for features to use common components without coupling; review):
  1. `home/api.ts:30,51`: `home` hand-builds `/shifts?tab=open` and `/roster?unit=…&month=…`, which belong to other features; renaming those query parameters would break notice links with every suite green. Add lib link builders (`rosterLink`, an open-tab vein link) beside `veinLink`/`dayLink` and use them.
  2. 21 files import one module on two lines (`@/lib/api/types` in 17, `@/lib/api/reference` in 3, `./api` in `people/PersonData.tsx`): merge each pair. The only defect this move introduced.
  3. `lib/api/keys.ts`: `adminKeys.setup`, `.roles`, `.assignments` have one consuming feature each; move them into `setup/api.ts` and `roles/api.ts` with the same key values.
  4. The 500-character reason limit is copied in `DecisionScreen.tsx:27`, `ReassignScreen.tsx:25`, `TradePanel.tsx:28`, and the xlsx MIME type in three files: `lib/api/limits.ts` (`maxReason`) and an `xlsxType` in `lib/api/files.ts`.
  5. `SelfConfirm` (`RolesScreen.tsx:177`), `DisconnectConfirm` (`SettingsScreen.tsx:342`), `ClearConfirm` (`RuleForm.tsx:396`): one `components/ui/Confirm.tsx`; this changes how two boxes look, so before and after screenshots.
  6. `<p role="alert" className="font-medium text-danger">` appears 23 times across six features: promote `RuleForm`'s `FieldError` to `components/ui/FieldError.tsx`.
  7. `lib/api/files.ts`: un-export the unused `exportZone`; one `savePersonalData(data)` for the two identical saves in `AccountScreen.tsx` and `PersonData.tsx`.
  8. `HomeScreen.tsx:32`: use `holds(session, 'org.manage')`.
  9. `lib/api/keys.ts`: rename `listed`/`changed` to `tradeStaleMs`/`reloadedByTrade` and make the array `readonly QueryKey[]`.
  10. `TradePanel.tsx:23`: rename `button`/`input`; use `controlClass` for the input (screenshots: it changes an invalid or disabled field's look).
  - QA: `lib/i18n/index.test.ts` back to `'.'`.
