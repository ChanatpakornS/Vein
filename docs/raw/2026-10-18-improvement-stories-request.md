# 2026-10-18 — Improvement stories request

Source: the product owner (csap), in the project thread "What is this
project can be improved?", after the M1 story was accepted on 2026-10-12.

## Context

Claude reviewed `main` at `bd1329d` (PR #10 YAML config and PR #11 logger
merged) and proposed six improvements, most important first:

1. Cut down the structure refactor: finish VEIN-115, split only `httpapi`
   and `trade`, and add the Go architecture test.
2. Make Vein hold up at hospital size: paging on the unbounded lists and a
   load test for AC-59.
3. Close the data-safety gaps: removing a traded shift, reasons kept after
   erasure, an unchecked organisation time zone, expired sessions never
   deleted.
4. Harden security before real users: lockout per address, LINE Login
   nonce and claim checks, the `__Host-` cookie prefix, the echoed
   `migrate` argument.
5. Make the tests cheaper: a clean database per run, shared journey setup,
   the month-end midnight flakes.
6. A lighter delivery lane for small, one-off fixes.

## Request

Product owner, verbatim: "create the story ticket for each one and continue
the loop work on each one"

## Decisions taken by the orchestrator, as defaults (shown at the design gate)

- **One story per improvement**, six stories in `docs/stories/`, dated
  2026-10-18, each delivered by one plan. One shared roadmap,
  `docs/plans/2026-10-18-improvements-roadmap.md`, orders them.
- **Order: fixes before structure.** Data safety (3), security (4), scale
  (2) and tests (5) come first, then the slimmed refactor (1), then the
  small-change lane (6). Reason: the fix plans can be designed against
  today's code and reach the pilot sooner; the refactor then moves the
  finished code once. VEIN-115, already in QA under the approved refactor
  plan, is resumed straight away, since it only touches the web app.
- **AC ids continue from M1.** `ac_coverage.py` reads AC ids from test
  names across the whole repository, so a second `AC-01` would collide
  with M1's. The new stories number their ACs from AC-63 onwards.
- **Every human gate applies.** The 2026-10-04 waiver covered the M1 story
  only. The six design gates are shown to the product owner together, and
  each story ends at its own story gate.
