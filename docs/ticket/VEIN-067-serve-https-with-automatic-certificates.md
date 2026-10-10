---
id: VEIN-067
title: Serve HTTPS with automatic certificates
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 4)
acs: []
deferred: []
depends_on: [VEIN-066]
status: qa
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


## QA

Pending.

## Feedback

None yet.
