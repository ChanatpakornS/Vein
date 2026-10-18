# Vein Slim Structure Refactor — Split the HTTP Adapter and Trading, Guard the Layers, Drop the Rest

## Overview

The structure refactor approved on 2026-10-15 (VEIN-114 to VEIN-131) moves
every Go package into core and adapters, with no change in behaviour. Sixteen
tickets of moves remain. Most packages are small and stable, so moving them
buys little. This story keeps the parts that pay off now: the platform
layer and the architecture test, trading split into core and adapters, and
the HTTP adapter moved onto the services. It drops the other moves and
leaves the web feature folders (VEIN-114, VEIN-115) as they are.

## What objective of the user story

- As a **developer**, I want the two packages where most change happens,
  HTTP and trading, split so a business rule lives in one place, so that a
  change to one rule touches one place.
- As a **developer**, I want a test that fails when code breaks the layers,
  so that the structure holds without anyone policing it.
- As the **product owner**, I want the refactor to stop at the parts that
  pay for themselves, so that the pilot is not delayed by moves that change
  nothing for users.

## Acceptance Criteria

- **AC-79 Layer guard.** Given the Go server, when a core package imports
  pgx, `net/http`, excelize or any adapter package, or a package outside
  `cmd/vein-api` imports the wiring, then a Go test fails and names the
  importing package and the import. Packages that were not moved are
  listed in the test as allowed, by name.
- **AC-80 Trading split.** Given the trading code, when the refactor is
  done, then its models, rules and service live in a core package with no
  SQL, and all of its SQL lives in a postgres adapter package that
  implements the core's ports.
- **AC-81 HTTP adapter on the services.** Given the JSON API, when the
  refactor is done, then the HTTP adapter calls the services through their
  ports, opens one unit of work per request, and no handler runs SQL of
  its own.
- **AC-82 No change in behaviour.** Given the baseline taken before the
  first ticket of this story, when the story is done, then every test name
  that passed on the baseline still passes, and the M1 AC coverage table is
  identical.
- **AC-83 The rest is dropped.** Given the refactor plan's tickets that this
  story does not keep, when the story's plan is approved, then those
  tickets are marked `dropped` with the reason, and the refactor plan and
  `src/server/README.md` describe the layout as it stands.
