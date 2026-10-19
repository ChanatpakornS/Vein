# Vein Improvements Plan 2 — Security Hardening Implementation Plan

> **For agentic workers:** implement this plan through the delivery workflow in `.claude/skills/implement/SKILL.md` (the `implement` skill in Claude Code). Each task below becomes one `VEIN-NNN` ticket in `docs/ticket/`, in order, after Plan 1's last ticket; the orchestrator assigns the ids. Steps use checkbox (`- [ ]`) syntax for tracking.

**Story:** [`docs/stories/2026-10-18-security-hardening.md`](../stories/2026-10-18-security-hardening.md),
AC-68 to AC-71. **Roadmap:** [`2026-10-18-improvements-roadmap.md`](2026-10-18-improvements-roadmap.md), row 2.
**Background:** the M1 design review's "Security, low" and Ops follow-ups
([`2026-10-03-vein-m1-design-review.md`](../stories/2026-10-03-vein-m1-design-review.md)):
the LINE nonce and `iss`/`exp` checks VEIN-024 deferred, the `__Host-`
prefix VEIN-022 left out, the argument VEIN-011's `migrate` echoes; and
the interim gate review's R5, lockout per person only.

> **Re-check 2026-10-19** (system designer, against `0571391`, Plan 1 done:
> VEIN-132 to VEIN-139). The design, its decisions D1–D12 and the five
> tasks' scope are unchanged; the plan was moved onto Plan 1's code:
> 1. **`create-org -time-zone`** (VEIN-137, default `org.DefaultTimeZone`,
>    `Asia/Bangkok`): Task 1's `parseCreateOrg` reads it through
>    `parseFlags` with that default, so the flag list in its errors ends
>    "-track, -rank and -time-zone"; `TestAC71CreateOrgReadsItsFlagsInEveryForm`
>    reads `--time-zone=Asia/Tokyo` and checks the defaults; the
>    `createorg.go` hunk is rebased on VEIN-137's file, and Step 2's quoted
>    output is the re-check's.
> 2. **CI:** VEIN-132 already checks each story on its own tickets
>    (`coverage done|all <story> || status=1`), so Task 5's `done_tickets`
>    rewrite of the step is gone, and open question 6 is resolved. Task 1
>    (new Step 5) adds `coverage done docs/stories/2026-10-18-security-hardening.md || status=1`,
>    which `TestVEIN132EveryDoneTicketsStoryHasACoverageLine` needs once
>    Task 1's ticket is done, and has the VEIN-132 scratch-repository tests
>    keep only M1's and data safety's lines (`scratchStepScript`), since
>    the new line fails five of their subtests. Task 5's Step 5 switches
>    the line to `all`, pinned by `TestVEIN144…` as `TestVEIN139…` pins
>    data safety's (the test names assume Tasks 1 to 5 are VEIN-140 to
>    VEIN-144). `src/deploy/README.md` (CI, item 5) already describes both
>    forms, so Task 5 no longer changes it.
> 3. **`src/server/README.md`:** Task 3's settings rows are rebased on
>    Plan 1's `VEIN_ANONYMISE_INTERVAL` row (context lines only).
> 4. **Conventions, Read first, File structure, Verification:** the base
>    commit, what `TestVEIN069…` and the VEIN-132 tests pin, the files above.
>
> Every other block applies unchanged. Plan 1 left `internal/line`,
> `api.go`, `routes.go` and the cookie code alone; its migrations
> 0023–0028 need nothing from this plan, which adds none; its hourly
> deletion of expired `line_link_requests` (0028) needs nothing from the
> nonce, which is derived, not stored.

**Goal:** close M1's four small security gaps without changing how staff
sign in day to day. After this plan:
- once a client address has had 100 failed sign-ins (the setting
  `VEIN_SIGNIN_ADDRESS_LIMIT`) within 15 minutes (`VEIN_SIGNIN_ADDRESS_WINDOW`),
  across any staff IDs, every sign-in from it answers 429 `locked` with
  `until`, the end of the window, whether or not the staff ID exists; each
  person's own lock (10 wrong secrets, 15 minutes) works as before (AC-68);
- the LINE callback links a person only with an ID token that carries the
  nonce Vein issued for that link request, was issued by
  `https://access.line.me` for the organisation's LOGIN channel and has not
  expired; any other is refused, nothing is linked, and the request cannot
  be retried (AC-69);
- over HTTPS the session cookie is `__Host-vein_session`, `Secure`,
  `HttpOnly`, `Path=/`, no `Domain`; over plain HTTP on `localhost` it is
  `vein_dev_session`; a `vein_session` cookie is not honoured, so everyone
  signs in once (AC-70);
- every `vein-api` command refuses an argument or flag it does not expect
  by the command and the argument's position, never its value (AC-71);
- CI's AC coverage step checks this story whole (the roadmap's rule for a
  plan's last ticket).

**Architecture:**
- **The client address (AC-68) is the TCP peer, `r.RemoteAddr`.**
  `X-Forwarded-For` is read only when that peer is one of the trusted
  proxies, `VEIN_TRUSTED_PROXIES` (IP addresses or CIDR prefixes; **none
  by default**). Then the header is read right to left, skipping trusted
  proxies; the first hop that is not one is the client. A malformed hop
  stops the walk at the last trusted hop; a header of trusted hops only
  gives its left-most. Today `vein-api` terminates TLS itself
  (`src/deploy`, no proxy in front), so the default never reads the
  header, and no client can choose the address it counts under. A proxy
  added later must append the client's address to `X-Forwarded-For` and
  be listed, or every sign-in counts under the proxy's address; the
  settings table and `src/deploy/README.md` say so.
- **What counts, under which key:** a sign-in refused as
  `invalid_credentials` or `locked` on either sign-in route
  (`POST /api/v1/session`, `POST /api/v1/session/code`). An IPv4 address
  is its own key; an IPv6 address counts under its `/64`, the block one
  host usually holds; an IPv4-mapped IPv6 address counts as the IPv4
  address. The window is fixed: it starts at the address's first failure
  and ends `window` later, whatever comes after. A success does not reset
  the count; a refused attempt is not counted.
- **A ward behind one NAT address:** the default, 100 failures in 15
  minutes, lets ten people each reach their own lock in one window before
  the address is refused, and cuts a spray from unlimited to 400 guesses
  an hour per address. The operator raises it for a large NAT; the
  attempt that reaches the limit logs one warning naming the address.
- **New package `internal/addrlimit`** (standard library only): `Limiter`
  (counts per key in memory, at most 100,000 keys; when full it drops
  ended windows, and if every window is live it does not count a new key,
  so memory stays bounded and each person's lock still holds),
  `ClientAddr`, `ParseTrusted`.
- **`internal/httpapi`:** the two sign-in routes are `limited`. `serve`
  checks the address **after** the organisation is found (an unknown host
  still answers 404) and **before** the body is read or a connection is
  taken, answering with the person-lock error (`auth.LockedError`), so
  the answer cannot depend on the staff ID. The handlers count a refusal
  through `call.signInFailed`, which keeps the transaction (the person's
  count, AC-09) as before.
- **LINE (AC-69):** the nonce is derived from the link request's state:
  `line.Nonce(state) = base64url(SHA-256("vein-line-nonce:" + state))`.
  The state is 32 random bytes, works once, and only for the session that
  consented, so the nonce needs **no new column and no migration** (Plan 1
  adds one; two plans adding migrations in parallel would collide). It
  goes in the consent screen's address and to LINE's verify endpoint, and
  `LoginClient.UserID` then checks, itself, `iss`, `aud` (the channel the
  request used: the organisation's own LOGIN channel when it has one),
  `exp` against `LoginClient.Now`, and `nonce`. `line.Claim` already
  deletes the request before LINE is called, so a refused answer cannot
  be retried.
- **Cookie (AC-70):** `server.sessionCookie()` returns
  `__Host-vein_session` when `SecureCookies` is on (off `localhost`) and
  `vein_dev_session` otherwise; reading, setting and clearing all use it.
  Clearing sends the same attributes, without which a browser ignores it.
- **Commands (AC-71):** `run`'s errors and a new flag parser for
  `create-org` (`parseFlags`, replacing package `flag`) name the command
  and a 1-based position counted from the first word after `vein-api`.
  `shown()`, which quoted "plain" values, goes.
- **No web change:** the web already shows a 429 `locked` answer as "Too
  many wrong tries. Try again after {{time}}." and never reads the cookie.
  No `openapi.json` change: both sign-in routes already document 429.

**Tech stack:** Go 1.25 standard library (`net/netip`, `crypto/sha256`,
`sync`). **No package is added**: `go.mod`, `go.sum`, `package.json` and
`pnpm-lock.yaml` do not change. **No migration.**

**Read first:**
- The story; the roadmap's rules; the design review's "Security, low" and
  Ops follow-ups; `src/server/README.md` (Settings, Settings in a YAML
  file, Logging).
- `src/server/internal/httpapi/api.go` (`Deps`, `newServer`, `serve`,
  `setSession`, `clearSession`) and `routes.go` (`signIn`,
  `signInWithCode`, `isSignInRefusal`).
- `src/server/internal/auth` (`MaxFailedAttempts`, `LockoutDuration`,
  `LockedError`) and how `httpapi` answers it (429 `locked`, `until`).
- `src/server/internal/line/login.go`, `store.go`, and
  `src/server/internal/httpapi/line.go`.
- `src/server/cmd/vein-api/main.go` (`run`, `serverDeps`, `loadConfig`),
  `createorg.go`.
- `src/server/internal/logging` (`Warn`, the shared keys).
- `src/deploy/README.md` (HTTPS), `src/deploy/vein.env.example`.
- `.github/workflows/ci.yml` (the coverage step, its `coverage` function)
  and `src/server/cmd/vein-api/vein069_qa_acceptance_test.go`,
  `vein132_*_test.go` and `sign_ins_test.go` (`TestVEIN139…`), which pin
  parts of it.

**Conventions:**
- Run Go commands in `src/server`. The `httpapi` and `cmd/vein-api` tests
  need the compose PostgreSQL that `src/server/README.md` describes.
- A test that proves an AC carries `AC-68`, `AC-69`, `AC-70` or `AC-71` in
  its name, as M1's tests do. Tests M1 already had keep their names and
  only change what they expect.
- `go-standards` applies to every `.go` file (the hook injects it). Every
  log line goes through `internal/logging`; none carries a staff ID, a
  password, a code, a token or a claim.
- `TestVEIN069…` constrains `ci.yml`: the check job keeps the substrings
  `ac_coverage.py --story "$story"`, `--check`, `test-results/go.json`,
  `src/web/test-results/vitest.json` and
  `src/web/test-results/playwright.json`; every call of the step's
  `coverage` function has the shape
  `coverage done|all docs/stories/<file>.md || status=1` and names a story
  that exists, M1's among them; `|| status=$?` appears exactly once in the
  job (the Go step's); no `|| true`, `set +e` or `continue-on-error`.
  `TestVEIN132EveryDoneTicketsStoryHasACoverageLine` wants a line for every
  story with a done ticket, and the other `TestVEIN132…` tests run the
  step in a scratch repository.
- New files are given in full; changed files as diffs that apply with
  `git apply` from the repository root, task after task, on `0571391`
  (Plan 1 done, VEIN-132 to VEIN-139). They were first written on
  `1cdd2a3`; the re-check of 2026-10-19 moved them onto Plan 1's code.
- Commit after every task; the subject starts with the ticket id.

**Branch:** the roadmap's branch, which the session assigns. Never
`main`.

**Re-check before Task 1** (done 2026-10-19; see the note at the top).
Plan 1 (data safety) lands first, on the same branch. Before Task 1, the
system designer re-checks this plan against the code:
- **CI's coverage step must already pass M1's run only M1's tickets.**
  Today it passes every done ticket's id, and `ac_coverage.py` stops with
  exit 2 on a ticket of another story, so the first done ticket of Plan 1
  fails CI (open question 6). If Plan 1 has not changed that, stop and
  raise it before Task 1: this plan's tickets would fail CI the same way.
- Plan 1 may touch files this plan changes: `cmd/vein-api/main.go`
  (imports, `serverDeps`), `src/server/README.md` (the settings table,
  the layout table), `config.example.yaml`, `vein.env.example`,
  `internal/line/store.go` (the sweep of expired link requests) and
  `ci.yml`. Where a hunk does not apply, apply it by hand: every hunk
  here is independent of Plan 1's.
- In `ci.yml`, keep the form Plan 1 gave the step and add only this
  story's line (`done` in Task 1, Step 5; `all` in Task 5, Step 5).

**Verification:** every code block was written and run in a throwaway
copy of `1cdd2a3` (Go 1.25.14, PostgreSQL 17 from `compose.yaml`), then
replayed task by task in a second fresh copy from per-task patches:
- **Red:** each task's tests, put on the tree first, fail as its Step 2
  shows (quoted from the replay, shortened).
- **Green:** after each task, `gofmt -l .` prints nothing, `go vet ./...`
  passes, and `go test -count=1` passes on the task's packages: Task 1
  `cmd/vein-api` (but for `TestAC60QA068…`, which needs a `.git` the
  first replay copy lacked, and which passes after Task 5 with one);
  Task 2 `internal/addrlimit`; Task 3 `internal/addrlimit`,
  `internal/httpapi`, `cmd/vein-api`; Task 4 `internal/line`,
  `internal/httpapi`; Task 5 `internal/httpapi`, `cmd/vein-api` (with
  `TestVEIN069…`).
- **Whole module after Task 5:** `go test -race -count=1 ./...` passes:
  28 packages, 9,240 tests passed, 12 skipped (the backup, restore and
  roles tests, which skip here without PostgreSQL 17's client tools and
  run in CI). 100 passing tests and subtests name AC-68 to AC-71.
- **The plan itself:** every block of this document, extracted and applied
  in order (diffs with `git apply`, new files written) to a fresh copy of
  `1cdd2a3`, gives a tree byte-identical to the first copy.
- **CI's step, run as bash** (its `run:` block extracted from `ci.yml`) in
  a scratch root with the repository's 131 real tickets, five stand-ins
  for this plan's tickets (four done, one in QA), the real `go test -json`
  results above (the 12 environment skips removed, as CI runs them) and
  synthetic web results for AC-01 to AC-62: **today's step exits 2**
  (`ac_coverage: no ticket for this story with id VEIN-901, VEIN-902,
  VEIN-903, VEIN-904`); Task 5's step exits 0, M1 `pass 62` and this
  story `pass 4`, both `Check: PASS`; with AC-69's tests removed it exits
  1 (`Check: FAIL (missing: AC-69)`). Without the stand-ins, the old and
  new selections pick the same 114 M1 tickets.
- **Re-check 2026-10-19, on a copy of `0571391`** (Go 1.25, PostgreSQL
  17): every block of this document, applied in order, applies cleanly;
  replayed task by task, each task's tests fail first (Step 2s; Task 1's
  new Step 5 fails the five VEIN-132 subtests it quotes, Task 5's
  `TestVEIN144…` fails until the line changes) and pass after its code,
  with `gofmt -l .` empty and `go vet ./...` clean, on the packages above
  (Task 1's `cmd/vein-api` whole, `TestAC60QA068…` included). After Task
  5, `go test -race -count=1 ./...` passes, and `go test -json ./...`
  gives 28 packages, 10,210 tests passed, none failed or skipped (the
  PostgreSQL 17 client tools were there); 100 passing tests and subtests
  name AC-68 to AC-71. With stand-in tickets VEIN-140 to VEIN-144,
  `ac_coverage.py --story docs/stories/2026-10-18-security-hardening.md --check`
  gives `pass 4`, `Check: PASS`. CI's step run as bash in the copy: the
  `all` line passes the whole story; the `done` line with only VEIN-140
  done passes (`Scope: tickets VEIN-140`); with none done it fails
  (`::error::no done ticket of …`), as data safety's did between
  VEIN-132's commit and its `done`.
- **Unverified:** a real LINE Login (the stand-ins answer as LINE's
  documentation says, the nonce on the verify endpoint included); a real
  browser keeping, sending and clearing `__Host-vein_session` (the tests
  read `Set-Cookie` headers); a real reverse proxy in front of `vein-api`;
  the GitHub Actions run itself; M1's coverage with real web results.

## Decisions

The recommended answers the design assumes; the design gate confirms or
changes them (open questions 1 to 7).

| # | Question | Decision | Why |
|---|---|---|---|
| D1 | What is the client address? | **`r.RemoteAddr`**, unless that peer is in `VEIN_TRUSTED_PROXIES`; then the right-most `X-Forwarded-For` hop that is not a trusted proxy. **None trusted by default.** | `X-Forwarded-For` is whatever the client wrote, unless a proxy you run appended it. `vein-api` serves HTTPS itself today, so trusting the header by default would let a sprayer pick a new address per guess. Rejected: the left-most hop (client-chosen); `Forwarded` (RFC 7239; no proxy Vein is likely to sit behind needs it, and one header is enough to get right). |
| D2 | What counts, keyed how? | **Refused sign-ins** (`invalid_credentials`, `locked`) on both sign-in routes, per **IPv4 address** or **IPv6 `/64`**. A success does not reset; an attempt the address limit refuses is not counted. | A spray is many staff IDs, one address. An IPv6 host usually holds a whole `/64` and could rotate through it. A reset on success would let a sprayer who knows one password go on. |
| D3 | Which window? | **Fixed**, from the address's first failure, `window` long. | One `until` the answer can give and the log can name; no sliding bookkeeping. |
| D4 | Defaults and ranges | **100 failures in 15 minutes**; a whole number ≥ 1, a duration from `1m` to `24h`; YAML keys `vein.signin.address_limit`, `vein.signin.address_window`, `vein.trusted_proxies` (a list). | Ten people of one ward can each reach their own lock in a window first; a spray drops to 400 guesses an hour per address. The bounds refuse a typo (`15` without a unit, `30s`). |
| D5 | The refused answer | **429 `locked` with `until`**, the person-lock answer, given after the organisation is found and before the body is read or the database touched. | One answer whether or not the staff ID exists (AC-68); the web already words it ("Too many wrong tries. Try again after …"); a refused address costs no connection. |
| D6 | Where are the counts kept? | **In the server's memory**, one `Limiter` per server, at most 100,000 addresses; when full, ended windows are dropped, and if all are live a new address is not counted. | Vein runs as one `vein-api` (`src/deploy`). No migration (Plan 1 adds one), no write per failure. A restart clears the counts, which is acceptable for a 15-minute window. Rejected: a database table (a write per failed sign-in, a sweep, a migration). |
| D7 | What is logged? | **One `WARN` when an address reaches the limit**, with `route`, `client_addr` and `until`; never the staff ID or the password. | The operator sees a spray, or a NAT that needs a higher limit (open question 4). |
| D8 | Where does the LINE nonce live? | **Derived from the state**: `line.Nonce(state)`; the request stores nothing new. | The state is random, single-use and bound to the consenting session, which is what the nonce must be; no column, no migration (open question 2). |
| D9 | Who checks the ID token? | **Vein, after LINE's verify endpoint**: `iss == https://access.line.me`, `aud ==` the channel the request used, `exp` after `LoginClient.Now()`, `nonce ==` the request's; the error says which check failed and quotes no claim. The nonce also goes to LINE's verify endpoint, which checks it too. | AC-69 asks for each check; doing them locally means a stand-in, or a change at LINE, cannot skip one. |
| D10 | Cookie names | **`__Host-vein_session`** when cookies are `Secure` (off `localhost`); **`vein_dev_session`** otherwise. Only the name the server sets is read. | Browsers refuse a `__Host-` cookie without `Secure`, and not every browser keeps a `Secure` cookie on `http://localhost`. Reading `vein_session` too would keep a cookie AC-70 says must not be honoured (open question 3). |
| D11 | How do command errors name an argument? | **`<command>: argument <n> <why>`**, `n` counted from 1 for the first word after `vein-api`; `create-org` reads its flags with `parseFlags`, not package `flag`. | Package `flag`'s errors quote the flag (`flag provided but not defined: -postgres://…`), so M1 replaced them with one fixed text that cannot say which word is wrong; `run`'s `shown()` quoted any "plain" word, which can still be a password. |
| D12 | CI | **M1's run selects M1's own done tickets; this story is checked whole.** | `ac_coverage.py` refuses another story's ticket (exit 2). When Task 5 lands every AC of this story has its tests, so the whole-story check is the strict one. |

## File structure

| File | Task | Change |
|---|---|---|
| `src/server/cmd/vein-api/args.go` | 1 | new: `unexpectedArg`, `parseFlags`, `flagList` |
| `src/server/cmd/vein-api/args_test.go` | 1 | new: `TestAC71…` |
| `src/server/cmd/vein-api/main.go` | 1, 3 | `run` refuses by position, `shown` goes (1); `signInLimit`, `trustedProxies` in `serverDeps` (3) |
| `src/server/cmd/vein-api/createorg.go` | 1 | flags through `parseFlags` |
| `src/server/cmd/vein-api/{main,main_acceptance,ops,createorg,createorg_qa_acceptance,vein064_qa_acceptance}_test.go` | 1 | the new error texts |
| `src/server/internal/addrlimit/limiter.go`, `client.go` | 2 | new: `Limiter`, `ClientAddr`, `ParseTrusted` |
| `src/server/internal/addrlimit/{limiter,client,export}_test.go` | 2 | new: `TestAC68…` |
| `src/server/internal/httpapi/api.go` | 3, 5 | `Deps` limit fields, `route.limited`, the check in `serve` (3); the cookie names (5) |
| `src/server/internal/httpapi/routes.go` | 3 | `limited` sign-in routes, `signInFailed` |
| `src/server/internal/httpapi/fixture_test.go` | 3 | a test client's `remote` address |
| `src/server/internal/httpapi/signin_limit_test.go` | 3 | new: `TestAC68…` |
| `src/server/cmd/vein-api/signin_limit_test.go` | 3 | new: `TestAC68TheSignInLimitComesFromTheSettings` |
| `src/server/config.example.yaml`, `src/deploy/vein.env.example`, `src/deploy/README.md` | 3 | the new settings |
| `src/server/internal/line/login.go`, `store.go` | 4 | the nonce; the `iss`, `aud`, `exp`, `nonce` checks |
| `src/server/internal/httpapi/line.go` | 4 | pass the nonce |
| `src/server/internal/line/{login,nonce}_test.go`, `src/server/internal/httpapi/line_checks_test.go` | 4 | `TestAC69…` (`nonce_test.go`, `line_checks_test.go` new) |
| `src/server/internal/httpapi/{line,settings,vein024_acceptance,vein034_acceptance,vein056_acceptance}_test.go` | 4 | stand-ins for LINE take and answer the nonce |
| `src/server/internal/httpapi/session_cookie_test.go` | 5 | new: `TestAC70…` |
| `src/server/internal/httpapi/{session,prepare,logging,line,vein022_acceptance,vein024_acceptance,vein034_acceptance,vein035_acceptance}_test.go`, `src/server/cmd/vein-api/journey_test.go` | 5 | the new cookie names |
| `.github/workflows/ci.yml` | 1, 5 | this story's `coverage done` line (1); switched to `coverage all` (5) |
| `src/server/cmd/vein-api/{vein132_qa_acceptance,vein132_coverage_step}_test.go` | 1 | the scratch-repository runs keep only M1's and data safety's lines (`scratchStepScript`) |
| `src/server/cmd/vein-api/security_story_line_test.go` | 5 | new: `TestVEIN144…`, the `all` line pinned |
| `.claude/skills/typescript-standards/SKILL.md` | 5 | the cookie's name |
| `src/server/README.md` | 1–5 | commands, layout and settings rows |

| Task | Ticket title | ACs | Depends on |
|---|---|---|---|
| 1 | Refuse unexpected command arguments by position | AC-71 | — |
| 2 | Count failed sign-ins per client address | AC-68 (part) | 1 |
| 3 | Refuse sign-in from an address past the limit | AC-68 | 2 |
| 4 | Check the LINE ID token's nonce, issuer, audience and expiry | AC-69 | 3 |
| 5 | Name the session cookie `__Host-vein_session` and check the story in CI | AC-70 | 4 |

Tasks 1, 2 and 4 are independent in code; the order keeps one ticket at a
time (the roadmap's rule) and puts the smallest first.

---

## Task 1: Refuse unexpected command arguments by position

**Delivers:** AC-71 in full. **Files:** `src/server/cmd/vein-api/args.go`
(new), `args_test.go` (new), `main.go`, `createorg.go`, the six tests
that expected the old texts, `src/server/README.md`; this story's `done`
line in `.github/workflows/ci.yml`, and the two VEIN-132 test files that
run the step in a scratch repository.

- [ ] **Step 1: Write the failing tests**

`TestAC71ACommandErrorNamesThePositionNeverTheValue` runs every way a
word reaches a command in the wrong place, each carrying `s3cret`, and
wants the exact error; `TestAC71CreateOrgReadsItsFlagsInEveryForm` keeps
`create-org`'s accepted forms working (`-name v`, `--name=v`, `--`, the
defaults); `TestAC71TheProcessPrintsNoValue` runs the built process, with
text and JSON logs, and reads stderr.

`src/server/cmd/vein-api/args_test.go` (new):

````go
package main

import (
	"strings"
	"testing"
)

// secretURL is a connection URL pasted where an argument goes.
const secretURL = "postgres://vein:s3cret@db.example/vein"

// AC-71: an argument or flag a command does not expect is refused by the
// command's name and the argument's position, counted from the first word
// after vein-api, and never by its value, however it is written.
func TestAC71ACommandErrorNamesThePositionNeverTheValue(t *testing.T) {
	const createOrgFlags = "-name, -slug, -admin-staff-id, -admin-name, -track, -rank and -time-zone"
	notACommand := "argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves"
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"a URL as the command", []string{secretURL}, notACommand},
		{"a word as the command", []string{"s3cret"}, notACommand},
		{"a flag as the command", []string{"--addr=s3cret"}, notACommand},
		{"serve spelled out", []string{"serve"}, notACommand},
		{"an empty command", []string{""}, notACommand},
		{"migrate in another case", []string{"Migrate"}, notACommand},
		{"a URL after migrate", []string{"migrate", secretURL}, "migrate: argument 2 is unexpected; migrate takes no arguments"},
		{"a word after migrate", []string{"migrate", "s3cret", "--all"}, "migrate: argument 2 is unexpected; migrate takes no arguments"},
		{"a URL after version", []string{"version", secretURL}, "version: argument 2 is unexpected; version takes no arguments"},
		{"a URL as a create-org flag", []string{"create-org", "-name", "X", "-" + secretURL},
			"create-org: argument 4 is not one of its flags, which are " + createOrgFlags},
		{"an unknown flag with a value", []string{"create-org", "--url=" + secretURL},
			"create-org: argument 2 is not one of its flags, which are " + createOrgFlags},
		{"an unknown flag spelled like a known one", []string{"create-org", "-Name", "s3cret"},
			"create-org: argument 2 is not one of its flags, which are " + createOrgFlags},
		{"a flag with no value after it", []string{"create-org", "-slug", "s3cret", "-name"},
			"create-org: argument 4 is a flag with no value after it"},
		{"a URL after the flags", []string{"create-org", "-name", "X", secretURL},
			"create-org: argument 4 is unexpected; create-org takes flags only"},
		{"a single dash", []string{"create-org", "-"}, "create-org: argument 2 is unexpected; create-org takes flags only"},
		{"a URL after --", []string{"create-org", "-name", "X", "--", secretURL},
			"create-org: argument 5 is unexpected; create-org takes flags only"},
	}
	for _, tc := range tests {
		t.Run("AC-71/"+tc.name, func(t *testing.T) {
			// A refused command reads no setting, so it never connects.
			err := runBounded(t, tc.args, noEnv(t))
			if err == nil || err.Error() != tc.want {
				t.Fatalf("run = %v, want the error %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "s3cret") {
				t.Errorf("error %q quotes a value", err)
			}
		})
	}
}

// AC-71: create-org reads the flags it takes in every form package flag
// reads, so refusing by position changes nothing that worked.
func TestAC71CreateOrgReadsItsFlagsInEveryForm(t *testing.T) {
	got, err := parseCreateOrg([]string{"-name", "Wattana", "--slug=wattana", "-admin-staff-id=A1", "--admin-name", "Ann",
		"-track", "First", "-track", "Nursing", "--time-zone=Asia/Tokyo", "--"})
	want := createOrgFlags{name: "Wattana", slug: "wattana", adminStaffID: "A1", adminName: "Ann", track: "Nursing", rank: "Administrator",
		timeZone: "Asia/Tokyo"}
	if err != nil || got != want {
		t.Errorf("parseCreateOrg = %+v, %v; want %+v", got, err, want)
	}
	for _, help := range []string{"-h", "--help", "-help"} {
		if _, err := parseCreateOrg([]string{"-name", "X", help}); err != errCreateOrgHelp {
			t.Errorf("parseCreateOrg(%s) = %v, want the usage line", help, err)
		}
	}
	if got, err := parseCreateOrg([]string{"-name", "-slug", "-slug", "s", "-admin-staff-id", "A1", "-admin-name", "Ann"}); err != nil ||
		got.name != "-slug" || got.slug != "s" {
		t.Errorf("a value that starts with a dash = %+v, %v; want it taken as the value, as package flag does", got, err)
	} else if got.track != "Administration" || got.timeZone != "Asia/Bangkok" {
		t.Errorf("the defaults = %q, %q; want Administration and Asia/Bangkok", got.track, got.timeZone)
	}
}

// AC-71: the process prints the same error, with no value, as a text line
// and as a JSON log line.
func TestAC71TheProcessPrintsNoValue(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		t.Run("AC-71/a URL after migrate, with "+format+" logs", func(t *testing.T) {
			stdout, stderr, code := runVein064Process(t, []string{"migrate", secretURL}, map[string]string{"VEIN_LOG_FORMAT": format})
			if code != 1 || stdout != "" || !strings.Contains(stderr, "migrate: argument 2 is unexpected; migrate takes no arguments") {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit 1 and the error by position", code, stdout, stderr)
			}
			if strings.Contains(stderr, "s3cret") || strings.Contains(stderr, "postgres://") {
				t.Errorf("stderr %q quotes the argument", stderr)
			}
		})
	}
}
````

The tests M1 already has expected the old texts; change what they expect:

````diff
diff --git a/src/server/cmd/vein-api/createorg_qa_acceptance_test.go b/src/server/cmd/vein-api/createorg_qa_acceptance_test.go
--- a/src/server/cmd/vein-api/createorg_qa_acceptance_test.go
+++ b/src/server/cmd/vein-api/createorg_qa_acceptance_test.go
@@ -155,11 +155,11 @@ func TestAC09TheCreateOrgProcessRefusesWithoutEchoingTheConnectionURL(t *testing
 		{"no VEIN_DATABASE_URL", ok, nil, "VEIN_DATABASE_URL is required\n"},
 		{"a wrong database password", ok, map[string]string{"VEIN_DATABASE_URL": wrongPassword}, "open app database: "},
 		{"a pasted URL as a flag", []string{"create-org", "-postgres://vein:s3cret-qa@db.example/vein"},
-			map[string]string{"VEIN_DATABASE_URL": appURL}, "create-org: unknown flag, a flag without its value, or an extra argument; "},
+			map[string]string{"VEIN_DATABASE_URL": appURL}, "create-org: argument 2 is not one of its flags, which are "},
 		{"a pasted URL as the slug", []string{"create-org", "-name", "X", "-slug", "postgres://vein:s3cret-qa@db.example/vein", "-admin-staff-id", "A1", "-admin-name", "Ann"},
 			map[string]string{"VEIN_DATABASE_URL": appURL}, "create-org: -slug must be "},
 		{"a pasted URL as an extra argument", append(append([]string{}, ok...), "postgres://vein:s3cret-qa@db.example/vein"),
-			map[string]string{"VEIN_DATABASE_URL": appURL}, "create-org: unknown flag"},
+			map[string]string{"VEIN_DATABASE_URL": appURL}, "create-org: argument 10 is unexpected; create-org takes flags only"},
 		{"-h", []string{"create-org", "-h"}, map[string]string{"VEIN_DATABASE_URL": appURL}, "create-org: usage: "},
 	}
 	for _, tc := range tests {
diff --git a/src/server/cmd/vein-api/createorg_test.go b/src/server/cmd/vein-api/createorg_test.go
--- a/src/server/cmd/vein-api/createorg_test.go
+++ b/src/server/cmd/vein-api/createorg_test.go
@@ -188,9 +188,10 @@ func TestCreateOrgRefusesBeforeItCreatesAnything(t *testing.T) {
 		want string
 	}{
 		{"an unknown flag, not echoed", []string{"-name", "X", "-postgres://vein:secret@host", "-slug", fresh},
-			"create-org: unknown flag, a flag without its value, or an extra argument"},
-		{"a flag without its value", []string{"-name"}, "create-org: unknown flag"},
-		{"an extra argument", []string{"-name", "X", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann", "now"}, "create-org: unknown flag"},
+			"create-org: argument 4 is not one of its flags"},
+		{"a flag without its value", []string{"-name"}, "create-org: argument 2 is a flag with no value after it"},
+		{"an extra argument", []string{"-name", "X", "-slug", fresh, "-admin-staff-id", "A1", "-admin-name", "Ann", "now"},
+			"create-org: argument 10 is unexpected; create-org takes flags only"},
 		{"no slug", []string{"-name", "X", "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -slug is required"},
 		{"no admin", []string{"-name", "X", "-slug", fresh}, "create-org: -admin-staff-id is required"},
 		{"a slug that is not a DNS label", []string{"-name", "X", "-slug", "Not_A_Label", "-admin-staff-id", "A1", "-admin-name", "Ann"}, "create-org: -slug must be"},
diff --git a/src/server/cmd/vein-api/main_acceptance_test.go b/src/server/cmd/vein-api/main_acceptance_test.go
--- a/src/server/cmd/vein-api/main_acceptance_test.go
+++ b/src/server/cmd/vein-api/main_acceptance_test.go
@@ -181,11 +181,11 @@ func TestTheProcessExitsOneWithTheReasonOnStderrWhenItRefuses(t *testing.T) {
 		vars map[string]string
 		want string
 	}{
-		{"an unknown command", []string{"bogus"}, nil, `vein-api: unknown command "bogus"` + "\n"},
-		{"an argument after migrate", []string{"migrate", "now"}, nil, `vein-api: unexpected argument "now" after migrate` + "\n"},
-		{"VEIN-015/a connection URL pasted as the command", []string{"postgres://vein:s3cret@db.example/vein"}, nil, "vein-api: unknown command (not shown)\n"},
-		{"VEIN-015/a connection URL pasted after migrate", []string{"migrate", "postgresql://vein:s3cret@db.example/vein"}, nil, "vein-api: unexpected argument (not shown) after migrate\n"},
-		{"VEIN-015/a user and password without a scheme", []string{"vein:s3cret@db.example"}, nil, "vein-api: unknown command (not shown)\n"},
+		{"an unknown command", []string{"bogus"}, nil, "vein-api: argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves\n"},
+		{"an argument after migrate", []string{"migrate", "now"}, nil, "vein-api: migrate: argument 2 is unexpected; migrate takes no arguments\n"},
+		{"VEIN-015/a connection URL pasted as the command", []string{"postgres://vein:s3cret@db.example/vein"}, nil, "vein-api: argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves\n"},
+		{"VEIN-015/a connection URL pasted after migrate", []string{"migrate", "postgresql://vein:s3cret@db.example/vein"}, nil, "vein-api: migrate: argument 2 is unexpected; migrate takes no arguments\n"},
+		{"VEIN-015/a user and password without a scheme", []string{"vein:s3cret@db.example"}, nil, "vein-api: argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves\n"},
 		{"serving with no VEIN_DATABASE_URL", nil, nil, "vein-api: VEIN_DATABASE_URL is required\n"},
 		{"migrating with no VEIN_MIGRATE_URL", []string{"migrate"}, nil, "vein-api: VEIN_MIGRATE_URL is required\n"},
 		{"serving as the schema owner", nil, map[string]string{"VEIN_DATABASE_URL": ownerURL, "VEIN_ADDR": "127.0.0.1:0"}, "database role bypasses row-level security\n"},
diff --git a/src/server/cmd/vein-api/main_test.go b/src/server/cmd/vein-api/main_test.go
--- a/src/server/cmd/vein-api/main_test.go
+++ b/src/server/cmd/vein-api/main_test.go
@@ -87,20 +87,21 @@ func TestMain(m *testing.M) {
 }
 
 func TestRunRefusesUnknownCommandsAndExtraArguments(t *testing.T) {
+	const notACommand = "argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves"
 	tests := []struct {
 		name string
 		args []string
 		want string
 	}{
-		{"an unknown command", []string{"bogus"}, `unknown command "bogus"`},
-		{"serve spelled out, which serving takes no argument for", []string{"serve"}, `unknown command "serve"`},
-		{"a flag, which serving takes none of", []string{"--addr=9090"}, `unknown command "--addr=9090"`},
-		{"a connection URL, which is not shown", []string{"postgres://vein:secret@localhost/vein"}, "unknown command (not shown)"},
-		{"a URL after migrate, which is not shown", []string{"migrate", "postgres://vein:secret@localhost/vein"}, "unexpected argument (not shown) after migrate"},
-		{"an empty argument", []string{""}, `unknown command ""`},
-		{"migrate in another case", []string{"Migrate"}, `unknown command "Migrate"`},
-		{"an argument after migrate", []string{"migrate", "now"}, `unexpected argument "now" after migrate`},
-		{"several arguments after migrate", []string{"migrate", "up", "--all"}, `unexpected argument "up" after migrate`},
+		{"an unknown command", []string{"bogus"}, notACommand},
+		{"serve spelled out, which serving takes no argument for", []string{"serve"}, notACommand},
+		{"a flag, which serving takes none of", []string{"--addr=9090"}, notACommand},
+		{"a connection URL, which is not shown", []string{"postgres://vein:secret@localhost/vein"}, notACommand},
+		{"a URL after migrate, which is not shown", []string{"migrate", "postgres://vein:secret@localhost/vein"}, "migrate: argument 2 is unexpected; migrate takes no arguments"},
+		{"an empty argument", []string{""}, notACommand},
+		{"migrate in another case", []string{"Migrate"}, notACommand},
+		{"an argument after migrate", []string{"migrate", "now"}, "migrate: argument 2 is unexpected; migrate takes no arguments"},
+		{"several arguments after migrate", []string{"migrate", "up", "--all"}, "migrate: argument 2 is unexpected; migrate takes no arguments"},
 	}
 	for _, tc := range tests {
 		t.Run(tc.name, func(t *testing.T) {
diff --git a/src/server/cmd/vein-api/ops_test.go b/src/server/cmd/vein-api/ops_test.go
--- a/src/server/cmd/vein-api/ops_test.go
+++ b/src/server/cmd/vein-api/ops_test.go
@@ -16,7 +16,7 @@ func TestVersionPrintsTheBuildsVersion(t *testing.T) {
 		t.Errorf("printVersion = %q, %v; want the version line", out.String(), err)
 	}
 	if err := runBounded(t, []string{"version", "now"}, noEnv(t)); err == nil ||
-		err.Error() != `unexpected argument "now" after version` {
+		err.Error() != "version: argument 2 is unexpected; version takes no arguments" {
 		t.Errorf("run(version now) = %v, want the extra argument refused", err)
 	}
 }
diff --git a/src/server/cmd/vein-api/vein064_qa_acceptance_test.go b/src/server/cmd/vein-api/vein064_qa_acceptance_test.go
--- a/src/server/cmd/vein-api/vein064_qa_acceptance_test.go
+++ b/src/server/cmd/vein-api/vein064_qa_acceptance_test.go
@@ -70,13 +70,13 @@ func TestVEIN064QAVersionProcess(t *testing.T) {
 	}
 	t.Run("VEIN-064/an argument after version exits 1", func(t *testing.T) {
 		stdout, stderr, code := runVein064Process(t, []string{"version", "now"}, nil)
-		if code != 1 || stdout != "" || stderr != `vein-api: unexpected argument "now" after version`+"\n" {
+		if code != 1 || stdout != "" || stderr != "vein-api: version: argument 2 is unexpected; version takes no arguments\n" {
 			t.Errorf("vein-api version now = exit %d, stdout %q, stderr %q", code, stdout, stderr)
 		}
 	})
 	t.Run("VEIN-064/a connection URL after version is not shown", func(t *testing.T) {
 		stdout, stderr, code := runVein064Process(t, []string{"version", "postgres://vein:s3cret@db.example/vein"}, nil)
-		if code != 1 || stdout != "" || stderr != "vein-api: unexpected argument (not shown) after version\n" {
+		if code != 1 || stdout != "" || stderr != "vein-api: version: argument 2 is unexpected; version takes no arguments\n" {
 			t.Errorf("vein-api version <url> = exit %d, stdout %q, stderr %q", code, stdout, stderr)
 		}
 	})
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 -run 'TestAC71|TestRunRefuses|TestCreateOrg' ./cmd/vein-api/`

Expected: FAIL, the old texts (from the replay, shortened):

```
--- FAIL: TestAC71ACommandErrorNamesThePositionNeverTheValue (0.00s)
    --- FAIL: …/AC-71/a_word_as_the_command (0.00s)
        args_test.go:50: run = unknown command "s3cret", want the error "argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves"
    --- FAIL: …/AC-71/a_word_after_migrate (0.00s)
        args_test.go:50: run = unexpected argument "s3cret" after migrate, want the error "migrate: argument 2 is unexpected; migrate takes no arguments"
    --- FAIL: …/AC-71/a_flag_with_no_value_after_it (0.00s)
        args_test.go:50: run = create-org: unknown flag, a flag without its value, or an extra argument; the flags are -name, -slug, -admin-staff-id, -admin-name, -track, -rank and -time-zone, want the error "create-org: argument 4 is a flag with no value after it"
--- FAIL: TestAC71TheProcessPrintsNoValue (0.03s)
    --- FAIL: …/AC-71/a_URL_after_migrate,_with_text_logs (0.01s)
        args_test.go:89: exit 1, stdout "", stderr "vein-api: unexpected argument (not shown) after migrate\n"; want exit 1 and the error by position
--- FAIL: TestCreateOrgRefusesBeforeItCreatesAnything (0.46s)
--- FAIL: TestRunRefusesUnknownCommandsAndExtraArguments (0.00s)
```

- [ ] **Step 3: Refuse by position**

The parser reads the forms package `flag` read, so every documented
`create-org` call works unchanged:

`src/server/cmd/vein-api/args.go` (new):

````go
package main

import (
	"errors"
	"fmt"
	"strings"
)

// A command's error for an argument it does not expect names the command
// and the argument's position, counted from 1 for the first word after
// vein-api, and never the argument: one typed or pasted by mistake may be a
// connection URL with its password, and errors go to logs (AC-71).

// errHelp is parseFlags' answer to -h or -help.
var errHelp = errors.New("help asked for")

// unexpectedArg returns the error for argument pos, which command does not
// expect; why says what is wrong with it without quoting it.
func unexpectedArg(command string, pos int, why string) error {
	return fmt.Errorf("%s: argument %d %s", command, pos, why)
}

// stringFlag is a flag a command takes, and where its value goes.
type stringFlag struct {
	name  string
	value *string
}

// parseFlags reads args, the words after command, the first of which is
// argument first, as string flags in the forms package flag reads: -name
// value or -name=value, with one dash or two; a repeated flag's last value
// wins, and "--" ends the flags. It refuses, by position, a word that is not
// a flag, a flag that is not one of flags, a flag with no value after it,
// and any word after "--". -h and -help return errHelp.
func parseFlags(command string, args []string, first int, flags []stringFlag) error {
	takesFlagsOnly := "is unexpected; " + command + " takes flags only"
	for i := 0; i < len(args); i++ {
		pos, arg := first+i, args[i]
		if arg == "--" {
			if i+1 < len(args) {
				return unexpectedArg(command, pos+1, takesFlagsOnly)
			}
			return nil
		}
		name, ok := strings.CutPrefix(arg, "-")
		if !ok || name == "" {
			return unexpectedArg(command, pos, takesFlagsOnly)
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(name, "-"), "=")
		var dst *string
		for _, f := range flags {
			if f.name == name {
				dst = f.value
			}
		}
		switch {
		case dst == nil && (name == "h" || name == "help"):
			return errHelp
		case dst == nil:
			return unexpectedArg(command, pos, "is not one of its flags, which are "+flagList(flags))
		case !hasValue && i+1 == len(args):
			return unexpectedArg(command, pos, "is a flag with no value after it")
		case !hasValue:
			i++
			value = args[i]
		}
		*dst = value
	}
	return nil
}

// flagList returns flags' names as a sentence: "-a, -b and -c".
func flagList(flags []stringFlag) string {
	names := make([]string, len(flags))
	for i, f := range flags {
		names[i] = "-" + f.name
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
````

````diff
diff --git a/src/server/cmd/vein-api/createorg.go b/src/server/cmd/vein-api/createorg.go
--- a/src/server/cmd/vein-api/createorg.go
+++ b/src/server/cmd/vein-api/createorg.go
@@ -4,7 +4,6 @@ import (
 	"context"
 	"encoding/json"
 	"errors"
-	"flag"
 	"fmt"
 	"io"
 	"strings"
@@ -28,11 +27,6 @@ type createOrgFlags struct {
 	name, slug, adminStaffID, adminName, track, rank, timeZone string
 }
 
-// errCreateOrgUsage is create-org's error for flags it cannot read. It names
-// the flags, never what was typed, which may be a pasted secret.
-var errCreateOrgUsage = errors.New("create-org: unknown flag, a flag without its value, or an extra argument; " +
-	"the flags are -name, -slug, -admin-staff-id, -admin-name, -track, -rank and -time-zone")
-
 // errCreateOrgHelp is create-org's answer to -h or -help: its usage line.
 // It is an error, as every answer but a created organisation is, so it goes
 // to stderr with exit status 1 and stdout carries only a one-time code.
@@ -43,25 +37,23 @@ var errCreateOrgHelp = errors.New("create-org: usage: vein-api create-org " +
 // an IANA zone, from the server or the database (AC-66).
 var errCreateOrgTimeZone = errors.New("create-org: -time-zone must be an IANA time zone, such as Asia/Bangkok")
 
-// parseCreateOrg reads create-org's flags. Every flag but -track, -rank
-// and -time-zone is required. It returns errCreateOrgHelp for -h or -help.
+// parseCreateOrg reads create-org's flags, args, the words after
+// "create-org", which is argument 1. Every flag but -track, -rank and
+// -time-zone is required. It returns errCreateOrgHelp for -h or -help, and
+// refuses a word it does not expect by its position, never quoting it (see
+// parseFlags).
 func parseCreateOrg(args []string) (createOrgFlags, error) {
-	var f createOrgFlags
-	fs := flag.NewFlagSet("create-org", flag.ContinueOnError)
-	fs.SetOutput(io.Discard)
-	fs.StringVar(&f.name, "name", "", "the organisation's name")
-	fs.StringVar(&f.slug, "slug", "", "its subdomain")
-	fs.StringVar(&f.adminStaffID, "admin-staff-id", "", "the first Org Admin's staff ID")
-	fs.StringVar(&f.adminName, "admin-name", "", "the first Org Admin's name")
-	fs.StringVar(&f.track, "track", "Administration", "the first Org Admin's track")
-	fs.StringVar(&f.rank, "rank", "Administrator", "the first Org Admin's rank in that track")
-	fs.StringVar(&f.timeZone, "time-zone", org.DefaultTimeZone, "the organisation's IANA time zone")
-	err := fs.Parse(args)
-	if errors.Is(err, flag.ErrHelp) {
+	f := createOrgFlags{track: "Administration", rank: "Administrator", timeZone: org.DefaultTimeZone}
+	err := parseFlags("create-org", args, 2, []stringFlag{
+		{"name", &f.name}, {"slug", &f.slug}, {"admin-staff-id", &f.adminStaffID},
+		{"admin-name", &f.adminName}, {"track", &f.track}, {"rank", &f.rank},
+		{"time-zone", &f.timeZone},
+	})
+	if errors.Is(err, errHelp) {
 		return createOrgFlags{}, errCreateOrgHelp
 	}
-	if err != nil || fs.NArg() > 0 {
-		return createOrgFlags{}, errCreateOrgUsage
+	if err != nil {
+		return createOrgFlags{}, err
 	}
 	for _, req := range []struct{ flag, value string }{
 		{"-name", f.name}, {"-slug", f.slug}, {"-admin-staff-id", f.adminStaffID}, {"-admin-name", f.adminName},
diff --git a/src/server/cmd/vein-api/main.go b/src/server/cmd/vein-api/main.go
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -67,8 +67,6 @@ import (
 	"net/url"
 	"os"
 	"os/signal"
-	"regexp"
-	"strconv"
 	"strings"
 	"syscall"
 	"time"
@@ -189,19 +187,21 @@ func notifyContextWith(sigc chan os.Signal, release func(chan<- os.Signal)) (con
 // argument serves; "migrate" migrates; "create-org" creates an organisation
 // (see createOrg); "version" prints the build's version. It refuses any
 // other command, and any argument after "migrate" or "version", before it
-// reads a setting.
+// reads a setting, naming the argument's position and never the argument
+// (AC-71).
 func run(ctx context.Context, args []string, getenv func(string) string) error {
 	if len(args) == 0 {
 		return serve(ctx, getenv, new(net.ListenConfig).Listen, nil)
 	}
-	if args[0] == "create-org" {
+	switch args[0] {
+	case "create-org":
 		return createOrg(ctx, args[1:], getenv, os.Stdout, time.Now())
-	}
-	if args[0] != "migrate" && args[0] != "version" {
-		return fmt.Errorf("unknown command %s", shown(args[0]))
+	case "migrate", "version":
+	default:
+		return errors.New("argument 1 is not a command; the commands are create-org, migrate and version, and no argument serves")
 	}
 	if len(args) > 1 {
-		return fmt.Errorf("unexpected argument %s after %s", shown(args[1]), args[0])
+		return unexpectedArg(args[0], 2, "is unexpected; "+args[0]+" takes no arguments")
 	}
 	if args[0] == "version" {
 		return printVersion(os.Stdout)
@@ -209,21 +209,6 @@ func run(ctx context.Context, args []string, getenv func(string) string) error {
 	return migrate(ctx, getenv)
 }
 
-// plainArgument matches an argument that cannot be a connection URL or carry
-// its password: letters, digits, '_', '.', '=' and '-' only, so no ':', '/'
-// or '@'.
-var plainArgument = regexp.MustCompile(`^[A-Za-z0-9_.=-]{0,40}$`)
-
-// shown returns arg quoted for an error message if it matches plainArgument,
-// and "(not shown)" otherwise: an argument pasted by mistake may be a
-// connection URL with a password, and errors go to logs.
-func shown(arg string) string {
-	if plainArgument.MatchString(arg) {
-		return strconv.Quote(arg)
-	}
-	return "(not shown)"
-}
-
 // listenFunc opens a listener, as net.ListenConfig.Listen does. serve takes
 // one, so a test can see the address and context it listens with without
 // binding the address.
````

- [ ] **Step 4: Document it**

````diff
diff --git a/src/server/README.md b/src/server/README.md
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -66,7 +66,10 @@ git (`.gitignore` ignores them in `src/server/`).
 `vein-api create-org` creates an organisation (see
 [Organisations and sign-in](#organisations-and-sign-in)), and
 `vein-api version` prints the build's version (`dev` unless the build set
-it, as `src/deploy/build-release.sh` does); it refuses any other command.
+it, as `src/deploy/build-release.sh` does); it refuses any other command,
+and any argument or flag a command does not take, by its position (the
+first word after `vein-api` is argument 1), never quoting it: a word
+pasted by mistake may be a connection URL with its password (AC-71).
 Every command logs to stderr, as text lines, or as one JSON object per
 line with `VEIN_LOG_FORMAT=json`; serving logs its version and address
 when it starts. The error a command exits 1 on is, with
````

- [ ] **Step 5: Check this story's done tickets in CI**

Once this ticket is done, `TestVEIN132EveryDoneTicketsStoryHasACoverageLine`
(Plan 1, VEIN-132) wants a coverage line for this story in CI's
`AC coverage` step, so this first ticket adds it in the `done` form, as
VEIN-132 did for data safety; Task 5, the plan's last, switches it to
`all`. Until the orchestrator marks this ticket done, the line fails the
step with `::error::no done ticket of docs/stories/2026-10-18-security-hardening.md`,
as data safety's did between VEIN-132's commit and its `done`.

````diff
diff --git a/.github/workflows/ci.yml b/.github/workflows/ci.yml
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -173,6 +173,7 @@ jobs:
           # unchecked; a Go test over the repository fails when one is missing.
           coverage done docs/stories/2026-10-03-vein-m1-design.md || status=1
           coverage all docs/stories/2026-10-18-data-safety.md || status=1
+          coverage done docs/stories/2026-10-18-security-hardening.md || status=1
           exit "$status"
       - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
         if: ${{ !cancelled() }}
````

The VEIN-132 tests run the real step in a scratch repository that holds
only M1's and data safety's stories, so the new line fails them
(`go test -count=1 -run VEIN132 ./cmd/vein-api/`, from the re-check):

```
--- FAIL: TestVEIN132TheCoverageStepReadsEveryDoneTicket/a_---_in_the_body_does_not_open_front_matter
--- FAIL: TestVEIN132QATheCoverageStepChecksEachStoryOnItsOwnTickets/a_done_ticket_of_another_story_does_not_break_M1's_check
--- FAIL: TestVEIN132QATheCoverageStepChecksEachStoryOnItsOwnTickets/a_story's_done_line_checks_only_its_own_done_tickets
--- FAIL: TestVEIN132QARound2NoDoneTicketIsDroppedSilently/front_matter-like_text_in_a_todo_ticket's_body_is_ignored
--- FAIL: TestVEIN132QARound2NoDoneTicketIsDroppedSilently/a_done_ticket's_odd_values_reach_its_own_story's_line
```

They run the step with only the lines of the stories they build; the
guard, `TestVEIN132EveryDoneTicketsStoryHasACoverageLine`, keeps reading
the whole step:

````diff
diff --git a/src/server/cmd/vein-api/vein132_coverage_step_test.go b/src/server/cmd/vein-api/vein132_coverage_step_test.go
--- a/src/server/cmd/vein-api/vein132_coverage_step_test.go
+++ b/src/server/cmd/vein-api/vein132_coverage_step_test.go
@@ -12,7 +12,7 @@ import (
 // whose story is no file, never takes a body --- for front matter, and
 // says when it cannot read the tickets.
 func TestVEIN132TheCoverageStepReadsEveryDoneTicket(t *testing.T) {
-	script := coverageStepScript(t)
+	script := scratchStepScript(t)
 	m1Done := vein132Ticket{"VEIN-001", vein132M1Story, "done", "AC-01"}
 	// Every story with a done ticket has its own line in the step, so a
 	// case that wants exit 0 needs data safety's done ticket passing too.
diff --git a/src/server/cmd/vein-api/vein132_qa_acceptance_test.go b/src/server/cmd/vein-api/vein132_qa_acceptance_test.go
--- a/src/server/cmd/vein-api/vein132_qa_acceptance_test.go
+++ b/src/server/cmd/vein-api/vein132_qa_acceptance_test.go
@@ -4,6 +4,7 @@ import (
 	"os"
 	"os/exec"
 	"path/filepath"
+	"regexp"
 	"strings"
 	"testing"
 )
@@ -44,6 +45,21 @@ func coverageStepScript(t *testing.T) string {
 	return strings.Join(script, "\n") + "\n"
 }
 
+// scratchStepScript returns the coverage step's script with only the
+// coverage lines of the two stories vein132Repo writes, M1 and data
+// safety: a later story's line would find no story file, or no done ticket
+// of its own, in the scratch repository and fail every run.
+func scratchStepScript(t *testing.T) string {
+	t.Helper()
+	line := regexp.MustCompile(`(?m)^coverage (?:done|all) (\S+) \|\| status=1\n`)
+	return line.ReplaceAllStringFunc(coverageStepScript(t), func(l string) string {
+		if story := line.FindStringSubmatch(l)[1]; story == vein132M1Story || story == vein132SafeStory {
+			return l
+		}
+		return ""
+	})
+}
+
 type vein132Ticket struct{ id, story, status, acs string }
 
 // vein132Repo builds a scratch repository root: the real ac_coverage.py,
@@ -129,7 +145,7 @@ func runCoverageStep(t *testing.T, root, script string) (int, string) {
 // tickets. M1 keeps today's check (its own done tickets), and a done
 // ticket of another story no longer makes ac_coverage.py exit 2.
 func TestVEIN132QATheCoverageStepChecksEachStoryOnItsOwnTickets(t *testing.T) {
-	script := coverageStepScript(t)
+	script := scratchStepScript(t)
 	tickets := []vein132Ticket{
 		{"VEIN-001", vein132M1Story, "done", "AC-01"},
 		{"VEIN-002", vein132M1Story, "qa", "AC-02"},
@@ -243,7 +259,7 @@ func TestVEIN132QATheCoverageStepChecksEachStoryOnItsOwnTickets(t *testing.T) {
 // front matter is ignored, and a done ticket's quoted, \r-ended and
 // commented values reach its own story's line.
 func TestVEIN132QARound2NoDoneTicketIsDroppedSilently(t *testing.T) {
-	script := coverageStepScript(t)
+	script := scratchStepScript(t)
 	m1Done := []vein132Ticket{{"VEIN-001", vein132M1Story, "done", "AC-01"}}
 	put := func(t *testing.T, root, name, content string) {
 		t.Helper()
````

- [ ] **Step 6: Run them and see them pass**

Run: `gofmt -l .` (prints nothing), `go vet ./...`, then
`go test -race -count=1 ./cmd/vein-api/`

Expected: `ok`. (`TestAC60QA068…` needs the repository's `.git`; it is
unrelated and passes in a clone.)

- [ ] **Step 7: Commit**

```bash
git add src/server/cmd/vein-api src/server/README.md .github/workflows/ci.yml
git commit -m "VEIN-NNN fix(cmd): refuse an unexpected argument by its position, never its value"
```

---

## Task 2: Count failed sign-ins per client address

**Delivers:** AC-68 in part: counting failures per client address within
a window, and finding the client's address behind trusted proxies.
**Deferred:** refusing sign-in, the settings and the log → Task 3.
**Files:** `src/server/internal/addrlimit/` (new: `limiter.go`,
`client.go`, `limiter_test.go`, `client_test.go`, `export_test.go`),
`src/server/README.md`. **Depends on:** Task 1 (order only).

- [ ] **Step 1: Write the failing tests**

The limiter's tests drive time by hand; the client-address cases include
every way a client could write `X-Forwarded-For` to move its count.

`src/server/internal/addrlimit/limiter_test.go` (new):

````go
package addrlimit_test

import (
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/addrlimit"
)

var t0 = time.Date(2026, 10, 18, 7, 0, 0, 0, time.UTC)

// failN counts n failures from addr at now and reports which of them, from
// 1, brought it to the limit; 0 if none did.
func failN(l *addrlimit.Limiter, addr netip.Addr, now time.Time, n int) int {
	reachedAt := 0
	for i := 1; i <= n; i++ {
		if _, reached := l.Fail(addr, now); reached {
			reachedAt = i
		}
	}
	return reachedAt
}

// AC-68: an address that passes the limit within the window is refused,
// whatever it tries next, until the window that began at its first
// failure ends; then it starts again.
func TestAC68ALimiterRefusesAnAddressUntilTheWindowEnds(t *testing.T) {
	ward := netip.MustParseAddr("203.0.113.7")
	l := addrlimit.New(3, 15*time.Minute)

	t.Run("AC-68/failures under the limit are not refused", func(t *testing.T) {
		if at := failN(l, ward, t0, 2); at != 0 {
			t.Errorf("failure %d reached the limit of 3", at)
		}
		if _, refused := l.Refused(ward, t0.Add(time.Minute)); refused {
			t.Error("refused after 2 failures, under the limit of 3")
		}
	})
	t.Run("AC-68/the failure that reaches the limit says so, once, and until when", func(t *testing.T) {
		until, reached := l.Fail(ward, t0.Add(10*time.Minute))
		if !reached || !until.Equal(t0.Add(15*time.Minute)) {
			t.Errorf("third failure = %v, %v; want the limit reached until the window's end, %v", until, reached, t0.Add(15*time.Minute))
		}
		if _, reached := l.Fail(ward, t0.Add(11*time.Minute)); reached {
			t.Error("a failure past the limit reported reaching it again")
		}
	})
	t.Run("AC-68/the address is refused until the window ends", func(t *testing.T) {
		for _, at := range []time.Duration{11 * time.Minute, 15*time.Minute - time.Nanosecond} {
			until, refused := l.Refused(ward, t0.Add(at))
			if !refused || !until.Equal(t0.Add(15*time.Minute)) {
				t.Errorf("at +%v: Refused = %v, %v; want refused until %v", at, until, refused, t0.Add(15*time.Minute))
			}
		}
	})
	t.Run("AC-68/when the window ends the address starts again", func(t *testing.T) {
		if _, refused := l.Refused(ward, t0.Add(15*time.Minute)); refused {
			t.Error("refused at the window's end")
		}
		if at := failN(l, ward, t0.Add(16*time.Minute), 3); at != 3 {
			t.Errorf("in the new window, failure %d reached the limit; want the third", at)
		}
	})
}

// AC-68: each network counts apart: another address, and another IPv6
// /64, is not refused for this one's failures; one /64 counts as one, and
// an IPv4-mapped IPv6 address as its IPv4 address.
func TestAC68EachNetworkCountsApart(t *testing.T) {
	tests := []struct {
		name          string
		failing, same string
		other         string
	}{
		{"IPv4", "203.0.113.7", "203.0.113.7", "203.0.113.8"},
		{"IPv6 in one /64", "2001:db8:1:2::10", "2001:db8:1:2:ffff::1", "2001:db8:1:3::10"},
		{"IPv4 mapped in IPv6", "::ffff:203.0.113.7", "203.0.113.7", "::ffff:203.0.113.9"},
	}
	for _, tc := range tests {
		t.Run("AC-68/"+tc.name, func(t *testing.T) {
			l := addrlimit.New(2, time.Hour)
			failN(l, netip.MustParseAddr(tc.failing), t0, 2)
			if _, refused := l.Refused(netip.MustParseAddr(tc.same), t0); !refused {
				t.Errorf("%s not refused after %s's failures; want them counted as one", tc.same, tc.failing)
			}
			if _, refused := l.Refused(netip.MustParseAddr(tc.other), t0); refused {
				t.Errorf("%s refused for %s's failures", tc.other, tc.failing)
			}
		})
	}
}

// AC-68: the limiter's memory is bounded. When it is full of live windows
// a new address is not counted, while those counted stay refused; a
// window that ended makes room.
func TestAC68TheLimiterTracksABoundedNumberOfAddresses(t *testing.T) {
	l := addrlimit.New(1, time.Minute)
	addrlimit.SetMaxTracked(l, 2)
	a, b, c := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2"), netip.MustParseAddr("192.0.2.3")
	l.Fail(a, t0)
	l.Fail(b, t0)
	t.Run("AC-68/a new address is not counted while the table is full", func(t *testing.T) {
		if _, reached := l.Fail(c, t0); reached {
			t.Error("a third address was counted in a table of 2")
		}
		if _, refused := l.Refused(c, t0); refused {
			t.Error("the uncounted address is refused")
		}
		if _, refused := l.Refused(a, t0); !refused {
			t.Error("a counted address is no longer refused")
		}
	})
	t.Run("AC-68/an ended window makes room", func(t *testing.T) {
		if _, reached := l.Fail(c, t0.Add(time.Minute)); !reached {
			t.Error("the third address is not counted after the others' windows ended")
		}
		if n := addrlimit.Tracked(l); n != 1 {
			t.Errorf("%d addresses tracked, want the ended ones dropped and 1 left", n)
		}
	})
}

// AC-68: failures that arrive at the same time are each counted, and
// exactly one of them reaches the limit.
func TestAC68ConcurrentFailuresAreEachCounted(t *testing.T) {
	l := addrlimit.New(50, time.Minute)
	ward := netip.MustParseAddr("203.0.113.7")
	var wg sync.WaitGroup
	var mu sync.Mutex
	reached := 0
	for range 100 {
		wg.Go(func() {
			if _, r := l.Fail(ward, t0); r {
				mu.Lock()
				reached++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if _, refused := l.Refused(ward, t0); !refused || reached != 1 {
		t.Errorf("after 100 concurrent failures: refused %v, the limit reached %d times; want refused, reached once", refused, reached)
	}
}

func TestNewRefusesALimitOrWindowThatIsNotPositive(t *testing.T) {
	for _, tc := range []struct {
		limit  int
		window time.Duration
	}{{0, time.Minute}, {1, 0}, {-1, -time.Minute}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("New(%d, %v) did not panic", tc.limit, tc.window)
				}
			}()
			addrlimit.New(tc.limit, tc.window)
		}()
	}
}
````

`src/server/internal/addrlimit/client_test.go` (new):

````go
package addrlimit_test

import (
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/addrlimit"
)

// AC-68: the client's address is the peer's, unless the peer is a trusted
// proxy; then it is the right-most address in X-Forwarded-For that is not
// a trusted proxy, so a client cannot choose the address it is counted
// under by writing the header itself.
func TestAC68TheClientAddressBelievesOnlyTrustedProxies(t *testing.T) {
	proxies, err := addrlimit.ParseTrusted("10.0.0.0/8, 2001:db8:ffff::1")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		peer    string
		xff     []string
		trusted bool
		want    string
	}{
		{"no proxy trusted: the peer, whatever the header says", "203.0.113.7:51234", []string{"198.51.100.1"}, false, "203.0.113.7"},
		{"a peer that is not a trusted proxy: the peer", "203.0.113.7:51234", []string{"198.51.100.1"}, true, "203.0.113.7"},
		{"a trusted proxy: the address it was connected from", "10.0.0.1:443", []string{"203.0.113.7"}, true, "203.0.113.7"},
		{"a client's own header is ignored", "10.0.0.1:443", []string{"198.51.100.1, 192.0.2.99, 203.0.113.7"}, true, "203.0.113.7"},
		{"a chain of trusted proxies", "10.0.0.1:443", []string{"198.51.100.1, 203.0.113.7, 10.0.0.2"}, true, "203.0.113.7"},
		{"several header lines are one list", "10.0.0.1:443", []string{"198.51.100.1", "203.0.113.7", "10.0.0.2"}, true, "203.0.113.7"},
		{"a trusted proxy with no header", "10.0.0.1:443", nil, true, "10.0.0.1"},
		{"only trusted proxies in the header", "10.0.0.1:443", []string{"10.0.0.3, 10.0.0.2"}, true, "10.0.0.3"},
		{"a word that is not an address stops at the last proxy", "10.0.0.1:443", []string{"203.0.113.7, unknown, 10.0.0.2"}, true, "10.0.0.2"},
		{"an address with a port", "10.0.0.1:443", []string{"203.0.113.7:61000"}, true, "203.0.113.7"},
		{"IPv6 in brackets with a port", "10.0.0.1:443", []string{"[2001:db8::7]:61000"}, true, "2001:db8::7"},
		{"IPv6 bare", "[2001:db8:ffff::1]:443", []string{"2001:db8::7"}, true, "2001:db8::7"},
		{"an IPv4-mapped peer", "[::ffff:10.0.0.1]:443", []string{"203.0.113.7"}, true, "203.0.113.7"},
	}
	for _, tc := range tests {
		t.Run("AC-68/"+tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/v1/session", nil)
			r.RemoteAddr = tc.peer
			for _, line := range tc.xff {
				r.Header.Add("X-Forwarded-For", line)
			}
			var trusted []netip.Prefix
			if tc.trusted {
				trusted = proxies
			}
			if got := addrlimit.ClientAddr(r, trusted); got != netip.MustParseAddr(tc.want) {
				t.Errorf("ClientAddr = %v, want %s", got, tc.want)
			}
		})
	}
}

// AC-68: the trusted proxies are a list of addresses and prefixes; a bad
// item is named by its position, never quoted.
func TestAC68TheTrustedProxiesAreAddressesAndPrefixes(t *testing.T) {
	got, err := addrlimit.ParseTrusted(" 10.1.2.3/8 ,192.0.2.10, 2001:db8::/32,::ffff:192.0.2.11 ")
	want := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.0.2.10/32"),
		netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("192.0.2.11/32")}
	if err != nil || len(got) != len(want) {
		t.Fatalf("ParseTrusted = %v, %v; want %v", got, err, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d = %v, want %v", i+1, got[i], want[i])
		}
	}
	if got, err := addrlimit.ParseTrusted("  "); err != nil || got != nil {
		t.Errorf("an empty list = %v, %v; want none trusted", got, err)
	}
	for _, tc := range []struct{ list, want string }{
		{"10.0.0.1,s3cret.example", "item 2 is not an IP address or a CIDR prefix"},
		{"10.0.0.1,,10.0.0.2", "item 2 is not an IP address or a CIDR prefix"},
		{"10.0.0.0/33", "item 1 is not an IP address or a CIDR prefix"},
		{"fe80::1%eth0", "item 1 is not an IP address or a CIDR prefix"},
	} {
		_, err := addrlimit.ParseTrusted(tc.list)
		if err == nil || err.Error() != tc.want || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("ParseTrusted(%q) = %v, want %q", tc.list, err, tc.want)
		}
	}
}
````

`export_test.go` lets the tests shrink the bound and read the count of
tracked addresses:

`src/server/internal/addrlimit/export_test.go` (new):

````go
package addrlimit

// SetMaxTracked sets how many addresses l counts at once, so a test can fill
// it.
func SetMaxTracked(l *Limiter, n int) { l.max = n }

// Tracked returns how many addresses l counts now.
func Tracked(l *Limiter) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.seen)
}
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 ./internal/addrlimit/`

Expected: FAIL, the package does not exist yet:

```
internal/addrlimit/export_test.go:5:23: undefined: Limiter
internal/addrlimit/export_test.go:8:17: undefined: Limiter
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/addrlimit [build failed]
```

- [ ] **Step 3: Write the limiter and the client address**

`Fail` reports `reached` exactly once per window, on the failure that
makes the count equal the limit, so Task 3 logs once. `key` unmaps an
IPv4-mapped address, drops any IPv6 zone, and masks IPv6 to `/64`.

`src/server/internal/addrlimit/limiter.go` (new):

````go
// Package addrlimit slows password spraying, one password tried across
// many staff IDs (AC-68). A Limiter counts the failed sign-ins from each
// client network address, whatever staff IDs they named, and refuses the
// address once it has had its limit within a window, until the window
// ends. ClientAddr finds the address of a request's client, believing
// X-Forwarded-For only from a trusted proxy.
//
// The counts live in the server's memory: a restart forgets them, and two
// servers would count apart. Vein runs as one server (src/deploy).
package addrlimit

import (
	"net/netip"
	"sync"
	"time"
)

// The defaults of the server's limit. A ward, or a whole hospital, may
// reach Vein from one NAT address, so the limit is far above the mistyped
// passwords of its staff in one window, and far below a spray's pace: 400
// guesses an hour from one address at most.
const (
	DefaultLimit  = 100
	DefaultWindow = 15 * time.Minute
)

// maxTracked is the most addresses a Limiter counts at once, about 10 MB of
// memory. When every one of them is in a live window, a new address is not
// counted until a window ends: whoever has that many addresses is beyond a
// limit per address, and each person's own lockout still holds.
const maxTracked = 100_000

// Limiter counts failed sign-ins per client network address. Its methods
// may be called at the same time.
type Limiter struct {
	limit  int
	window time.Duration
	max    int

	mu   sync.Mutex
	seen map[netip.Prefix]count
}

// count is one address's failures in its window, which began at start.
type count struct {
	start    time.Time
	failures int
}

// New returns a Limiter that refuses an address once it has had limit
// failed sign-ins within window, from the first of them until the window
// ends. It panics unless limit and window are positive, a wiring bug.
func New(limit int, window time.Duration) *Limiter {
	if limit < 1 || window <= 0 {
		panic("addrlimit.New: limit and window must be positive")
	}
	return &Limiter{limit: limit, window: window, max: maxTracked, seen: map[netip.Prefix]count{}}
}

// Refused reports whether a sign-in from addr is refused at now, and if so
// until when.
func (l *Limiter) Refused(addr netip.Addr, now time.Time) (until time.Time, refused bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, ok := l.live(key(addr), now)
	if !ok || c.failures < l.limit {
		return time.Time{}, false
	}
	return c.start.Add(l.window), true
}

// Fail counts a failed sign-in from addr at now. It reports whether this
// failure is the one that brought addr to the limit, and until when addr
// is then refused, so a caller can log the moment once.
func (l *Limiter) Fail(addr netip.Addr, now time.Time) (until time.Time, reached bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := key(addr)
	c, ok := l.live(k, now)
	if !ok {
		if len(l.seen) >= l.max {
			l.prune(now)
		}
		if len(l.seen) >= l.max {
			return time.Time{}, false
		}
		c = count{start: now}
	}
	c.failures++
	l.seen[k] = c
	return c.start.Add(l.window), c.failures == l.limit
}

// live returns k's count if its window has not ended at now, and deletes
// it if it has.
func (l *Limiter) live(k netip.Prefix, now time.Time) (count, bool) {
	c, ok := l.seen[k]
	if ok && !now.Before(c.start.Add(l.window)) {
		delete(l.seen, k)
		return count{}, false
	}
	return c, ok
}

// prune deletes every count whose window has ended at now.
func (l *Limiter) prune(now time.Time) {
	for k, c := range l.seen {
		if !now.Before(c.start.Add(l.window)) {
			delete(l.seen, k)
		}
	}
}

// key returns the network addr is counted under: an IPv4 address itself,
// an IPv4-mapped IPv6 address as its IPv4 address, and any other IPv6
// address as its /64, which a provider gives one home or host whole. The
// zero Addr, which no request over TCP has, is one key of its own.
func key(addr netip.Addr) netip.Prefix {
	addr = addr.Unmap().WithZone("")
	if !addr.IsValid() {
		return netip.Prefix{}
	}
	bits := 32
	if addr.Is6() {
		bits = 64
	}
	p, _ := addr.Prefix(bits) // never fails: bits fits a valid addr of either family
	return p
}
````

`src/server/internal/addrlimit/client.go` (new):

````go
package addrlimit

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// ClientAddr returns the network address of the client that sent r: the
// peer that connected, from r.RemoteAddr, unless the peer is in trusted, a
// proxy in front of Vein. Then it is the right-most address in
// X-Forwarded-For that is not in trusted. Each proxy appends the address
// it was connected from, so the addresses right of that one were written
// by trusted proxies, and any left of it by the client, who can write
// anything, and are never read. A trusted peer whose X-Forwarded-For names
// only trusted proxies, or is missing, is the client; a word there that is
// not an address stops the reading at the last trusted proxy before it.
// With trusted empty, X-Forwarded-For is never read. The zero Addr comes
// only from a RemoteAddr that is not an address, which net/http never sets.
func ClientAddr(r *http.Request, trusted []netip.Prefix) netip.Addr {
	client := parseHop(r.RemoteAddr)
	if !isTrusted(client, trusted) {
		return client
	}
	hops := forwardedFor(r.Header)
	for i := len(hops) - 1; i >= 0; i-- {
		hop := parseHop(hops[i])
		if !hop.IsValid() {
			return client
		}
		if !isTrusted(hop, trusted) {
			return hop
		}
		client = hop
	}
	return client
}

// forwardedFor returns the addresses of every X-Forwarded-For line of h,
// in order, as one list.
func forwardedFor(h http.Header) []string {
	var hops []string
	for _, line := range h.Values("X-Forwarded-For") {
		for hop := range strings.SplitSeq(line, ",") {
			hops = append(hops, strings.TrimSpace(hop))
		}
	}
	return hops
}

// parseHop returns the IP address s names, with or without a port, an
// IPv6 address in brackets or not; and the zero Addr if it names none. An
// IPv4-mapped IPv6 address is returned as its IPv4 address.
func parseHop(s string) netip.Addr {
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap()
	}
	if a, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")); err == nil {
		return a.Unmap()
	}
	return netip.Addr{}
}

// isTrusted reports whether a is a valid address in one of trusted.
func isTrusted(a netip.Addr, trusted []netip.Prefix) bool {
	if !a.IsValid() {
		return false
	}
	a = a.WithZone("")
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ParseTrusted reads list, the proxies whose X-Forwarded-For ClientAddr
// believes: IP addresses and CIDR prefixes, such as 10.0.0.0/8, separated
// by commas, with any spaces around each. An empty list trusts none. An
// item that is neither returns an error naming its position, never the
// item.
func ParseTrusted(list string) ([]netip.Prefix, error) {
	if strings.TrimSpace(list) == "" {
		return nil, nil
	}
	var trusted []netip.Prefix
	for i, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		p, err := netip.ParsePrefix(item)
		if err != nil {
			a, aerr := netip.ParseAddr(item)
			if aerr != nil || a.Zone() != "" {
				return nil, fmt.Errorf("item %d is not an IP address or a CIDR prefix", i+1)
			}
			a = a.Unmap()
			p = netip.PrefixFrom(a, a.BitLen())
		}
		trusted = append(trusted, p.Masked())
	}
	return trusted, nil
}
````

````diff
diff --git a/src/server/README.md b/src/server/README.md
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -337,6 +337,7 @@ With Docker, `docker compose down -v` resets everything.
 | `internal/notice` | The in-app notices a person gets |
 | `internal/shifttype` | Shift types and which one a roster code means at a unit |
 | `internal/auth` | Password and code hashing, credentials, sessions |
+| `internal/addrlimit` | Counting failed sign-ins per client network address, in memory, and finding a request's client address behind trusted proxies (AC-68) |
 | `internal/rbac` | The permission catalogue, built-in and custom roles, assignments |
 | `internal/audit` | The append-only audit log's writer, and its reader for the audit viewer (`GET /api/v1/audit-events`, AC-50) |
 | `internal/line` | LINE Login, the people's LINE links and the organisation's LINE channels, and the Messaging API that pushes messages (`Messenger`); `internal/line/linetest` stands in for LINE in tests |
````

- [ ] **Step 4: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, then
`go test -race -count=1 ./internal/addrlimit/`

Expected: `ok`.

- [ ] **Step 5: Commit**

```bash
git add src/server/internal/addrlimit src/server/README.md
git commit -m "VEIN-NNN feat(server): count failed sign-ins per client address"
```

---

## Task 3: Refuse sign-in from an address past the limit

**Delivers:** AC-68 in full. **Files:** `internal/httpapi/api.go`,
`routes.go`, `fixture_test.go`, `signin_limit_test.go` (new);
`cmd/vein-api/main.go`, `signin_limit_test.go` (new);
`src/server/README.md`, `config.example.yaml`, `src/deploy/README.md`,
`src/deploy/vein.env.example`. **Depends on:** Task 2.

- [ ] **Step 1: Write the failing tests**

A test client gets an address to come from:

````diff
diff --git a/src/server/internal/httpapi/fixture_test.go b/src/server/internal/httpapi/fixture_test.go
--- a/src/server/internal/httpapi/fixture_test.go
+++ b/src/server/internal/httpapi/fixture_test.go
@@ -163,6 +163,7 @@ type client struct {
 	host    string
 	cookies map[string]*http.Cookie
 	header  http.Header // extra headers for every request
+	remote  string      // the address requests come from; empty is httptest's, 192.0.2.1:1234
 }
 
 // do sends a request with body, as JSON if it is not nil, and returns the
@@ -179,6 +180,9 @@ func (c *client) do(method, path string, body any) *http.Response {
 	}
 	req := httptest.NewRequest(method, path, r)
 	req.Host = c.host
+	if c.remote != "" {
+		req.RemoteAddr = c.remote
+	}
 	if body != nil {
 		req.Header.Set("Content-Type", "application/json")
 	}
````

The API tests: failures across staff IDs and both routes count together;
then one answer for every staff ID, and the person's own count untouched;
another address unaffected; the window's end; a success that does not
clear; the person's own lock from many addresses; a trusted proxy; the one
log line.

`src/server/internal/httpapi/signin_limit_test.go` (new):

````go
package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// withSignInLimit returns f with a server that refuses a client address
// after limit failed sign-ins in 15 minutes, behind the trusted proxies.
func withSignInLimit(f orgFixture, limit int, trusted ...netip.Prefix) orgFixture {
	f.srv = newServer(Deps{Pool: f.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: f.clock.Now,
		SignInLimit: limit, SignInWindow: 15 * time.Minute, TrustedProxies: trusted}, routes)
	return f
}

// clientAt returns a browser whose requests come from remote, an
// address and port.
func (f orgFixture) clientAt(t *testing.T, remote string) *client {
	c := f.client(t)
	c.remote = remote
	return c
}

// failedAttempts returns person personID's count of failed sign-ins.
func (f orgFixture) failedAttempts(t *testing.T, personID string) int {
	t.Helper()
	var n int
	testdb.InOrg(t, f.pool, f.org.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT failed_attempts FROM credentials WHERE person_id = $1", personID).Scan(&n)
	})
	return n
}

// signInAttempt is one sign-in a browser sends.
type signInAttempt struct {
	path string
	body map[string]string
}

func passwordAttempt(staffID, password string) signInAttempt {
	return signInAttempt{"/api/v1/session", map[string]string{"staffId": staffID, "password": password}}
}

func codeAttempt(staffID, code string) signInAttempt {
	return signInAttempt{"/api/v1/session/code", map[string]string{"staffId": staffID, "code": code}}
}

// AC-68: failed sign-ins from one address, across any staff IDs, count
// together; past the limit every sign-in from the address is refused, with
// one answer whether or not the staff ID exists, until the window ends.
// Another address is not refused.
func TestAC68SignInIsRefusedFromAnAddressPastTheLimit(t *testing.T) {
	pool := testdb.New(t)
	f := withSignInLimit(newOrgFixture(t, pool, nil), 5)
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	f.signedIn(t, ann)
	bee := f.addPerson(t, "N0002", "Bee", f.ward.ID)
	beeCode := f.invite(t, bee.ID)
	ward := f.clientAt(t, "203.0.113.7:50000")
	until := f.clock.Now().Add(15 * time.Minute).UTC().Format(time.RFC3339)

	t.Run("AC-68/failed sign-ins across staff IDs and both routes count together", func(t *testing.T) {
		for _, a := range []signInAttempt{
			passwordAttempt("N0001", "wrong password"), passwordAttempt("NOBODY1", "wrong password"),
			codeAttempt("N0002", "00000-00000"), passwordAttempt("NOBODY2", "wrong password"), codeAttempt("NOBODY3", "00000-00000"),
		} {
			expectError(t, ward.do(http.MethodPost, a.path, a.body), http.StatusUnauthorized, "invalid_credentials")
		}
	})
	annFailed := f.failedAttempts(t, ann.ID)
	t.Run("AC-68/then every sign-in from the address is refused alike, whether or not the staff ID exists", func(t *testing.T) {
		var first string
		for i, a := range []signInAttempt{
			passwordAttempt("N0001", testPassword), passwordAttempt("NOBODY4", testPassword),
			codeAttempt("N0002", beeCode), codeAttempt("NOBODY5", beeCode),
		} {
			resp := ward.do(http.MethodPost, a.path, a.body)
			b := string(readBody(t, resp))
			if resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(b, `"code":"locked"`) || !strings.Contains(b, `"until":"`+until+`"`) {
				t.Errorf("attempt %d = %d %s, want 429 locked until %s", i, resp.StatusCode, b, until)
			}
			if i == 0 {
				first = b
			} else if b != first {
				t.Errorf("attempt %d answered %s, attempt 0 %s; want one answer", i, b, first)
			}
		}
		if len(ward.cookies) != 0 {
			t.Errorf("refused sign-ins set cookies %v", ward.cookies)
		}
	})
	t.Run("AC-68/a refused attempt never reaches the person's credentials", func(t *testing.T) {
		if got := f.failedAttempts(t, ann.ID); got != annFailed {
			t.Errorf("Ann's failed attempts = %d after the refusals, want %d as before them", got, annFailed)
		}
	})
	t.Run("AC-68/another address signs in", func(t *testing.T) {
		f.clientAt(t, "198.51.100.9:40000").mustDo(http.MethodPost, "/api/v1/session",
			map[string]string{"staffId": "N0001", "password": testPassword}, http.StatusOK)
	})
	t.Run("AC-68/once the window ends the address signs in again, the refused code unused", func(t *testing.T) {
		f.clock.advance(15 * time.Minute)
		ward.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": "N0002", "code": beeCode}, http.StatusOK)
	})
}

// AC-68: a sign-in that works does not clear the address's count, so
// knowing one password does not let a spray go on.
func TestAC68ASuccessDoesNotClearTheAddressCount(t *testing.T) {
	pool := testdb.New(t)
	f := withSignInLimit(newOrgFixture(t, pool, nil), 3)
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	f.signedIn(t, ann)
	ward := f.clientAt(t, "203.0.113.7:50000")
	for _, staffID := range []string{"NOBODY1", "NOBODY2"} {
		expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": staffID, "password": "guess 1"}),
			http.StatusUnauthorized, "invalid_credentials")
	}
	ward.mustDo(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "N0001", "password": testPassword}, http.StatusOK)
	expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "NOBODY3", "password": "guess 1"}),
		http.StatusUnauthorized, "invalid_credentials")
	expectError(t, ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "N0001", "password": testPassword}),
		http.StatusTooManyRequests, "locked")
}

// AC-68: a person's own lockout works as before when each wrong password
// comes from another address, none of them near the address limit.
func TestAC68APersonsOwnLockoutKeepsWorking(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil) // the default limit
	ann := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	f.signedIn(t, ann)
	for i := range auth.MaxFailedAttempts {
		expectError(t, f.clientAt(t, fmt.Sprintf("203.0.113.%d:1", i+1)).do(http.MethodPost, "/api/v1/session",
			map[string]string{"staffId": "N0001", "password": "wrong password"}), http.StatusUnauthorized, "invalid_credentials")
	}
	d := expectError(t, f.clientAt(t, "198.51.100.9:1").do(http.MethodPost, "/api/v1/session",
		map[string]string{"staffId": "N0001", "password": testPassword}), http.StatusTooManyRequests, "locked")
	if want := f.clock.Now().Add(auth.LockoutDuration).UTC().Format(time.RFC3339); d.Params["until"] != want {
		t.Errorf("AC-68: Ann locked until %v, want %s, her own lock", d.Params["until"], want)
	}
}

// AC-68: behind a trusted proxy each client counts under its own address,
// which X-Forwarded-For gives; a client cannot change the address it
// counts under by writing the header itself, behind a proxy or not.
func TestAC68BehindATrustedProxyEachClientCountsApart(t *testing.T) {
	pool := testdb.New(t)
	base := newOrgFixture(t, pool, nil)
	ann := base.addPerson(t, "N0001", "Ann", base.ward.ID)
	base.signedIn(t, ann)
	fail := func(c *client, forwardedFor string) *http.Response {
		c.header = http.Header{"X-Forwarded-For": {forwardedFor}}
		return c.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "NOBODY", "password": "guess 1"})
	}

	t.Run("AC-68/behind the proxy, one client's failures refuse that client only", func(t *testing.T) {
		f := withSignInLimit(base, 2, netip.MustParsePrefix("10.0.0.0/8"))
		proxy := f.clientAt(t, "10.0.0.1:443")
		for range 2 {
			expectError(t, fail(proxy, "203.0.113.7"), http.StatusUnauthorized, "invalid_credentials")
		}
		expectError(t, fail(proxy, "203.0.113.7"), http.StatusTooManyRequests, "locked")
		expectError(t, fail(proxy, "198.51.100.1, 203.0.113.7"), http.StatusTooManyRequests, "locked")
		proxy.header = http.Header{"X-Forwarded-For": {"198.51.100.9"}}
		proxy.mustDo(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "N0001", "password": testPassword}, http.StatusOK)
	})
	t.Run("AC-68/with no proxy trusted, the header changes nothing", func(t *testing.T) {
		f := withSignInLimit(base, 2)
		ward := f.clientAt(t, "203.0.113.7:50000")
		expectError(t, fail(ward, "198.51.100.1"), http.StatusUnauthorized, "invalid_credentials")
		expectError(t, fail(ward, "198.51.100.2"), http.StatusUnauthorized, "invalid_credentials")
		expectError(t, fail(ward, "198.51.100.3"), http.StatusTooManyRequests, "locked")
	})
}

// AC-68: the attempt that brings an address to the limit is logged once,
// with the address and the end of the window, never the staff ID or the
// password.
func TestAC68ReachingTheLimitIsLoggedOnce(t *testing.T) {
	pool := testdb.New(t)
	f := withSignInLimit(newOrgFixture(t, pool, nil), 2)
	ward := f.clientAt(t, "203.0.113.7:50000")
	logs := recordJSONLog(t)
	for range 4 {
		ward.do(http.MethodPost, "/api/v1/session", map[string]string{"staffId": "SPRAYED", "password": "guess one"})
	}
	var lines []map[string]any
	for _, line := range logs() {
		if strings.HasPrefix(line["msg"].(string), "api: too many failed sign-ins") {
			lines = append(lines, line)
		}
	}
	until := f.clock.Now().Add(15 * time.Minute).UTC().Format(time.RFC3339)
	if len(lines) != 1 || lines[0]["client_addr"] != "203.0.113.7" || lines[0]["until"] != until || lines[0]["level"] != "WARN" {
		t.Fatalf("AC-68: lines = %v, want one WARN naming 203.0.113.7 until %s", lines, until)
	}
	for k, v := range lines[0] {
		if s, ok := v.(string); ok && (strings.Contains(s, "SPRAYED") || strings.Contains(s, "guess one")) {
			t.Errorf("AC-68: field %s = %q carries the staff ID or the password", k, s)
		}
	}
}
````

The settings, from the environment or the YAML file:

`src/server/cmd/vein-api/signin_limit_test.go` (new):

````go
package main

import (
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// AC-68: the limit per address, its window and the trusted proxies come
// from the server's settings, the YAML file included, with defaults high
// enough for a ward behind one address; a bad value stops serve, naming the
// variable and never quoting the value.
func TestAC68TheSignInLimitComesFromTheSettings(t *testing.T) {
	t.Run("AC-68/unset, 100 failed sign-ins in 15 minutes, and no proxy trusted", func(t *testing.T) {
		d, err := serverDeps(nil, envOf(nil))
		if err != nil || d.SignInLimit != 100 || d.SignInWindow != 15*time.Minute || d.TrustedProxies != nil {
			t.Errorf("serverDeps = limit %d, window %v, proxies %v, error %v; want 100, 15m, none",
				d.SignInLimit, d.SignInWindow, d.TrustedProxies, err)
		}
	})
	t.Run("AC-68/set in the YAML file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "vein.yaml")
		yaml := "vein:\n  signin:\n    address_limit: 300\n    address_window: 30m\n  trusted_proxies:\n    - 10.0.0.0/8\n    - 2001:db8::1\n"
		if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		getenv, err := loadConfig(envOf(map[string]string{"VEIN_CONFIG": path}))
		if err != nil {
			t.Fatal(err)
		}
		d, err := serverDeps(nil, getenv)
		want := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("2001:db8::1/128")}
		if err != nil || d.SignInLimit != 300 || d.SignInWindow != 30*time.Minute || !slices.Equal(d.TrustedProxies, want) {
			t.Errorf("serverDeps = limit %d, window %v, proxies %v, error %v; want 300, 30m, %v",
				d.SignInLimit, d.SignInWindow, d.TrustedProxies, err, want)
		}
	})
	t.Run("AC-68/a bad value is refused by the variable's name", func(t *testing.T) {
		for _, tc := range []struct{ name, value string }{
			{"VEIN_SIGNIN_ADDRESS_LIMIT", "0"}, {"VEIN_SIGNIN_ADDRESS_LIMIT", "-5"}, {"VEIN_SIGNIN_ADDRESS_LIMIT", "1.5"},
			{"VEIN_SIGNIN_ADDRESS_LIMIT", "s3cret"}, {"VEIN_SIGNIN_ADDRESS_WINDOW", "30s"}, {"VEIN_SIGNIN_ADDRESS_WINDOW", "25h"},
			{"VEIN_SIGNIN_ADDRESS_WINDOW", "15"}, {"VEIN_SIGNIN_ADDRESS_WINDOW", "s3cret"}, {"VEIN_TRUSTED_PROXIES", "10.0.0.1,s3cret"},
		} {
			_, err := serverDeps(nil, envOf(map[string]string{tc.name: tc.value}))
			if err == nil || !strings.HasPrefix(err.Error(), tc.name) || strings.Contains(err.Error(), "s3cret") {
				t.Errorf("%s=%s: serverDeps = %v, want an error naming the variable, never quoting the value", tc.name, tc.value, err)
			}
		}
	})
}
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 -run TestAC68 ./internal/httpapi/ ./cmd/vein-api/`

Expected: FAIL, the fields do not exist yet:

```
cmd/vein-api/signin_limit_test.go:20:22: d.SignInLimit undefined (type httpapi.Deps has no field or method SignInLimit)
internal/httpapi/signin_limit_test.go:22:3: unknown field SignInLimit in struct literal of type Deps
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/httpapi [build failed]
FAIL	github.com/ChanatpakornS/Vein/src/server/cmd/vein-api [build failed]
```

- [ ] **Step 3: Refuse and count in the API**

The check runs right after the `call` is built in `serve`, so after
`orgOf` (an unknown host keeps its 404) and before the body is read.
Under concurrent requests an address can pass the check a few times
before the failure that reaches the limit is counted; that overshoot is
bounded by the requests in flight and does not matter for a spray.

````diff
diff --git a/src/server/internal/httpapi/api.go b/src/server/internal/httpapi/api.go
--- a/src/server/internal/httpapi/api.go
+++ b/src/server/internal/httpapi/api.go
@@ -10,12 +10,14 @@ import (
 	"mime"
 	"net"
 	"net/http"
+	"net/netip"
 	"net/url"
 	"strings"
 	"time"
 
 	"github.com/jackc/pgx/v5"
 
+	"github.com/ChanatpakornS/Vein/src/server/internal/addrlimit"
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
 	"github.com/ChanatpakornS/Vein/src/server/internal/line"
@@ -69,6 +71,16 @@ type Deps struct {
 	// Web answers every path the API and /healthz do not take: the app,
 	// from NewWebApp or, in development, NewWebDevProxy. nil serves no app.
 	Web http.Handler
+	// SignInLimit and SignInWindow refuse sign-in from a client address
+	// once it has had SignInLimit failed sign-ins within SignInWindow,
+	// until the window ends (AC-68); zero means addrlimit.DefaultLimit and
+	// addrlimit.DefaultWindow.
+	SignInLimit  int
+	SignInWindow time.Duration
+	// TrustedProxies are the proxies in front of the server whose
+	// X-Forwarded-For names the client (see addrlimit.ClientAddr); none,
+	// the default, when the server faces the internet itself.
+	TrustedProxies []netip.Prefix
 }
 
 // NewServer returns the handler for all of Vein: GET /healthz, the JSON API
@@ -90,6 +102,8 @@ type server struct {
 	// channelOf reads the organisation's own LINE channel: line.GetChannel,
 	// which a test may replace to make the read fail.
 	channelOf func(ctx context.Context, tx pgx.Tx) (line.Channel, error)
+	// signInLimit counts failed sign-ins per client address (AC-68).
+	signInLimit *addrlimit.Limiter
 }
 
 // ServeHTTP answers r with the route its method and path match. Each
@@ -117,10 +131,16 @@ func newServer(d Deps, table []route) *server {
 	if d.NewLINE == nil {
 		d.NewLINE = func(id, secret string) line.Provider { return &line.LoginClient{ChannelID: id, ChannelSecret: secret} }
 	}
+	if d.SignInLimit == 0 {
+		d.SignInLimit = addrlimit.DefaultLimit
+	}
+	if d.SignInWindow == 0 {
+		d.SignInWindow = addrlimit.DefaultWindow
+	}
 	d.BaseDomain = strings.ToLower(d.BaseDomain)
 	mux := http.NewServeMux()
 	s := &server{Deps: d, routes: table, mux: mux, prepareSlots: make(chan struct{}, maxPrepares),
-		channelOf: line.GetChannel}
+		channelOf: line.GetChannel, signInLimit: addrlimit.New(d.SignInLimit, d.SignInWindow)}
 	mux.HandleFunc("GET /healthz", healthz(d.Pool))
 	for i := range table {
 		rt := &table[i]
@@ -176,6 +196,10 @@ type route struct {
 	// the route's access refuses is sent to, with 303, instead of a JSON
 	// error.
 	failTo string
+	// limited, for a sign-in route, refuses a client address past the
+	// sign-in limit before the body is read, and lets the handler count a
+	// refused sign-in against it with signInFailed (AC-68).
+	limited bool
 }
 
 // call is one request to a route, inside the transaction db.InOrg scoped to
@@ -191,6 +215,7 @@ type call struct {
 	host      string // the host orgID was found by: lowercase, no trailing dot, with any port
 	now       time.Time
 	principal auth.Principal // zero without a session
+	addr      netip.Addr     // the client's address, on a limited route
 	grants    rbac.Grants    // a permitted route's caller's grants
 	tree      *org.Tree      // loaded by the first loadTree
 	body      any            // the decoded request body, if the route reads one
@@ -227,6 +252,15 @@ func (s *server) serve(w http.ResponseWriter, r *http.Request, rt *route) {
 		logging.Set(ctx, logging.OrgKey, orgID)
 	}
 	c := &call{ctx: ctx, w: w, r: r, srv: s, route: rt, orgID: orgID, host: host}
+	if rt.limited {
+		// Before the body and the database: a refused address costs
+		// neither, and its answer cannot depend on the staff ID it sent.
+		c.addr = addrlimit.ClientAddr(r, s.TrustedProxies)
+		if until, refused := s.signInLimit.Refused(c.addr, s.Now()); refused {
+			s.fail(ctx, w, r, rt, &auth.LockedError{Until: until})
+			return
+		}
+	}
 	if rt.body != nil {
 		// Read the whole body before taking a database connection, so a
 		// client that sends it slowly holds none.
diff --git a/src/server/internal/httpapi/routes.go b/src/server/internal/httpapi/routes.go
--- a/src/server/internal/httpapi/routes.go
+++ b/src/server/internal/httpapi/routes.go
@@ -7,6 +7,7 @@ import (
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/line"
+	"github.com/ChanatpakornS/Vein/src/server/internal/logging"
 	"github.com/ChanatpakornS/Vein/src/server/internal/org"
 	"github.com/ChanatpakornS/Vein/src/server/internal/people"
 	"github.com/ChanatpakornS/Vein/src/server/internal/rbac"
@@ -17,8 +18,9 @@ import (
 // these routes with the same access and permission.
 var routes = []route{
 	{method: http.MethodGet, path: "/api/v1/org", access: public, handle: getOrg},
-	{method: http.MethodPost, path: "/api/v1/session", access: public, body: bodyOf[signInBody], handle: signIn},
-	{method: http.MethodPost, path: "/api/v1/session/code", access: public, body: bodyOf[signInWithCodeBody], handle: signInWithCode},
+	{method: http.MethodPost, path: "/api/v1/session", access: public, body: bodyOf[signInBody], handle: signIn, limited: true},
+	{method: http.MethodPost, path: "/api/v1/session/code", access: public, body: bodyOf[signInWithCodeBody], handle: signInWithCode,
+		limited: true},
 	{method: http.MethodGet, path: "/api/v1/session", access: signedIn, handle: getSession},
 	{method: http.MethodDelete, path: "/api/v1/session", access: signedIn, handle: signOut},
 	{method: http.MethodPut, path: "/api/v1/session/password", access: signedIn, body: bodyOf[setPasswordBody], handle: setPassword},
@@ -222,9 +224,7 @@ func signIn(c *call) (int, any, error) {
 	in := c.body.(*signInBody)
 	s, err := auth.SignIn(c.ctx, c.tx, c.srv.Hasher, in.StaffID, in.Password, c.now)
 	if err != nil {
-		// A refused sign-in counts as a failed attempt; commit the count.
-		c.keepOnError = isSignInRefusal(err)
-		return 0, nil, err
+		return c.signInFailed(err)
 	}
 	return c.signedInAs(s)
 }
@@ -238,8 +238,7 @@ func signInWithCode(c *call) (int, any, error) {
 	in := c.body.(*signInWithCodeBody)
 	s, err := auth.SignInWithCode(c.ctx, c.tx, c.srv.Hasher, in.StaffID, in.Code, c.now)
 	if err != nil {
-		c.keepOnError = isSignInRefusal(err)
-		return 0, nil, err
+		return c.signInFailed(err)
 	}
 	return c.signedInAs(s)
 }
@@ -250,6 +249,22 @@ func isSignInRefusal(err error) bool {
 	return errors.Is(err, auth.ErrInvalidCredentials) || errors.Is(err, auth.ErrLocked)
 }
 
+// signInFailed answers a sign-in that failed with err. A refusal is a
+// failed attempt: the transaction is kept, so the person's count is
+// (AC-09), and the attempt counts against the client's address (AC-68).
+// The attempt that brings the address to the limit is logged, once, with
+// the address and the end of its window, for the operator.
+func (c *call) signInFailed(err error) (int, any, error) {
+	if isSignInRefusal(err) {
+		c.keepOnError = true
+		if until, reached := c.srv.signInLimit.Fail(c.addr, c.now); reached {
+			logging.Warn(c.ctx, "api: too many failed sign-ins from one address; refusing its sign-ins until the window ends",
+				logging.Route(c.route.path), "client_addr", c.addr.String(), "until", until.UTC())
+		}
+	}
+	return 0, nil, err
+}
+
 func getSession(c *call) (int, any, error) {
 	body, err := c.session(c.principal)
 	if err != nil {
````

- [ ] **Step 4: Read the settings**

An error names the variable and never quotes the value; a YAML list for
`vein.trusted_proxies` reaches the variable comma-joined, as
`internal/config` joins every list.

````diff
diff --git a/src/server/cmd/vein-api/main.go b/src/server/cmd/vein-api/main.go
--- a/src/server/cmd/vein-api/main.go
+++ b/src/server/cmd/vein-api/main.go
@@ -64,13 +64,16 @@ import (
 	"log/slog"
 	"net"
 	"net/http"
+	"net/netip"
 	"net/url"
 	"os"
 	"os/signal"
+	"strconv"
 	"strings"
 	"syscall"
 	"time"
 
+	"github.com/ChanatpakornS/Vein/src/server/internal/addrlimit"
 	"github.com/ChanatpakornS/Vein/src/server/internal/auth"
 	"github.com/ChanatpakornS/Vein/src/server/internal/config"
 	"github.com/ChanatpakornS/Vein/src/server/internal/db"
@@ -362,10 +365,12 @@ func serveTLS(ctx context.Context, s *tlsSettings, deps httpapi.Deps, listen lis
 // VEIN_BASE_DOMAIN, and Secure session cookies everywhere but on the default
 // base domain, localhost, which development reaches over plain HTTP, and the
 // LINE Login channel from VEIN_LINE_CHANNEL_ID and VEIN_LINE_CHANNEL_SECRET;
-// without both, LINE linking answers that it is unavailable; and the app
-// (see webApp). It returns an error if VEIN_BASE_DOMAIN is not a bare domain
-// (see baseDomain), if only one of the LINE variables is set, naming them
-// and never their values, or if the app's setting is refused.
+// without both, LINE linking answers that it is unavailable; the app (see
+// webApp); and the sign-in limit per client address and the trusted proxies
+// (see signInLimit and trustedProxies). It returns an error if
+// VEIN_BASE_DOMAIN is not a bare domain (see baseDomain), if only one of the
+// LINE variables is set, naming them and never their values, or if the
+// app's, the limit's or the proxies' setting is refused.
 func serverDeps(pool *db.AppPool, getenv func(string) string) (httpapi.Deps, error) {
 	domain, err := baseDomain(getenv)
 	if err != nil {
@@ -388,9 +393,53 @@ func serverDeps(pool *db.AppPool, getenv func(string) string) (httpapi.Deps, err
 	if d.Web, err = webApp(getenv, domain); err != nil {
 		return httpapi.Deps{}, err
 	}
+	if d.SignInLimit, d.SignInWindow, err = signInLimit(getenv); err != nil {
+		return httpapi.Deps{}, err
+	}
+	if d.TrustedProxies, err = trustedProxies(getenv); err != nil {
+		return httpapi.Deps{}, err
+	}
 	return d, nil
 }
 
+// signInLimit returns how many failed sign-ins a client address may make
+// within how long before its sign-ins are refused until that time is over
+// (AC-68): VEIN_SIGNIN_ADDRESS_LIMIT, a whole number of at least 1, and
+// VEIN_SIGNIN_ADDRESS_WINDOW, a Go duration from 1m to 24h, or addrlimit's
+// defaults when unset. It returns an error naming the variable, not its
+// value, for any other value.
+func signInLimit(getenv func(string) string) (int, time.Duration, error) {
+	limit, window := addrlimit.DefaultLimit, addrlimit.DefaultWindow
+	if v := strings.TrimSpace(getenv("VEIN_SIGNIN_ADDRESS_LIMIT")); v != "" {
+		n, err := strconv.Atoi(v)
+		if err != nil || n < 1 {
+			return 0, 0, errors.New("VEIN_SIGNIN_ADDRESS_LIMIT must be a whole number of failed sign-ins, at least 1, such as 100")
+		}
+		limit = n
+	}
+	if v := strings.TrimSpace(getenv("VEIN_SIGNIN_ADDRESS_WINDOW")); v != "" {
+		d, err := time.ParseDuration(v)
+		if err != nil || d < time.Minute || d > 24*time.Hour {
+			return 0, 0, errors.New("VEIN_SIGNIN_ADDRESS_WINDOW must be a duration from 1m to 24h, such as 15m")
+		}
+		window = d
+	}
+	return limit, window, nil
+}
+
+// trustedProxies returns the proxies in front of the server whose
+// X-Forwarded-For names the client (see addrlimit.ClientAddr), from
+// VEIN_TRUSTED_PROXIES: IP addresses and CIDR prefixes separated by commas,
+// or none when unset, as when vein-api serves HTTPS itself (src/deploy). It
+// returns an error naming the variable and the position of a bad item.
+func trustedProxies(getenv func(string) string) ([]netip.Prefix, error) {
+	p, err := addrlimit.ParseTrusted(getenv("VEIN_TRUSTED_PROXIES"))
+	if err != nil {
+		return nil, fmt.Errorf("VEIN_TRUSTED_PROXIES: %w", err)
+	}
+	return p, nil
+}
+
 // webApp returns the handler for the app: the static export in VEIN_WEB_DIR,
 // read now, or, in development, a proxy to the Next dev server at
 // VEIN_WEB_DEV_URL; nil, serving no app, when neither is set. It returns an
````

- [ ] **Step 5: Document the settings and the proxy rule**

````diff
diff --git a/src/deploy/README.md b/src/deploy/README.md
--- a/src/deploy/README.md
+++ b/src/deploy/README.md
@@ -94,6 +94,14 @@ to HTTPS. A name that is not an organisation's address gets no
 certificate, so wildcard DNS cannot make it spend the domain's quota.
 Every HTTPS answer carries `Strict-Transport-Security: max-age=63072000`.
 
+With no proxy in front, the address a request comes from is the client's,
+which the sign-in limit per address counts under (AC-68), so
+`VEIN_TRUSTED_PROXIES` stays unset. A proxy or load balancer put in front
+later must append the client's address to `X-Forwarded-For`, and its own
+addresses go in `VEIN_TRUSTED_PROXIES`; otherwise every sign-in counts
+under the proxy's address, and a hundred mistyped passwords anywhere
+refuse everyone for 15 minutes.
+
 DNS needs one wildcard record, `*.<base domain>`, pointing at the server
 (see Hosting). A new organisation needs no DNS or certificate step:
 `vein-api create-org`, then open its address.
diff --git a/src/deploy/vein.env.example b/src/deploy/vein.env.example
--- a/src/deploy/vein.env.example
+++ b/src/deploy/vein.env.example
@@ -33,6 +33,14 @@ VEIN_LOG_FORMAT=json
 # vein-api and check that systemctl is-active vein-api prints active.
 #VEIN_NOTIFY_INTERVAL=30s
 #VEIN_LINE_PUSH=on
+# Sign-in (AC-68): a client address with VEIN_SIGNIN_ADDRESS_LIMIT failed
+# sign-ins (default 100) within VEIN_SIGNIN_ADDRESS_WINDOW (default 15m) is
+# refused until the window ends. vein-api serves HTTPS itself here, with no
+# proxy in front, so VEIN_TRUSTED_PROXIES stays unset; set it only if a
+# proxy or load balancer is put in front (README, HTTPS).
+#VEIN_SIGNIN_ADDRESS_LIMIT=100
+#VEIN_SIGNIN_ADDRESS_WINDOW=15m
+#VEIN_TRUSTED_PROXIES=
 # PDPA (AC-61): Vein erases the staff deactivated a year ago or more when
 # vein-api starts and then every VEIN_ANONYMISE_INTERVAL (default 1h; at
 # least 1s, or 0 to turn it off), a duration with its unit; any other
diff --git a/src/server/README.md b/src/server/README.md
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -154,6 +154,8 @@ and refuses to start on a bad one:
 | `VEIN_ANONYMISE_INTERVAL` | `1h` | How often the server anonymises, in every organisation, the staff deactivated a year ago or more and not yet erased (AC-61), as an erasure does: a Go duration of at least `1s`, or `0` to turn the anonymiser off. It starts once the server listens; a failed round is logged and tried again at the next one, and an organisation where some people fail to erase keeps the others' erasures. A shutdown during a round lets the organisation in progress finish and commit, for up to ten seconds, and skips the rest. Each round then deletes, in every organisation, the sessions and LINE link requests that expired more than a day ago (AC-67), and logs how many; `0` turns that off too. |
 | `VEIN_LINE_PUSH` | unset: off | `on` to push notices to people's linked LINE accounts through each organisation's LINE Official Account (its Messaging API channel access token, `PUT /api/v1/settings/line`); `off` or unset to push nothing, so every notice stays in the app and waits, and is never sent once it is more than a day old. Off unless set, so no test or development server sends LINE a message. |
 | `VEIN_ACME_EMAIL` | unset | The contact Let's Encrypt writes to about the certificates; serve logs a warning at startup when it is empty. |
+| `VEIN_SIGNIN_ADDRESS_LIMIT`, `VEIN_SIGNIN_ADDRESS_WINDOW` | `100`, `15m` | Password spraying (AC-68): once a client address has had this many failed sign-ins, across any staff IDs, within the window, which starts at its first failure, every sign-in from it answers 429 `locked` until the window ends, whether or not the staff ID exists and before any is looked up. A whole number of at least 1, and a Go duration from `1m` to `24h`. A hospital may reach Vein from one NAT address, so keep the limit well above its staff's mistyped passwords in one window; the server logs a warning naming the address each time one reaches it. The counts are in memory: a restart clears them. Each person's own lock, 10 wrong secrets in a row for 15 minutes, works as before. |
+| `VEIN_TRUSTED_PROXIES` | unset: none | The proxies in front of the server, as IP addresses or CIDR prefixes separated by commas (a list in the YAML file), such as `10.0.0.0/8`. A request from one of them is counted under the right-most address of `X-Forwarded-For` that is not one of them; with none set, `X-Forwarded-For` is never read and a request counts under the address that connected. Leave it unset while `vein-api` serves HTTPS itself, as `src/deploy` does; behind a proxy, set it, or every sign-in counts under the proxy's address. |
 | `VEIN_ACME_DIRECTORY` | Let's Encrypt | The ACME directory, an `https` URL; `https://acme-staging-v02.api.letsencrypt.org/directory` for a trial run, whose certificates no browser trusts. |
 
 Create an organisation with its first Org Admin, who gets a one-time code
diff --git a/src/server/config.example.yaml b/src/server/config.example.yaml
--- a/src/server/config.example.yaml
+++ b/src/server/config.example.yaml
@@ -17,3 +17,7 @@ vein:
   # notify:interval: 30s                 # VEIN_NOTIFY_INTERVAL
   # sweep:interval: 1m                   # VEIN_SWEEP_INTERVAL
   # line:push: "off"                     # VEIN_LINE_PUSH: on or off
+  # signin:address_limit: 100            # VEIN_SIGNIN_ADDRESS_LIMIT
+  # signin:address_window: 15m           # VEIN_SIGNIN_ADDRESS_WINDOW
+  # trusted_proxies:                     # VEIN_TRUSTED_PROXIES: only behind a proxy
+  #   - 10.0.0.0/8
````

- [ ] **Step 6: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, then
`go test -race -count=1 ./internal/addrlimit/ ./internal/httpapi/ ./cmd/vein-api/`

Expected: `ok` for each (the `httpapi` suite takes several minutes).

- [ ] **Step 7: Commit**

```bash
git add src/server src/deploy
git commit -m "VEIN-NNN feat(server): refuse sign-in from an address past the failed sign-in limit"
```

---

## Task 4: Check the LINE ID token's nonce, issuer, audience and expiry

**Delivers:** AC-69 in full. **Files:** `internal/line/login.go`,
`store.go`, `login_test.go`, `nonce_test.go` (new);
`internal/httpapi/line.go`, `line_checks_test.go` (new), and the five
tests whose stand-ins for LINE implement `line.Provider`;
`src/server/README.md`. **Depends on:** Task 3 (order only).

- [ ] **Step 1: Write the failing tests**

The nonce is one per request and not guessable from another's:

`src/server/internal/line/nonce_test.go` (new):

````go
package line_test

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// AC-69: each link request has its own nonce, the one its consent screen
// is given, which Claim returns with the request; it is never the state.
func TestAC69EachLinkRequestHasItsOwnNonce(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	s := newSignedIn(t, pool)
	var ann, bee string
	testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
		var err error
		if ann, err = line.Begin(ctx, tx, s.ann.ID, s.annS.ID, t0); err != nil {
			return err
		}
		bee, err = line.Begin(ctx, tx, s.bee.ID, s.beeS.ID, t0)
		return err
	})
	t.Run("AC-69/the claimed request carries the nonce issued with its state", func(t *testing.T) {
		var r line.Request
		testdb.InOrg(t, pool, s.org.ID, func(tx pgx.Tx) error {
			var err error
			r, err = line.Claim(ctx, tx, s.annS.ID, ann, t0.Add(time.Minute))
			return err
		})
		if r.Nonce != line.Nonce(ann) {
			t.Errorf("claimed nonce %q, want %q", r.Nonce, line.Nonce(ann))
		}
	})
	t.Run("AC-69/each request's nonce is its own and is not its state", func(t *testing.T) {
		a, b := line.Nonce(ann), line.Nonce(bee)
		if a == b || a == ann || a != line.Nonce(ann) || !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(a) {
			t.Errorf("nonces %q and %q for states %q and %q; want two different, stable, URL-safe values that are not the states", a, b, ann, bee)
		}
	})
}
````

`LoginClient` against an `httptest` LINE whose verify endpoint answers the
claims a case chooses, with the client's clock fixed. Each refusal names
its check and the client never quotes a claim:

````diff
diff --git a/src/server/internal/line/login_test.go b/src/server/internal/line/login_test.go
--- a/src/server/internal/line/login_test.go
+++ b/src/server/internal/line/login_test.go
@@ -2,12 +2,14 @@ package line_test
 
 import (
 	"context"
+	"encoding/json"
 	"errors"
 	"net/http"
 	"net/http/httptest"
 	"net/url"
 	"strings"
 	"testing"
+	"time"
 
 	"github.com/ChanatpakornS/Vein/src/server/internal/line"
 )
@@ -19,18 +21,30 @@ const (
 	lineUser      = "U4af4980629f9b4d4b3d7c4f2a2b4c6d8"
 )
 
+// verifiedAt is the time the clients of these tests check ID tokens at.
+var verifiedAt = time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)
+
+// requestNonce is the nonce issued for the link request these tests answer.
+var requestNonce = line.Nonce("Ckk8x3S7n1Lr2u0yQe5WmTq9Zp4Hd6Va1Bf3Gj7Kc2M")
+
 // lineServer answers as LINE Login v2.1 does, in the shapes its reference
 // documents (https://developers.line.biz/en/reference/line-login/): the
 // token endpoint turns a code into tokens, and the verify endpoint turns an
-// ID token into its claims. It fails the test on a request LINE would
-// refuse.
+// ID token into its claims: LINE's issuer, the channel aud, the subject
+// sub, an expiry an hour after verifiedAt and the nonce the call sends,
+// which claims, if set, changes first. It fails the test on a request LINE
+// would refuse.
 type lineServer struct {
 	t                *testing.T
 	code, idToken    string
 	aud, sub         string
+	claims           func(map[string]any)
 	tokenStatus      int
 	tokenError       string // the error body of a refused token call; empty means invalid_grant's
+	verifyStatus     int
+	verifyError      string // the error body of a refused verify call
 	tokens, verifies int
+	nonceSent        string // the nonce the verify call sent
 }
 
 func (s *lineServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
@@ -65,8 +79,18 @@ func (s *lineServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
 		if r.PostForm.Get("id_token") != s.idToken || r.PostForm.Get("client_id") != channelID {
 			s.t.Errorf("verify form = %q", r.PostForm.Encode())
 		}
-		_, _ = w.Write([]byte(`{"iss":"https://access.line.me","sub":"` + s.sub + `","aud":"` + s.aud +
-			`","exp":1504169092,"iat":1504263657,"amr":["pwd"]}`))
+		s.nonceSent = r.PostForm.Get("nonce")
+		if s.verifyStatus != 0 {
+			w.WriteHeader(s.verifyStatus)
+			_, _ = w.Write([]byte(s.verifyError))
+			return
+		}
+		claims := map[string]any{"iss": "https://access.line.me", "sub": s.sub, "aud": s.aud,
+			"exp": verifiedAt.Add(time.Hour).Unix(), "iat": verifiedAt.Unix(), "nonce": s.nonceSent, "amr": []string{"pwd"}}
+		if s.claims != nil {
+			s.claims(claims)
+		}
+		_ = json.NewEncoder(w).Encode(claims)
 	default:
 		http.NotFound(w, r)
 	}
@@ -77,12 +101,13 @@ func newClient(t *testing.T, s *lineServer) *line.LoginClient {
 	srv := httptest.NewServer(s)
 	t.Cleanup(srv.Close)
 	return &line.LoginClient{ChannelID: channelID, ChannelSecret: channelSecret,
-		TokenEndpoint: srv.URL + "/oauth2/v2.1/token", VerifyEndpoint: srv.URL + "/oauth2/v2.1/verify", HTTP: srv.Client()}
+		TokenEndpoint: srv.URL + "/oauth2/v2.1/token", VerifyEndpoint: srv.URL + "/oauth2/v2.1/verify", HTTP: srv.Client(),
+		Now: func() time.Time { return verifiedAt }}
 }
 
 func TestAC09AuthorizeURLAsksLINEForTheUserIDOnly(t *testing.T) {
 	c := &line.LoginClient{ChannelID: channelID, ChannelSecret: channelSecret}
-	u, err := url.Parse(c.AuthorizeURL("st4te", redirectURI))
+	u, err := url.Parse(c.AuthorizeURL("st4te", "n0nce", redirectURI))
 	if err != nil {
 		t.Fatal(err)
 	}
@@ -90,7 +115,7 @@ func TestAC09AuthorizeURLAsksLINEForTheUserIDOnly(t *testing.T) {
 		t.Errorf("endpoint = %s, want %s", u.Scheme+"://"+u.Host+u.Path, line.AuthorizeEndpoint)
 	}
 	want := url.Values{"response_type": {"code"}, "client_id": {channelID}, "redirect_uri": {redirectURI},
-		"state": {"st4te"}, "scope": {"openid"}}
+		"state": {"st4te"}, "scope": {"openid"}, "nonce": {"n0nce"}}
 	if u.Query().Encode() != want.Encode() {
 		t.Errorf("query = %q, want %q", u.Query().Encode(), want.Encode())
 	}
@@ -101,10 +126,13 @@ func TestAC09AuthorizeURLAsksLINEForTheUserIDOnly(t *testing.T) {
 
 func TestAC09UserIDExchangesTheCodeAndVerifiesTheToken(t *testing.T) {
 	s := &lineServer{t: t, code: "abcd1234", idToken: "eyJhbGciOiJIUzI1NiJ9.e30.sig", aud: channelID, sub: lineUser}
-	got, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI)
+	got, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI, requestNonce)
 	if err != nil || got != lineUser {
 		t.Fatalf("UserID = %q, %v; want %s", got, err, lineUser)
 	}
+	if s.nonceSent != requestNonce {
+		t.Errorf("verify sent nonce %q, want the request's, for LINE to check too", s.nonceSent)
+	}
 	if s.tokens != 1 || s.verifies != 1 {
 		t.Errorf("token calls %d, verify calls %d; want one each", s.tokens, s.verifies)
 	}
@@ -124,7 +152,7 @@ func TestUserIDRefusesWhatLINEDoesNotConfirm(t *testing.T) {
 		t.Run(tc.name, func(t *testing.T) {
 			s := tc.s
 			s.t = t
-			_, err := newClient(t, &s).UserID(context.Background(), "abcd1234", redirectURI)
+			_, err := newClient(t, &s).UserID(context.Background(), "abcd1234", redirectURI, requestNonce)
 			if !errors.Is(err, line.ErrExchange) {
 				t.Errorf("UserID = %v, want ErrExchange", err)
 			}
@@ -136,7 +164,7 @@ func TestUserIDRefusesWhatLINEDoesNotConfirm(t *testing.T) {
 	t.Run("LINE cannot be reached", func(t *testing.T) {
 		c := &line.LoginClient{ChannelID: channelID, ChannelSecret: channelSecret,
 			TokenEndpoint: "http://127.0.0.1:1/oauth2/v2.1/token"}
-		if _, err := c.UserID(context.Background(), "abcd1234", redirectURI); !errors.Is(err, line.ErrExchange) {
+		if _, err := c.UserID(context.Background(), "abcd1234", redirectURI, requestNonce); !errors.Is(err, line.ErrExchange) {
 			t.Errorf("UserID = %v, want ErrExchange", err)
 		}
 	})
@@ -162,7 +190,7 @@ func TestUserIDNamesLINEsError(t *testing.T) {
 	for _, tc := range tests {
 		t.Run(tc.name, func(t *testing.T) {
 			s := &lineServer{t: t, code: "abcd1234", tokenStatus: tc.status, tokenError: tc.body}
-			_, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI)
+			_, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI, requestNonce)
 			if !errors.Is(err, line.ErrExchange) {
 				t.Fatalf("UserID = %v, want ErrExchange", err)
 			}
@@ -179,3 +207,53 @@ func TestUserIDNamesLINEsError(t *testing.T) {
 		})
 	}
 }
+
+// AC-69: LINE's ID token links no one unless it carries the nonce issued
+// for this link request, LINE is its issuer, the organisation's LOGIN
+// channel its audience, and it has not expired. The error says which check
+// failed and quotes no claim.
+func TestAC69UserIDRefusesAnIDTokenNotIssuedForThisRequest(t *testing.T) {
+	const otherNonce = "bm9uY2Utb2YtYW5vdGhlci1yZXF1ZXN0LXMzY3JldA"
+	tests := []struct {
+		name   string
+		claims func(map[string]any)
+		want   string
+	}{
+		{"another request's nonce", func(c map[string]any) { c["nonce"] = otherNonce }, "nonce"},
+		{"no nonce", func(c map[string]any) { delete(c, "nonce") }, "nonce"},
+		{"another issuer", func(c map[string]any) { c["iss"] = "https://access.line.me.s3cret.example" }, "issuer"},
+		{"no issuer", func(c map[string]any) { delete(c, "iss") }, "issuer"},
+		{"another channel", func(c map[string]any) { c["aud"] = "1999999999" }, "another channel"},
+		{"expired as it is checked", func(c map[string]any) { c["exp"] = verifiedAt.Unix() }, "expired"},
+		{"expired an hour ago", func(c map[string]any) { c["exp"] = verifiedAt.Add(-time.Hour).Unix() }, "expired"},
+		{"no expiry", func(c map[string]any) { delete(c, "exp") }, "expired"},
+	}
+	for _, tc := range tests {
+		t.Run("AC-69/"+tc.name, func(t *testing.T) {
+			s := &lineServer{t: t, code: "abcd1234", idToken: "x.y.z", aud: channelID, sub: lineUser, claims: tc.claims}
+			got, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI, requestNonce)
+			if got != "" || !errors.Is(err, line.ErrExchange) || !strings.Contains(err.Error(), tc.want) {
+				t.Fatalf("UserID = %q, %v; want no user and ErrExchange naming the %s", got, err, tc.want)
+			}
+			for _, v := range []string{otherNonce, "s3cret", "1999999999", lineUser, "x.y.z"} {
+				if strings.Contains(err.Error(), v) {
+					t.Errorf("error %q quotes %q", err, v)
+				}
+			}
+		})
+	}
+	t.Run("AC-69/LINE's own refusal of the nonce", func(t *testing.T) {
+		s := &lineServer{t: t, code: "abcd1234", idToken: "x.y.z", aud: channelID, sub: lineUser, verifyStatus: http.StatusBadRequest,
+			verifyError: `{"error":"invalid_request","error_description":"Invalid IdToken Nonce."}`}
+		if got, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI, requestNonce); got != "" ||
+			!errors.Is(err, line.ErrExchange) || !strings.Contains(err.Error(), "invalid_request") {
+			t.Errorf("UserID = %q, %v; want ErrExchange with LINE's code", got, err)
+		}
+	})
+	t.Run("AC-69/no nonce to check against asks LINE nothing", func(t *testing.T) {
+		s := &lineServer{t: t, code: "abcd1234", idToken: "x.y.z", aud: channelID, sub: lineUser}
+		if _, err := newClient(t, s).UserID(context.Background(), "abcd1234", redirectURI, ""); !errors.Is(err, line.ErrExchange) || s.tokens != 0 {
+			t.Errorf("UserID with no nonce = %v after %d token calls; want ErrExchange and none", err, s.tokens)
+		}
+	})
+}
````

Through the API: the consent screen gets the request's nonce; each bad
token links nothing and the request cannot be retried with a good one,
without LINE being asked again; an organisation's own channel is the
audience. The stand-in here does not check the nonce itself, as LINE
would, so Vein's own checks are what is proven:

`src/server/internal/httpapi/line_checks_test.go` (new):

````go
package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ChanatpakornS/Vein/src/server/internal/line"
	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// idTokenLINE answers as LINE Login does, at an httptest server, with ID
// tokens whose claims a test chooses. The token endpoint turns a code into
// an ID token; the verify endpoint answers its claims: LINE's issuer, the
// channel, the LINE user the code names, an expiry an hour after now, and
// the nonce the call sends, as for a token issued for the request, which
// the code's change, if any, then alters. It does not refuse a nonce
// itself, as LINE would, so that Vein's own checks are what is proven.
type idTokenLINE struct {
	srv *httptest.Server
	now func() time.Time

	mu      sync.Mutex
	changes map[string]func(claims map[string]any) // by code
	tokens  int                                    // calls to the token endpoint
}

const idTokenChannel = "1660000069"

func newIDTokenLINE(t *testing.T, now func() time.Time) *idTokenLINE {
	l := &idTokenLINE{now: now, changes: map[string]func(map[string]any){}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.tokens++
		l.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"token_type": "Bearer", "id_token": "idtoken." + r.PostFormValue("code")})
	})
	mux.HandleFunc("POST /verify", func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimPrefix(r.PostFormValue("id_token"), "idtoken.")
		user, _ := strings.CutPrefix(code, "code-for-")
		claims := map[string]any{"iss": line.Issuer, "aud": idTokenChannel, "sub": user,
			"exp": l.now().Add(time.Hour).Unix(), "iat": l.now().Unix(), "nonce": r.PostFormValue("nonce")}
		l.mu.Lock()
		if change := l.changes[code]; change != nil {
			change(claims)
		}
		l.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(claims)
	})
	l.srv = httptest.NewServer(mux)
	t.Cleanup(l.srv.Close)
	return l
}

// client returns a LINE Login client for the channel, at l's endpoints.
func (l *idTokenLINE) client() *line.LoginClient {
	return &line.LoginClient{ChannelID: idTokenChannel, ChannelSecret: "secret", TokenEndpoint: l.srv.URL + "/token",
		VerifyEndpoint: l.srv.URL + "/verify", HTTP: l.srv.Client(), Now: l.now}
}

// answer makes the ID token LINE issues for code have claims changed by
// change.
func (l *idTokenLINE) answer(code string, change func(claims map[string]any)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.changes[code] = change
}

func (l *idTokenLINE) tokenCalls() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.tokens
}

// AC-69: the LINE callback links the person only with an ID token issued
// for their own link request: its nonce the one Vein issued for the
// request, LINE its issuer, the organisation's LOGIN channel its audience,
// and not expired. Any other is refused, nothing is linked, and the request
// cannot be retried with another answer.
func TestAC69TheCallbackLinksOnlyWithAnIDTokenForTheRequest(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	fake := newIDTokenLINE(t, f.clock.Now)
	f = f.withLINE(fake.client())

	t.Run("AC-69/the consent screen is given the request's nonce", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "L0000", "Ann", f.ward.ID))
		b := decodeBody[authorizeBody](t, c.mustDo(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusOK))
		u, err := url.Parse(b.AuthorizeURL)
		if err != nil {
			t.Fatal(err)
		}
		if state := u.Query().Get("state"); state == "" || u.Query().Get("nonce") != line.Nonce(state) {
			t.Errorf("authorize URL %s, want the nonce issued for its state", b.AuthorizeURL)
		}
	})
	for i, tc := range []struct {
		name   string
		claims func(map[string]any)
	}{
		{"a nonce other than the one issued for the request", func(c map[string]any) { c["nonce"] = line.Nonce("another request's state") }},
		{"no nonce", func(c map[string]any) { delete(c, "nonce") }},
		{"an issuer other than LINE", func(c map[string]any) { c["iss"] = "https://access.line.me.evil.example" }},
		{"an audience other than the organisation's LOGIN channel", func(c map[string]any) { c["aud"] = "1999999999" }},
		{"an expired token", func(c map[string]any) { c["exp"] = f.clock.Now().Add(-time.Second).Unix() }},
	} {
		t.Run("AC-69/"+tc.name+": nothing is linked, and the request cannot be retried", func(t *testing.T) {
			c := f.signedIn(t, f.addPerson(t, fmt.Sprintf("L%04d", i+1), "Bee", f.ward.ID))
			state, _ := startLink(t, c)
			bad, good := "code-for-"+lineUserID(100+i), "code-for-"+lineUserID(200+i)
			fake.answer(bad, tc.claims)
			if got := comeBack(t, c, url.Values{"code": {bad}, "state": {state}}); got != lineFailed {
				t.Errorf("callback sent the browser to %q, want %q", got, lineFailed)
			}
			if linked(t, c) {
				t.Fatal("linked with the refused token")
			}
			calls := fake.tokenCalls()
			if got := comeBack(t, c, url.Values{"code": {good}, "state": {state}}); got != lineFailed {
				t.Errorf("retry sent the browser to %q, want %q", got, lineFailed)
			}
			if linked(t, c) || fake.tokenCalls() != calls {
				t.Errorf("the retry linked %v after %d more calls to LINE; want nothing linked and LINE not asked", linked(t, c), fake.tokenCalls()-calls)
			}
		})
	}
	t.Run("AC-69/a token issued for the request links the person", func(t *testing.T) {
		c := f.signedIn(t, f.addPerson(t, "L0099", "Cat", f.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(300)}, "state": {state}}); got != lineLinked || !linked(t, c) {
			t.Errorf("callback sent the browser to %q, linked %v; want %q and linked", got, linked(t, c), lineLinked)
		}
	})
}

// AC-69: at an organisation that has connected its own LINE channel, the
// audience must be that channel: a token for the server's channel, which
// linking used before, is refused.
func TestAC69AnOrganisationsOwnChannelIsTheAudience(t *testing.T) {
	s := setUpStaffed(t, newOrgFixture(t, testdb.New(t), nil))
	fake := newIDTokenLINE(t, s.clock.Now)
	s.srv = newServer(Deps{Pool: s.pool, BaseDomain: testBaseDomain, Hasher: fastHasher, Now: s.clock.Now, LINE: fake.client(),
		NewLINE: func(id, secret string) line.Provider {
			c := fake.client()
			c.ChannelID, c.ChannelSecret = id, secret
			return c
		}}, routes)
	s.admin.mustDo(http.MethodPut, "/api/v1/settings/line", lineConnect, http.StatusOK)

	t.Run("AC-69/a token for the server's channel links nothing", func(t *testing.T) {
		c := s.signedIn(t, s.addPerson(t, "L0001", "Lin", s.ward.ID))
		state, _ := startLink(t, c)
		if got := comeBack(t, c, url.Values{"code": {"code-for-" + lineUserID(1)}, "state": {state}}); got != lineFailed || linked(t, c) {
			t.Errorf("callback sent the browser to %q, linked %v; want %q and nothing linked", got, linked(t, c), lineFailed)
		}
	})
	t.Run("AC-69/a token for the organisation's channel links", func(t *testing.T) {
		c := s.signedIn(t, s.addPerson(t, "L0002", "Mon", s.ward.ID))
		state, _ := startLink(t, c)
		code := "code-for-" + lineUserID(2)
		fake.answer(code, func(claims map[string]any) { claims["aud"] = lineConnect["loginChannelId"] })
		if got := comeBack(t, c, url.Values{"code": {code}, "state": {state}}); got != lineLinked || !linked(t, c) {
			t.Errorf("callback sent the browser to %q, linked %v; want %q and linked", got, linked(t, c), lineLinked)
		}
	})
}
````

The stand-ins for LINE in M1's tests take the nonce, and the
`httptest` LINE of VEIN-024's acceptance test answers it, as LINE does:

````diff
diff --git a/src/server/internal/httpapi/line_test.go b/src/server/internal/httpapi/line_test.go
--- a/src/server/internal/httpapi/line_test.go
+++ b/src/server/internal/httpapi/line_test.go
@@ -20,14 +20,15 @@ import (
 )
 
 // fakeLINE stands in for LINE Login: its consent screen is a URL carrying
-// the state, and it confirms a code of the form "code-for-<user ID>".
+// the state and nonce, and it confirms a code of the form
+// "code-for-<user ID>", whatever the nonce; lineLoginServer checks it.
 type fakeLINE struct{}
 
-func (fakeLINE) AuthorizeURL(state, redirectURI string) string {
-	return "https://line.test/authorize?" + url.Values{"state": {state}, "redirect_uri": {redirectURI}}.Encode()
+func (fakeLINE) AuthorizeURL(state, nonce, redirectURI string) string {
+	return "https://line.test/authorize?" + url.Values{"state": {state}, "nonce": {nonce}, "redirect_uri": {redirectURI}}.Encode()
 }
 
-func (fakeLINE) UserID(_ context.Context, code, _ string) (string, error) {
+func (fakeLINE) UserID(_ context.Context, code, _, _ string) (string, error) {
 	if id, ok := strings.CutPrefix(code, "code-for-"); ok {
 		return id, nil
 	}
@@ -215,18 +216,18 @@ type recordingLINE struct {
 	uris []string
 }
 
-func (r *recordingLINE) AuthorizeURL(state, redirectURI string) string {
+func (r *recordingLINE) AuthorizeURL(state, nonce, redirectURI string) string {
 	r.mu.Lock()
 	defer r.mu.Unlock()
 	r.uris = append(r.uris, redirectURI)
-	return r.fakeLINE.AuthorizeURL(state, redirectURI)
+	return r.fakeLINE.AuthorizeURL(state, nonce, redirectURI)
 }
 
-func (r *recordingLINE) UserID(ctx context.Context, code, redirectURI string) (string, error) {
+func (r *recordingLINE) UserID(ctx context.Context, code, redirectURI, nonce string) (string, error) {
 	r.mu.Lock()
 	r.uris = append(r.uris, redirectURI)
 	r.mu.Unlock()
-	return r.fakeLINE.UserID(ctx, code, redirectURI)
+	return r.fakeLINE.UserID(ctx, code, redirectURI, nonce)
 }
 
 // AC-09: the redirect URI is built from the host the organisation was
@@ -396,7 +397,8 @@ func newStalledLINE(t *testing.T) *stalledLINE {
 	})
 	mux.HandleFunc("POST /verify", func(w http.ResponseWriter, r *http.Request) {
 		w.Header().Set("Content-Type", "application/json")
-		_, _ = w.Write([]byte(`{"sub":"` + lineUserID(1) + `","aud":"1660000000"}`))
+		_ = json.NewEncoder(w).Encode(map[string]any{"iss": line.Issuer, "sub": lineUserID(1), "aud": "1660000000",
+			"exp": time.Now().Add(time.Hour).Unix(), "nonce": r.PostFormValue("nonce")})
 	})
 	s.srv = httptest.NewServer(mux)
 	t.Cleanup(s.srv.Close)
diff --git a/src/server/internal/httpapi/settings_test.go b/src/server/internal/httpapi/settings_test.go
--- a/src/server/internal/httpapi/settings_test.go
+++ b/src/server/internal/httpapi/settings_test.go
@@ -47,8 +47,8 @@ type channelLINE struct {
 	channelID string
 }
 
-func (c channelLINE) AuthorizeURL(state, redirectURI string) string {
-	return fakeLINE{}.AuthorizeURL(state, redirectURI) + "&" + url.Values{"client_id": {c.channelID}}.Encode()
+func (c channelLINE) AuthorizeURL(state, nonce, redirectURI string) string {
+	return fakeLINE{}.AuthorizeURL(state, nonce, redirectURI) + "&" + url.Values{"client_id": {c.channelID}}.Encode()
 }
 
 var lineConnect = map[string]string{"loginChannelId": "1650000000", "loginChannelSecret": "0123456789abcdef0123456789abcdef",
diff --git a/src/server/internal/httpapi/vein024_acceptance_test.go b/src/server/internal/httpapi/vein024_acceptance_test.go
--- a/src/server/internal/httpapi/vein024_acceptance_test.go
+++ b/src/server/internal/httpapi/vein024_acceptance_test.go
@@ -49,15 +49,15 @@ type fakeLINEServer struct {
 	mu         sync.Mutex
 	n          int
 	codes      map[string]fakeCode // code → what it was issued for
-	tokens     map[string]string   // ID token → LINE user ID
+	tokens     map[string]fakeCode // ID token → the code's user and nonce
 	tokenCalls int
 	refuse     bool // the token endpoint refuses every code
 }
 
-type fakeCode struct{ user, redirectURI string }
+type fakeCode struct{ user, redirectURI, nonce string }
 
 func newFakeLINEServer(t *testing.T) *fakeLINEServer {
-	f := &fakeLINEServer{t: t, codes: map[string]fakeCode{}, tokens: map[string]string{}}
+	f := &fakeLINEServer{t: t, codes: map[string]fakeCode{}, tokens: map[string]fakeCode{}}
 	mux := http.NewServeMux()
 	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
 		q := r.URL.Query()
@@ -77,7 +77,7 @@ func newFakeLINEServer(t *testing.T) *fakeLINEServer {
 			f.mu.Lock()
 			f.n++
 			code := fmt.Sprintf("code%04d", f.n)
-			f.codes[code] = fakeCode{user: user, redirectURI: q.Get("redirect_uri")}
+			f.codes[code] = fakeCode{user: user, redirectURI: q.Get("redirect_uri"), nonce: q.Get("nonce")}
 			f.mu.Unlock()
 			bq.Set("code", code)
 		}
@@ -99,13 +99,13 @@ func newFakeLINEServer(t *testing.T) *fakeLINEServer {
 		}
 		f.n++
 		tok := fmt.Sprintf("idtoken%04d", f.n)
-		f.tokens[tok] = c.user
+		f.tokens[tok] = c
 		w.Header().Set("Content-Type", "application/json")
 		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 2592000, "scope": "openid", "id_token": tok})
 	})
 	mux.HandleFunc("POST /verify", func(w http.ResponseWriter, r *http.Request) {
 		f.mu.Lock()
-		user, ok := f.tokens[r.PostFormValue("id_token")]
+		tok, ok := f.tokens[r.PostFormValue("id_token")]
 		f.mu.Unlock()
 		if !ok || r.PostFormValue("client_id") != qaChannelID {
 			w.WriteHeader(http.StatusBadRequest)
@@ -113,7 +113,8 @@ func newFakeLINEServer(t *testing.T) *fakeLINEServer {
 			return
 		}
 		w.Header().Set("Content-Type", "application/json")
-		_ = json.NewEncoder(w).Encode(map[string]any{"iss": "https://access.line.me", "sub": user, "aud": qaChannelID, "exp": 1, "iat": 0})
+		_ = json.NewEncoder(w).Encode(map[string]any{"iss": "https://access.line.me", "sub": tok.user, "aud": qaChannelID,
+			"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nonce": tok.nonce})
 	})
 	f.srv = httptest.NewServer(mux)
 	t.Cleanup(f.srv.Close)
diff --git a/src/server/internal/httpapi/vein034_acceptance_test.go b/src/server/internal/httpapi/vein034_acceptance_test.go
--- a/src/server/internal/httpapi/vein034_acceptance_test.go
+++ b/src/server/internal/httpapi/vein034_acceptance_test.go
@@ -80,11 +80,11 @@ func (c *qa034Calls) snapshot() (made, codes []string) {
 	return append([]string(nil), c.made...), append([]string(nil), c.codes...)
 }
 
-func (l qa034LINE) AuthorizeURL(state, redirectURI string) string {
+func (l qa034LINE) AuthorizeURL(state, _, redirectURI string) string {
 	return "https://line.test/authorize?" + url.Values{"client_id": {l.name}, "state": {state}, "redirect_uri": {redirectURI}}.Encode()
 }
 
-func (l qa034LINE) UserID(_ context.Context, code, _ string) (string, error) {
+func (l qa034LINE) UserID(_ context.Context, code, _, _ string) (string, error) {
 	l.log.add(&l.log.codes, l.name+":"+code)
 	if id, ok := strings.CutPrefix(code, "code-for-"); ok {
 		return id, nil
diff --git a/src/server/internal/httpapi/vein056_acceptance_test.go b/src/server/internal/httpapi/vein056_acceptance_test.go
--- a/src/server/internal/httpapi/vein056_acceptance_test.go
+++ b/src/server/internal/httpapi/vein056_acceptance_test.go
@@ -28,11 +28,11 @@ import (
 // session never calls it; it only has to be there.
 type qa056LINE struct{}
 
-func (qa056LINE) AuthorizeURL(state, redirectURI string) string {
+func (qa056LINE) AuthorizeURL(state, _, _ string) string {
 	return "https://line.qa/authorize?state=" + state
 }
 
-func (qa056LINE) UserID(context.Context, string, string) (string, error) {
+func (qa056LINE) UserID(context.Context, string, string, string) (string, error) {
 	return "", line.ErrExchange
 }
 
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 -run TestAC69 ./internal/line/ ./internal/httpapi/`

Expected: FAIL, the nonce does not exist yet (shortened):

```
internal/line/login_test.go:28:25: undefined: line.Nonce
internal/line/login_test.go:105:3: unknown field Now in struct literal of type line.LoginClient
internal/line/login_test.go:110:55: too many arguments in call to c.AuthorizeURL
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/line [build failed]
internal/httpapi/line_checks_test.go:49:40: undefined: line.Issuer
internal/httpapi/line_test.go:73:44: cannot use fakeLINE{} (value of struct type fakeLINE) as line.Provider value in argument to newOrgFixture(t, pool, nil).withLINE: fakeLINE does not implement line.Provider (wrong type for method AuthorizeURL)
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/httpapi [build failed]
```

- [ ] **Step 3: Issue the nonce and check the token**

`Provider` changes shape: `AuthorizeURL(state, nonce, redirectURI)` and
`UserID(ctx, code, redirectURI, nonce)`. `UserID` refuses an empty nonce
before it calls LINE.

````diff
diff --git a/src/server/internal/httpapi/line.go b/src/server/internal/httpapi/line.go
--- a/src/server/internal/httpapi/line.go
+++ b/src/server/internal/httpapi/line.go
@@ -49,16 +49,18 @@ func startLineLink(c *call) (int, any, error) {
 	if err != nil {
 		return 0, nil, err
 	}
-	return http.StatusOK, authorizeBody{AuthorizeURL: provider.AuthorizeURL(state, c.lineRedirectURI())}, nil
+	return http.StatusOK, authorizeBody{AuthorizeURL: provider.AuthorizeURL(state, line.Nonce(state), c.lineRedirectURI())}, nil
 }
 
 // finishLineLink is where LINE sends the browser back. It claims the
 // session's request by its state and commits, so the state works once and
 // only for the session that consented; then, holding no transaction, has
-// LINE confirm the code; then links the person in a new transaction. A
-// failure between the two leaves the state used, which is safe. Every
-// outcome sends the browser back to the app's LINE page; a failure's cause
-// goes to the log, a failure to read the organisation's channel included.
+// LINE confirm the code, refusing an ID token not issued for this request
+// (AC-69); then links the person in a new transaction. A failure between
+// the two leaves the state used, which is safe: a refused answer cannot be
+// retried with another. Every outcome sends the browser back to the app's
+// LINE page; a failure's cause goes to the log, a failure to read the
+// organisation's channel included.
 func finishLineLink(c *call) (int, any, error) {
 	q := c.r.URL.Query()
 	provider, own, err := c.lineProvider()
@@ -100,11 +102,12 @@ func finishLineLink(c *call) (int, any, error) {
 func back(to string) (int, any, error) { return http.StatusSeeOther, redirect{location: to}, nil }
 
 // confirmLink has LINE turn code into the person's LINE user ID, with no
-// transaction held, then links them under the consent req records and
-// audits it in a transaction of its own. channelChanged, for the log, says
-// whether the organisation's channel changed since the person consented.
+// transaction held, checking the ID token against req's nonce, then links
+// them under the consent req records and audits it in a transaction of its
+// own. channelChanged, for the log, says whether the organisation's channel
+// changed since the person consented.
 func (c *call) confirmLink(provider line.Provider, channelChanged string, req line.Request, code string) (int, any, error) {
-	userID, err := provider.UserID(c.ctx, code, c.lineRedirectURI())
+	userID, err := provider.UserID(c.ctx, code, c.lineRedirectURI(), req.Nonce)
 	if err != nil {
 		logging.Warn(c.ctx, "api: LINE did not confirm a link", logging.Route(c.route.path), logging.Person(req.PersonID),
 			"channel_changed", channelChanged, "err", err)
diff --git a/src/server/internal/line/login.go b/src/server/internal/line/login.go
--- a/src/server/internal/line/login.go
+++ b/src/server/internal/line/login.go
@@ -14,16 +14,19 @@ import (
 	"net/url"
 	"regexp"
 	"strings"
+	"time"
 )
 
 // Provider is LINE Login, or a stand-in for it in tests.
 type Provider interface {
 	// AuthorizeURL returns the address of LINE's consent screen, which sends
-	// the person back to redirectURI with a code and the given state.
-	AuthorizeURL(state, redirectURI string) string
+	// the person back to redirectURI with a code and the given state, and
+	// has LINE put nonce in the ID token it issues for the code.
+	AuthorizeURL(state, nonce, redirectURI string) string
 	// UserID exchanges the code LINE sent back to redirectURI for the LINE
-	// user ID of the person who consented.
-	UserID(ctx context.Context, code, redirectURI string) (string, error)
+	// user ID of the person who consented. It refuses an ID token that does
+	// not carry nonce, the one issued for this request (AC-69).
+	UserID(ctx context.Context, code, redirectURI, nonce string) (string, error)
 }
 
 // LINE Login v2.1 endpoints
@@ -34,6 +37,9 @@ const (
 	VerifyEndpoint    = "https://api.line.me/oauth2/v2.1/verify"
 )
 
+// Issuer is the issuer of every ID token LINE Login issues.
+const Issuer = "https://access.line.me"
+
 // ErrExchange reports that LINE did not turn a code into a user ID: the code
 // was wrong, used or old, or LINE could not be reached. Its text never
 // carries a token or the channel secret.
@@ -53,25 +59,37 @@ type LoginClient struct {
 	// timeout. A client given here must set its own Timeout: only ctx
 	// bounds a request otherwise.
 	HTTP *http.Client
+	// Now returns the current time, which an ID token must not have
+	// expired at; nil means time.Now.
+	Now func() time.Time
 }
 
 // AuthorizeURL returns LINE's consent screen for the channel, asking only
-// for the openid scope: Vein needs the user ID, nothing else.
-func (c *LoginClient) AuthorizeURL(state, redirectURI string) string {
+// for the openid scope: Vein needs the user ID, nothing else. LINE puts
+// nonce in the ID token it issues for the person's answer.
+func (c *LoginClient) AuthorizeURL(state, nonce, redirectURI string) string {
 	q := url.Values{
 		"response_type": {"code"},
 		"client_id":     {c.ChannelID},
 		"redirect_uri":  {redirectURI},
 		"state":         {state},
 		"scope":         {"openid"},
+		"nonce":         {nonce},
 	}
 	return or(c.AuthorizeEndpoint, AuthorizeEndpoint) + "?" + q.Encode()
 }
 
 // UserID exchanges code for an ID token at the token endpoint, has LINE
-// verify the token for the channel, and returns its subject, the user ID.
-// Every failure returns an error wrapping ErrExchange.
-func (c *LoginClient) UserID(ctx context.Context, code, redirectURI string) (string, error) {
+// verify the token for the channel and nonce, and returns its subject, the
+// user ID, once it has checked the claims LINE answers itself, as OpenID
+// Connect asks (AC-69): the issuer is LINE, the audience is the channel,
+// the token has not expired, and its nonce is nonce, so a token LINE issued
+// for another request is refused. Every failure returns an error wrapping
+// ErrExchange, which says which check failed and quotes no claim.
+func (c *LoginClient) UserID(ctx context.Context, code, redirectURI, nonce string) (string, error) {
+	if nonce == "" {
+		return "", fmt.Errorf("no nonce to check the ID token against: %w", ErrExchange)
+	}
 	var token struct {
 		IDToken string `json:"id_token"`
 	}
@@ -88,19 +106,39 @@ func (c *LoginClient) UserID(ctx context.Context, code, redirectURI string) (str
 		return "", fmt.Errorf("token: no ID token: %w", ErrExchange)
 	}
 	var claims struct {
-		Sub string `json:"sub"`
-		Aud string `json:"aud"`
+		Iss   string `json:"iss"`
+		Sub   string `json:"sub"`
+		Aud   string `json:"aud"`
+		Exp   int64  `json:"exp"`
+		Nonce string `json:"nonce"`
 	}
 	if err := c.post(ctx, or(c.VerifyEndpoint, VerifyEndpoint), url.Values{
 		"id_token":  {token.IDToken},
 		"client_id": {c.ChannelID},
+		"nonce":     {nonce},
 	}, &claims); err != nil {
 		return "", fmt.Errorf("verify: %w", err)
 	}
-	if claims.Aud != c.ChannelID || !userIDFormat.MatchString(claims.Sub) {
-		return "", fmt.Errorf("verify: the token is not for this channel, or has no user ID: %w", ErrExchange)
+	now := time.Now
+	if c.Now != nil {
+		now = c.Now
+	}
+	var refused string
+	switch {
+	case claims.Iss != Issuer:
+		refused = "the ID token's issuer is not LINE"
+	case claims.Aud != c.ChannelID:
+		refused = "the ID token is for another channel"
+	case !now().Before(time.Unix(claims.Exp, 0)):
+		refused = "the ID token has expired"
+	case claims.Nonce != nonce:
+		refused = "the ID token's nonce is not this request's"
+	case !userIDFormat.MatchString(claims.Sub):
+		refused = "the ID token has no user ID"
+	default:
+		return claims.Sub, nil
 	}
-	return claims.Sub, nil
+	return "", fmt.Errorf("verify: %s: %w", refused, ErrExchange)
 }
 
 // post sends form to endpoint and decodes a 200 response's JSON into v.
diff --git a/src/server/internal/line/store.go b/src/server/internal/line/store.go
--- a/src/server/internal/line/store.go
+++ b/src/server/internal/line/store.go
@@ -32,6 +32,21 @@ var (
 type Request struct {
 	PersonID    string
 	ConsentedAt time.Time
+	// Nonce is the nonce issued for the request, which LINE's ID token for
+	// the person's answer must carry (AC-69).
+	Nonce string
+}
+
+// Nonce returns the nonce Vein issues for the link request whose state is
+// state. LINE puts it in the ID token it issues for the person's answer,
+// and the callback refuses a token without it (AC-69), so a token LINE
+// issued for another request, or another person's, links no one. It is
+// derived from the state, which is random, works once, and only for the
+// session that consented, so the request stores nothing more; the state
+// and the nonce travel together in the consent screen's address.
+func Nonce(state string) string {
+	sum := sha256.Sum256([]byte("vein-line-nonce:" + state))
+	return base64.RawURLEncoding.EncodeToString(sum[:])
 }
 
 // Begin records, in the organisation tx is scoped to, that person personID,
@@ -68,9 +83,11 @@ func Begin(ctx context.Context, tx pgx.Tx, personID, sessionID string, now time.
 }
 
 // Claim finds and deletes the request state names for session sessionID in
-// the organisation tx is scoped to, and returns it. A state that is
-// malformed, unknown, used, expired at now, or another session's returns
-// ErrUnknownState.
+// the organisation tx is scoped to, and returns it with its nonce. A state
+// that is malformed, unknown, used, expired at now, or another session's
+// returns ErrUnknownState. Once the claim commits, the request cannot be
+// claimed again, so a refused answer from LINE cannot be retried with
+// another.
 func Claim(ctx context.Context, tx pgx.Tx, sessionID, state string, now time.Time) (Request, error) {
 	if db.CheckID(sessionID) != nil || len(state) != base64.RawURLEncoding.EncodedLen(32) {
 		return Request{}, ErrUnknownState
@@ -88,6 +105,7 @@ func Claim(ctx context.Context, tx pgx.Tx, sessionID, state string, now time.Tim
 	if err != nil {
 		return Request{}, fmt.Errorf("claim LINE link request: %w", err)
 	}
+	r.Nonce = Nonce(state)
 	return r, nil
 }
 
````

````diff
diff --git a/src/server/README.md b/src/server/README.md
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -342,7 +342,7 @@ With Docker, `docker compose down -v` resets everything.
 | `internal/addrlimit` | Counting failed sign-ins per client network address, in memory, and finding a request's client address behind trusted proxies (AC-68) |
 | `internal/rbac` | The permission catalogue, built-in and custom roles, assignments |
 | `internal/audit` | The append-only audit log's writer, and its reader for the audit viewer (`GET /api/v1/audit-events`, AC-50) |
-| `internal/line` | LINE Login, the people's LINE links and the organisation's LINE channels, and the Messaging API that pushes messages (`Messenger`); `internal/line/linetest` stands in for LINE in tests |
+| `internal/line` | LINE Login, which links a person only with an ID token issued for their own link request, by its nonce, issuer, audience and expiry (AC-69), the people's LINE links and the organisation's LINE channels, and the Messaging API that pushes messages (`Messenger`); `internal/line/linetest` stands in for LINE in tests |
 | `internal/notify` | The notification work no request does: the reminders before the cutoff, the daily digests, pushing the outbox's notices to LINE, and the loop that serve runs |
 | `internal/eligibility` | Who may book a shift (structural checks) |
 | `internal/config` | Reading settings from a YAML file and an env file under the environment (see [Settings in a YAML file](#settings-in-a-yaml-file)) |
````

- [ ] **Step 4: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, then
`go test -race -count=1 ./internal/line/ ./internal/httpapi/`

Expected: `ok` for both.

- [ ] **Step 5: Commit**

```bash
git add src/server/internal/line src/server/internal/httpapi src/server/README.md
git commit -m "VEIN-NNN fix(line): link only with an ID token issued for the link request"
```

---

## Task 5: Name the session cookie `__Host-vein_session` and check the story in CI

**Delivers:** AC-70 in full, and this story in CI's coverage step (the
roadmap's rule for a plan's last ticket). **Files:**
`internal/httpapi/api.go`, `session_cookie_test.go` (new), the eight
`httpapi` tests and `cmd/vein-api/journey_test.go` that name the cookie;
`.github/workflows/ci.yml` and `cmd/vein-api/security_story_line_test.go`
(new); `src/server/README.md`; `.claude/skills/typescript-standards/SKILL.md`.
**Depends on:** Task 4; CI's whole-story check needs the tests of Tasks 1
to 4.

- [ ] **Step 1: Write the failing tests**

`src/server/internal/httpapi/session_cookie_test.go` (new):

````go
package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ChanatpakornS/Vein/src/server/internal/testdb"
)

// setCookie returns the one Set-Cookie line of resp, split into the
// cookie's name=value and its attributes in lower case, failing the test
// unless there is exactly one.
func setCookie(t *testing.T, resp *http.Response) (nameValue string, attrs []string) {
	t.Helper()
	lines := resp.Header.Values("Set-Cookie")
	if len(lines) != 1 {
		t.Fatalf("Set-Cookie = %q, want one cookie", lines)
	}
	parts := strings.Split(lines[0], "; ")
	for _, a := range parts[1:] {
		attrs = append(attrs, strings.ToLower(a))
	}
	return parts[0], attrs
}

// hasAttr reports whether attrs holds want, or, for want ending in "=",
// an attribute with that name.
func hasAttr(attrs []string, want string) bool {
	for _, a := range attrs {
		if a == want || (strings.HasSuffix(want, "=") && strings.HasPrefix(a, want)) {
			return true
		}
	}
	return false
}

// AC-70: over HTTPS the session cookie is __Host-vein_session, Secure,
// HttpOnly, on Path=/ and with no Domain, so only the organisation's exact
// host can set or read it; it is cleared with the same attributes, without
// which a browser ignores the clearing; and a cookie under the old name is
// not honoured.
func TestAC70OverHTTPSTheSessionCookieIsHostOnly(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil)
	f.srv = newServer(Deps{Pool: pool, BaseDomain: testBaseDomain, SecureCookies: true, Hasher: fastHasher, Now: f.clock.Now}, routes)
	p := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.client(t)
	resp := c.do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sign-in = %d %s", resp.StatusCode, readBody(t, resp))
	}
	nameValue, attrs := setCookie(t, resp)
	token := strings.TrimPrefix(nameValue, "__Host-vein_session=")

	t.Run("AC-70/the cookie is __Host-vein_session, Secure, HttpOnly, on / and with no Domain", func(t *testing.T) {
		if !strings.HasPrefix(nameValue, "__Host-vein_session=") || token == "" {
			t.Errorf("cookie %q, want __Host-vein_session with the token", nameValue)
		}
		for _, want := range []string{"secure", "httponly", "path=/", "samesite=lax"} {
			if !hasAttr(attrs, want) {
				t.Errorf("attributes %q lack %s", attrs, want)
			}
		}
		if hasAttr(attrs, "domain=") {
			t.Errorf("attributes %q name a Domain", attrs)
		}
	})
	t.Run("AC-70/the session works under it", func(t *testing.T) {
		c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
	})
	t.Run("AC-70/a cookie under the old name, or the development name, is not honoured", func(t *testing.T) {
		for _, name := range []string{"vein_session", devSessionCookie} {
			old := &client{t: t, h: f.srv, host: f.host, cookies: map[string]*http.Cookie{name: {Name: name, Value: token}}}
			expectError(t, old.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
		}
	})
	t.Run("AC-70/signing out clears it with the same name and attributes", func(t *testing.T) {
		resp := c.do(http.MethodDelete, "/api/v1/session", nil)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("sign out = %d", resp.StatusCode)
		}
		nameValue, attrs := setCookie(t, resp)
		if nameValue != "__Host-vein_session=" || !hasAttr(attrs, "secure") || !hasAttr(attrs, "path=/") ||
			!hasAttr(attrs, "max-age=0") || hasAttr(attrs, "domain=") {
			t.Errorf("clearing cookie %q %q, want __Host-vein_session emptied, Secure, on / with no Domain", nameValue, attrs)
		}
	})
}

// AC-70: over plain HTTP on a development host the cookie keeps working,
// under a name the browser accepts without Secure: vein_dev_session, with
// no __Host- or __Secure- prefix. The old name is not honoured there
// either.
func TestAC70OverPlainHTTPTheCookieKeepsWorking(t *testing.T) {
	pool := testdb.New(t)
	f := newOrgFixture(t, pool, nil) // SecureCookies off, as on localhost
	p := f.addPerson(t, "N0001", "Ann", f.ward.ID)
	c := f.client(t)
	resp := c.do(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sign-in = %d %s", resp.StatusCode, readBody(t, resp))
	}
	nameValue, attrs := setCookie(t, resp)
	token := strings.TrimPrefix(nameValue, "vein_dev_session=")
	t.Run("AC-70/the cookie is vein_dev_session, HttpOnly, on / with no Domain, and not Secure", func(t *testing.T) {
		if !strings.HasPrefix(nameValue, "vein_dev_session=") || token == "" || hasAttr(attrs, "secure") ||
			!hasAttr(attrs, "httponly") || !hasAttr(attrs, "path=/") || hasAttr(attrs, "domain=") {
			t.Errorf("cookie %q %q, want vein_dev_session, HttpOnly, on / with no Domain, not Secure", nameValue, attrs)
		}
	})
	t.Run("AC-70/the session works under it", func(t *testing.T) {
		c.mustDo(http.MethodGet, "/api/v1/session", nil, http.StatusOK)
	})
	t.Run("AC-70/a cookie under the old name is not honoured", func(t *testing.T) {
		old := &client{t: t, h: f.srv, host: f.host, cookies: map[string]*http.Cookie{"vein_session": {Name: "vein_session", Value: token}}}
		expectError(t, old.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
	})
}
````

The tests that named the cookie use the constant for the name they mean
(`devSessionCookie` on the test server, which runs without `Secure`), and
the journey through the built server, which runs off `localhost`, reads
`__Host-vein_session`:

````diff
diff --git a/src/server/cmd/vein-api/journey_test.go b/src/server/cmd/vein-api/journey_test.go
--- a/src/server/cmd/vein-api/journey_test.go
+++ b/src/server/cmd/vein-api/journey_test.go
@@ -66,7 +66,7 @@ func (b *browser) do(method, path string, body any) (*http.Response, []byte) {
 		b.t.Fatal(err)
 	}
 	for _, c := range resp.Cookies() {
-		if c.Name == "vein_session" {
+		if c.Name == "__Host-vein_session" {
 			if c.MaxAge < 0 {
 				b.cookie = nil
 			} else {
@@ -172,6 +172,11 @@ func TestAC09AnInvitedPersonSignsInToTheApp(t *testing.T) {
 			t.Fatalf("cookie = %+v, want a host-only Secure HttpOnly session cookie", b.cookie)
 		}
 	})
+	t.Run("AC-70/off localhost, vein-api names the session cookie __Host-vein_session, on / and host-only", func(t *testing.T) {
+		if b.cookie == nil || b.cookie.Name != "__Host-vein_session" || b.cookie.Path != "/" || b.cookie.Domain != "" || !b.cookie.Secure {
+			t.Errorf("cookie = %+v, want __Host-vein_session, Secure, on / with no Domain", b.cookie)
+		}
+	})
 	t.Run("AC-09/until they set a password, member routes refuse them", func(t *testing.T) {
 		b.expect(http.MethodPost, "/api/v1/line/link", map[string]bool{"consent": true}, http.StatusForbidden)
 	})
diff --git a/src/server/internal/httpapi/line_test.go b/src/server/internal/httpapi/line_test.go
--- a/src/server/internal/httpapi/line_test.go
+++ b/src/server/internal/httpapi/line_test.go
@@ -273,13 +273,13 @@ func TestAC09ACallbackWithoutASessionGoesToTheFailurePage(t *testing.T) {
 		t.Run(tc.name, func(t *testing.T) {
 			c := f.client(t)
 			if tc.cookie != "" {
-				c.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: tc.cookie}
+				c.cookies[devSessionCookie] = &http.Cookie{Name: devSessionCookie, Value: tc.cookie}
 			}
 			resp := c.do(http.MethodGet, "/api/v1/line/callback?state=x&code=y", nil)
 			if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != lineFailed {
 				t.Fatalf("callback = %d to %q, want 303 to %q", resp.StatusCode, resp.Header.Get("Location"), lineFailed)
 			}
-			if _, kept := c.cookies[sessionCookie]; kept {
+			if _, kept := c.cookies[devSessionCookie]; kept {
 				t.Error("the session cookie was not cleared")
 			}
 		})
diff --git a/src/server/internal/httpapi/logging_test.go b/src/server/internal/httpapi/logging_test.go
--- a/src/server/internal/httpapi/logging_test.go
+++ b/src/server/internal/httpapi/logging_test.go
@@ -55,7 +55,7 @@ func TestRequestLinesCarryTheRequestAndSessionIDs(t *testing.T) {
 			t.Errorf("request %d: org, user = %q, %q; want %q, %q", i, got[logging.OrgKey], got[logging.UserKey], f.org.ID, p.ID)
 		}
 		corr, _ := got[logging.CorrelationIDKey].(string)
-		if !uuid.MatchString(corr) || corr == c.cookies[sessionCookie].Value {
+		if !uuid.MatchString(corr) || corr == c.cookies[devSessionCookie].Value {
 			t.Errorf("request %d: correlation_id = %q, want the session's row ID", i, got[logging.CorrelationIDKey])
 		}
 		for k, v := range got {
diff --git a/src/server/internal/httpapi/prepare_test.go b/src/server/internal/httpapi/prepare_test.go
--- a/src/server/internal/httpapi/prepare_test.go
+++ b/src/server/internal/httpapi/prepare_test.go
@@ -51,7 +51,7 @@ func TestAC05AnUploadIsPreparedOnlyWithASessionAndAFewAtATime(t *testing.T) {
 	t.Run("AC-05/a session cookie lets the upload be read", func(t *testing.T) {
 		prepares.Store(0)
 		c := f.client(t)
-		c.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: "stale"}
+		c.cookies[devSessionCookie] = &http.Cookie{Name: devSessionCookie, Value: "stale"}
 		expectError(t, c.do(http.MethodPost, "/api/v1/prepared", body), http.StatusUnauthorized, "no_session")
 		if n := prepares.Load(); n != 1 {
 			t.Errorf("prepare ran %d times, want 1", n)
@@ -72,7 +72,7 @@ func TestAC05AnUploadIsPreparedOnlyWithASessionAndAFewAtATime(t *testing.T) {
 		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/prepared", strings.NewReader(`{"file":""}`))
 		req.Host = f.host
 		req.Header.Set("Content-Type", "application/json")
-		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "stale"})
+		req.AddCookie(&http.Cookie{Name: devSessionCookie, Value: "stale"})
 		rec := httptest.NewRecorder()
 		done := make(chan struct{})
 		go func() { srv.ServeHTTP(rec, req); close(done) }()
@@ -91,9 +91,9 @@ func TestAC05AnUploadIsPreparedOnlyWithASessionAndAFewAtATime(t *testing.T) {
 			t.Fatal("prepare is not bounded")
 		}
 		c := f.client(t)
-		c.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: "stale"}
+		c.cookies[devSessionCookie] = &http.Cookie{Name: devSessionCookie, Value: "stale"}
 		for range cap(srv.prepareSlots) + 1 {
-			c.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: "stale"}
+			c.cookies[devSessionCookie] = &http.Cookie{Name: devSessionCookie, Value: "stale"}
 			expectError(t, c.do(http.MethodPost, "/api/v1/prepared", body), http.StatusUnauthorized, "no_session")
 		}
 		if n := len(srv.prepareSlots); n != 0 {
diff --git a/src/server/internal/httpapi/session_test.go b/src/server/internal/httpapi/session_test.go
--- a/src/server/internal/httpapi/session_test.go
+++ b/src/server/internal/httpapi/session_test.go
@@ -29,7 +29,7 @@ func TestAC09SignInOverTheAPI(t *testing.T) {
 		if s.Person.ID != p.ID || s.Person.Name != "Ann" || s.PasswordSet {
 			t.Errorf("session = %+v, want Ann with no password set", s)
 		}
-		ck := c.cookies[sessionCookie]
+		ck := c.cookies[devSessionCookie]
 		if ck == nil || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" || ck.Domain != "" || ck.Secure {
 			t.Errorf("cookie = %+v, want a host-only HttpOnly SameSite=Lax cookie on / (not Secure: SecureCookies is off)", ck)
 		}
@@ -51,7 +51,7 @@ func TestAC09SignInOverTheAPI(t *testing.T) {
 			t.Errorf("after setting a password, session = %+v, want passwordSet", s)
 		}
 		c.mustDo(http.MethodDelete, "/api/v1/session", nil, http.StatusNoContent)
-		if _, ok := c.cookies[sessionCookie]; ok {
+		if _, ok := c.cookies[devSessionCookie]; ok {
 			t.Error("signing out left the cookie set")
 		}
 		expectError(t, c.do(http.MethodGet, "/api/v1/session", nil), http.StatusUnauthorized, "no_session")
@@ -272,7 +272,7 @@ func TestAC09SetPasswordOnAnEndedSessionAnswersNoSession(t *testing.T) {
 	t.Run("AC-09/the refusal is no_session and clears the cookie", func(t *testing.T) {
 		expectError(t, c.do(http.MethodPut, "/api/v1/test/password-after-sign-out", map[string]string{"password": testPassword}),
 			http.StatusUnauthorized, "no_session")
-		if _, ok := c.cookies[sessionCookie]; ok {
+		if _, ok := c.cookies[devSessionCookie]; ok {
 			t.Error("the cookie is still set")
 		}
 	})
@@ -289,7 +289,7 @@ func TestTheSessionCookieIsSecureWhenAsked(t *testing.T) {
 	p := f.addPerson(t, "N0001", "Ann", f.ward.ID)
 	c := f.client(t)
 	c.mustDo(http.MethodPost, "/api/v1/session/code", map[string]string{"staffId": p.StaffID, "code": f.invite(t, p.ID)}, http.StatusOK)
-	if ck := c.cookies[sessionCookie]; ck == nil || !ck.Secure {
+	if ck := c.cookies[hostSessionCookie]; ck == nil || !ck.Secure {
 		t.Errorf("cookie = %+v, want Secure", ck)
 	}
 }
diff --git a/src/server/internal/httpapi/vein022_acceptance_test.go b/src/server/internal/httpapi/vein022_acceptance_test.go
--- a/src/server/internal/httpapi/vein022_acceptance_test.go
+++ b/src/server/internal/httpapi/vein022_acceptance_test.go
@@ -95,7 +95,7 @@ func qaDo(t *testing.T, url, method, host, path, body, token string) (*http.Resp
 		req.Header.Set("Content-Type", "application/json")
 	}
 	if token != "" {
-		req.AddCookie(&http.Cookie{Name: "vein_session", Value: token})
+		req.AddCookie(&http.Cookie{Name: "vein_dev_session", Value: token})
 	}
 	resp, err := http.DefaultClient.Do(req)
 	if err != nil {
@@ -126,7 +126,7 @@ func qaWant(t *testing.T, resp *http.Response, body string, status int, code str
 func qaToken(t *testing.T, resp *http.Response) string {
 	t.Helper()
 	for _, ck := range resp.Cookies() {
-		if ck.Name == "vein_session" && ck.Value != "" {
+		if ck.Name == "vein_dev_session" && ck.Value != "" {
 			return ck.Value
 		}
 	}
@@ -209,7 +209,7 @@ func TestAC09AndAC58SignInJourneyOverRealHTTP(t *testing.T) {
 		req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/session", nil)
 		req.Host = a.host
 		req.Header.Set("Origin", "https://"+b.host)
-		req.AddCookie(&http.Cookie{Name: "vein_session", Value: tok})
+		req.AddCookie(&http.Cookie{Name: "vein_dev_session", Value: tok})
 		r2, err := http.DefaultClient.Do(req)
 		if err != nil {
 			t.Fatal(err)
diff --git a/src/server/internal/httpapi/vein024_acceptance_test.go b/src/server/internal/httpapi/vein024_acceptance_test.go
--- a/src/server/internal/httpapi/vein024_acceptance_test.go
+++ b/src/server/internal/httpapi/vein024_acceptance_test.go
@@ -285,7 +285,7 @@ func (w lineWorld) comeBack(back *url.URL, tok string) (int, string, error) {
 	}
 	req.Host = back.Host
 	if tok != "" {
-		req.AddCookie(&http.Cookie{Name: "vein_session", Value: tok})
+		req.AddCookie(&http.Cookie{Name: "vein_dev_session", Value: tok})
 	}
 	resp, err := noFollow.Do(req)
 	if err != nil {
diff --git a/src/server/internal/httpapi/vein034_acceptance_test.go b/src/server/internal/httpapi/vein034_acceptance_test.go
--- a/src/server/internal/httpapi/vein034_acceptance_test.go
+++ b/src/server/internal/httpapi/vein034_acceptance_test.go
@@ -207,7 +207,7 @@ func qa034Callback(o rbacOrg, token string, q url.Values) string {
 		o.t.Fatal(err)
 	}
 	req.Host = o.host
-	req.AddCookie(&http.Cookie{Name: "vein_session", Value: token})
+	req.AddCookie(&http.Cookie{Name: "vein_dev_session", Value: token})
 	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
 	resp, err := c.Do(req)
 	if err != nil {
diff --git a/src/server/internal/httpapi/vein035_acceptance_test.go b/src/server/internal/httpapi/vein035_acceptance_test.go
--- a/src/server/internal/httpapi/vein035_acceptance_test.go
+++ b/src/server/internal/httpapi/vein035_acceptance_test.go
@@ -463,7 +463,7 @@ func TestAC07ConcurrentMarksRecordAtMostOneEvent(t *testing.T) {
 				}
 				req.Host = o.host
 				req.Header.Set("Content-Type", "application/json")
-				req.AddCookie(&http.Cookie{Name: "vein_session", Value: tok})
+				req.AddCookie(&http.Cookie{Name: "vein_dev_session", Value: tok})
 				<-start
 				resp, err := http.DefaultClient.Do(req)
 				if err != nil {
````

- [ ] **Step 2: Run them and see them fail**

Run: `go test -count=1 -run TestAC70 ./internal/httpapi/`, then
`go test -count=1 -run TestAC09AnInvitedPersonSignsInToTheApp ./cmd/vein-api/`

Expected: FAIL:

```
internal/httpapi/line_test.go:276:15: undefined: devSessionCookie
internal/httpapi/session_cookie_test.go:73:49: undefined: devSessionCookie
FAIL	github.com/ChanatpakornS/Vein/src/server/internal/httpapi [build failed]

--- FAIL: TestAC09AnInvitedPersonSignsInToTheApp (0.28s)
    --- FAIL: …/AC-09/the_invited_person_signs_in_with_staff_ID_and_code,_and_has_no_password_yet (0.08s)
        journey_test.go:172: cookie = , want a host-only Secure HttpOnly session cookie
    --- FAIL: …/AC-70/off_localhost,_vein-api_names_the_session_cookie___Host-vein_session,_on_/_and_host-only (0.00s)
        journey_test.go:177: cookie = , want __Host-vein_session, Secure, on / with no Domain
```

- [ ] **Step 3: Name the cookie by the scheme**

````diff
diff --git a/src/server/internal/httpapi/api.go b/src/server/internal/httpapi/api.go
--- a/src/server/internal/httpapi/api.go
+++ b/src/server/internal/httpapi/api.go
@@ -41,8 +41,27 @@ const defaultBodyTimeout = 10 * time.Second
 // uploaded workbook read, at once; a request waits for a turn.
 const maxPrepares = 4
 
-// sessionCookie is the name of the cookie that holds the session token.
-const sessionCookie = "vein_session"
+// The names of the cookie that holds the session token. Over HTTPS it is
+// __Host-vein_session, which a browser keeps only if it is Secure, has
+// Path=/ and no Domain, so it is bound to the organisation's exact host and
+// no sibling subdomain can set or read it (AC-70). Over plain HTTP, in
+// development, a browser refuses a __Host- cookie, so it is
+// vein_dev_session. The server reads only the name it sets, so a cookie
+// under M1's name, vein_session, is not honoured: each person signs in once
+// after the change.
+const (
+	hostSessionCookie = "__Host-vein_session"
+	devSessionCookie  = "vein_dev_session"
+)
+
+// sessionCookie returns the name of the cookie that holds the session
+// token: hostSessionCookie when cookies are Secure, else devSessionCookie.
+func (s *server) sessionCookie() string {
+	if s.SecureCookies {
+		return hostSessionCookie
+	}
+	return devSessionCookie
+}
 
 // Deps are what the server needs.
 type Deps struct {
@@ -269,7 +288,7 @@ func (s *server) serve(w http.ResponseWriter, r *http.Request, rt *route) {
 		if prepares && rt.access != public {
 			// Preparing costs CPU and memory, so a caller with no session
 			// at all is refused first, as run would refuse them.
-			if _, err := r.Cookie(sessionCookie); err != nil {
+			if _, err := r.Cookie(s.sessionCookie()); err != nil {
 				writeError(w, errNoSession)
 				return
 			}
@@ -337,7 +356,7 @@ type redirect struct{ location string }
 
 // run checks the caller's access and runs the handler.
 func (c *call) run() (int, any, error) {
-	if ck, err := c.r.Cookie(sessionCookie); err == nil {
+	if ck, err := c.r.Cookie(c.srv.sessionCookie()); err == nil {
 		p, err := auth.Lookup(c.ctx, c.tx, ck.Value, c.now)
 		switch {
 		case err == nil:
@@ -376,7 +395,7 @@ func (c *call) run() (int, any, error) {
 			// up leaves the person no grants and ends their session. Look
 			// again, so they answer as signed out, not as forbidden: each
 			// statement sees every commit the one before it saw.
-			if ck, err := c.r.Cookie(sessionCookie); err == nil {
+			if ck, err := c.r.Cookie(c.srv.sessionCookie()); err == nil {
 				_, err := auth.Lookup(c.ctx, c.tx, ck.Value, c.now)
 				if errors.Is(err, auth.ErrNoSession) {
 					c.clearSession()
@@ -500,18 +519,22 @@ func (s *server) decode(w http.ResponseWriter, r *http.Request, v any, limit int
 }
 
 // setSession sets the session cookie for s when the response is written.
+// Domain stays empty, so the cookie is host-only, as the __Host- prefix
+// needs.
 func (c *call) setSession(s auth.Session) {
 	c.cookies = append(c.cookies, &http.Cookie{
-		Name: sessionCookie, Value: s.Token, Path: "/", Expires: s.ExpiresAt,
+		Name: c.srv.sessionCookie(), Value: s.Token, Path: "/", Expires: s.ExpiresAt,
 		MaxAge: int(s.ExpiresAt.Sub(c.now).Seconds()), HttpOnly: true, Secure: c.srv.SecureCookies,
 		SameSite: http.SameSiteLaxMode,
 	})
 }
 
-// clearSession clears the session cookie when the response is written.
+// clearSession clears the session cookie when the response is written,
+// with the attributes it was set with: a browser ignores a __Host- cookie,
+// even one that clears, without them.
 func (c *call) clearSession() {
 	c.cookies = append(c.cookies, &http.Cookie{
-		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: c.srv.SecureCookies,
+		Name: c.srv.sessionCookie(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: c.srv.SecureCookies,
 		SameSite: http.SameSiteLaxMode,
 	})
 }
````

- [ ] **Step 4: Document it**

````diff
diff --git a/.claude/skills/typescript-standards/SKILL.md b/.claude/skills/typescript-standards/SKILL.md
--- a/.claude/skills/typescript-standards/SKILL.md
+++ b/.claude/skills/typescript-standards/SKILL.md
@@ -60,7 +60,8 @@ app built as a static export, which vein-api serves on the API's origin.
   `pnpm gen:api`. Never edit `src/api/schema.ts` by hand; `pnpm check:api`
   fails when it is stale.
 - Keep local UI state in `useState`; derive the rest during render.
-- The session is the `vein_session` cookie, which JavaScript cannot read.
+- The session is the `__Host-vein_session` cookie (`vein_dev_session` over
+  plain HTTP), which JavaScript cannot read.
   Never store a token, code or password in `localStorage`,
   `sessionStorage`, a URL or a log.
 
diff --git a/src/server/README.md b/src/server/README.md
--- a/src/server/README.md
+++ b/src/server/README.md
@@ -143,7 +143,7 @@ and refuses to start on a bad one:
 
 | Variable | Default | Meaning |
 |---|---|---|
-| `VEIN_BASE_DOMAIN` | `localhost` | The domain each organisation is a subdomain of, such as `vein.example`: a bare domain, with no port, scheme or path. Off `localhost`, the session cookie is `Secure`, so serve over HTTPS. |
+| `VEIN_BASE_DOMAIN` | `localhost` | The domain each organisation is a subdomain of, such as `vein.example`: a bare domain, with no port, scheme or path. Off `localhost`, the session cookie is `__Host-vein_session`: `Secure`, `HttpOnly`, on `Path=/` and with no `Domain`, so only the organisation's exact host can set or read it (AC-70); serve over HTTPS. On `localhost`, over plain HTTP, where a browser refuses that name, it is `vein_dev_session`, not `Secure`. A cookie under M1's name, `vein_session`, is not honoured: after the release that renamed it, everyone signs in once. |
 | `VEIN_WEB_DIR` | unset: no app | The app's static export, `../web/out` after `pnpm build` in `src/web`, read once when the server starts, so restart the server after a new build. Every path that `/api` and `GET /healthz` do not take is the app's: the page `<path>.html` or `<path>/index.html`, else the file the path names, else `404.html` with status 404. A path with a segment starting with `.`, other than `.well-known`, is always the 404 page. Each page is sent under a Content-Security-Policy that allows its own inline scripts by their hashes and nothing else inline. |
 | `VEIN_WEB_DEV_URL` | unset | Development only: the address of `pnpm dev` (`next dev`) on this machine, `localhost`, `127.0.0.1` or `[::1]`, such as `http://127.0.0.1:3000`. The server passes the app's paths to it with the host unchanged. Not with `VEIN_WEB_DIR`, and only with the base domain `localhost`. While it is set, `VEIN_ADDR` defaults to `127.0.0.1:8080` and must be a loopback address, since the dev server runs whatever code it is sent. |
 | `VEIN_LINE_CHANNEL_ID`, `VEIN_LINE_CHANNEL_SECRET` | unset: LINE linking answers 503 `line_unavailable` | The LINE Login channel people link LINE through at an organisation that has not connected its own LINE Official Account in Settings (`PUT /api/v1/settings/line`); once it has, linking uses the organisation's channel. Set both or neither; register `https://<slug>.<base domain>/api/v1/line/callback` as each channel's callback URL. |
````

- [ ] **Step 5: Check this story whole in CI**

Task 1 gave CI's `AC coverage` step this story's line in the `done` form;
as the plan's last ticket, this one switches it to `all`, so every AC of
the story must have a passing test (the roadmap's rule, as VEIN-139 did
for data safety). `src/deploy/README.md` (CI, item 5) already describes
both forms and needs no change. The pin, like VEIN-139's:

`src/server/cmd/vein-api/security_story_line_test.go` (new):

````go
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
````

It fails until the line changes
(`go test -count=1 -run VEIN144 ./cmd/vein-api/`, from the re-check):

```
security_story_line_test.go:15: VEIN-144/0 coverage all lines for the security-hardening story, want 1
security_story_line_test.go:18: VEIN-144/the security-hardening story still has a coverage done line
```

````diff
diff --git a/.github/workflows/ci.yml b/.github/workflows/ci.yml
--- a/.github/workflows/ci.yml
+++ b/.github/workflows/ci.yml
@@ -173,7 +173,7 @@ jobs:
           # unchecked; a Go test over the repository fails when one is missing.
           coverage done docs/stories/2026-10-03-vein-m1-design.md || status=1
           coverage all docs/stories/2026-10-18-data-safety.md || status=1
-          coverage done docs/stories/2026-10-18-security-hardening.md || status=1
+          coverage all docs/stories/2026-10-18-security-hardening.md || status=1
           exit "$status"
       - uses: actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2
         if: ${{ !cancelled() }}
````

- [ ] **Step 6: Run them and see them pass**

Run: `gofmt -l .`, `go vet ./...`, then
`go test -race -count=1 ./internal/httpapi/ ./cmd/vein-api/`, then the
whole module as `developer.md` step 5 says. Then the coverage of this
story, from `src/server`:

```bash
go test -count=1 -json ./... > /tmp/go.json
cd ../.. && python3 .claude/scripts/ac_coverage.py \
  --story docs/stories/2026-10-18-security-hardening.md --results /tmp/go.json --check
```

Expected: `ok` for every package; the report lists AC-68 to AC-71 as
`pass` and ends `Check: PASS`.

- [ ] **Step 7: Commit**

```bash
git add src/server .github/workflows/ci.yml .claude/skills/typescript-standards/SKILL.md
git commit -m "VEIN-NNN fix(server): name the session cookie __Host-vein_session; check the story in CI"
```

---

## AC coverage

| AC | Finished by | Proved by |
|---|---|---|
| AC-68 | Task 3 (Task 2 delivers the limiter and the client address) | `internal/addrlimit`: `TestAC68ALimiterRefusesAnAddressUntilTheWindowEnds`, `TestAC68EachNetworkCountsApart`, `TestAC68TheLimiterTracksABoundedNumberOfAddresses`, `TestAC68ConcurrentFailuresAreEachCounted`, `TestAC68TheClientAddressBelievesOnlyTrustedProxies` (13 cases), `TestAC68TheTrustedProxiesAreAddressesAndPrefixes`; `internal/httpapi`: `TestAC68SignInIsRefusedFromAnAddressPastTheLimit` (5), `TestAC68ASuccessDoesNotClearTheAddressCount`, `TestAC68APersonsOwnLockoutKeepsWorking`, `TestAC68BehindATrustedProxyEachClientCountsApart` (2), `TestAC68ReachingTheLimitIsLoggedOnce`; `cmd/vein-api`: `TestAC68TheSignInLimitComesFromTheSettings` (3) |
| AC-69 | Task 4 | `internal/line`: `TestAC69EachLinkRequestHasItsOwnNonce` (2), `TestAC69UserIDRefusesAnIDTokenNotIssuedForThisRequest` (10); `internal/httpapi`: `TestAC69TheCallbackLinksOnlyWithAnIDTokenForTheRequest` (7), `TestAC69AnOrganisationsOwnChannelIsTheAudience` (2) |
| AC-70 | Task 5 | `internal/httpapi`: `TestAC70OverHTTPSTheSessionCookieIsHostOnly` (4), `TestAC70OverPlainHTTPTheCookieKeepsWorking` (3); `cmd/vein-api`: the `AC-70/…` subtest of `TestAC09AnInvitedPersonSignsInToTheApp` |
| AC-71 | Task 1 | `cmd/vein-api`: `TestAC71ACommandErrorNamesThePositionNeverTheValue` (16), `TestAC71CreateOrgReadsItsFlagsInEveryForm`, `TestAC71TheProcessPrintsNoValue` (2) |

## Not in this plan

- **A limit shared between servers:** the counts are per process (D6).
  If Vein ever runs more than one `vein-api`, the limit moves to the
  database or a shared store, in a story of its own.
- **`Forwarded` (RFC 7239):** only `X-Forwarded-For` is read (D1).
- **A CAPTCHA, or slowing an address down before it is refused:** AC-68
  asks for a refusal past a limit, nothing between.
- **Reading `vein_session` during a transition:** AC-70 says the old name
  is not honoured.
- **Plan 1's sweep of expired LINE link requests:** this plan adds no
  column to them, so the sweep needs nothing from it.
- **Release note for the pilot:** everyone signs in once after the
  release with Task 5 (AC-70); the orchestrator puts it in the pull
  request.

## Open questions

1. **Are 100 failed sign-ins in 15 minutes the right default?** A ward,
   or a whole hospital, may share one NAT address. **Recommended:** yes:
   ten people can each reach their own lock in one window first, and a
   spray drops to 400 guesses an hour per address; an operator who sees
   the warning for a NAT raises `VEIN_SIGNIN_ADDRESS_LIMIT`.
2. **May the LINE nonce be derived from the state, with nothing stored?**
   **Recommended:** yes (D8): the state is 32 random bytes, works once and
   only for the consenting session, which is what OpenID Connect asks of a
   nonce; it needs no migration, so it cannot collide with Plan 1's.
   The alternative stores a random nonce in `line_link_requests` (one
   migration, numbered after Plan 1's).
3. **`vein_dev_session` over plain HTTP, and `vein_session` never
   honoured, in development too?** **Recommended:** yes (D10): a browser
   refuses `__Host-` without `Secure`, and one rule everywhere is simpler
   than a transition; a developer signs in once.
4. **May the warning log the client address?** An IP address can be
   personal data under the PDPA. **Recommended:** yes: it is logged once
   per address and window, it is usually a NAT's or an attacker's, the
   operator needs it to act, and it lives as long as the other logs.
5. **Counts in memory, per process?** **Recommended:** yes while Vein runs
   as one `vein-api` (D6); a restart forgets at most one window.
6. **Resolved by Plan 1 (VEIN-132), re-check 2026-10-19:** CI's step
   now checks each story on its own tickets through its `coverage`
   function; Task 1 adds this story's `done` line and Task 5 switches it
   to `all`. The question as asked at the design gate:
   **CI breaks at the first done ticket of any story but M1's.** The
   coverage step passes every done ticket's id to M1's run, and
   `ac_coverage.py` stops with exit 2 on another story's ticket, so
   Plan 1's first done ticket fails CI, before this plan starts.
   **Recommended:** Plan 1's first ticket gives M1's run only M1's
   tickets, with the `done_tickets` function of Task 5, Step 5 here (or
   the orchestrator moves Plan 6's Task 1, `--done`, ahead of Plan 1).
   Task 5 then only adds this story's line.
7. **No switch to turn the address limit off?** **Recommended:** none: a
   very high `VEIN_SIGNIN_ADDRESS_LIMIT` does it, and a switch is one
   more way to leave spraying open by mistake.
