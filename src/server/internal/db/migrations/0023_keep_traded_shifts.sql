-- A shift that changed hands keeps its trade record (AC-63). Deleting a
-- shift deletes its listings, their requests and its decisions with it
-- (0019's cascades), so removing a shift that an approved trade or an
-- emergency reassignment gave to someone would drop the decision that
-- records it and lower its month's trade-quota count (AC-45), which counts
-- approved decisions. shifts_keep_trades refuses that delete, from every
-- role and on every path: a Roster Manager's removal, an import, the
-- schema owner. A shift with no approved or reassigned decision, such as
-- one whose only decision is a rejection, is deleted as before.
--
-- It is a BEFORE row trigger, so it refuses before the cascades run. It
-- reads trade_decisions as the role that deletes: row-level security shows
-- vein_app the decisions of its own organisation, which are the only ones
-- a shift it may delete can have. It is SECURITY INVOKER and pins
-- search_path, as the tenant guard asks of every trigger function.
CREATE FUNCTION shifts_keep_trades() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.trade_decisions d
               WHERE d.org_id = OLD.org_id AND d.shift_id = OLD.id AND d.outcome IN ('approved', 'reassigned')) THEN
        RAISE EXCEPTION 'a shift that changed hands through a trade keeps its record'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'shifts_traded',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    RETURN OLD;
END
$$;

CREATE TRIGGER shifts_keep_trades
    BEFORE DELETE ON shifts
    FOR EACH ROW EXECUTE FUNCTION shifts_keep_trades();
