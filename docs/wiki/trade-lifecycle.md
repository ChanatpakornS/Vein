# Trade lifecycle

How a shift moves from one person to another in Vein. In M1 it is a one-way
handover only.

```
Holder releases ──► OPEN (holder still responsible)
                     │ eligible staff request
                     ▼
              Holder picks one ──► rule checks
                                     ▼
                             PENDING (approver of the owning unit)
                                     │ approved
                                     ▼
                             ASSIGNED to the taker
```

- **Vacancy:** there is no holder, so the approver picks from the requests.
- **Cross-unit:** the owning unit's approver decides, and the taker's home
  head gets an FYI.
- **Reject:** back to OPEN with the other requests kept. The rejected
  person can't request again. The reason is optional.
- **Cancel / withdraw:** the holder can cancel a release, or a requester can
  withdraw, any time before approval.
- **Cutoff:** a configurable time before the shift starts. Unfinished
  trades expire and the holder keeps the shift.
- **Emergency:** inside the cutoff, an approver reassigns the shift
  directly.
- **On-top:** an optional amount shown on the release
  ([on-top-amount](on-top-amount.md)).

## Sources

- [2026-10-03-vein-m1-requirements-session.md](../raw/2026-10-03-vein-m1-requirements-session.md)
