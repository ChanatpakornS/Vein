---
id: VEIN-144
title: Name the session cookie __Host-vein_session and check the story in CI
story: docs/stories/2026-10-18-security-hardening.md
plan: docs/plans/2026-10-18-improvements-plan-2-security-hardening.md (Task 5)
acs: [AC-70]
deferred: []
depends_on: [VEIN-143]
status: todo
---

# VEIN-144 — Name the session cookie __Host-vein_session and check the story in CI

## Goal

Over HTTPS the session cookie is `__Host-vein_session` (Secure, HttpOnly, Path=/, no Domain); over plain HTTP on localhost it is `vein_dev_session`; `vein_session` is not honoured; CI checks this story whole.

## Acceptance criteria in scope

| AC | What this ticket must prove | Deferred to |
|---|---|---|
| AC-70 | The cookie's name and attributes over HTTPS and plain HTTP; the old name is not read; clearing works | — |

## Design notes

- `sessionCookie()` returns `__Host-vein_session` when cookies are Secure, `vein_dev_session` otherwise; clearing sends the same attributes.
- About 9 tests change for the new names; `typescript-standards` skill and README row updated.
- CI: the security-hardening line switches from `done` to `all`, pinned by `TestVEIN144TheCheckJobChecksTheWholeSecurityHardeningStory`.
- Release note for the pull request: everyone signs in once after this ships. Full steps: the plan, Task 5.

## Implementation

## QA

## Feedback
