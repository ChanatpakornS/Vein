# Vein Milestone 1 — Internal Shift Marketplace for Hospitals: Setup, Roster, Listing and Trading

## Overview

Vein (from Thai เวร, "shift") is a B2B internal shift marketplace for
hospitals. Milestone 1 lets staff release shifts they cannot work and book
shifts that colleagues release or approvers post as vacancies. Every trade
is checked against the hospital's own configurable fatigue and quota rules,
picked by the holder, and approved by the owning unit's approver. Admins
model the organisation as a tree of units with trading boundaries, tracks
and ranks, shift types, roles and rules; roster managers import the monthly
Excel roster. Vein replaces informal ขายเวร in LINE groups and paper forms
with one visible, auditable record.

## What objective of the user story

- As a **staff member**, I want to release a shift I cannot work and pick
  who takes it, so that I am covered without chasing colleagues in LINE
  groups.
- As a **staff member**, I want to see the open shifts I can book, and why I
  cannot book the others, so that I can pick up extra shifts with
  confidence.
- As an **approver**, I want only rule-checked requests in one queue, so
  that I can approve trades quickly and safely.
- As an **approver**, I want to post vacancies and reassign shifts in an
  emergency, so that every shift is covered.
- As a **roster manager**, I want to import the Excel roster I already
  build, so that Vein shows the real schedule without retyping it.
- As an **org admin**, I want to model my organisation's units, boundaries,
  ranks, shift types, roles and rules, so that Vein enforces my hospital's
  policy rather than a generic one.
- As the **hospital**, I want every trade visible and auditable, so that the
  roster always shows who is responsible for each shift.

### Scope

**In M1:** admin setup, roster import and publish, sign-in with LINE
linking, dashboard → calendar → vein list → vein detail, release, vacancies,
requests, holder pick, rule engine, approval and override, emergency
reassignment, notifications, audit log, roster export.

**Out of M1:** two-way swap (แลกเวร), payment processing, roster builder or
auto-scheduling, SSO, HIS or payroll integration, native mobile apps, leave
management, and the deferred rules listed in AC-44.

### Delivery stages

1. **Stage 1 — foundation and listing:** AC-01 to AC-24, except the
   parts marked "from Stage 2". Read-only dashboard, calendar, list and
   detail; no trading.
2. **Stage 2 — trading:** AC-25 to AC-57, plus the parts of earlier ACs
   marked "from Stage 2".

AC-58 to AC-62 (non-functional) apply to both stages.

### Success measures (proposed, to validate with the pilot customer)

- At least 80% of trades in pilot units go through Vein within 3 months.
- Median time from release to approval is under 24 hours.
- Zero approved trades break a Block rule.
- Vacancy fill rate is above the pre-Vein baseline.

## Acceptance Criteria

### Organisation setup (Stage 1)

- **AC-01 Unit tree.** Given an Org Admin, when they add, rename or move a
  unit, then the tree accepts any depth, the organisation is its root, and
  every unit except the root has exactly one parent.
- **AC-02 Trading boundary.** Given an Org Admin, when they mark a unit as a
  trading boundary, then every member of that unit or its descendants uses
  the nearest boundary at or above their unit for eligibility. The root is
  always a boundary.
- **AC-03 Tracks and ranks.** Given an Org Admin, when they define a track
  with ordered ranks, then each person has exactly one track and one rank,
  and ranks compare only within the same track.
- **AC-04 Shift types.** Given an Org Admin, when they define a shift type
  with code, label, start time, length, colour, track and an optional unit,
  then the roster import maps that code to the type, and a type may cross
  midnight.
- **AC-05 People.** Given an Org Admin, when they import a staff list with
  staff ID, name, track, rank and home unit, then each row creates or
  updates one person with exactly one home membership. The admin can add
  secondary memberships, send sign-in invites, and deactivate people.
- **AC-06 Roles.** Given the built-in roles Staff, Approver, Rule Override,
  Roster Manager and Org Admin, when an admin assigns a person a role at a
  unit, then the role's permissions apply to that unit and its whole
  subtree. Admins can create custom roles from any set of permissions.
- **AC-07 Setup checklist.** Given a new organisation, when the Org Admin
  opens admin home, then a checklist shows tree → tracks and ranks → shift
  types → people → roles → rules → settings, each with its completion state,
  and every step can be reopened.
- **AC-08 Settings.** Given an Org Admin, when they open settings, then they
  can set the trade cutoff in hours (default 24), connect the LINE Official
  Account, and set the default language (Thai).

### Sign-in and platform (Stage 1)

- **AC-09 First sign-in.** Given an invited person, when they sign in with
  their staff ID and a one-time code for the first time, then they set a
  password and are prompted to link LINE. Linking requires explicit consent.
- **AC-10 No LINE linked.** Given a person without LINE linked, when a
  notification is sent to them, then it is delivered in-app and a banner
  prompts them to link LINE.
- **AC-11 Language and dates.** Given any user, when they use Vein, then the
  UI is in Thai by default with an English option, and Thai shows
  Buddhist-era (พ.ศ.) dates.
- **AC-12 Responsive web.** Given a staff member on a low-end Android phone,
  when they open any staff screen, then it is usable without horizontal
  scrolling and renders Thai text correctly.

### Roster (Stage 1)

- **AC-13 Import validation.** Given a Roster Manager uploading the template
  for a unit and month (rows are staff IDs, columns are days, cells are
  shift codes), when Vein validates it, then it reports unknown staff IDs,
  unknown codes, overlapping shifts and people who are not members of the
  unit, and saves the valid content as a Draft.
- **AC-14 Draft and publish.** Given a Draft roster, when the Roster Manager
  edits single shifts and then publishes, then its shifts become visible to
  members and can be traded, and the unit's members are notified.
- **AC-15 Shift rank.** Given a shift created by import or by hand, when it
  is saved, then its track is the shift type's track and its minimum rank
  defaults to the holder's rank. The minimum rank does not change when the
  shift is traded. Vacancies follow AC-32.
- **AC-16 Re-import after publish.** Given a published roster, when a new
  file is imported, then Vein shows a preview of changes, never overwrites a
  traded shift, and flags conflicts to the Roster Manager.
- **AC-17 Editing a listed shift.** Given a shift with an active listing,
  when the Roster Manager edits it, then the listing is cancelled and
  everyone involved is notified.

### Listing views (Stage 1, extended in Stage 2)

- **AC-18 Dashboard.** Given a signed-in person, when they open the
  dashboard, then they see their next 7 days of shifts. From Stage 2 they
  also see their trades, "needs your action" items, the 5 soonest open
  shifts they can book, and, if they hold Approver, the approvals queue.
- **AC-19 Calendar.** Given a person, when they open the calendar, then
  each day shows their shift badges and, from Stage 2, the number of open
  shifts they can book. Tapping a day opens the vein list for that day.
- **AC-20 Vein list.** Given a chosen day, when the list opens, then it has
  the tabs Mine, Open for me (Stage 2) and My unit's roster. Each row shows
  the type badge, times, unit, holder or "Vacancy", status and on-top
  amount.
- **AC-21 Vein detail.** Given a shift, when a person opens it, then they
  see the unit path, date, type and times, track and minimum rank, holder,
  status, on-top amount and history.

### Eligibility (Stage 1 model, enforced from Stage 2)

- **AC-22 Eligibility.** Given a person and a listed shift, when Vein
  checks eligibility, then the person can book only if all hold:
  1. the shift's unit is inside the person's nearest trading boundary;
  2. the shift's unit is at the same depth (distance from the root) as the
     person's unit, or deeper;
  3. the shift's track is the person's track and the person's rank is at or
     above the shift's minimum rank;
  4. the rule checks (AC-41 to AC-46) allow it.
- **AC-23 Memberships.** Given a person with secondary memberships, when
  eligibility is checked, then each membership is evaluated on its own and
  the person can book if any membership allows it.
- **AC-24 Reference scenarios.** Given Hospital → Surgery Department (Dee)
  → Ward 5A (Ann), Ward 5B (Cat) → Step-down Team under 5B, and Hospital →
  Medicine Department → Ward 3A, with Surgery and Medicine marked as
  boundaries, when eligibility is checked, then the results are:

  | Person | Shift unit | Result |
  |---|---|---|
  | Ann | Ward 5A | allowed |
  | Cat | Ward 5A | allowed |
  | Dee | Ward 5A | allowed |
  | Dee | team two levels below Surgery | allowed |
  | Ann | Step-down Team | allowed |
  | Ann | Surgery Department | not allowed (above her level) |
  | Cat | Ward 3A | not allowed (crosses a boundary) |
  | Dee | Ward 3A | not allowed (crosses a boundary) |

### Release, requests and vacancies (Stage 2)

- **AC-25 Ineligible shown with reason.** Given a shift inside a person's
  boundary that they cannot book, when it appears in Open for me or its
  detail, then it is greyed, the Request button is disabled, and every
  failing check is shown with its limit and actual value.
- **AC-26 Release.** Given the holder of a published future shift before
  the cutoff, when they release it with an optional on-top amount (if the
  on-top field is enabled) and a reason (if required), then a listing is
  created in OPEN and the holder stays responsible for the shift.
- **AC-27 One listing.** Given a shift with an active listing, when anyone
  tries to list it again, then Vein refuses.
- **AC-28 Request.** Given an eligible person, when they open a listing,
  then they see their own rule results before confirming. Each person has
  at most one active request per listing and can withdraw it before
  approval.
- **AC-29 Holder pick.** Given an OPEN listing with requests, when the
  holder views it, then each request shows ✅ (all checks pass), ⚠️ (warnings)
  or 🔶 (needs an override) with expandable rule detail. When the holder picks one, the listing moves to PENDING and
  the approvers are notified.
- **AC-30 Cancel.** Given an OPEN or PENDING listing, when the holder
  cancels it, then it moves to CANCELLED, all active requests are declined,
  and everyone involved is notified.
- **AC-31 Cutoff expiry.** Given an OPEN or PENDING listing, when the trade
  cutoff is reached, then it moves to EXPIRED, the holder keeps the shift,
  and everyone involved is notified.
- **AC-32 Vacancy.** Given an Approver, when they post an unassigned shift
  with unit, date, type and minimum rank (default: the lowest rank in the
  track), then a listing is created in OPEN. When the Approver picks a
  request, that pick is the approval.

### Approval (Stage 2)

- **AC-33 Who approves.** Given a PENDING listing, when Vein routes it, then
  it goes to people holding Approver through an assignment at the shift's
  unit or an ancestor, starting at the nearest level that has an eligible
  approver.
- **AC-34 Conflict rule.** Given an approver who holds the shift or made the
  picked request, when the listing is routed, then they cannot decide it.
  If no eligible approver remains at any level, it goes to the Org Admins.
- **AC-35 Cross-unit notice.** Given a taker whose home unit differs from
  the shift's unit, when the trade is approved, then the approvers of the
  taker's home unit receive an FYI and cannot block it.
- **AC-36 Approve.** Given a PENDING listing, when an approver approves,
  then all checks run again. If none fails at Block or Override, the
  shift's holder becomes the taker, the listing moves to APPROVED, other
  requests are declined, and the rule results are saved with the decision.
- **AC-37 Override.** Given a re-check with any Override failure and no
  Block failure, when an approver decides, then only "Approve with
  override" is available, it requires the Rule Override permission and a
  written reason, and it is recorded in the audit log.
- **AC-38 Block at approval.** Given a re-check with any Block failure,
  when an approver opens the decision, then approval is unavailable and the
  failing checks are shown.
- **AC-39 Reject.** Given a PENDING listing, when an approver rejects it
  with an optional reason, then it returns to OPEN, the other requests stay
  active, and the rejected person cannot request that listing again.
- **AC-40 Emergency reassignment.** Given a shift inside the trade cutoff,
  when an Approver reassigns it directly, then they choose from people shown
  with their rule results, must give a reason, and any failing check,
  including Block, needs the Rule Override permission. The old holder, the
  new holder and both home units' approvers are notified.

### Rule engine (Stage 2)

- **AC-41 Severities.** Given a rule set to Block, Override, Warn or Off,
  when it fails, then Block prevents the request, pick and approval;
  Override allows request and pick but needs an override at approval; Warn
  shows ⚠️ to the holder and approver; Off is not checked.
- **AC-42 When rules run.** Given a trade, when a person browses, requests,
  picks or approves, then the rules run on the taker's whole schedule after
  the trade, across all their units. Quota rules also run for the holder.
  Every result records the rule, the limit and the actual value.
- **AC-43 Settings resolution.** Given rule settings per track, when Vein
  resolves a rule for a shift, then the nearest unit at or above the
  shift's unit that sets it wins, unless an ancestor locked it. If the
  shift's unit and the taker's home unit resolve to different values, the
  stricter value applies.
- **AC-44 M1 rules and defaults.** Given a new organisation, when rules are
  first opened, then these defaults apply (Nursing / Medicine):

  | Rule | Default | Severity |
  |---|---|---|
  | Eligibility (AC-22) | always on | Block |
  | No overlapping shifts | always on | Block |
  | Trade cutoff before shift start | 24h (AC-08) | Block |
  | Minimum rest between shifts | 11h / 8h | Block |
  | Maximum continuous duty | 12h / 24h | Block |
  | Maximum hours in any 7 days | 60h / 80h | Override |
  | Maximum consecutive working days | 7 | Block |
  | Monthly quota per shift type | ชบ ≤ 2 | Override |
  | Monthly trade quota | 4 | Override |
  | Reason required on release | off | toggle |
  | On-top field visible | on | toggle |

  Deferred beyond M1: consecutive streaks of selected shift types, rest
  after a night block, forbidden sequences, shift debt (ค้างเวร), freeze
  window after publishing, and exemptions by age or pregnancy.
- **AC-45 Measurement.** Given the rules in AC-44, when they are evaluated,
  then:
  - rest is the gap between one shift's end and the next shift's start;
  - shifts with a gap under 1 hour count as one continuous duty;
  - "any 7 days" is every rolling 168-hour window;
  - consecutive working days count calendar days with any shift time;
  - monthly quotas use the calendar month of the shift's date and count
    approved and pending trades;
  - the trade quota counts both giving and taking.
- **AC-46 Exact limits.** Given a minimum rest of 11h, when the gap is
  exactly 11h00, then the check passes; when it is 10h59, it fails.

### Notifications (Stage 2)

- **AC-47 Events.** Given the events below, when one occurs, then the
  listed people are notified in-app and through LINE, with a link to the
  vein detail:

  | Event | Recipients |
  |---|---|
  | New request | holder |
  | Holder picks a request | that requester and the routed approvers |
  | Approved | holder, taker, declined requesters; FYI to the taker's home unit approvers if cross-unit |
  | Rejected | taker (with reason) and holder |
  | Cancelled or expired | everyone involved |
  | 12 hours before the cutoff, action still pending | the holder or the routed approvers |
  | Emergency reassignment | old holder, new holder, both home units' approvers |
  | Roster published | members of that unit |

- **AC-48 In-app only.** Given a request is withdrawn or an override is
  used, when it happens, then it appears in-app and in the audit log only.
- **AC-49 Daily digest.** Given a person who opted in, when their digest time
  arrives (default 18:00, changeable by the person), then they receive one
  message listing new listings and
  vacancies they can book.

### Audit and export (Stage 2)

- **AC-50 Audit log.** Given any trade event, override with its reason,
  roster change or configuration change, when it happens, then an
  append-only audit event records the actor, action, target, before and
  after values, and time. Org Admins see all events; approvers see events
  in their scope.
- **AC-51 Export.** Given a published month, when a Roster Manager exports
  it, then the Excel file lists each shift with the person who holds it
  after all approved trades.

### Edge cases (Stage 2)

- **AC-52 Simultaneous actions.** Given two conflicting actions on one
  listing, such as two approvals or a pick and a withdrawal, when both are
  submitted, then the first succeeds and the second gets "already decided"
  with a refreshed view.
- **AC-53 Changes mid-trade.** Given a change to a schedule, rank, unit,
  boundary or rule value, when a pending trade is next checked, then the
  new values apply and requests that are no longer eligible are declined
  with the reason.
- **AC-54 Deactivation.** Given a person is deactivated, when it takes
  effect, then their requests are withdrawn, their listings are cancelled,
  and their rostered shifts are flagged to the Roster Manager.
- **AC-55 Cutoff during decision.** Given an approver on the decision
  screen, when the cutoff passes before they submit, then approval fails
  with "expired".
- **AC-56 Empty vacancy.** Given a vacancy with no requests, when the
  cutoff is reached, then it expires and its approvers are notified.
- **AC-57 Time zone.** Given an organisation, when times are shown or
  compared, then they use the organisation's time zone (default
  Asia/Bangkok), including shifts that cross midnight.

### Non-functional (all stages)

- **AC-58 Tenant isolation.** Given a user of organisation A, when they
  request any data of organisation B, then Vein returns not found.
  Permissions are enforced on the server.
- **AC-59 Performance.** Given a 50-person unit, when a member opens Open
  for me for a month, then the list with rule results loads in under 1
  second. Vein supports organisations of up to 5,000 staff and 200 units.
- **AC-60 Availability.** Given normal operation, when measured monthly,
  then the service is available at least 99.5% of the time.
- **AC-61 PDPA.** Given a person's data, when they ask, then it can be
  exported, or deleted except their name where the audit log references
  it. Deactivated staff are anonymised after one year,
  except their names in the audit log. Audit events are kept for the life
  of the contract.
- **AC-62 Hosting.** Given an organisation, when its data is stored, then
  it is hosted in the region nearest Thailand.

## Reference

### Domain model

| Entity | Key fields |
|---|---|
| Organisation | tenant; root of the unit tree |
| Unit | parent, name, is_trading_boundary |
| Track, Rank | track name; rank order within track |
| Person | staff ID, name, track, rank, LINE link |
| Membership | person, unit, home or secondary |
| Role, Role Assignment | permission bundle; person + role + unit |
| Shift Type | code, label, start, length, colour, track, optional unit |
| Roster | unit, month, draft or published |
| Shift | unit, date, type, track, minimum rank, holder (empty = vacancy) |
| Listing | shift, listed by, on-top amount, reason, state |
| Request | listing, requester, status |
| Decision | approver, outcome, reason, override reason, rule-results snapshot |
| Rule Setting | rule, track, unit, parameters, severity, locked |
| Audit Event | actor, action, target, before, after, time |

Listing states:

```
          holder picks           approved
 OPEN ─────────────────► PENDING ─────────► APPROVED  (shift.holder = taker)
  ▲                         │
  └──────── rejected ───────┘   (that request rejected; others stay)

 OPEN / PENDING ──► CANCELLED   (holder cancels)
 OPEN / PENDING ──► EXPIRED     (trade cutoff reached)
 Vacancy: OPEN ──► APPROVED     (approver's pick is the approval)
```

Request statuses: active → picked → approved, or withdrawn, rejected or
declined.

### Verification approach

- Eligibility: AC-24 scenarios as fixed acceptance tests.
- Rule engine: table-driven tests at exact limits, midnight-crossing
  shifts, rolling windows, month boundaries, inheritance and locks, and the
  stricter-value rule.
- Listing states: every allowed and forbidden transition, plus AC-52
  concurrency cases.
- Import: sample files that are valid, have unknown codes, overlaps or
  non-members, and re-imports after a trade.
- Permissions: a role × action matrix including the conflict rule and Org
  Admin escalation.
- End to end: release → pick → approve; vacancy; rejection; expiry;
  emergency override.
- Pilot: one ward on Stage 1, then Stage 2.

### Open risks

1. Hospitals that ban selling shifts may object to the on-top field;
   mitigated by the admin toggle.
2. Thai rules are changing; the Nursing Council's 2026 announcement was
   postponed. Every rule value is configurable.
3. Hospitals lay out their Excel rosters differently; the template may need
   per-hospital column mappings.
4. LINE messaging costs and quotas grow with staff numbers.
5. Staff may keep trading in LINE groups unless hospital policy says only
   Vein trades count.
6. Each hospital calculates ค่าเวร differently; the export may not match
   their payroll.
7. Government hospitals may require government cloud or in-country data.

### Glossary

| Term | Meaning |
|---|---|
| เวร (Vein) | a shift |
| ขายเวร | handing your shift to someone else, often for extra pay |
| แลกเวร | a two-way swap of shifts |
| On-top | extra money a holder offers on top of the shift pay |
| ช / บ / ด | morning / afternoon / night shift codes |
| ค่าเวร | shift pay |
| Holder | the person currently responsible for a shift |
| Taker | the person a listing is handed to |
| Listing | a released shift or a posted vacancy |
| Trading boundary | a unit that limits how far trades can reach |

### Sources

- [Requirements session](../raw/2026-10-03-vein-m1-requirements-session.md)
- [Shift-trade rules research](../raw/2026-10-03-shift-trade-rules-research.md)
- [Journey sketch](../raw/2026-10-03-m1-journey-sketch.png)
- [Wiki index](../wiki/index.md)
