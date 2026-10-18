# Vein at Hospital Scale — Paged Lists and a Load Test for 5,000 Staff and 200 Units

## Overview

AC-59 promises that Vein supports organisations of up to 5,000 staff and
200 units, and that Open for me loads in under a second for a 50-person
unit. Nothing measures that today. The approvals queue, the people list and
the role lists return every row, the dashboard's 42-day open-shifts read
was never timed against a running API, and the holder panel reads each
requester separately. This story pages those lists, removes the per-row
reads, and adds a load test that CI runs on every push.

## What objective of the user story

- As an **approver**, I want the approvals queue to open quickly however
  long it is, so that I can work through it on a phone.
- As an **org admin**, I want the people and role lists to stay fast in a
  5,000-person organisation, so that setup does not stall.
- As the **hospital**, I want Vein's speed promise checked automatically,
  so that a slow change is caught before staff feel it.

## Acceptance Criteria

- **AC-72 Paged approvals queue.** Given an approver whose queue holds more
  than one page, when they open Approvals, then the API returns at most one
  page in the queue's current order with a cursor to the next, and the
  screen loads the next page on demand. Requests added or decided between
  pages are neither repeated nor skipped.
- **AC-73 Paged people and role lists.** Given an Org Admin in an
  organisation of 5,000 staff, when they open People or Roles, then the
  people list and the role-assignment list are paged the same way, and the
  people list can be searched by name or staff ID on the server.
- **AC-74 No per-row reads.** Given a listing with many requesters, when
  the holder opens its trade panel, then Vein reads the requesters' details
  in a fixed number of queries, whatever the number of requesters.
- **AC-75 Load test.** Given a seeded organisation of 5,000 staff and 200
  units, when the load test runs in CI, then Open for me for a month in a
  50-person unit with rule results answers in under 1 second (AC-59), and
  the dashboard's open shifts, the first page of the approvals queue and
  the first page of People each answer in under 1 second. CI fails when any
  limit is passed.
