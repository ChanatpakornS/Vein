# Vein Test Suite Upkeep — A Clean Database per Run, Shared Journey Setup and No Month-End Flakes

## Overview

The Go suite is thorough but expensive to live with. The shared `vein_test`
database is never cleaned and holds millions of rows, so runs slow down and
depend on what earlier runs left. The five journey test files each build
their own organisation, and two of them index `/units` without a guard.
Journeys can fail when a run straddles midnight at the end of a month in
Bangkok. This story makes every run start clean, shares the journey
set-up, and pins the clock so the suite gives the same answer at any hour.

## What objective of the user story

- As a **developer**, I want every test run to start from a clean database,
  so that results do not depend on earlier runs and runs stay fast.
- As a **developer**, I want one way to set up a journey's organisation, so
  that a new journey test is short and consistent.
- As a **developer**, I want the suite to pass at any time of day, so that
  a red build always means a real fault.

## Acceptance Criteria

- **AC-76 Clean database per run.** Given a Go test run, when it starts,
  then the database tests use a fresh database created from a migrated
  template, and that database is dropped when the run ends. Databases and
  `vein_scratch_*` roles left by a killed earlier run are removed at the
  next start. The shared `vein_test` database no longer grows from run to
  run, and CI and `src/server/README.md` describe the same set-up.
- **AC-77 Shared journey setup.** Given a journey test in `cmd/vein-api`,
  when it needs an organisation with units, people and roles, then it gets
  them from one shared helper; the five journey files keep no set-up code
  of their own, and a journey that expects a unit and finds none fails
  with a message instead of a panic.
- **AC-78 Any time of day.** Given the clock at 23:59 Bangkok time on the
  last day of a month, when the journey tests run, then they pass: every
  journey takes "now" from a clock the test sets, and a test runs the
  journeys at that instant.
