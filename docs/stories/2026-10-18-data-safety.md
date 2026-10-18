# Vein Data Safety — Keep Trade Records, Erase Free Text, Check Time Zones and Clear Expired Sign-ins

## Overview

M1's story review left four gaps where Vein can lose or keep the wrong data.
Removing a traded shift deletes its decision records and lowers the month's
trade count. Erasing a person leaves the free-text reasons they wrote. An
organisation's time zone is never checked, and the digest silently skips an
unknown one. Expired sessions and LINE link requests are never deleted.
This story closes those gaps before the pilot holds real staff data.

## What objective of the user story

- As the **hospital**, I want a trade's record to survive any later roster
  edit, so that the audit trail and the trade quotas stay true.
- As a **staff member**, I want my erasure to remove what I wrote, so that
  PDPA erasure means what it says.
- As an **org admin**, I want Vein to refuse a time zone it cannot use, so
  that the digest and the calendars never silently stop.
- As the **hospital**, I want expired sign-in data removed, so that Vein
  keeps no more personal data than it needs.

## Acceptance Criteria

- **AC-63 Removing a traded shift.** Given a shift that changed hands
  through an approved trade or an emergency reassignment, when a Roster
  Manager removes it, then Vein refuses with the code `shift_traded`, and
  the shift, its trade decisions, the month's trade-quota count and the
  audit log are unchanged. A shift that never changed hands is removed as
  today.
- **AC-64 Removal notice.** Given a shift with an active listing, when a
  Roster Manager removes it, then the `trade.cancelled` notice each affected
  person gets names the shift's date and shift type and says the roster
  changed, rather than reading as if the holder cancelled.
- **AC-65 Erasure clears free text.** Given a person who is erased, when the
  erasure finishes, then every free-text reason they wrote reads
  "(erased)": their listings' reasons, the reason in their
  `listing.released` audit events, and the decline reasons on trade
  requests they decided. The audit events themselves, their kinds and their
  times, are kept, as AC-61 requires.
- **AC-66 Organisation time zone.** Given an organisation, when its time
  zone is written (by `create-org` or directly in the database), then a
  zone that is not a valid IANA zone is refused. Given an organisation whose
  stored zone cannot be loaded, when the digest or the expiry sweep meets
  it, then Vein logs a warning naming the organisation and the zone,
  instead of skipping it silently.
- **AC-67 Expired sign-in data.** Given sessions and LINE link requests
  that expired more than one day ago, when the hourly sweep runs, then they
  are deleted, and a live session or a pending link request is untouched.
