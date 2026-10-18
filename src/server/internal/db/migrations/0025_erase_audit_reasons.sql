-- Erasure clears what the person wrote (AC-65). AC-61 keeps the audit log
-- whole, and 0008 makes it append-only for every role, but an event can
-- carry free text its actor wrote: the reason a holder gave for releasing
-- a shift (listing.released), and the reason an approver gave for a
-- rejection, an override or an emergency reassignment (listing.rejected,
-- listing.approved, shift.reassigned). An erasure must leave that text
-- reading "(erased)". The events themselves, their kinds, times, actors'
-- names and every other value, are kept.
--
-- audit_events_append_only still refuses every UPDATE, DELETE and TRUNCATE
-- of every role, the schema owner's included, but one: an UPDATE of an
-- audit_events row that changes nothing but after's reason, to "(erased)",
-- in an event of those four kinds whose actor is an erased person. The
-- function is shared with the tenant guard's scratch tables, so the
-- exception reads OLD and NEW only for public.audit_events.
CREATE OR REPLACE FUNCTION audit_events_append_only() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND TG_TABLE_SCHEMA = 'public' AND TG_TABLE_NAME = 'audit_events' THEN
        IF OLD.action IN ('listing.released', 'listing.approved', 'listing.rejected', 'shift.reassigned')
           AND OLD.after ->> 'reason' IS NOT NULL
           AND NEW.after = jsonb_set(OLD.after, '{reason}', '"(erased)"')
           AND (to_jsonb(NEW) - 'after') = (to_jsonb(OLD) - 'after')
           AND EXISTS (SELECT 1 FROM public.persons p
                       WHERE p.org_id = OLD.org_id AND p.id = OLD.actor_person_id AND p.erased_at IS NOT NULL) THEN
            RETURN NEW;
        END IF;
    END IF;
    RAISE EXCEPTION 'audit events are append-only'
        USING ERRCODE = 'check_violation', CONSTRAINT = 'audit_events_append_only',
              SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
END
$$;

-- vein_app still holds no UPDATE on audit_events (0008), so the server
-- makes that one change through erase_audit_reasons, which runs as the
-- schema owner. It marks the reasons of erased person p_person's events in
-- the organisation the transaction is scoped to, and returns how many it
-- marked. It is the one reviewed SECURITY DEFINER function that writes, so
-- it is VOLATILE where the others are STABLE; otherwise it is reviewed as
-- they are: LANGUAGE sql, its tables named with their schema, search_path
-- pinned, executable by vein_app alone, and its body pinned by the tenant
-- guard (reviewedDefiners in internal/db/db_test.go). It runs as the owner,
-- whom row-level security does not restrict, so it names the organisation
-- itself, and the trigger above checks each row it changes again.
CREATE FUNCTION erase_audit_reasons(p_person uuid) RETURNS integer
    LANGUAGE sql VOLATILE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ WITH e AS (UPDATE public.audit_events a SET after = jsonb_set(a.after, '{reason}', '"(erased)"') WHERE a.org_id = public.current_org_id() AND a.actor_person_id = p_person AND a.action IN ('listing.released', 'listing.approved', 'listing.rejected', 'shift.reassigned') AND a.after ->> 'reason' <> '(erased)' AND EXISTS (SELECT 1 FROM public.persons p WHERE p.org_id = a.org_id AND p.id = p_person AND p.erased_at IS NOT NULL) RETURNING 1) SELECT count(*)::integer FROM e $$;
REVOKE ALL ON FUNCTION erase_audit_reasons(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION erase_audit_reasons(uuid) TO vein_app;
