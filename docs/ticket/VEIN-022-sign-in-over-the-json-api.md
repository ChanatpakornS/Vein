---
id: VEIN-022
title: Sign in over the JSON API
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 10)
acs: [AC-09, AC-58]
deferred: [AC-09, AC-58]
depends_on: [VEIN-021]
status: todo
---

# VEIN-022 — Sign in over the JSON API

## Goal

`/api/v1` resolves the organisation from the host and serves sign-in, sign-out, the session and password setting, with sessions in cookies.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-09 | Sign in with a code or password, set a password, sign out, over HTTP with a host-only `HttpOnly` `SameSite=Lax` cookie | VEIN-026 |
| AC-58 | An unknown host answers 404 like a missing thing; a `permitted` route that never calls `authorize` answers 500; unmapped errors are logged and answered `internal` | VEIN-023 |

## Design notes

- From VEIN-018: commit the transaction after `ErrInvalidCredentials` or `LockedError` from `SignIn`, `SignInWithCode` and `SetPassword`, so failed attempts are counted; `SetPassword` takes `now`.
- `internal/httpapi` (`api.go`, `routes.go`, `errors.go`, `session.go`, `openapi.json`): one route table declares each route's access; each request runs in one `InOrg` transaction and the response is written after commit.
- Unsafe requests must be same-origin JSON; every request has a 15-second deadline under `r.Context()` (VEIN-011 carry-over).
- From VEIN-016: lowercase the host's first label before `org.IDBySlug`, which matches exactly (DNS names are case-insensitive).
- `openapi.json` is the contract, with a parity test against the route table (decision A6).
- Full steps and verified code: the plan, Task 10.

## Implementation

Pending.

## QA

Pending.

## Feedback

None yet.
