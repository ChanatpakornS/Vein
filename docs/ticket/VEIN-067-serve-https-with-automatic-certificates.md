---
id: VEIN-067
title: Serve HTTPS with automatic certificates
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-10-vein-m1-plan-6-pilot-hosting.md (Task 4)
acs: []
deferred: []
depends_on: [VEIN-066]
status: todo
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

Pending.

## QA

Pending.

## Feedback

None yet.
