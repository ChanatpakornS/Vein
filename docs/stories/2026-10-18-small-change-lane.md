# Vein Small-Change Lane — Developer, QA and Review for a One-Off Fix Without a Plan

## Overview

Every change to Vein today goes through a story, a plan, a design gate,
developer, QA, review and a story gate. That suits new features but is
heavy for a one-off fix: a refactor plan alone ran to 4,557 lines. This
story adds a small-change lane to the delivery workflow. A bounded fix
outside any story gets one ticket and runs developer, QA and review, with
no plan document and no design gate. The lane refuses work that is not
small and sends it to a story instead.

## What objective of the user story

- As the **product owner**, I want a small fix delivered without writing a
  plan, so that the process cost matches the size of the change.
- As the **product owner**, I want the same tests, QA and review on a small
  fix as on a story ticket, so that the lighter lane is not a weaker one.

## Acceptance Criteria

- **AC-84 The lane.** Given a fix the user asks for outside any story, when
  it fits the lane's limits, then the `implement` skill gives it one ticket
  with `story: none` and runs developer, QA and review on it, with no plan
  document and no design gate, and the human sees the result as a pull
  request to review.
- **AC-85 The limits.** Given a requested small change, when it adds or
  changes a migration, changes `openapi.json`, adds a dependency, or is
  expected to touch more than ten production files, then the orchestrator
  does not use the lane and proposes a story instead, saying which limit
  applies.
- **AC-86 Coverage tool.** Given tickets with `story: none`, when
  `ac_coverage.py` runs for any story, then it ignores them, and CI's
  coverage step passes with such tickets present. A test of the coverage
  tool proves both.
