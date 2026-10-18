-- A listing that a Roster Manager's change or removal of its shift
-- cancelled tells everyone involved that the roster changed, and names the
-- shift as it was (AC-64): its date, its shift type's code and label, and
-- its unit. A removed shift is gone by the time the app lists the notice
-- or the notifier pushes it (0019 sets shift_id to NULL), so the notice
-- keeps those as its payload, a JSON object with cause roster_changed.
-- A holder's own cancellation has no payload, and reads as before.
--
-- notifications_payload_check (0021) let only a digest have a payload; it
-- now lets a trade.cancelled notice have this one. It is added NOT VALID
-- and validated once the table is altered, as 0021's checks are: every
-- existing trade.cancelled notice has no payload, so nothing is refused.
ALTER TABLE notifications
    DROP CONSTRAINT notifications_payload_check,
    ADD CONSTRAINT notifications_payload_check CHECK (CASE kind
        WHEN 'digest.daily' THEN payload IS NOT NULL AND jsonb_typeof(payload) = 'object'
        WHEN 'trade.cancelled' THEN payload IS NULL OR (jsonb_typeof(payload) = 'object'
            AND payload @> '{"cause": "roster_changed"}' AND payload ?& ARRAY['date', 'code', 'label', 'unit'])
        ELSE payload IS NULL
    END) NOT VALID;

ALTER TABLE notifications VALIDATE CONSTRAINT notifications_payload_check;
