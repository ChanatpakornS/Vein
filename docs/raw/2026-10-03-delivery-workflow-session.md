# Delivery workflow and architecture follow-up session — 2026-10-03

Record of a session between the product owner (CSAP) and Claude, held after
the M1 roadmap and Plan 1 were written. The product owner's words are quoted
verbatim. `*` marks Claude's recommended option ("lean").

## Architecture follow-up (open — no answers yet)

Opened with "Continue the architecture discussion". The earlier architecture
conversation was not available to this session, so Claude resumed from what
it produced: the roadmap and Plan 1 (Go API, React SPA on the same origin,
one PostgreSQL database with row-level security). Claude asked:

- **A1 — Tenant resolution before sign-in.** Staff IDs are unique per
  organisation and RLS hides every row until `app.org_id` is set. Options: org
  code on the sign-in form · subdomain per organisation* · path prefix.
- **A2 — Cross-tenant access.** Options: every table keeps RLS and
  cross-tenant reads go only through named `SECURITY DEFINER` functions
  (`org_by_slug`, `session_lookup`, `claim_jobs`)* · a few global tables
  without RLS · a second role with `BYPASSRLS`.
- **A3 — Write skew across listings.** Two approvals for the same taker on
  different listings can each pass the re-check and together break a Block
  rule (overlap, rest). Options: lock the affected person rows, holder and
  taker in ID order, before re-reading schedules, in every write that changes
  a holder or shift time* · SERIALIZABLE with retries · detect afterwards.
  Plus a `version` column on listings for "already decided" (AC-52).
- **A4 — Time-driven work** (expiry, reminders, digests, anonymisation, LINE
  retries). Options: a PostgreSQL `jobs` table claimed with
  `FOR UPDATE SKIP LOCKED` by a worker in the same binary* · an external
  queue · a cron ticker. Deadlines are enforced at write time (AC-55); the
  job only records expiry and notifies.
- **A5 — Append-only audit vs PDPA deletion.** Options: before/after values
  hold IDs and display names only, append-only enforced in the database
  (explicit `REVOKE UPDATE, DELETE`, since `0001_tenancy.sql` grants them by
  default), deletion anonymises the person row* · full snapshots scrubbed on
  deletion.
- **A6 — API contract and translations.** Options: OpenAPI as the contract
  with generated TypeScript types, hand-written Go handlers, codes plus
  parameters translated in the SPA, push texts from a Go catalogue* ·
  hand-written TS types · server renders all strings.

Product owner: "Could it be the monorepo instead of monolith ? or in scale
the distributed system should not be used for b2b"

Claude's answer: monorepo (where code lives) and monolith (how it runs) are
independent; Vein is already both. At M1 scale (5,000 staff and 200 units per
organisation, 99.5% availability) a distributed system adds failure modes and
breaks the single-transaction guarantees A3 and A4 rely on, and government
hospitals may need to self-host (risk 7). B2B SaaS grows by cells — whole
copies of the monolith per region or large customer — not by microservices.
Proposed **A0 — modular monolith in a monorepo, growing by cells***, with
packages that touch only their own tables and one binary with `serve`,
`worker` and `migrate` roles.

A0–A6 remain open.

## Delivery workflow

Product owner: "Ok first discuss the workflow with me / When implementation
plan was in progress there's should have flow like this / System design >
developer > QA testing > feedback > Business Analyze (Huma gate here) update
this workflow in .Claude / But this require the subagent working. Intention
was when I told start implementing all story should be record in
docs/stories apply the task or called ticket in /docs/ticket using prefix
VEIN-XXX (XXX is running number start from 001) then testing coverage based
on AC"

Claude proposed: the main session orchestrates (subagents cannot start
subagents or ask the user); roles `system-designer`, `developer`,
`qa-tester`, `business-analyst`, with `code-improver` in the feedback step;
templates 01–04 mapped to story, design, ticket and review; tests carry AC
ids and a script reports AC coverage; at most 3 feedback rounds before the
human is asked.

**W1 — What is one ticket?**
Options: A one plan task* · B one whole plan · C one AC group as a slice.
Answer: "A"

**W2 — How often is the human gate?**
Options: A once per plan, the BA report as the PR description* · B once per
ticket · C once per story.
Answer: "c"

**W3 — A design gate after system design?**
Options: A yes, the human approves the ticket list before code* · B no.
Answer: "a"

**W4 — Where does the approved M1 spec go?**
Options: A move it as-is to `docs/stories/` and retire `docs/specs/`* ·
B split it into one story per area.
Answer: "a"

Then: "And apply".

Consequence recorded: with W2 C and W4 A, M1 is one story, so the human
story gate comes once, after Plan 9. The design gate (W3) is the human
checkpoint for each plan.
