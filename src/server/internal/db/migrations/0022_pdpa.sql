-- A person's data under PDPA (AC-61). A person asks for their data and gets
-- it exported; an erasure anonymises their row and deletes what else is
-- theirs alone, keeping the names the audit log copied in (0008); and the
-- staff deactivated a year ago are anonymised by Vein itself.
--
-- deactivated_at is when the person was last deactivated, NULL while they
-- are active (persons_deactivated_check). persons_deactivated_at keeps it,
-- whatever writes active: it stamps a person who becomes inactive with the
-- transaction's start, clears it for one who becomes active again, and
-- keeps it for one who stays inactive unless the write sets it. A
-- person who was inactive before this migration counts from their last
-- person.deactivated event, or from the migration if the log has none, so
-- no one is anonymised early.
--
-- erased_at is when the person's data was erased; an erased person stays
-- inactive (persons_erased_check), so they are never signed in or rostered
-- again under the anonymous name.
ALTER TABLE persons
    ADD COLUMN deactivated_at timestamptz,
    ADD COLUMN erased_at      timestamptz;

UPDATE persons p SET deactivated_at = coalesce(
    (SELECT max(e.occurred_at) FROM audit_events e
     WHERE e.org_id = p.org_id AND e.target_type = 'person' AND e.target_id = p.id AND e.action = 'person.deactivated'),
    now())
WHERE NOT p.active;

-- The function is SECURITY INVOKER, reads no table, and pins search_path,
-- as the tenant guard asks of every trigger function. It is a BEFORE row
-- trigger, so the row it stamps is the row the checks below see.
CREATE FUNCTION persons_deactivated_at() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    IF NEW.active THEN
        NEW.deactivated_at := NULL;
    ELSIF TG_OP = 'INSERT' OR OLD.active THEN
        NEW.deactivated_at := now();
    ELSE
        NEW.deactivated_at := coalesce(NEW.deactivated_at, OLD.deactivated_at);
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER persons_deactivated_at
    BEFORE INSERT OR UPDATE ON persons
    FOR EACH ROW EXECUTE FUNCTION persons_deactivated_at();

ALTER TABLE persons
    ADD CONSTRAINT persons_deactivated_check CHECK (active = (deactivated_at IS NULL)),
    ADD CONSTRAINT persons_erased_check CHECK (erased_at IS NULL OR NOT active);

-- The people Vein anonymises next, in each organisation.
CREATE INDEX persons_lapsed ON persons (org_id, deactivated_at) WHERE erased_at IS NULL AND NOT active;

-- The daily anonymiser (internal/pdpa) works in one organisation's
-- transaction at a time, so it first needs to know which organisations have
-- someone deactivated at or before p_before and not yet erased, which
-- row-level security hides from it outside them. orgs_with_lapsed_people
-- returns their IDs as an array, empty for none, and nothing else. It is
-- reviewed as orgs_with_due_listings (0020) is: SECURITY DEFINER, its table
-- named with its schema, search_path pinned, executable by vein_app alone,
-- and its body pinned by the tenant guard (reviewedDefiners in
-- internal/db/db_test.go).
CREATE FUNCTION orgs_with_lapsed_people(p_before timestamptz) RETURNS uuid[]
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT coalesce(array_agg(DISTINCT p.org_id), '{}') FROM public.persons p WHERE NOT p.active AND p.erased_at IS NULL AND p.deactivated_at <= p_before $$;
REVOKE ALL ON FUNCTION orgs_with_lapsed_people(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION orgs_with_lapsed_people(timestamptz) TO vein_app;
