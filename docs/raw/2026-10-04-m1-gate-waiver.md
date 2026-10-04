# M1 human-gate waiver — 2026-10-04

Record of a product-owner decision during delivery of the M1 story. The
product owner's words are quoted verbatim.

## Context

VEIN-005 (migrator and tenant scoping, AC-58) reached `blocked` after three
feedback rounds. Isolation held in the current schema (160 AC-58 tests; QA
and review found no way for one organisation to read or change another's
rows), but each round found further unusual objects a future migration could
add without the tenant guard test noticing. Claude escalated with three
options: (a) mark VEIN-005 done and record the remaining guard hardening as
follow-up ticket VEIN-013 at the start of Plan 2 (recommended); (b) a fourth
round; (c) stop for a human review.

## Decision

Product owner: "go ahead no human-gate now for this story only"

Recorded:
- Option (a): VEIN-005 is done; VEIN-013 carries the remaining guard
  hardening and is delivered as the first ticket of Plan 2.
- For the rest of the M1 story only, the human gates are waived: the design
  gate of each remaining plan and the escalation after three feedback rounds.
  The orchestrator proceeds on the designer's recommended answers and records
  each decision it takes in the ticket or plan.
- Stories after M1 use the full workflow with every human gate.
