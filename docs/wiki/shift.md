# Shift

One person's slot: a unit, a date, a shift type, and a holder. It matches
one cell of the Excel roster.

- **Shift types:** admin-defined per organisation, optionally per unit.
  Each has a code, label, start, end, colour and track, e.g. ช / บ / ด,
  12h D/N, On-call 24h. The Excel import maps cell codes to types.
- **Rank requirement:** a track and a minimum rank
  ([tracks-and-ranks](tracks-and-ranks.md)).
- **Vacancy:** a shift with no holder, posted by an approver for booking.
- **States:** see [trade-lifecycle](trade-lifecycle.md). Only published,
  future shifts before the cutoff can be traded
  ([roster-lifecycle](roster-lifecycle.md)).

## Sources

- [2026-10-03-vein-m1-requirements-session.md](../raw/2026-10-03-vein-m1-requirements-session.md)
