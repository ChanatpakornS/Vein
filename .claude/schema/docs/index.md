# Document templates

Each template is the shape of one stage of the delivery workflow in
[`AGENTS.md`](../../../AGENTS.md#delivery-workflow). Copy the headings,
replace every `$`-prefixed or `...` placeholder, and keep the order.

| Template | Stage | Written by | Lands in |
|---|---|---|---|
| [01_story.md](01_story.md) | Story: what users need, with acceptance criteria | product owner with the BA, then approved | `docs/stories/YYYY-MM-DD-<topic>.md` |
| [02_feature.md](02_feature.md) | System design: stack, knowledge, technical impact | system-designer | `docs/plans/` (roadmap); plans keep the step-by-step plan format |
| [03_task.md](03_task.md) | Ticket: one plan task, its ACs and its history | orchestrator, from the design | `docs/ticket/VEIN-NNN-<slug>.md` |
| [04_review.md](04_review.md) | Story review: AC coverage, business fit, human decision | business-analyst, then the human gate | `docs/stories/<story-file>-review.md` |

## Ticket front matter

| Field | Meaning |
|---|---|
| id | `VEIN-` plus a three-digit running number, starting at 001. Never reused, even for a dropped ticket |
| story | Path of the story the ticket delivers |
| plan | Path of the plan, and the task number the ticket implements |
| acs | Every AC the ticket delivers in whole or in part, as `[AC-01, AC-02]`; `[]` for an enabler |
| deferred | The subset of `acs` this ticket leaves unfinished; the AC table names who finishes each |
| depends_on | Tickets that must be `done` first |
| status | `todo` → `dev` → `qa` → `feedback` → `done`; or `blocked` (needs the human) or `dropped` |

Keep each list on one line in `[a, b]` form. `.claude/scripts/ac_coverage.py`
reads these fields without a YAML library.
