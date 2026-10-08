---
id: VEIN-014
title: Add the SQL and TypeScript standards
story: docs/stories/2026-10-03-vein-m1-design.md
plan: docs/plans/2026-10-03-vein-m1-plan-2-sign-in-rbac-audit.md (Task 2)
acs: []
deferred: []
depends_on: []
status: done
---

# VEIN-014 — Add the SQL and TypeScript standards

## Goal

`*.sql`, `*.ts` and `*.tsx` files load their standards through the `AGENTS.md` capabilities table, and the skill hook injects every skill once per session, not only the first.

## Acceptance criteria in scope

None — enabler for VEIN-016 to VEIN-026.

## Design notes

- SQL standards are a checklist pointing at `src/server/README.md`'s tenancy rules, which stay canonical; TypeScript standards cover strict TS, the generated API client, i18n and Vitest naming with AC ids.
- Fix `.claude/hooks/enforce_ai_skills.py`: its once-per-session marker is keyed by the file stem (`SKILL` for every skill), so after `go-standards` no other skill is injected; key it by the skill's path.
- Update the roadmap's stack line and lines ~80–82 (VEIN-012 carry-over).
- Full steps and verified code: the plan, Task 2.

## Implementation

### Round 1

- **Commits:** `88725fe` VEIN-014 docs: add SQL and TypeScript standards, and load every skill once per session
- **Files:** `.claude/skills/sql-standards/SKILL.md` and `.claude/skills/typescript-standards/SKILL.md` (verbatim from the plan, Task 2 Step 2); `AGENTS.md` rows for `*.sql`, `*.ts` and `*.tsx`; `.claude/hooks/enforce_ai_skills.py` keys its marker by the skill's path (`skill_rel` with `/` as `__`); roadmap stack line and Standards note.
- **Step 1 (bug shown, before the fix):** in a scratch copy with a `*.ts` row, `a.go` printed `Loaded .claude/skills/go-standards/SKILL.md`, then `b.ts` printed only a `Reminder`.
- **Checks:** Step 4 run from the repository root: `a.go`, `b.sql`, `c.ts` each `Loaded .claude/skills/<name>/SKILL.md`; `d.tsx` and `e.go` `Reminder`. The hook's row regex reads exactly the four table rows. Claude Code registered `sql-standards` and `typescript-standards` as skills once the files existed.
- **Plan deviations:** none.
- **Not done:** the SQL standards name the guard's `reviewedDefiners` and `appendOnlyTables`, which Tasks 4 and 7 add; until then README rule 6 ("no function is `SECURITY DEFINER`") is what holds, and the skill says the README wins.

## QA

Enabler with no ACs, so no acceptance test or coverage gate applies. The Step 4 hook check above is the proof; it was run after the commit with exit 0 and the expected output. No Go or SQL file changed, so the Go suite was not re-run.

## Feedback

### Round 1 — 2026-10-08

- **Blocking:** none.
- **Non-blocking:** none. The diff is the plan's verified text; the review was done by the orchestrator rather than a `code-improver` dispatch.
