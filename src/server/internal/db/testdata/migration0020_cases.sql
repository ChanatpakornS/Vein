-- dialect: postgres   (source: src/server/internal/db/migrations/0020_trade_sweep.sql uses SECURITY DEFINER, SET search_path, make_interval and array_agg(DISTINCT ...); RLS via current_org_id() in 0001/0019; style from testdata/migration0019_cases.sql)
--
-- Case list for migration 0020: orgs_with_due_listings(p_now timestamptz) RETURNS uuid[].
-- Run by TestAC31AC56AC58Migration0020Cases as the schema owner (role vein, allowed to SET ROLE vein_app)
-- in a fresh scratch database migrated to the head, because the "empty array" case compares the whole,
-- unfiltered result with '{}'. Other cases look only at fixture orgs (ids c0200000-...).
-- Every case name starts with the acceptance criterion it proves. By hand, on an empty database:
--   psql -v ON_ERROR_STOP=1 -f migration0020_cases.sql "$VEIN_TEST_ADMIN_URL"
-- Postgres DDL is transactional: one transaction that ends in ROLLBACK. Nothing is kept.
-- Fixture UUIDs: c0200000-0000-4000-8000- || <2 hex entity> || 00000000 || <2 hex org key>.
-- Entities: 00 org, 01 unit, 02 track, 03 rank, 04 person, 05 roster, 06 shift type,
--   7n shift n, 8n listing n, 9n request n. T = 2030-01-10 12:00 UTC is p_now for the boundary cases.

BEGIN;

-- === setup ===
CREATE FUNCTION pg_temp.id(ent text, k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT ('c0200000-0000-4000-8000-' || ent || repeat('0', 10 - length(ent)) || k)::uuid
$$;

-- Calls the function as vein_app with app.org_id unset, then returns to the owner.
CREATE FUNCTION pg_temp.app_call(ts timestamptz) RETURNS uuid[] LANGUAGE plpgsql AS $$
DECLARE r uuid[];
BEGIN
  EXECUTE 'SET LOCAL ROLE vein_app';
  PERFORM set_config('app.org_id', '', true);
  r := public.orgs_with_due_listings(ts);
  EXECUTE 'RESET ROLE';
  RETURN r;
END $$;

-- Fixture listings vein_app can read with no org set (RLS must hide all of them).
CREATE FUNCTION pg_temp.app_sees() RETURNS bigint LANGUAGE plpgsql AS $$
DECLARE n bigint;
BEGIN
  EXECUTE 'SET LOCAL ROLE vein_app';
  PERFORM set_config('app.org_id', '', true);
  SELECT count(*) INTO n FROM public.listings WHERE org_id::text LIKE 'c0200000-%';
  EXECUTE 'RESET ROLE';
  RETURN n;
END $$;

CREATE TEMP TABLE checks (n serial, name text, expected text, actual text);
CREATE TEMP TABLE fx_orgs (k text, cutoff int);
CREATE TEMP TABLE fx_listings (k text, n int, off interval, state text);

-- === fixtures ===
-- Cutoff hours differ per org: 24 (a*, b1, c1, d1, f*), 1 (e1, e3), 48 (e2).
-- f1 and f2 hold a vacancy (kind vacancy, no requests); every other listing is a release.
INSERT INTO fx_orgs VALUES ('a1', 24), ('a2', 24), ('a3', 24), ('b1', 24), ('c1', 24), ('d1', 24),
                           ('e1', 1), ('e2', 48), ('e3', 1), ('f1', 24), ('f2', 24);
-- One listing per shift; off is the shift start relative to T.
INSERT INTO fx_listings VALUES
 ('a1', 1, interval '24 hours',                  'open'),      -- start - cutoff = T exactly
 ('a2', 1, interval '24 hours' - interval '1 second', 'open'), -- one second inside the cutoff
 ('a3', 1, interval '24 hours' + interval '1 second', 'open'), -- one second outside the cutoff
 ('b1', 1, interval '24 hours',                  'pending'),
 ('c1', 1, interval '0',                         'approved'),  -- shift already started, but not open or pending
 ('c1', 2, interval '0',                         'cancelled'),
 ('c1', 3, interval '0',                         'expired'),
 ('d1', 1, interval '0',                         'open'),      -- two due listings in one org
 ('d1', 2, interval '24 hours',                  'pending'),
 ('e1', 1, interval '2 hours',                   'open'),      -- cutoff 1h: not due (would be due at 24h)
 ('e2', 1, interval '47 hours',                  'open'),      -- cutoff 48h: due (not due at 24h)
 ('e3', 1, interval '1 hour',                    'open'),      -- cutoff 1h, exactly at
 ('f1', 1, interval '24 hours',                  'open'),      -- vacancy, no requests, at the cutoff
 ('f2', 1, interval '24 hours' + interval '1 second', 'open'); -- vacancy, no requests, one second before it

INSERT INTO orgs (id, name, trade_cutoff_hours) SELECT pg_temp.id('00', k), 'test-org-' || k, cutoff FROM fx_orgs;
INSERT INTO units (id, org_id, parent_id, name, is_trading_boundary)
SELECT pg_temp.id('01', k), pg_temp.id('00', k), NULL, 'test-unit-' || k, true FROM fx_orgs;
INSERT INTO tracks (id, org_id, name) SELECT pg_temp.id('02', k), pg_temp.id('00', k), 'test-track-' || k FROM fx_orgs;
INSERT INTO ranks (id, org_id, track_id, name, level)
SELECT pg_temp.id('03', k), pg_temp.id('00', k), pg_temp.id('02', k), 'test-rank-' || k, 1 FROM fx_orgs;
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id)
SELECT pg_temp.id('04', k), pg_temp.id('00', k), 'TS' || k, 'test-person-' || k, pg_temp.id('02', k), pg_temp.id('03', k) FROM fx_orgs;
INSERT INTO rosters (id, org_id, unit_id, month)
SELECT pg_temp.id('05', k), pg_temp.id('00', k), pg_temp.id('01', k), '2030-01-01' FROM fx_orgs;
INSERT INTO shift_types (id, org_id, code, label, start_minute, length_minutes, colour, track_id)
SELECT pg_temp.id('06', k), pg_temp.id('00', k), 'TST', 'test-shift-' || k, 480, 480, '#112233', pg_temp.id('02', k) FROM fx_orgs;
INSERT INTO shifts (id, org_id, roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id, starts_at, ends_at)
SELECT pg_temp.id('7' || n, k), pg_temp.id('00', k), pg_temp.id('05', k), pg_temp.id('01', k), '2030-01-01', '2030-01-10',
       pg_temp.id('06', k), pg_temp.id('02', k), pg_temp.id('03', k),
       timestamptz '2030-01-10 12:00+00' + off, timestamptz '2030-01-10 12:00+00' + off + interval '8 hours'
  FROM fx_listings;
-- Open first; pending and approved get their request and pick below (listings_picked_check).
INSERT INTO listings (id, org_id, shift_id, kind, listed_by, state, closed_at)
SELECT pg_temp.id('8' || n, k), pg_temp.id('00', k), pg_temp.id('7' || n, k),
       CASE WHEN k LIKE 'f%' THEN 'vacancy' ELSE 'release' END, pg_temp.id('04', k),
       CASE WHEN state IN ('cancelled', 'expired') THEN state ELSE 'open' END,
       CASE WHEN state IN ('cancelled', 'expired') THEN now() END
  FROM fx_listings;
INSERT INTO trade_requests (id, org_id, listing_id, requester_id, state, closed_at)
SELECT pg_temp.id('9' || n, k), pg_temp.id('00', k), pg_temp.id('8' || n, k), pg_temp.id('04', k),
       CASE WHEN state = 'approved' THEN 'approved' ELSE 'picked' END,
       CASE WHEN state = 'approved' THEN now() END
  FROM fx_listings WHERE state IN ('pending', 'approved');
UPDATE listings l
   SET state = f.state, picked_request_id = pg_temp.id('9' || f.n, f.k),
       closed_at = CASE WHEN f.state = 'approved' THEN now() END
  FROM fx_listings f
 WHERE f.state IN ('pending', 'approved')
   AND l.org_id = pg_temp.id('00', f.k) AND l.id = pg_temp.id('8' || f.n, f.k);

-- === verification ===
CREATE TEMP TABLE due AS SELECT
  ARRAY(SELECT x FROM unnest(pg_temp.app_call('2030-01-10 12:00+00')) x WHERE x::text LIKE 'c0200000-%') AS arr;
CREATE TEMP TABLE due_late AS SELECT
  ARRAY(SELECT x FROM unnest(pg_temp.app_call('2031-01-01 00:00+00')) x WHERE x::text LIKE 'c0200000-%') AS arr;

-- Per-org membership at T, as vein_app with no org set.
INSERT INTO checks (name, expected, actual)
SELECT v.ac || ' at T: org ' || v.k || ' ' || v.why, v.want, (pg_temp.id('00', v.k) = ANY (due.arr))::text
  FROM due, (VALUES
   ('AC-31', 'a1', 'open, starts exactly cutoff after p_now: due', 'true'),
   ('AC-31', 'a2', 'open, one second inside the cutoff: due', 'true'),
   ('AC-31', 'a3', 'open, one second outside the cutoff: not due', 'false'),
   ('AC-31', 'b1', 'pending, at the boundary: due', 'true'),
   ('AC-31', 'c1', 'approved, cancelled, expired on started shifts: not due', 'false'),
   ('AC-31', 'd1', 'open and pending both due: due', 'true'),
   ('AC-31', 'e1', 'cutoff 1h, starts in 2h: not due', 'false'),
   ('AC-31', 'e2', 'cutoff 48h, starts in 47h: due', 'true'),
   ('AC-31', 'e3', 'cutoff 1h, starts in exactly 1h: due', 'true'),
   ('AC-56', 'f1', 'vacancy with no requests, at the cutoff: due', 'true'),
   ('AC-56', 'f2', 'vacancy with no requests, one second before the cutoff: not due', 'false')) v(ac, k, why, want);
INSERT INTO checks (name, expected, actual)
SELECT 'AC-31 at T: exactly the due fixture orgs, sorted, each once (DISTINCT, d1 has two listings)',
       (SELECT array_agg(pg_temp.id('00', k) ORDER BY pg_temp.id('00', k))::text FROM (VALUES ('a1'), ('a2'), ('b1'), ('d1'), ('e2'), ('e3'), ('f1')) v(k)),
       arr::text FROM due;
INSERT INTO checks (name, expected, actual)
SELECT 'AC-31 p_now a year later: every org with an open or pending listing, still not c1',
       (SELECT array_agg(pg_temp.id('00', k) ORDER BY pg_temp.id('00', k))::text
          FROM (VALUES ('a1'), ('a2'), ('a3'), ('b1'), ('d1'), ('e1'), ('e2'), ('e3'), ('f1'), ('f2')) v(k)),
       arr::text FROM due_late;
INSERT INTO checks (name, expected, actual)
SELECT 'AC-31 p_now in 1970, nothing due: empty array, not NULL (unfiltered; needs a fresh schema)', '{}',
       coalesce(pg_temp.app_call('1970-01-01 00:00+00')::text, 'NULL');
INSERT INTO checks (name, expected, actual)
SELECT 'AC-31 NULL p_now returns NULL (STRICT), as vein_app', 'NULL', coalesce(pg_temp.app_call(NULL)::text, 'NULL');

-- RLS: the same app role and session see none of the rows the function read.
INSERT INTO checks (name, expected, actual)
SELECT 'AC-58 vein_app, no org set, sees 0 fixture listings directly (RLS hides them)', '0', pg_temp.app_sees()::text;
INSERT INTO checks (name, expected, actual)
SELECT 'AC-58 owner sees all ' || count(*) || ' fixture listings (control)', (SELECT count(*)::text FROM fx_listings), count(*)::text
  FROM listings WHERE org_id::text LIKE 'c0200000-%';

-- Definition: SECURITY DEFINER, STRICT, STABLE, language sql, pinned search_path, owner, grants.
INSERT INTO checks (name, expected, actual)
SELECT 'AC-58 ' || t.name, t.want, t.got FROM (
  SELECT p.oid, p.prosecdef, p.proisstrict, p.provolatile, p.proretset, p.prorettype, p.proowner, p.proconfig, p.proacl, p.prolang
    FROM pg_proc p WHERE p.oid = 'public.orgs_with_due_listings(timestamptz)'::regprocedure) f,
  LATERAL (VALUES
   ('is SECURITY DEFINER', 'true', f.prosecdef::text),
   ('is STRICT', 'true', f.proisstrict::text),
   ('is STABLE', 's', f.provolatile::text),
   ('is LANGUAGE sql', 'sql', (SELECT lanname::text FROM pg_language WHERE oid = f.prolang)),
   ('search_path pinned to exactly pg_catalog, pg_temp, no other setting', 'search_path=pg_catalog, pg_temp',
      coalesce(array_to_string(f.proconfig, ' | '), 'NULL')),
   ('owned by the owner of public.orgs', 'true',
      (f.proowner = (SELECT relowner FROM pg_class WHERE oid = 'public.orgs'::regclass))::text),
   ('returns uuid[] only (IDs, not a table or set)', 'uuid[] false', format_type(f.prorettype, NULL) || ' ' || f.proretset::text),
   ('PUBLIC holds no EXECUTE', '0',
      (SELECT count(*)::text FROM aclexplode(coalesce(f.proacl, acldefault('f', f.proowner))) a
        WHERE a.privilege_type = 'EXECUTE' AND a.grantee = 0)),
   ('EXECUTE granted to vein_app alone besides the owner', 'vein_app',
      (SELECT coalesce(string_agg(pg_get_userbyid(a.grantee)::text, ',' ORDER BY 1), 'none')
         FROM aclexplode(coalesce(f.proacl, acldefault('f', f.proowner))) a
        WHERE a.privilege_type = 'EXECUTE' AND a.grantee <> f.proowner)),
   ('vein_app can execute it', 'true', has_function_privilege('vein_app', f.oid, 'EXECUTE')::text)
  ) t(name, want, got);
-- Only IDs come back: each element is an org id that exists.
INSERT INTO checks (name, expected, actual)
SELECT 'AC-58 every element returned a year later is an id in orgs (must be 0 strays)', '0', count(*)::text
  FROM unnest(pg_temp.app_call('2031-01-01 00:00+00')) x WHERE NOT EXISTS (SELECT 1 FROM orgs o WHERE o.id = x);

SELECT n, name, expected, actual, CASE WHEN actual IS NOT DISTINCT FROM expected THEN 'PASS' ELSE 'FAIL' END AS result
  FROM checks
UNION ALL
SELECT 9999, 'TOTAL failures (must be 0)', '0', count(*)::text, CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END
  FROM checks WHERE actual IS DISTINCT FROM expected
ORDER BY 1;

-- === teardown ===
-- Everything above (fixtures, temp tables, pg_temp functions) lives in this transaction and is undone here.
ROLLBACK;
