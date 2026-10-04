# 2026-10-04 — Plan 2 architecture decisions (adopted under the M1 gate waiver)

Source: the orchestrator's record of the Plan 2 system design. The product
owner waived the design gates for the rest of M1
([2026-10-04-m1-gate-waiver.md](2026-10-04-m1-gate-waiver.md)), so the
system designer's recommended answers to the open architecture questions
A0–A6 ([2026-10-03-delivery-workflow-session.md](2026-10-03-delivery-workflow-session.md))
were adopted without a human review. The product owner may override any of
them; an override comes in as a new raw file.

Full reasoning, checked against the code Plan 1 left:
[Plan 2, Decisions](../plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md#decisions).

## Decisions

- **A0 — Modular monolith in a monorepo: kept.** One repository with
  `src/server` and `src/web`; one binary, `vein-api` (`serve`, `migrate`,
  `create-org`). A package writes only its own tables; it may read another
  package's tables in a join when it needs one snapshot.
- **A1 — Organisation before sign-in: a subdomain per organisation.**
  `orgs.slug` holds it; requests name their organisation by host,
  `<slug>.<VEIN_BASE_DOMAIN>` (`<slug>.localhost` in development). Cost:
  wildcard DNS and certificate in Plan 6.
- **A2 — Reads across organisations: a reviewed allowlist of
  `SECURITY DEFINER` functions, pinned by the tenant guard.** Plan 2 adds
  only `org_by_slug(text) → uuid`. The guard's `reviewedDefiners` pins each
  function's body, result type, `LANGUAGE sql`, `STABLE`,
  `search_path = pg_catalog, pg_temp`, owner and grants; any unlisted definer
  function still fails. No `session_lookup`: sessions are read inside
  `db.InOrg` once the host names the organisation. `claim_jobs` waits for A4.
- **A3 — Write skew across listings:** not needed in Plan 2; the one risk
  (removing the last two Org Admins concurrently) is handled by locking Org
  Admin rows in ID order.
- **A4 — Time-driven work:** not needed in Plan 2; expiry is enforced when
  rows are read.
- **A5 — Append-only audit vs PDPA deletion:** append-only in the database
  (`REVOKE UPDATE, DELETE` plus a trigger refusing `UPDATE`, `DELETE` and
  `TRUNCATE` for every role); events copy names and hold IDs and display
  names only; PDPA deletion anonymises the person's row (Plan 9).
- **A6 — API contract and translations:** `internal/httpapi/openapi.json` is
  the contract, held to the route table by a Go test; TypeScript types are
  generated from it (openapi-typescript, openapi-fetch); handlers are
  hand-written; errors are stable codes translated in the SPA.

## Also settled

- One LINE Login channel from `VEIN_LINE_CHANNEL_ID` and
  `VEIN_LINE_CHANNEL_SECRET` for Plan 2; Plan 3's AC-08 settings move it to
  each organisation. Without them, linking answers 503 `line_unavailable`.
- AC-09 counts as finished without a live LINE call; Plan 6's pilot links a
  real account.
- Sign-ins are not audited; roles, assignments, invites and LINE links are.
- Playwright stays in Plan 5.
- The skill hook bug (every skill keyed by the stem `SKILL`) is fixed in
  VEIN-014.
