-- Vein keeps no sign-in data longer than it needs (AC-67). A session
-- (0007) ends at expires_at and a LINE link request (0010) ten minutes
-- after it began, but until now neither row was ever deleted. The
-- anonymiser's hourly round (internal/pdpa) now deletes, in each
-- organisation, the sessions and link requests that expired more than a
-- day ago; the day keeps a row that has only just expired for whoever is
-- looking into a sign-in problem.
--
-- The round finds the rows by expires_at, across organisations and then in
-- one; these indexes serve both.
CREATE INDEX sessions_expiry ON sessions (expires_at);
CREATE INDEX line_link_requests_expiry ON line_link_requests (expires_at);

-- The round works in one organisation's transaction at a time, so it first
-- needs to know which organisations have a session or a link request that
-- expired before p_before, which row-level security hides from it outside
-- them. orgs_with_expired_sign_ins returns their IDs as an array, empty for
-- none, and nothing else. It is reviewed as orgs_with_lapsed_people (0022)
-- is: SECURITY DEFINER, its tables named with their schema, search_path
-- pinned, executable by vein_app alone, and its body pinned by the tenant
-- guard (reviewedDefiners in internal/db/db_test.go).
CREATE FUNCTION orgs_with_expired_sign_ins(p_before timestamptz) RETURNS uuid[]
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT coalesce(array_agg(DISTINCT w.org_id), '{}') FROM (SELECT s.org_id FROM public.sessions s WHERE s.expires_at < p_before UNION ALL SELECT r.org_id FROM public.line_link_requests r WHERE r.expires_at < p_before) w $$;
REVOKE ALL ON FUNCTION orgs_with_expired_sign_ins(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION orgs_with_expired_sign_ins(timestamptz) TO vein_app;
