# Delivery workflow

How a story becomes working software: system design, a human design gate
per plan, developer → QA → feedback per ticket, then a business-analyst
review and a human gate per story.

**Trigger.** The product owner says "start implementing". The main session
orchestrates; subagents do each step but cannot start other subagents or ask
the human anything. Procedure: `.claude/skills/implement/SKILL.md`.

**Flow**

| Step | Who | Produces |
|---|---|---|
| 1 System design | system-designer | the plan, checked against current code, and one proposed ticket per plan task |
| ⛔ Design gate | human, once per plan | approval of the ticket list; nothing is built before it |
| 2 Tickets | orchestrator | `docs/ticket/VEIN-NNN-<slug>.md` |
| 3 Develop | developer | test-first code and commits named after the ticket |
| 4 QA | qa-tester | acceptance tests per AC, a full-suite run, PASS or FAIL |
| 5 Feedback | orchestrator + code-improver | blocking findings back to step 3, 3 rounds at most |
| 6 Business analysis | business-analyst | the story review in `docs/stories/` |
| ⛔ Story gate | human, once per story | accept, or reject with follow-up tickets |

**Tickets.** One ticket per plan task. Ids are `VEIN-` plus a
repository-wide running number from 001, never reused. Status runs
`todo → dev → qa → feedback → done`, or `blocked` or `dropped`.

**AC coverage is the test gate.** A test proves an AC when its name carries
the AC id. `.claude/scripts/ac_coverage.py` reports each AC of the story as
pass, partial, untracked, deferred, fail, skipped, missing or not started.
A ticket is done only when its ACs are proven or explicitly deferred. The
story passes only when every AC is `pass`.

**For M1.** M1 is one story ([M1 scope](m1-scope.md)), so its story gate
comes once, after Plan 9. The design gate is the checkpoint for each of the
nine plans. On 2026-10-04 the product owner waived the design gates and the
three-round escalation for the rest of M1 only; later stories use every gate.

## Sources

- [2026-10-03-delivery-workflow-session.md](../raw/2026-10-03-delivery-workflow-session.md)
- [2026-10-04-m1-gate-waiver.md](../raw/2026-10-04-m1-gate-waiver.md)
