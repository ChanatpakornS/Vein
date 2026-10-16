# 2026-10-15 — Structure refactor decisions

Source: the product owner, in session, after the M1 story's nine plans were
done.

## Request

Refactor the file structure of the whole codebase, back end and front end,
with no change in behaviour:
- the Go server should follow the hexagonal architecture in a simpler form;
- the web app should be organised by feature, with some common components;
  code may change so features use the common components, without coupling
  features to each other.

## Decisions

- **Back end: strict ports and adapters.** Chosen over "hexagon by
  directory", which would have kept SQL inside the business packages. Every
  business package splits into a core part (models, rules, services, port
  interfaces; no pgx, no `net/http`, no excelize) and adapters
  (`adapter/postgres/<context>` for all SQL, `adapter/httpapi`,
  `adapter/line`, `adapter/excel`); database plumbing is `platform/db` and
  `platform/testdb`; `cmd/vein-api` stays the composition root.
- **Front end: feature folders.** `src/web/src/features/<feature>/` holds a
  feature's screens, components, API hooks and tests; shared presentational
  components in `components/ui`; shared plumbing in `lib/`; a feature imports
  only `components/ui`, `lib` and the test helpers, never another feature.
- **Plan approved as recommended** at the design gate:
  [the refactor plan](../plans/2026-10-15-refactor-hexagonal-and-feature-folders.md),
  tickets VEIN-114 to VEIN-131, with the designer's recommended answers to
  its 12 open questions: `adapter/httpapi` (not `adapter/http`, which would
  shadow `net/http`); tickets filed under the M1 story with no ACs; the
  `<context>test` packages kept as the test API; trading as one ticket;
  services wired in `internal/wiring`; 13 web features; no feature
  `index.ts`.
- **Escalation.** For these tickets, when blocking findings remain after
  three feedback rounds, the orchestrator decides, records the decision in
  the ticket, and carries leftovers forward.
- **Proof of no change.** Every ticket keeps the same test names passing and
  the per-AC table equal to the baseline on main `d286317`: Go 9,126 tests,
  Vitest 898, Playwright 46, 62 of 62 ACs pass.
