-- dialect: postgres   (source: src/server/internal/db/migrations/0027_digest_zone_warning.sql, which replaces
--   orgs_with_notice_work(p_now timestamptz) so that a digest in a zone PostgreSQL does not know, or in 'localtime' or
--   'posixrules', is due once a UTC day; style from migration0026_cases.sql and migration0021_cases.sql)
--
-- Case list for migration 0027, run by TestAC66Migration0027Cases as the schema owner (role vein, a superuser, allowed
-- to SET ROLE vein_app) in a scratch database migrated to the head. One transaction that ends in ROLLBACK. The bad
-- zones are planted as testdb.PlantTimeZone plants them: with session_replication_role = replica, so that 0026's
-- trigger orgs_time_zone_known does not fire, and back to origin before any case runs.
-- Spending a day (notice.SpendDigestDay) is Go and is tested by TestAC66SpendDigestDay; here a spent day is a
-- last_sent_on written by the fixture. Cases 1 to 44 are reported here; the Go test adds its own (R1 body, M3).
-- Every case name starts with the acceptance criterion it proves.
-- Fixture UUIDs: c0270000-0000-4000-8000- || <2 hex entity> || 00000000 || <2 hex key>. Entities: 00 organisation,
--   01 track, 02 rank, 03 person. Keys:
--   a1 Asia/Bangkok send 18:00 never sent (K1)
--   a3 Pacific/Auckland send 00:30 last 2030-03-10 (K3)      a4 America/Los_Angeles send 02:00 last 2030-03-09 (K4)
--   b1..b4 'Mars/Olympus', 'asia/bangkok', 'posixrules', 'localtime', send 23:59, never sent (U, due)
--   c1..c4 the same zones, send 00:00, last 2030-03-10 (U, spent)
--   d1 Asia/Bangkok send 18:00 never sent (due)            d2 'Mars/Olympus' send 23:59 never sent (due)
--   d3 'localtime' last 2030-03-10 (spent)                 d4 Asia/Bangkok, no subscription
--   d5 Asia/Bangkok send 00:00 last 2030-03-10 (spent)     d6 Asia/Bangkok send 18:01 never sent (early)

BEGIN;

-- === setup ===
CREATE FUNCTION pg_temp.id(ent text, k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT ('c0270000-0000-4000-8000-' || ent || repeat('0', 10 - length(ent)) || k)::uuid
$$;
CREATE FUNCTION pg_temp.o(k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$ SELECT pg_temp.id('00', k) $$;

-- Whether organisation k is in orgs_with_notice_work(t), called as the owner.
CREATE FUNCTION pg_temp.due(k text, t timestamptz) RETURNS text LANGUAGE sql VOLATILE AS $$
  SELECT (pg_temp.o(k) = ANY (public.orgs_with_notice_work(t)))::text
$$;

-- The fixture organisations in orgs_with_notice_work(t) whose key starts with prefix, as sorted keys.
CREATE FUNCTION pg_temp.due_keys(prefix text, t timestamptz) RETURNS text LANGUAGE sql VOLATILE AS $$
  SELECT coalesce(string_agg(right(x::text, 2), ',' ORDER BY 1), '<none>')
    FROM unnest(public.orgs_with_notice_work(t)) x
   WHERE x::text LIKE 'c0270000-%' AND right(x::text, 2) LIKE prefix || '%'
$$;

-- Runs q, a query of one text value, as as_role (NULL: the owner) in organisation org (NULL: none), and undoes
-- everything it did. Returns its value, or err:<sqlstate> <constraint> on <table>.
CREATE FUNCTION pg_temp.val(as_role text, org uuid, q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE r text; st text; con text; tbl text; msg text;
BEGIN
  BEGIN
    IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
    PERFORM set_config('app.org_id', coalesce(org::text, ''), true);
    EXECUTE q INTO r;
    RAISE EXCEPTION 'undo:%', coalesce(r, '<null>') USING ERRCODE = 'P0099';
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, tbl = TABLE_NAME, msg = MESSAGE_TEXT;
    IF st = 'P0099' THEN RETURN substr(msg, 6); END IF;
    RETURN 'err:' || st || ' ' || coalesce(con, '') || ' on ' || coalesce(tbl, '');
  END;
END $$;

-- As vein_app in organisation d4, a temporary digest_subscriptions that has d3 and d4 due at 00:00, never sent,
-- shadows the table for an unqualified name; orgs_with_notice_work must still read public's. Reports what the
-- unqualified name reads and the fixture d organisations due at 03-10 11:00Z; undoes everything.
CREATE FUNCTION pg_temp.decoy() RETURNS text LANGUAGE plpgsql AS $$
DECLARE shadow text; due text; st text; msg text;
BEGIN
  BEGIN
    SET LOCAL ROLE vein_app;
    PERFORM set_config('app.org_id', pg_temp.o('d4')::text, true);
    EXECUTE 'CREATE TEMP TABLE digest_subscriptions (org_id uuid, person_id uuid, send_at time, opted_in_at timestamptz,
               last_sent_on date)';
    EXECUTE format('INSERT INTO digest_subscriptions VALUES (%L, %L, ''00:00'', now(), NULL), (%L, %L, ''00:00'', now(), NULL)',
                   pg_temp.o('d3'), pg_temp.id('03', 'd3'), pg_temp.o('d4'), pg_temp.id('03', 'd4'));
    EXECUTE 'SELECT string_agg(right(org_id::text, 2), '','' ORDER BY 1) FROM digest_subscriptions' INTO shadow;
    due := pg_temp.due_keys('d', '2030-03-10 11:00+00');
    RAISE EXCEPTION 'undo:shadow %|due %', shadow, due USING ERRCODE = 'P0099';
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, msg = MESSAGE_TEXT;
    IF st = 'P0099' THEN RETURN substr(msg, 6); END IF;
    RETURN 'err:' || st || ' ' || msg;
  END;
END $$;

CREATE TEMP TABLE checks (n int PRIMARY KEY, name text NOT NULL, expected text, actual text);

-- === fixtures ===
-- Planted as testdb.PlantTimeZone does: the trigger does not fire under replica.
SET LOCAL session_replication_role = replica;
INSERT INTO orgs (id, name, time_zone)
SELECT pg_temp.o(k), 'test-org-' || k, z FROM (VALUES
  ('a1', 'Asia/Bangkok'), ('a3', 'Pacific/Auckland'), ('a4', 'America/Los_Angeles'),
  ('b1', 'Mars/Olympus'), ('b2', 'asia/bangkok'), ('b3', 'posixrules'), ('b4', 'localtime'),
  ('c1', 'Mars/Olympus'), ('c2', 'asia/bangkok'), ('c3', 'posixrules'), ('c4', 'localtime'),
  ('d1', 'Asia/Bangkok'), ('d2', 'Mars/Olympus'), ('d3', 'localtime'), ('d4', 'Asia/Bangkok'),
  ('d5', 'Asia/Bangkok'), ('d6', 'Asia/Bangkok')) v(k, z);
SET LOCAL session_replication_role = origin;
INSERT INTO tracks (id, org_id, name) SELECT pg_temp.id('01', right(o.id::text, 2)), o.id, 'RN' FROM orgs o
 WHERE o.id::text LIKE 'c0270000-%';
INSERT INTO ranks (id, org_id, track_id, name, level)
SELECT pg_temp.id('02', right(o.id::text, 2)), o.id, pg_temp.id('01', right(o.id::text, 2)), 'RN', 1 FROM orgs o
 WHERE o.id::text LIKE 'c0270000-%';
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id)
SELECT pg_temp.id('03', right(o.id::text, 2)), o.id, 'N001', 'Ann', pg_temp.id('01', right(o.id::text, 2)),
       pg_temp.id('02', right(o.id::text, 2)) FROM orgs o
 WHERE o.id::text LIKE 'c0270000-%';
INSERT INTO digest_subscriptions (org_id, person_id, send_at, opted_in_at, last_sent_on)
SELECT pg_temp.o(k), pg_temp.id('03', k), s::time, now(), l::date FROM (VALUES
  ('a1', '18:00', NULL), ('a3', '00:30', '2030-03-10'), ('a4', '02:00', '2030-03-09'),
  ('b1', '23:59', NULL), ('b2', '23:59', NULL), ('b3', '23:59', NULL), ('b4', '23:59', NULL),
  ('c1', '00:00', '2030-03-10'), ('c2', '00:00', '2030-03-10'), ('c3', '00:00', '2030-03-10'), ('c4', '00:00', '2030-03-10'),
  ('d1', '18:00', NULL), ('d2', '23:59', NULL), ('d3', '00:00', '2030-03-10'),
  ('d5', '00:00', '2030-03-10'), ('d6', '18:01', NULL)) v(k, s, l);

-- === K: a zone PostgreSQL knows keeps 0021's local reading ===
INSERT INTO checks VALUES
 (1, 'AC-66 K1 Bangkok send 18:00 is not due at 17:59 local (10:59Z)', 'false', pg_temp.due('a1', '2030-03-10 10:59+00')),
 (2, 'AC-66 K1 Bangkok send 18:00 is due at 18:00 local (11:00Z)', 'true', pg_temp.due('a1', '2030-03-10 11:00+00')),
 (3, 'AC-66 K3 Auckland send 00:30 last 03-10 is not due at 03-10 11:00Z (00:00 on 03-11 local)', 'false',
    pg_temp.due('a3', '2030-03-10 11:00+00')),
 (4, 'AC-66 K3 Auckland send 00:30 last 03-10 is due at 03-10 12:00Z (local date ahead of UTC)', 'true',
    pg_temp.due('a3', '2030-03-10 12:00+00')),
 (5, 'AC-66 K4 Los Angeles send 02:00 last 03-09 is not due at 03-10 03:00Z (local date behind UTC)', 'false',
    pg_temp.due('a4', '2030-03-10 03:00+00'));

-- === U: a zone PostgreSQL does not know, or localtime/posixrules, is due once a UTC day ===
INSERT INTO checks
SELECT n, 'AC-66 U' || i || ' ' || quote_literal(z) || ' never sent, send 23:59, is due at 00:00Z regardless of send_at',
       'true', pg_temp.due(k, '2030-03-10 00:00+00')
  FROM (VALUES (6, 1, 'b1', 'Mars/Olympus'), (7, 2, 'b2', 'asia/bangkok'), (8, 3, 'b3', 'posixrules'),
               (9, 4, 'b4', 'localtime')) v(n, i, k, z);
INSERT INTO checks
SELECT n, 'AC-66 U' || i || ' ' || quote_literal(z) || ' spent on UTC 03-10 is not due at 03-10 23:59:59Z', 'false',
       pg_temp.due(k, '2030-03-10 23:59:59+00')
  FROM (VALUES (10, 1, 'c1', 'Mars/Olympus'), (11, 2, 'c2', 'asia/bangkok'), (12, 3, 'c3', 'posixrules'),
               (13, 4, 'c4', 'localtime')) v(n, i, k, z);
INSERT INTO checks
SELECT n, 'AC-66 U' || i || ' ' || quote_literal(z) || ' spent on UTC 03-10 is due at 03-11 00:00Z', 'true',
       pg_temp.due(k, '2030-03-11 00:00+00')
  FROM (VALUES (14, 1, 'c1', 'Mars/Olympus'), (15, 2, 'c2', 'asia/bangkok'), (16, 3, 'c3', 'posixrules'),
               (17, 4, 'c4', 'localtime')) v(n, i, k, z);
INSERT INTO checks
SELECT n, 'AC-66 U' || i || ' ' || quote_literal(z) || ' spent on UTC 03-10 is not due at 03-10 00:00Z either', 'false',
       pg_temp.due(k, '2030-03-10 00:00+00')
  FROM (VALUES (18, 1, 'c1', 'Mars/Olympus'), (19, 2, 'c2', 'asia/bangkok'), (20, 3, 'c3', 'posixrules'),
               (21, 4, 'c4', 'localtime')) v(n, i, k, z);

-- === X: a mixed call ===
INSERT INTO checks VALUES
 (22, 'AC-66 X1 six mixed organisations at 03-10 11:00Z: no error, exactly the due Bangkok one and the unknown zone',
    'd1,d2', pg_temp.val(NULL, NULL, $q$SELECT pg_temp.due_keys('d', '2030-03-10 11:00+00')$q$));
INSERT INTO checks VALUES
 (23, 'AC-66 X2 the result has no duplicate and no id outside orgs', '0,0',
    (SELECT (count(*) - count(DISTINCT x))::text || ',' || count(*) FILTER (WHERE NOT EXISTS
       (SELECT 1 FROM public.orgs o WHERE o.id = x))::text
       FROM unnest(public.orgs_with_notice_work('2030-03-10 11:00+00')) x));

-- === R: the reviewed definer ===
INSERT INTO checks (n, name, expected, actual)
SELECT 23 + t.i, 'AC-66 R1 orgs_with_notice_work ' || t.name, t.want, t.got FROM (
  SELECT p.oid, p.prosecdef, p.proisstrict, p.provolatile, p.proretset, p.prorettype, p.proowner, p.proconfig, p.proacl,
         p.prolang, p.prosrc
    FROM pg_proc p WHERE p.oid = 'public.orgs_with_notice_work(timestamptz)'::regprocedure) f,
  LATERAL (VALUES
   (1, 'is SECURITY DEFINER', 'true', f.prosecdef::text),
   (2, 'is STRICT', 'true', f.proisstrict::text),
   (3, 'is STABLE', 's', f.provolatile::text),
   (4, 'is LANGUAGE sql', 'sql', (SELECT lanname::text FROM pg_language WHERE oid = f.prolang)),
   (5, 'pins search_path to pg_catalog, pg_temp and sets nothing else', 'search_path=pg_catalog, pg_temp',
      coalesce(array_to_string(f.proconfig, ' | '), 'NULL')),
   (6, 'is owned by the owner of public.orgs', 'true',
      (f.proowner = (SELECT relowner FROM pg_class WHERE oid = 'public.orgs'::regclass))::text),
   (7, 'returns uuid[], not a set', 'uuid[] false', format_type(f.prorettype, NULL) || ' ' || f.proretset::text),
   (8, 'qualifies every FROM and JOIN with its schema', '0',
      (SELECT count(*)::text FROM regexp_matches(f.prosrc, '\m(FROM|JOIN)\s+(?!public\.|pg_catalog\.|\()', 'gi'))),
   (9, 'reads pg_timezone_names from pg_catalog and sets localtime and posixrules apart', 'true,true',
      (f.prosrc LIKE '%pg_catalog.pg_timezone_names%')::text || ','
      || (f.prosrc LIKE '%NOT IN (''localtime'', ''posixrules'')%')::text)
  ) t(i, name, want, got);
INSERT INTO checks VALUES
 (33, 'AC-66 R2 EXECUTE is held by the owner and vein_app only, not PUBLIC', 'vein,vein_app',
    (SELECT string_agg(DISTINCT pg_get_userbyid(a.grantee)::text, ',' ORDER BY pg_get_userbyid(a.grantee)::text)
       FROM pg_proc p, aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
      WHERE p.oid = 'public.orgs_with_notice_work(timestamptz)'::regprocedure AND a.privilege_type = 'EXECUTE')),
 (34, 'AC-66 R2 vein_app can execute it', 'true',
    has_function_privilege('vein_app', 'public.orgs_with_notice_work(timestamptz)', 'EXECUTE')::text);
INSERT INTO checks VALUES
 (35, 'AC-66 R3 vein_app unscoped sees 0 fixture subscriptions', '0',
    pg_temp.val('vein_app', NULL,
      $q$SELECT count(*)::text FROM public.digest_subscriptions WHERE org_id::text LIKE 'c0270000-%'$q$)),
 (36, 'AC-66 R3 vein_app scoped to d2 sees only d2''s subscription', '1:d2',
    pg_temp.val('vein_app', pg_temp.o('d2'),
      $q$SELECT count(*)::text || ':' || string_agg(DISTINCT right(org_id::text, 2), ',')
           FROM public.digest_subscriptions WHERE org_id::text LIKE 'c0270000-%'$q$)),
 (37, 'AC-66 R3 vein_app unscoped gets the owner''s due organisations', pg_temp.due_keys('', '2030-03-10 11:00+00'),
    pg_temp.val('vein_app', NULL, $q$SELECT pg_temp.due_keys('', '2030-03-10 11:00+00')$q$)),
 (38, 'AC-66 R3 vein_app scoped to d2 gets the owner''s due organisations', pg_temp.due_keys('', '2030-03-10 11:00+00'),
    pg_temp.val('vein_app', pg_temp.o('d2'), $q$SELECT pg_temp.due_keys('', '2030-03-10 11:00+00')$q$)),
 (39, 'AC-66 R3 vein_app scoped to d4 (no subscription) gets the owner''s due organisations',
    pg_temp.due_keys('', '2030-03-10 00:00+00'),
    pg_temp.val('vein_app', pg_temp.o('d4'), $q$SELECT pg_temp.due_keys('', '2030-03-10 00:00+00')$q$));
INSERT INTO checks VALUES
 (40, 'AC-66 R4 a temporary digest_subscriptions decoy, due for d3 and d4, shadows the name but is ignored',
    'shadow d3,d4|due d1,d2', pg_temp.decoy());

-- === M: the migration ===
INSERT INTO checks VALUES
 (41, 'AC-66 M1 0026 and 0027 are each recorded once, 0027 not before 0026 and next after it', '1,1,true,0027_digest_zone_warning',
    (SELECT count(*) FILTER (WHERE version LIKE '0026%')::text || ',' || count(*) FILTER (WHERE version LIKE '0027%')::text
            || ',' || ((SELECT applied_at FROM schema_migrations WHERE version = '0026_check_time_zones')
                       <= (SELECT applied_at FROM schema_migrations WHERE version = '0027_digest_zone_warning'))::text
            || ',' || (SELECT min(version) FROM schema_migrations WHERE version > '0026_check_time_zones')
       FROM schema_migrations)),
 (42, 'AC-66 M2 the 0026 trigger is enabled and still refuses an unknown zone', 'O,err:23514 orgs_time_zone_check on orgs',
    (SELECT tgenabled::text FROM pg_trigger WHERE tgrelid = 'public.orgs'::regclass AND tgname = 'orgs_time_zone_known')
    || ',' || pg_temp.val(NULL, NULL,
      $q$WITH i AS (INSERT INTO orgs (id, name, time_zone) VALUES (pg_temp.o('f1'), 'test-org-f1', 'Mars/Olympus')
         RETURNING 1) SELECT 'inserted' FROM i$q$)),
 (43, 'AC-66 M2 the 0026 trigger still refuses moving an organisation to posixrules', 'err:23514 orgs_time_zone_check on orgs',
    pg_temp.val(NULL, NULL,
      $q$WITH u AS (UPDATE orgs SET time_zone = 'posixrules' WHERE id = pg_temp.o('a1') RETURNING 1) SELECT 'updated' FROM u$q$)),
 (44, 'AC-66 M3 orgs_with_notice_work has one overload', '1',
    (SELECT count(*)::text FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
      WHERE n.nspname = 'public' AND p.proname = 'orgs_with_notice_work'));

-- === report ===
SELECT n::text, name, expected, actual, result
  FROM (SELECT n, name, expected, coalesce(actual, '<null>') AS actual,
               CASE WHEN actual IS NOT DISTINCT FROM expected THEN 'PASS' ELSE 'FAIL' END AS result
          FROM checks
        UNION ALL
        SELECT 9999, 'total', count(*)::text, count(*) FILTER (WHERE actual IS DISTINCT FROM expected)::text,
               CASE WHEN count(*) FILTER (WHERE actual IS DISTINCT FROM expected) = 0 THEN 'PASS' ELSE 'FAIL' END
          FROM checks) report
 ORDER BY report.n;

ROLLBACK;
