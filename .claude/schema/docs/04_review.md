# $Story title — Story Review

## Overview

contents overview: what the story delivered and the recommendation, no more than 100 words

## Acceptance criteria coverage

...the unedited output of `python3 .claude/scripts/ac_coverage.py --story <story> --run --check`

## Tickets

| Ticket | Title | Status | ACs |
|---|---|---|---|
| VEIN-NNN | ... | done | AC-xx, AC-yy |

## Business fit

One row per user story in the story's objectives.

| User story | Verdict | Evidence |
|---|---|---|
| As a ..., I want ... | met / partly met / not met | AC ids and test names |

## Deviations and open items

- ...behaviour that differs from the story, with the ticket that introduced it
- ...ACs still deferred, known gaps, risks the pilot should watch

## Recommendation

Accept or Reject, and why, in one paragraph.

## Decision (human gate)

- **Decision:** Accepted / Rejected
- **By:** name
- **Date:** YYYY-MM-DD
- **Notes:** ...conditions, or the follow-up tickets created from a rejection
