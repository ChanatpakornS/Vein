-- The cutoff sweep (AC-31, AC-56): once a minute the server expires every
-- listing whose shift's trade cutoff has been reached. It works in one
-- organisation's transaction at a time, so it first needs to know which
-- organisations have such a listing, which row-level security hides from
-- it outside them.
--
-- orgs_with_due_listings returns the IDs of the organisations with a
-- listing open or pending whose shift starts within the organisation's
-- cutoff of p_now, as an array, empty for none. It is SECURITY DEFINER, so
-- it runs as the owner of orgs, whom row-level security does not restrict,
-- and it returns only IDs: the listings are read in a transaction scoped
-- to each. It names its tables with their schema and pins search_path, as
-- org_by_slug (0006) does. Only vein_app may execute it. The tenant guard
-- pins its body, settings, owner and grants (reviewedDefiners in
-- internal/db/db_test.go).
CREATE FUNCTION orgs_with_due_listings(p_now timestamptz) RETURNS uuid[]
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT coalesce(array_agg(DISTINCT l.org_id), '{}') FROM public.listings l JOIN public.shifts s ON s.org_id = l.org_id AND s.id = l.shift_id JOIN public.orgs o ON o.id = l.org_id WHERE l.state IN ('open', 'pending') AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) <= p_now $$;
REVOKE ALL ON FUNCTION orgs_with_due_listings(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION orgs_with_due_listings(timestamptz) TO vein_app;
