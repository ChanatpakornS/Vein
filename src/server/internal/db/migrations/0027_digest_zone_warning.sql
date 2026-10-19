-- The notifier meets an organisation whose stored time zone cannot be
-- loaded, rather than pass over its digests in silence (AC-66). 0021's
-- orgs_with_notice_work found no digest due in a zone PostgreSQL does not
-- know, so the notifier never visited such an organisation for its digests
-- and nothing said why they stopped. 0026 refuses writing such a zone, but
-- one stored before it, or one a later tz database drops, can still be met.
--
-- Its digest branch now finds a subscription in such a zone due once a UTC
-- day, the day it last had a digest being before the UTC date: AT TIME ZONE
-- would raise on the zone, so the test is still a CASE. 'localtime' and
-- 'posixrules' count as such a zone: PostgreSQL lists both, but they are
-- not IANA zones, 0026 refuses them, and the server refuses to load them
-- (roster.Location), so their day is the UTC day too. The notifier then
-- gives no digest, since it cannot tell the local time, spends the UTC day
-- (notice.SpendDigestDay), so it meets the organisation again the next day,
-- and logs a warning naming the organisation and the zone. Every other
-- part of the function is 0021's. It stays reviewed as 0021 made it:
-- SECURITY DEFINER, its tables named with their schema, search_path
-- pinned, executable by vein_app alone, and its body pinned by the tenant
-- guard (reviewedDefiners in internal/db/db_test.go).
CREATE OR REPLACE FUNCTION orgs_with_notice_work(p_now timestamptz) RETURNS uuid[]
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT coalesce(array_agg(DISTINCT w.org_id), '{}') FROM (SELECT n.org_id FROM public.notifications n WHERE n.push_state IN ('pending', 'sending') AND coalesce(n.push_after, '-infinity') <= p_now UNION ALL SELECT l.org_id FROM public.listings l JOIN public.shifts s ON s.org_id = l.org_id AND s.id = l.shift_id JOIN public.orgs o ON o.id = l.org_id WHERE l.state IN ('open', 'pending') AND l.reminded_at IS NULL AND s.starts_at - make_interval(hours => o.trade_cutoff_hours + 12) <= p_now AND s.starts_at - make_interval(hours => o.trade_cutoff_hours) > p_now AND (l.state = 'pending' OR EXISTS (SELECT 1 FROM public.trade_requests r WHERE r.org_id = l.org_id AND r.listing_id = l.id AND r.state = 'active')) UNION ALL SELECT d.org_id FROM public.digest_subscriptions d JOIN public.orgs o ON o.id = d.org_id WHERE CASE WHEN o.time_zone NOT IN ('localtime', 'posixrules') AND o.time_zone IN (SELECT z.name FROM pg_catalog.pg_timezone_names z) THEN (p_now AT TIME ZONE o.time_zone)::time >= d.send_at AND (d.last_sent_on IS NULL OR d.last_sent_on < (p_now AT TIME ZONE o.time_zone)::date) ELSE d.last_sent_on IS NULL OR d.last_sent_on < (p_now AT TIME ZONE 'UTC')::date END) w $$;
REVOKE ALL ON FUNCTION orgs_with_notice_work(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION orgs_with_notice_work(timestamptz) TO vein_app;
