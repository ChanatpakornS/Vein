# On-top amount

Decision: a holder may show an optional extra amount (e.g. "+1,500฿") on a
released shift. Vein displays it and never processes money.

- **Why:** it mirrors the real ขายเวร practice
  ([thai-shift-trading](thai-shift-trading.md)).
- **Payment:** Vein keeps no payment records. Pay follows whoever worked the
  shift in the final roster export.
- **Risk:** some hospitals ban selling shifts and would object to a price
  field.
- **Mitigation:** an admin toggle, "On-top field visible", on by default
  ([rule-engine](rule-engine.md)).

## Sources

- [2026-10-03-vein-m1-requirements-session.md](../raw/2026-10-03-vein-m1-requirements-session.md)
- [2026-10-03-shift-trade-rules-research.md](../raw/2026-10-03-shift-trade-rules-research.md)
