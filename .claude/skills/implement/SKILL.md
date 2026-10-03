---
name: implement
description: Runs this repository's delivery workflow. Use when the user says "start implementing", "implement plan N", "continue implementing" or "resume VEIN-NNN", or invokes /implement. Takes a story's plans through system design, a human design gate per plan, then developer → QA → feedback per ticket, and finally the business-analyst review and the human story gate. Do NOT use for a one-off fix outside a story.
---

# Delivery workflow

You, the main session, are the orchestrator. Subagents cannot start other
subagents and cannot ask the user anything, so you run every step: dispatch a
subagent, pass its output on, keep the ticket files current, and stop at each
human gate.

```
for each plan of the story:
  [1] system-designer ── plan + proposed tickets
  ⛔ design gate ─────── the human approves the ticket list
  [2] create tickets VEIN-NNN
  for each ticket, in dependency order:
    [3] developer → [4] qa-tester → [5] feedback
        blocking findings? → back to [3]   (3 rounds at most, then the human)
when every plan is done:
  [6] business-analyst ─ story review
  ⛔ story gate ──────── the human accepts or rejects the story
```

## Who writes what

| Step | Who | Writes |
|---|---|---|
| 1 | `system-designer` | `docs/plans/` |
| 3 | `developer` | `src/` and its commits |
| 4 | `sql-tester` (migrations only), then `qa-tester` | test files and their commit |
| 5 | `code-improver` | nothing |
| 6 | `business-analyst` | nothing; returns the review as text |
| all | you | ticket numbers, ticket files, every `status` change, the story review file, roadmap status, every push |

## Preflight

1. **Scope.** Take the story and plan the user names. Otherwise take the
   story in `docs/stories/` that has no accepted review yet, and its roadmap
   (`docs/plans/*-roadmap.md`). The current plan is the first one in the
   roadmap's sequence whose tickets are not all `done`.
2. **Resume, never restart.** If the current plan already has tickets, go to
   step 3 at the first ticket that is not `done`. Take a `blocked` ticket to
   the user first.
3. **Branch.** Use the branch the session assigns. Without one, use
   `feat/<story-key>` (for the M1 story, `feat/vein-m1`), created from `main`
   once per story; every plan of the story lands on it. Never commit to
   `main`. Start from a clean working tree.
4. **Next ticket number.** The highest `VEIN-NNN` in `docs/ticket/` plus one,
   or `VEIN-001`. Numbers are never reused, not even a dropped ticket's.
5. Read `AGENTS.md`, the story, the roadmap and the current plan.

## Step 1 — System design

Dispatch `system-designer` with the story path, the roadmap path and plan
number, the plan path (or "write plan N"), and the existing tickets as
`id — title — status`.

## Design gate ⛔ — once per plan

Show the user in chat:

- the plan path and the designer's list of plan changes;
- the proposed tickets table, with the ids they will receive;
- the plan's AC coverage table;
- the designer's open questions.

Then stop and wait. **Approved** → step 2. **Changes requested** → send them
to `system-designer` with its previous output, then show the gate again.
Never create a ticket or write code before approval.

## Step 2 — Create tickets

For each approved ticket, in order: allocate the next number and write
`docs/ticket/VEIN-NNN-<slug>.md` from `.claude/schema/docs/03_task.md`, with
`status: todo`, the designer's Goal, Design notes and AC table. The slug is
the title in lowercase, hyphenated, at most six words. Map the designer's row
numbers under Depends on to the new ids. Commit the plan and the tickets
together (`VEIN-001..VEIN-012 docs: plan 1 tickets`) and push.

## Per ticket — one at a time

The branch is shared, so tickets never run in parallel. Before step 3, note
`HEAD` as the ticket's base commit.

### Step 3 — Developer

Set `status: dev`. Dispatch `developer` with the ticket path; from round 2,
add the blocking findings and the round number. Append its Output block to
the ticket's Implementation section.

### Step 4 — QA

Set `status: qa`. If the ticket adds or changes a migration, first dispatch
`sql-tester` on it and keep its case list. Dispatch `qa-tester` with the
ticket path, the range `<base>..HEAD`, and that case list if there is one.
Never pass the developer's output: QA judges by the story, not by the
developer's account. Write its report into the ticket's QA section,
replacing the previous round's.

### Step 5 — Feedback

Dispatch `code-improver` on the files changed in `<base>..HEAD`
(`git diff --name-only <base>..HEAD`). Sort every finding:

- **Blocking:** everything QA lists when its verdict is FAIL (failing or
  skipped tests, an AC without proof, a regression, a broken package), and
  `code-improver` findings about error handling or correctness risks.
- **Non-blocking:** every other `code-improver` finding.

Record the round under the ticket's Feedback section, then:

- **Blocking items** → `status: feedback`, then step 3 with the blocking
  list. If round 3 still ends with blocking items, set `status: blocked`,
  commit, push, and stop to ask the user.
- **None** → `status: done`. Non-blocking findings stay recorded; they ride
  along if a later round happens and are listed for the story review.
  Commit the ticket file (`VEIN-NNN docs: done`), push, and tell the user in
  one line: `VEIN-NNN done in round N — AC-xx pass, AC-yy partial`.

### After the plan's last ticket

Mark the plan done in the roadmap's Status column with its ticket range, run
`python3 .claude/scripts/ac_coverage.py --story <story> --run --plan <plan path>`,
and give the user its Summary line. Then start step 1 for the next plan; its
design gate stops you again.

## Step 6 — Business analysis

Starts when every plan in the roadmap is done, or when the user asks for the
story gate.

1. Run `python3 .claude/scripts/ac_coverage.py --story <story> --run --check`,
   adding `--results <file>` for every non-Go suite, and save the output to a
   temporary file.
2. Dispatch `business-analyst` with the story path, that file, and the
   ticket paths.
3. Save its review as `docs/stories/<story-file-stem>-review.md`, commit
   and push.

## Story gate ⛔ — once per story

Show the user the review's overview, the coverage Summary line, the
recommendation and the review path. Then stop and wait.

- **Accepted** → fill the review's Decision section (decision, the user's
  name, today's date, notes), commit and push. Offer to open the story's pull
  request with the review as its description, and open it only when the user
  says yes. Merging is the user's.
- **Rejected** → fill the Decision section with the reasons. Each item that
  needs work becomes a proposed ticket: show them at a design gate, then run
  steps 2–5 for them, then step 6 again. If the story itself was wrong,
  record the correction in `docs/raw/` first and update the story and the
  wiki as `docs/index.md` requires, then re-plan.

## Rules

- Never skip a gate. Silence is not approval.
- Never mark a ticket `done` while QA's verdict is FAIL or its coverage check
  fails.
- Only you change a ticket's `status` or write ticket files; subagents return
  text.
- Every commit subject starts with the ticket id. Follow the session's commit
  attribution rules.
- Push after every ticket reaches `done` or `blocked`. Sessions and
  containers are short-lived.
