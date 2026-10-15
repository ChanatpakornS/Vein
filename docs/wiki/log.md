# Changelog

Append-only. Newest entries at the bottom. Never edit or remove past entries.
Format defined in [`../index.md`](../index.md).

## 2026-09-06 — Repository scaffold

- Ingested: setup task defining the AI boilerplate environment (LLM wiki
  pattern + modular skills architecture). No files added to `docs/raw/`.
- Created capabilities layer: `.ai/skills/go-standards.md`,
  `.ai/skills/php-standards.md`, `.ai/agents/` (empty), and root
  `AGENTS.md` with the dynamic context-loading rules.
- Created documentation layer: `docs/raw/`, `docs/wiki/`, `docs/schema/`,
  the documentation protocol at `docs/schema/AGENTS.md`, and this log.
- Index: initialized `docs/wiki/index.md` with empty category sections.

## 2026-09-26 — Harness moved from `.ai/` to `.claude/`

- Ingested: request to make the template usable as a harness by any AI agent,
  then to relocate the capabilities layer. No files added to `docs/raw/`.
- Moved `.ai/skills/go-standards.md` to
  `.claude/skills/go-standards/SKILL.md` and gave it `name` and `description`
  frontmatter, so Claude Code registers it as an invocable skill as well as a
  hook-injected standards file. The `.ai/` directory is gone; the paths
  recorded in the 2026-09-06 entry above are historical.
- Moved the role definitions to `.claude/agents/` — `code-improver`,
  `code-onboarding`, `sql-tester` — where Claude Code registers them as
  subagents. Each was rewritten to state input, procedure, output format,
  refusals, and stop condition.
- Moved the document templates to `.claude/schema/docs/`. Only `02_feature.md`
  has content; `index.md`, `01_story.md`, `03_task.md`, and `04_review.md` are
  still empty.
- Rewrote root `AGENTS.md` as the canonical, tool-agnostic instruction file,
  covering the directory contract, capabilities table, role registry, document
  templates, and the entry-point filename each agent tool reads. `CLAUDE.md`
  now imports it and holds only Claude Code specifics.
- Wrote `README.md` describing the template under the name `docs-template`.
- Wiki pages: none created or changed.
- Index: no change — no wiki pages added.

## 2026-10-03 — Vein M1 requirements session

- Ingested: `docs/raw/2026-10-03-vein-m1-requirements-session.md` (BA
  session Q&A, Q1–Q30 plus applied leans), `docs/raw/2026-10-03-shift-trade-rules-research.md`
  (ขายเวร practice, Thai and international working-time rules, scheduling
  product benchmark), and `docs/raw/2026-10-03-m1-journey-sketch.png`.
- Created wiki pages: `vein.md`, `thai-shift-trading.md`, `org-tree.md`,
  `tracks-and-ranks.md`, `shift.md`, `eligibility.md`, `rbac.md`,
  `rule-engine.md`, `platform.md`, `trade-lifecycle.md`,
  `roster-lifecycle.md`, `staff-journey.md`, `m1-scope.md`,
  `on-top-amount.md`.
- Index: added all 14 pages under Concepts, Components, Decisions and
  Processes.

## 2026-10-03 — M1 design approved

- Ingested: no new raw material. Design sections 1–4 were approved and
  written as the story spec `docs/specs/2026-10-03-vein-m1-design.md`
  (template `.claude/schema/docs/01_story.md`).
- Changed wiki page: `m1-scope.md` status now points to the spec.
- Index: no change.

## 2026-10-03 — M1 implementation roadmap and Plan 1

- Ingested: no new raw material. Wrote the technical roadmap
  `docs/plans/2026-10-03-vein-m1-roadmap.md` (template
  `.claude/schema/docs/02_feature.md`). Stack: Go API, React SPA,
  PostgreSQL with row-level security. Delivery: nine plans.
- Wrote Plan 1 (foundation): `docs/plans/2026-10-03-vein-m1-plan-1-foundation.md`.
- Changed wiki page: `m1-scope.md` status now links the roadmap.
- Index: no change.

## 2026-10-03 — Delivery workflow

- Ingested: `docs/raw/2026-10-03-delivery-workflow-session.md` (workflow
  decisions W1–W4, plus the open architecture questions A0–A6).
- Moved the M1 story spec from `docs/specs/` to
  `docs/stories/2026-10-03-vein-m1-design.md` and retired `docs/specs/`.
  Links in the roadmap, Plan 1 and `m1-scope.md` now point to the new path.
- Created wiki page: `delivery-workflow.md`. Changed: `m1-scope.md` (status
  links the workflow; one story gate for M1).
- Index: added `delivery-workflow.md` under Processes.

## 2026-10-04 — M1 gate waiver

- Ingested: `docs/raw/2026-10-04-m1-gate-waiver.md` (VEIN-005 decision and
  the waiver of human gates for the rest of the M1 story).
- Changed wiki page: `delivery-workflow.md` (M1 gate waiver).
- Index: no change.

## 2026-10-04 — Plan 1 done

- Ingested: no new raw material. Plan 1 (foundation) delivered as
  VEIN-001–VEIN-012; the server README (`src/server/README.md`) now holds
  the tenancy rules every later migration and store follows.
- Plan coverage: AC-23 and AC-24 `pass`; AC-01, AC-02, AC-03, AC-05, AC-22
  and AC-58 `partial`, their remaining parts deferred to Plans 2, 3 and 7.
- Changed wiki page: `m1-scope.md` (Plan 1 done).
- Index: no change.

## 2026-10-04 — Plan 2 written; architecture decisions

- Ingested: `docs/raw/2026-10-04-plan-2-architecture-decisions.md` (answers
  to A0–A6 adopted under the M1 gate waiver).
- Wrote Plan 2 (sign-in, RBAC, audit writer):
  `docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md`, tickets
  VEIN-013–VEIN-027. Plan 1's Task 12 text corrected (UTF8 reset, nine
  packages `ok`).
- Created wiki page: `architecture.md`.
- Index: added `architecture.md` under Decisions.

## 2026-10-08 — Web app as a Next.js static export

- Ingested: `docs/raw/2026-10-08-frontend-nextjs-decision.md` (the product
  owner's decision of 2026-10-08: `src/web` is Next.js, App Router, as a
  static export served by `vein-api`, replacing Vite and React Router), as
  built in VEIN-025 and VEIN-026.
- Changed wiki page: `architecture.md` (Shape and API name the app as a
  static export; new section on the export: `VEIN_WEB_DIR`, per-route HTML
  with the 404 fallback, per-page CSP from inline-script hashes, the
  `VEIN_WEB_DEV_URL` proxy, Client Components with TanStack Query and the
  generated client, the `(member)` session gate, no dynamic segments;
  the raw decision added to its Sources). The roadmap's Overview no longer
  calls the app a single-page app.
- Index: `architecture.md`'s line names the static export.

## 2026-10-15 — Structure refactor decided

- Ingested: `docs/raw/2026-10-15-structure-refactor-decisions.md` (the
  product owner's choice of strict ports and adapters for the server and
  feature folders for the web app; the refactor plan approved as recommended;
  escalation after three rounds left to the orchestrator).
- Wrote the plan `docs/plans/2026-10-15-refactor-hexagonal-and-feature-folders.md`
  and tickets VEIN-114–VEIN-131 (enablers under the M1 story, no ACs).
- Changed wiki page: `architecture.md` (the target structure, marked in
  progress; the raw decision added to its Sources).
- Index: no change.
