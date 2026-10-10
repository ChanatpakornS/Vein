---
id: VEIN-067
title: Serve HTTPS with automatic certificates
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 4)
acs: []
deferred: []
depends_on: [VEIN-066]
status: done
---

# VEIN-067 — Serve HTTPS with automatic certificates

## Goal

vein-api serves HTTPS with a certificate for each organisation's subdomain through `autocert` (golang.org/x/crypto, already a dependency).

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| — | Enabler; no AC of its own | — |

## Design notes

- Needs a user answer: No to build; Let's Encrypt approval needed before go-live (plan question 8).
- Steps that touch real accounts (AWS, DNS, secrets, certificates, a real deploy) are reviewed files a human applies, marked **(human)** in the plan.
- Size M. The full steps and verified code are in the plan, Task 4.

## Implementation

### Round 1

VEIN-067 is built and committed (not pushed). With `VEIN_TLS_CACHE_DIR` set, vein-api now serves HTTPS with an autocert certificate for each organisation's address. Every check below passed in this round, and the VEIN-064 to VEIN-066 tests still pass.

**Commits:** `709d1f1` VEIN-067 feat: serve HTTPS with automatic certificates

**Files:**
- /home/user/Vein/src/server/cmd/vein-api/tls.go (new): settings, certificate manager, host policy, HSTS header, `serveTLSOn`
- /home/user/Vein/src/server/cmd/vein-api/tls_test.go (new): written first and run red (compile errors from the missing names), then green
- /home/user/Vein/src/server/cmd/vein-api/main.go: usage doc, `org` import, `readTLSSettings` in `serve`, new `serveTLS`
- /home/user/Vein/src/server/README.md: rows for `VEIN_TLS_CACHE_DIR`, `VEIN_HTTPS_ADDR`, `VEIN_ACME_EMAIL`, `VEIN_ACME_DIRECTORY`
- /home/user/Vein/src/deploy/README.md: new "HTTPS" runbook section

**Checks:**
- `gofmt -l .` (src/server) → exit 0, prints nothing
- `go vet ./...` → exit 0
- `GOFLAGS=-mod=readonly go build ./...` → exit 0
- `VEIN_PG_BIN=/usr/lib/postgresql/16/bin VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 19 packages ok
- `git diff --exit-code src/server/go.mod src/server/go.sum` → exit 0, no change. autocert needs only `golang.org/x/net/idna`, and x/net is already required.
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py ... --ticket VEIN-067 --check` → exit 0, Check: PASS (0 ACs, enabler)
- Leftover check on 127.0.0.1:55432 → 0 `vein_scratch_%` roles, 0 such databases

**No outside network in the tests:**
- The HTTPS listener test uses a self-signed certificate and a bare `autocert.Manager{}` HTTP handler.
- The end-to-end `serve` test uses `VEIN_ACME_DIRECTORY=https://acme.invalid/directory`.
- In x/crypto v0.55.0, `GetCertificate` runs the host policy before any cache lookup or ACME call, so an unknown name fails the handshake without contacting any server.

**Plan deviations:**
- The plan's diffs for the two READMEs and `main.go` did not apply with `git apply`, because their line context had drifted since the plan was written. I made the same changes by hand. The Go code and both test files match the plan exactly.
- The plan's `src/deploy/README.md` text has the staging-then-production steps but no approval gate. As you asked, I added that:
  - a note that Let's Encrypt waits on open question 8, so `VEIN_TLS_CACHE_DIR` stays unset on any real server until then;
  - a **(human)** go-live step: staging directory first, then production, with the approval date recorded.
- The same section also gained an HSTS sentence and a paragraph naming the tests.

**Not done:** None. Turning HTTPS on in production is the (human) runbook step and waits for the user to approve Let's Encrypt.


### Round 2

All six fixes are in one commit (not pushed), and every check passed in this round. None of the fixes conflicted with QA's tests: `vein067_qa_acceptance_test.go` is unedited and passes.

**Commits:** `93482bc` VEIN-067 fix: bound and log the host lookup, probe the cache dir, redirect only org addresses (with the two requested trailers)

**Files:**
- /home/user/Vein/src/server/cmd/vein-api/tls.go
- /home/user/Vein/src/server/cmd/vein-api/main.go
- /home/user/Vein/src/server/cmd/vein-api/tls_test.go
- /home/user/Vein/src/server/README.md

**Checks:**
- `gofmt -l .` (src/server) → exit 0, prints nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` → exit 0, all 19 packages ok, QA's VEIN-067 tests included
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-067 --check` → exit 0, Check: PASS (enabler, 0 ACs)
- `git status` after the commit → clean; go.mod and go.sum unchanged
- Leftover check on 127.0.0.1:55432 → 0 `vein_scratch_%` roles, 0 databases
- `/nonexistent` was not created. The tests run as root, so this matters for QA's `/nonexistent/vein-tls` cases.

**Feedback addressed:**
1. **Unbounded, silent lookup** → `hostPolicy(domain, timeout, log, exists)` now limits the lookup to `hostLookupTimeout` (3 s). Any failure other than `db.ErrNotFound`, a timeout included, is logged at ERROR with the host name, and the name is refused either way. `serveTLS` passes `slog.Default()`.
   - Regression tests: `TestTheHostPolicyLogsAndRefusesAFailedLookup` and `TestTheHostPolicyCutsOffALookupThatHangs` (the lookup blocks until its context ends; the test uses a 50 ms timeout and expects `context.DeadlineExceeded` plus a log line). The existing policy test also asserts that not-found refusals log nothing.
2. **Unchecked cache directory** → `readTLSSettings` calls `probeCacheDir` last, after the localhost, dev-proxy and directory-URL checks. It runs `MkdirAll(dir, 0o700)`, then creates, writes, closes and removes a temp file. On failure, startup is refused with an error naming `VEIN_TLS_CACHE_DIR` and the path. The check runs last so that QA's fail-fast cases still get their own messages first.
   - Regression test: `TestReadTLSSettingsRefusesACacheDirectoryItCannotWrite` covers a path that is a file and a path below a file, both directly and through `serve` before it connects. I used file paths rather than chmod because chmod does not stop root from writing.
   - Also added: `TestReadTLSSettingsCreatesTheCacheDirectoryPrivateAndLeavesItEmpty` (mode is 0700, no probe file left).
   - My settings tests now use `t.TempDir()` instead of `/var/lib/vein/tls` and `/c`, which as root would have created real directories.
3. **Redirect for any Host** → new `httpsRedirect(policy)` is passed as the fallback to `m.HTTPHandler`:
   - Host is stripped of its port and checked with the same host policy, so this lookup is bounded too.
   - Not an organisation's address → 404.
   - GET/HEAD → 302 to `https://<host><RequestURI>`.
   - Other methods → 400 "Use HTTPS", as before.
   - Regression test: `TestHTTPSRedirectSendsOnlyAnOrganisationsAddress` (httptest, no network) covers foreign, unknown-slug, bare-domain, nested, suffix-trick and IP Hosts, all 404 with no Location header.
4. **Shadowed `h`** → the closure parameter is renamed `handler`.
5. **TLS version and email** → `tlsConfig(m)` sets `MinVersion: tls.VersionTLS12` (tested by `TestTLSConfigRefusesVersionsBelowTLS12`). `serveTLS` logs a WARN at startup when `VEIN_ACME_EMAIL` is empty.
6. **Weak unknown-address test** → `TestServeOverHTTPSRefusesACertificateForAnUnknownAddress` now points `VEIN_ACME_DIRECTORY` at a local 127.0.0.1 listener that counts connections. It asserts two things:
   - the client error is a `*net.OpError` with `Op == "remote error"`, meaning the server sent an alert;
   - the authority got 0 connections.

   No test contacts any outside network.

**Plan deviations:**
- **Redirect URL with a port:** a Host with a port now redirects without it (`host:80` → `https://host/...`). autocert's default added `:443`. QA's test only logs this case.
- **Redirect check queries the database:** the redirect check uses the same host policy, so each plain-HTTP request for an organisation's subdomain costs one lookup of up to 3 s. While the database is down, plain HTTP returns 404 instead of redirecting.
- **Logging inside the policy:** the go-standards rule says not to log and also return an error. Feedback item 1 asks for the log, and autocert turns the error into a bare handshake failure, so the log is kept, with a comment saying why.
- **README:** /home/user/Vein/src/server/README.md now describes the cache-directory probe, the redirect limited to organisation addresses, TLS 1.2, and the empty-email warning. /home/user/Vein/src/deploy/README.md still matches and is unchanged.
- **HSTS:** the value is unchanged, and the non-blocking items were left alone.

**Not done:** None.

## QA

### Round 1

**Verdict:** PASS

VEIN-067 does what Task 4 and D6 promise. The full suite passes with nothing skipped, and the coverage check passes. Three behaviours the ticket doesn't define are listed under Observations; none blocks.

**Commands:**
- `cd src/server && gofmt -l .` → exit 0, prints nothing
- `go vet ./...` → exit 0
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 -cover ./...` → exit 0, all 19 packages ok
- `go test -count=1 -json ./...` → 5974 pass, 0 fail, 0 skip
- My VEIN067 tests run 3 times in a row with `-race` → pass every time (not flaky)
- `VEIN_TEST_REQUIRE_PG_TOOLS=1 python3 .claude/scripts/ac_coverage.py --story docs/stories/2026-10-03-vein-m1-design.md --src src --run --results src/web/test-results/vitest.json --ticket VEIN-067 --check` → exit 0
- Leftover check on 127.0.0.1:55432 → 0 `vein_scratch_%` roles, 0 such databases

**Tests added:** commit `1ae39d0` on `claude/project-thread-56v07j`, not pushed. The file is /home/user/Vein/src/server/cmd/vein-api/vein067_qa_acceptance_test.go, and it is the only file committed. No production code changed and no package added.

How the tests avoid the outside network:
- `VEIN_ACME_DIRECTORY` points at a local 127.0.0.1 listener that counts the connections it gets and drops each one.
- Where HTTPS has to work end to end, a self-signed certificate is placed in the cache directory in autocert's own format.

| Claim (plan Task 4 / D6) | Test | Result |
|---|---|---|
| The host policy refuses names that are not an existing org's address, before any ACME call. Refused through `serve` with the real test DB: an unknown slug, the bare base domain, a name below an org's address, `<slug>.vein.example.evil`, another domain, no SNI, `www`, and an over-long label. The ACME directory gets 0 connections each time. | `TestVEIN067HostPolicyAsksTheDatabaseBeforeAnyACMECall/refused_*` | pass |
| An existing org's address passes the policy and only then reaches ACME, case-insensitively. This also shows the refusals come from the policy, not from a broken ACME setup. | `.../allowed_on_to_the_authority_*` | pass |
| HSTS `max-age=63072000` is on every HTTPS answer: 200 healthz and `/api/v1/org`, 401 people, 404 unknown route, POST, HEAD, and a Host header that is not the SNI name. No ACME call happens while a cached certificate is served. | `TestVEIN067HTTPSAndHTTPWithACachedCertificate/HSTS_on_every_HTTPS_answer` | pass |
| Plain HTTP redirects GET and HEAD to HTTPS with 302, keeping path and query. | `.../HTTP_redirects_GET_and_HEAD_to_HTTPS,_path_and_query_kept` | pass |
| Plain HTTP answers http-01 challenges: 200 with the token for an org's address, 404 for an unknown token (not redirected), 403 for an unknown org's host. | `.../HTTP_answers_http-01_challenges_only_for_an_organisation's_address` | pass |
| Both listeners close when `serve`'s context ends; `serve` returns nil. | end of `TestVEIN067HTTPSAndHTTPWithACachedCertificate` | pass |
| Without `VEIN_TLS_CACHE_DIR` (unset, blank, or unset alongside `VEIN_HTTPS_ADDR`/`VEIN_ACME_DIRECTORY`), serving is as before: one listener on `VEIN_ADDR`, plain HTTP, no HSTS. | `TestVEIN067WithoutTheCacheDirectoryServingIsUnchanged/*` | pass |
| Bad TLS settings fail fast (well under 5 s, before any DB connection) with a message naming the variable: localhost unset or given, the dev proxy off and on localhost, a plain-http directory, `https://` with no host, a non-URL, a bad escape. | `TestVEIN067BadTLSSettingsFailBeforeServeConnects/*` | pass |
| When the HTTPS or HTTP address is already in use, the error names the address and nothing is left listening. | `TestVEIN067AnAddressInUseIsReportedAndNothingIsLeftListening/*` | pass |

The developer's `tls_test.go` also passes. It tests `readTLSSettings`, `hostPolicy` with a fake lookup (including a DB-error refusal), `serveTLSOn` with HSTS and the redirect, and the case where one listener fails and both stop.

**Observations (behaviour the ticket doesn't define; reported, not required):**
1. **"Suspended" orgs:** the codebase has no suspension concept. Nothing in the schema or Go code mentions one, and `org_by_slug` only checks that the slug exists. So the only refusal possible is "no such organisation", and that one is tested.
2. **Dev-proxy refusal:** `readTLSSettings`'s check ("cannot be set with VEIN_WEB_DEV_URL") can't be reached through `serve`. Off localhost, `serverDeps` refuses first with "VEIN_WEB_DEV_URL is for development only; it needs VEIN_BASE_DOMAIN unset or localhost". On localhost, the localhost check fires first. The combination is still refused fast with a clear message.
3. **Plain-HTTP edge cases** (autocert's default handler):
   - POST over HTTP gets `400 Use HTTPS`, not a redirect.
   - HTTP answers carry no HSTS header.
   - A Host header with a port (`host:80`) redirects to `https://host:443/x`, with an explicit `:443`.

**Blocking findings:** None.
**Regressions:** None. The full Go suite passes, VEIN-064 to VEIN-066 QA tests included.
**Coverage check:** `Check: PASS` (VEIN-067 has 0 ACs; it is an enabler).
**Line coverage:**

| Package | Coverage |
|---|---|
| cmd/vein-api | 98.3% |
| audit | 83.3% |
| auth | 84.3% |
| db | 90.5% |
| eligibility | 96.1% |
| httpapi | 87.6% |
| line | 81.8% |
| names | 100.0% |
| notice | 74.3% |
| org | 94.0% |
| people | 91.3% |
| rbac | 79.2% |
| roster | 90.0% |
| rosterimport | 90.1% |
| sheet | 80.6% |
| shifttype | 86.4% |
| staffimport | 100.0% |
| testdb | 74.8% |
| track | 95.2% |


## Feedback

### Round 1

QA: PASS. Code review: `code-improver` over 0faa03a..709d1f1 (notes kept outside the repo). Triage by the orchestrator:

**Blocking** (correctness, with a realistic path):
1. The certificate host policy's database lookup has no timeout and logs nothing, so a database outage makes every handshake fail silently, and any stranger's handshake for an unknown slug holds an app-pool connection for as long as it takes. Fix: bound the lookup (a few seconds) and log errors other than not-found.
2. Nothing checks `VEIN_TLS_CACHE_DIR` at startup. An unwritable cache shows up only at the first issuance, and a cache that cannot keep certificates re-asks Let's Encrypt on every restart, which can exhaust its duplicate-certificate limit. Fix: in `readTLSSettings`, create the directory with 0700 and write and remove a probe file, refusing to start if either fails.

**Ride-along:**
3. Plain HTTP redirects any Host header to HTTPS. Fix: redirect only an organisation's address under the base domain (keep the 302 and the path and query QA's test pins), and answer 404 otherwise.
4. `tls.go`: the closure parameter `h` shadows the outer `h`; rename it.
5. Set `MinVersion: tls.VersionTLS12` explicitly, and log a warning at startup when `VEIN_ACME_EMAIL` is empty.
6. `tls_test.go`: the unknown-address test passes on any handshake failure; assert that the server refused it.

**Non-blocking** (recorded): the HSTS max-age is two years from the first go-live, and QA's test pins it; a short max-age first is a go-live runbook choice. A negative cache or rate limit on unknown-slug lookups is left for later. POST over HTTP gets autocert's `400 Use HTTPS` (QA observation).

### Round 2

Verified by the orchestrator on 93482bc: `gofmt -l .` clean, `go vet ./...` exit 0, `VEIN_TEST_REQUIRE_PG_TOOLS=1 go test -race -count=1 ./...` every package ok (QA's VEIN-067 tests unedited and passing), go.mod and go.sum unchanged, no `vein_scratch_%` roles or databases left, and the coverage check for VEIN-067 passes. Blocking items 1 and 2 and ride-alongs 3 to 6 are fixed. No blocking items remain. Recorded: plain-HTTP redirects now cost one bounded host lookup each, and return 404 while the database is down.
