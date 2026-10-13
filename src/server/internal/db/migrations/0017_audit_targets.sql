-- A shift's history (AC-21). The vein detail shows the audit events about
-- one shift, and its roster's publishing, oldest first; this index finds a
-- target's events without reading the organisation's whole log. It leads
-- with org_id, as every index of a tenant table does, and changes none of
-- audit_events' tenancy rules or its append-only guards (migration 0008).
CREATE INDEX audit_events_target ON audit_events (org_id, target_type, target_id, occurred_at);
