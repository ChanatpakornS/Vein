-- dialect: postgres   (source: src/server/internal/db/migrations/0022_pdpa.sql, plpgsql trigger + SECURITY DEFINER sql function + partial index; RLS via current_org_id() in 0004; style from testdata/migration0021_cases.sql)
--
-- Case list for migration 0022 (VEIN-106, AC-61): persons.deactivated_at (kept by trigger persons_deactivated_at),
-- persons.erased_at, persons_deactivated_check, persons_erased_check, index persons_lapsed,
-- orgs_with_lapsed_people(p_before timestamptz) RETURNS uuid[].
-- Run as the schema owner (role vein, allowed to SET ROLE vein_app) in a FRESH, EMPTY scratch database migrated to
-- the head (0001..0022). NOT safe on any other database: one case compares the whole, unfiltered result of the
-- function with '{}', which only an empty schema guarantees. By hand:
--   psql -v ON_ERROR_STOP=1 -f migration0022_cases.sql "$VEIN_TEST_ADMIN_URL"
-- Postgres DDL is transactional: one transaction that ends in ROLLBACK. Setup creates only pg_temp objects.
-- P = 2029-01-10 12:00 UTC = "now minus one year" for a now of 2030-01-10 12:00 UTC (the anonymiser's p_before).
-- Fixture UUIDs: c0220000-0000-4000-8000- || <2 hex entity> || 00000000 || <2 hex org key>; #EEKK expands to it.
-- Entities: 00 org, 02 track, 03 rank, 04/14/24 persons (fx_person), 54 person inserted by a case.
-- Org keys: a1 tenant A, b1 tenant B, c1..c7 definer scenarios:
--   a1: 04 active, 14 inactive 2029-06-01, 24 inactive 2029-02-01 erased.   b1: 04 active, 14 inactive 2020-01-01.
--   c1 deactivated at P, c2 P+1s, c3 P-1s, c4 erased and old, c5 active only, c6 two lapsed (listed once),
--   c7 an erased old person plus a lapsed one at P.

BEGIN;

-- === setup ===
CREATE FUNCTION pg_temp.id(ent text, k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT ('c0220000-0000-4000-8000-' || ent || repeat('0', 10 - length(ent)) || k)::uuid
$$;

CREATE FUNCTION pg_temp.tok(s text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT regexp_replace(s, '''?#([0-9a-f]{2})([0-9a-f]{2})''?', '''c0220000-0000-4000-8000-\1' || '00000000' || '\2''', 'g')
$$;

CREATE FUNCTION pg_temp.t(as_role text, as_org text, prep text[], q text, want_val boolean) RETURNS text
LANGUAGE plpgsql AS $$
DECLARE v text; st text; con text; col text; s text; qq text; pp text[]; org text;
BEGIN
  qq := pg_temp.tok(q);
  org := trim(both '''' from pg_temp.tok(as_org));
  SELECT coalesce(array_agg(pg_temp.tok(u.p) ORDER BY u.i), ARRAY[]::text[]) INTO pp FROM unnest(prep) WITH ORDINALITY u(p, i);
  BEGIN
    BEGIN
      IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
      IF org IS NOT NULL THEN PERFORM set_config('app.org_id', org, true); END IF;
      FOREACH s IN ARRAY pp LOOP EXECUTE s; END LOOP;
      IF want_val THEN EXECUTE qq INTO v; ELSE EXECUTE qq; v := 'ok'; END IF;
      RAISE EXCEPTION 'undo' USING ERRCODE = 'P0099';
    EXCEPTION WHEN SQLSTATE 'P0099' THEN NULL;
    END;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, col = COLUMN_NAME;
    RETURN btrim('ERR ' || st || ' ' || CASE WHEN st = '23502' THEN coalesce(col, '') ELSE coalesce(con, '') END);
  END;
  RETURN coalesce(v, 'NULL');
END $$;

CREATE FUNCTION pg_temp.ok(as_role text, as_org text, q text, prep text[] DEFAULT NULL) RETURNS text
LANGUAGE sql AS $$ SELECT pg_temp.t(as_role, as_org, prep, q, false) $$;
CREATE FUNCTION pg_temp.val(as_role text, as_org text, q text, prep text[] DEFAULT NULL) RETURNS text
LANGUAGE sql AS $$ SELECT pg_temp.t(as_role, as_org, prep, q, true) $$;
CREATE FUNCTION pg_temp.touched(as_role text, as_org text, stmt text, prep text[] DEFAULT NULL) RETURNS text
LANGUAGE sql AS $$ SELECT pg_temp.t(as_role, as_org, prep, 'WITH u AS (' || stmt || ' RETURNING 1) SELECT count(*)::text FROM u', true) $$;

-- UPDATE of org A person <ent>; SELECT of a boolean expression about it.
CREATE FUNCTION pg_temp.upd(ent text, set_sql text) RETURNS text LANGUAGE sql AS $$
  SELECT 'UPDATE persons SET ' || set_sql || ' WHERE org_id = #00a1 AND id = #' || ent || 'a1' $$;
CREATE FUNCTION pg_temp.pq(ent text, expr text) RETURNS text LANGUAGE sql AS $$
  SELECT 'SELECT (' || expr || ')::text FROM persons WHERE org_id = #00a1 AND id = #' || ent || 'a1' $$;
-- INSERT of new person #54a1; cols/vals append extra columns. np_val reads a boolean expression off the inserted row.
CREATE FUNCTION pg_temp.np(act text, cols text DEFAULT '', vals text DEFAULT '') RETURNS text LANGUAGE sql AS $$
  SELECT 'INSERT INTO persons (id, staff_id, name, track_id, rank_id, active' || cols || ') VALUES (#54a1, ''TS54a1'', ''test-person-54-a1'', #02a1, #03a1, '
    || act || vals || ')' $$;
CREATE FUNCTION pg_temp.np_val(act text, expr text, cols text DEFAULT '', vals text DEFAULT '') RETURNS text LANGUAGE sql AS $$
  SELECT 'WITH i AS (' || pg_temp.np(act, cols, vals) || ' RETURNING *) SELECT (' || expr || ')::text FROM i' $$;

CREATE TEMP TABLE checks (n serial, name text, expected text, actual text);
CREATE TEMP TABLE fx_org (k text);
CREATE TEMP TABLE fx_person (k text, ent text, at timestamptz, erased boolean);  -- at NULL = active

-- === fixtures ===
INSERT INTO fx_org VALUES ('a1'), ('b1'), ('c1'), ('c2'), ('c3'), ('c4'), ('c5'), ('c6'), ('c7');
INSERT INTO fx_person VALUES
 ('a1', '04', NULL, false), ('a1', '14', '2029-06-01 00:00+00', false), ('a1', '24', '2029-02-01 00:00+00', true),
 ('b1', '04', NULL, false), ('b1', '14', '2020-01-01 00:00+00', false),
 ('c1', '04', '2029-01-10 12:00:00+00', false), ('c2', '04', '2029-01-10 12:00:01+00', false),
 ('c3', '04', '2029-01-10 11:59:59+00', false), ('c4', '04', '2020-01-01 00:00+00', true),
 ('c5', '04', NULL, false),
 ('c6', '04', '2020-01-01 00:00+00', false), ('c6', '14', '2020-06-01 00:00+00', false),
 ('c7', '04', '2020-01-01 00:00+00', true), ('c7', '14', '2029-01-10 12:00:00+00', false);

INSERT INTO orgs (id, name, trade_cutoff_hours, time_zone) SELECT pg_temp.id('00', k), 'test-org-' || k, 24, 'Asia/Bangkok' FROM fx_org;
INSERT INTO tracks (id, org_id, name) SELECT pg_temp.id('02', k), pg_temp.id('00', k), 'test-track-' || k FROM fx_org;
INSERT INTO ranks (id, org_id, track_id, name, level)
SELECT pg_temp.id('03', k), pg_temp.id('00', k), pg_temp.id('02', k), 'test-rank-' || k, 1 FROM fx_org;
-- Everyone starts active; then deactivated (the trigger stamps now()); then deactivated_at is set to the fixture value
-- (a write that leaves the person inactive keeps what it sets); then erased.
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id)
SELECT pg_temp.id(ent, k), pg_temp.id('00', k), 'TS' || ent || k, 'test-person-' || ent || '-' || k, pg_temp.id('02', k), pg_temp.id('03', k)
  FROM fx_person;
UPDATE persons p SET active = false FROM fx_person f
 WHERE f.at IS NOT NULL AND p.org_id = pg_temp.id('00', f.k) AND p.id = pg_temp.id(f.ent, f.k);
UPDATE persons p SET deactivated_at = f.at FROM fx_person f
 WHERE f.at IS NOT NULL AND p.org_id = pg_temp.id('00', f.k) AND p.id = pg_temp.id(f.ent, f.k);
UPDATE persons p SET erased_at = timestamptz '2030-01-01 00:00+00' FROM fx_person f
 WHERE f.erased AND p.org_id = pg_temp.id('00', f.k) AND p.id = pg_temp.id(f.ent, f.k);

-- === verification ===
-- ---- A. columns, trigger, constraints, index ----
INSERT INTO checks (name, expected, actual)
SELECT 'AC-61 column persons.' || c || ' is timestamptz, nullable, no default', 'timestamp with time zone|YES|NULL',
       coalesce((SELECT data_type || '|' || is_nullable || '|' || coalesce(column_default, 'NULL') FROM information_schema.columns
                  WHERE table_schema = 'public' AND table_name = 'persons' AND column_name = c), 'missing')
  FROM unnest(ARRAY['deactivated_at', 'erased_at']) c;
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-61 trigger persons_deactivated_at is enabled, BEFORE, row, INSERT OR UPDATE', 'true',
  pg_temp.val(NULL, NULL, $q$SELECT (tgtype = 23 AND tgenabled = 'O')::text FROM pg_trigger
     WHERE tgrelid = 'public.persons'::regclass AND tgname = 'persons_deactivated_at'$q$)),
 ('AC-61 trigger function is SECURITY INVOKER with search_path pg_catalog, pg_temp', 'false|search_path=pg_catalog, pg_temp',
  pg_temp.val(NULL, NULL, $q$SELECT prosecdef::text || '|' || coalesce(array_to_string(proconfig, ' | '), 'NULL')
     FROM pg_proc WHERE oid = 'public.persons_deactivated_at()'::regprocedure$q$)),
 ('AC-61 persons_deactivated_check is active = (deactivated_at IS NULL)', 'true',
  pg_temp.val(NULL, NULL, $q$SELECT (pg_get_constraintdef(oid) LIKE '%active = (deactivated_at IS NULL)%')::text
     FROM pg_constraint WHERE conrelid = 'public.persons'::regclass AND conname = 'persons_deactivated_check'$q$)),
 ('AC-61 persons_erased_check is erased_at IS NULL OR NOT active', 'true',
  pg_temp.val(NULL, NULL, $q$SELECT (pg_get_constraintdef(oid) LIKE '%erased_at IS NULL%' AND pg_get_constraintdef(oid) LIKE '%NOT active%')::text
     FROM pg_constraint WHERE conrelid = 'public.persons'::regclass AND conname = 'persons_erased_check'$q$)),
 ('AC-61 persons_lapsed is a partial index on (org_id, deactivated_at)', 'true',
  pg_temp.val(NULL, NULL, $q$SELECT (pg_get_indexdef('public.persons_lapsed'::regclass) LIKE '%(org_id, deactivated_at) WHERE %')::text$q$));

-- ---- B. deactivated_at kept by the trigger (vein_app in org A unless noted; D = 2029-06-01 for 14a1) ----
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-61 insert inactive: deactivated_at = now()', 'true', pg_temp.val('vein_app', '#00a1', pg_temp.np_val('false', 'deactivated_at = now()'))),
 ('AC-61 insert inactive with explicit 2020 deactivated_at: overwritten by now()', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.np_val('false', 'deactivated_at = now()', ', deactivated_at', ', timestamptz ''2020-01-01 00:00+00'''))),
 ('AC-61 insert active: deactivated_at NULL', 'true', pg_temp.val('vein_app', '#00a1', pg_temp.np_val('true', 'deactivated_at IS NULL'))),
 ('AC-61 insert active with explicit deactivated_at: cleared, no error', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.np_val('true', 'deactivated_at IS NULL', ', deactivated_at', ', timestamptz ''2020-01-01 00:00+00'''))),
 ('AC-61 deactivate 04a1 (active -> false): deactivated_at = now()', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('04', 'deactivated_at = now()'), ARRAY[pg_temp.upd('04', 'active = false')])),
 ('AC-61 deactivate with an explicit 2020 deactivated_at in the same write: now() wins', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('04', 'deactivated_at = now()'),
    ARRAY[pg_temp.upd('04', $s$active = false, deactivated_at = timestamptz '2020-01-01 00:00+00'$s$)])),
 ('AC-61 owner deactivating 04a1 is stamped too (whatever writes active)', 'true',
  pg_temp.val(NULL, NULL, pg_temp.pq('04', 'deactivated_at = now()'), ARRAY[pg_temp.upd('04', 'active = false')])),
 ('AC-61 reactivate 14a1 (false -> true): deactivated_at cleared', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('14', 'deactivated_at IS NULL'), ARRAY[pg_temp.upd('14', 'active = true')])),
 ('AC-61 fixture 14a1 holds the explicit D set while inactive', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('14', $e$deactivated_at = timestamptz '2029-06-01 00:00+00'$e$))),
 ('AC-61 unrelated update of inactive 14a1 keeps deactivated_at', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('14', $e$deactivated_at = timestamptz '2029-06-01 00:00+00'$e$), ARRAY[pg_temp.upd('14', $s$name = 'test-person-14-renamed'$s$)])),
 ('AC-61 inactive 14a1 written active = false again keeps deactivated_at', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('14', $e$deactivated_at = timestamptz '2029-06-01 00:00+00'$e$), ARRAY[pg_temp.upd('14', 'active = false')])),
 ('AC-61 inactive 14a1 with explicit new deactivated_at: the write sets it', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('14', $e$deactivated_at = timestamptz '2029-07-01 00:00+00'$e$),
    ARRAY[pg_temp.upd('14', $s$deactivated_at = timestamptz '2029-07-01 00:00+00'$s$)])),
 ('AC-61 inactive 14a1 with explicit NULL deactivated_at: kept, not cleared', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('14', $e$deactivated_at = timestamptz '2029-06-01 00:00+00'$e$), ARRAY[pg_temp.upd('14', 'deactivated_at = NULL')])),
 ('AC-61 active 04a1 given a deactivated_at: cleared, no error', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('04', 'deactivated_at IS NULL'), ARRAY[pg_temp.upd('04', $s$deactivated_at = timestamptz '2020-01-01 00:00+00'$s$)])),
 ('AC-61 reactivate then deactivate 14a1 again: restamped now()', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('14', 'deactivated_at = now()'), ARRAY[pg_temp.upd('14', 'active = true'), pg_temp.upd('14', 'active = false')]));

-- ---- C. erased_at and its CHECKs ----
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-61 erase inactive 14a1 (1 row)', '1', pg_temp.touched('vein_app', '#00a1', pg_temp.upd('14', 'erased_at = now()'))),
 ('AC-61 erasing leaves deactivated_at as it was', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('14', $e$deactivated_at = timestamptz '2029-06-01 00:00+00' AND erased_at = now()$e$), ARRAY[pg_temp.upd('14', 'erased_at = now()')])),
 ('AC-61 erase active 04a1 refused', 'ERR 23514 persons_erased_check', pg_temp.touched('vein_app', '#00a1', pg_temp.upd('04', 'erased_at = now()'))),
 ('AC-61 deactivate and erase 04a1 in one write (1 row)', '1', pg_temp.touched('vein_app', '#00a1', pg_temp.upd('04', 'active = false, erased_at = now()'))),
 ('AC-61 deactivate and erase in one write: deactivated_at = erased_at = now()', 'true',
  pg_temp.val('vein_app', '#00a1', pg_temp.pq('04', 'deactivated_at = now() AND erased_at = now()'), ARRAY[pg_temp.upd('04', 'active = false, erased_at = now()')])),
 ('AC-61 reactivating erased 24a1 refused (trigger clears deactivated_at, erased_at stays)', 'ERR 23514 persons_erased_check',
  pg_temp.touched('vein_app', '#00a1', pg_temp.upd('24', 'active = true'))),
 ('AC-61 reactivating 24a1 and clearing erased_at in one write passes the database (the Go layer refuses: person_erased)', '1',
  pg_temp.touched('vein_app', '#00a1', pg_temp.upd('24', 'active = true, erased_at = NULL'))),
 ('AC-61 insert active person with erased_at refused', 'ERR 23514 persons_erased_check',
  pg_temp.ok('vein_app', '#00a1', pg_temp.np('true', ', erased_at', ', now()'))),
 ('AC-61 insert inactive person with erased_at accepted', 'ok',
  pg_temp.ok('vein_app', '#00a1', pg_temp.np('false', ', erased_at', ', now()')));

-- ---- D. orgs_with_lapsed_people (P = 2029-01-10 12:00 UTC) ----
CREATE TEMP TABLE due AS SELECT pg_temp.val('vein_app', '', $q$SELECT ARRAY(SELECT x FROM unnest(public.orgs_with_lapsed_people(timestamptz '2029-01-10 12:00+00')) x
  WHERE x::text LIKE 'c0220000-%' ORDER BY x)::text$q$) AS arr;
INSERT INTO checks (name, expected, actual)
SELECT 'AC-61 at P: org ' || v.k || ' ' || v.why, v.want, (due.arr LIKE '%' || pg_temp.id('00', v.k)::text || '%')::text
  FROM due, (VALUES
   ('c1', 'deactivated exactly at P (one year): due', 'true'),
   ('c2', 'deactivated at P+1s: not due', 'false'),
   ('c3', 'deactivated at P-1s: due', 'true'),
   ('c4', 'erased: not due', 'false'),
   ('c5', 'only an active person: not due', 'false'),
   ('c6', 'two lapsed people: due', 'true'),
   ('c7', 'one erased old person and one lapsed at P: due', 'true'),
   ('a1', 'inactive since 2029-06-01 (after P) and an erased one: not due', 'false'),
   ('b1', 'inactive since 2020: due', 'true')) v(k, why, want);
INSERT INTO checks (name, expected, actual)
SELECT 'AC-61 at P: exactly the due fixture orgs, sorted, each once (c6 has two people)',
       (SELECT array_agg(pg_temp.id('00', k) ORDER BY pg_temp.id('00', k))::text FROM (VALUES ('b1'), ('c1'), ('c3'), ('c6'), ('c7')) v(k)), arr FROM due;
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-61 p_before = P-1s: c1 (deactivated at P) not due', 'false',
  pg_temp.val('vein_app', '', $q$SELECT (public.orgs_with_lapsed_people(timestamptz '2029-01-10 11:59:59+00') @> ARRAY[#00c1]::uuid[])::text$q$)),
 ('AC-61 p_before = P+1s: c2 (deactivated at P+1s) due', 'true',
  pg_temp.val('vein_app', '', $q$SELECT (public.orgs_with_lapsed_people(timestamptz '2029-01-10 12:00:01+00') @> ARRAY[#00c2]::uuid[])::text$q$)),
 ('AC-61 p_before in 2031: exactly a1, b1, c1, c2, c3, c6, c7 (c4 erased, c5 active)',
  (SELECT array_agg(pg_temp.id('00', k) ORDER BY pg_temp.id('00', k))::text FROM (VALUES ('a1'), ('b1'), ('c1'), ('c2'), ('c3'), ('c6'), ('c7')) v(k)),
  pg_temp.val('vein_app', '', $q$SELECT ARRAY(SELECT x FROM unnest(public.orgs_with_lapsed_people(timestamptz '2031-01-01 00:00+00')) x
     WHERE x::text LIKE 'c0220000-%' ORDER BY x)::text$q$)),
 ('AC-61 p_before in 1970: no fixture org (empty array)', '{}',
  pg_temp.val('vein_app', '', $q$SELECT ARRAY(SELECT x FROM unnest(public.orgs_with_lapsed_people(timestamptz '1970-01-01 00:00+00')) x
     WHERE x::text LIKE 'c0220000-%')::text$q$)),
 ('AC-61 fixture persons removed: empty array, not NULL (unfiltered; needs a fresh schema)', '{}',
  pg_temp.val(NULL, NULL, $q$SELECT coalesce(public.orgs_with_lapsed_people(timestamptz '2031-01-01 00:00+00')::text, 'NULL')$q$,
    ARRAY[$p$DELETE FROM persons WHERE org_id::text LIKE 'c0220000-%'$p$])),
 ('AC-61 NULL p_before returns NULL (STRICT), as vein_app', 'NULL',
  pg_temp.val('vein_app', '', $q$SELECT coalesce(public.orgs_with_lapsed_people(NULL::timestamptz)::text, 'NULL')$q$)),
 ('AC-61 every element returned for 2031 is an id in orgs (must be 0 strays)', '0',
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text FROM unnest(public.orgs_with_lapsed_people(timestamptz '2031-01-01 00:00+00')) x
     WHERE NOT EXISTS (SELECT 1 FROM public.orgs o WHERE o.id = x)$q$)),
 ('AC-61 vein_app in org A gets org B''s id from the definer (IDs only)', 'true',
  pg_temp.val('vein_app', '#00a1', $q$SELECT (public.orgs_with_lapsed_people(timestamptz '2029-01-10 12:00+00') @> ARRAY[#00b1]::uuid[])::text$q$)),
 ('AC-61 vein_app with a blank org sees 0 fixture persons directly (RLS hides the work the function found)', '0',
  pg_temp.val('vein_app', '', $q$SELECT count(*)::text FROM public.persons WHERE org_id::text LIKE 'c0220000-%'$q$)),
 ('AC-61 owner sees all fixture persons (control)', (SELECT count(*) FROM fx_person)::text,
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text FROM public.persons WHERE org_id::text LIKE 'c0220000-%'$q$));
INSERT INTO checks (name, expected, actual)
SELECT 'AC-61 definer ' || t.name, t.want, t.got FROM (
  SELECT p.oid, p.prosecdef, p.proisstrict, p.provolatile, p.proretset, p.prorettype, p.proowner, p.proconfig, p.proacl, p.prolang, p.prosrc
    FROM pg_proc p WHERE p.oid = 'public.orgs_with_lapsed_people(timestamptz)'::regprocedure) f,
  LATERAL (VALUES
   ('is SECURITY DEFINER', 'true', f.prosecdef::text),
   ('is STRICT', 'true', f.proisstrict::text),
   ('is STABLE', 's', f.provolatile::text),
   ('is LANGUAGE sql', 'sql', (SELECT lanname::text FROM pg_language WHERE oid = f.prolang)),
   ('search_path pinned to exactly pg_catalog, pg_temp, no other setting', 'search_path=pg_catalog, pg_temp', coalesce(array_to_string(f.proconfig, ' | '), 'NULL')),
   ('owned by the owner of public.orgs', 'true', (f.proowner = (SELECT relowner FROM pg_class WHERE oid = 'public.orgs'::regclass))::text),
   ('returns uuid[] only, not a set', 'uuid[] false', format_type(f.prorettype, NULL) || ' ' || f.proretset::text),
   ('names its table with its schema (public.persons)', 'true', (f.prosrc LIKE '%public.persons p%')::text),
   ('PUBLIC holds no EXECUTE', '0',
      (SELECT count(*)::text FROM aclexplode(coalesce(f.proacl, acldefault('f', f.proowner))) a WHERE a.privilege_type = 'EXECUTE' AND a.grantee = 0)),
   ('EXECUTE granted to vein_app alone besides the owner', 'vein_app',
      (SELECT coalesce(string_agg(pg_get_userbyid(a.grantee)::text, ',' ORDER BY 1), 'none')
         FROM aclexplode(coalesce(f.proacl, acldefault('f', f.proowner))) a WHERE a.privilege_type = 'EXECUTE' AND a.grantee <> f.proowner)),
   ('vein_app can execute it', 'true', has_function_privilege('vein_app', f.oid, 'EXECUTE')::text)
  ) t(name, want, got);

-- ---- E. tenant isolation for vein_app ----
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-61 tenancy: vein_app in org A sees its 3 fixture persons', '3',
  pg_temp.val('vein_app', '#00a1', $q$SELECT count(*)::text FROM persons WHERE id::text LIKE 'c0220000-%'$q$)),
 ('AC-61 tenancy: vein_app in org B sees its 2 fixture persons', '2',
  pg_temp.val('vein_app', '#00b1', $q$SELECT count(*)::text FROM persons WHERE id::text LIKE 'c0220000-%'$q$)),
 ('AC-61 tenancy: vein_app with a blank org sees 0 fixture persons', '0',
  pg_temp.val('vein_app', '', $q$SELECT count(*)::text FROM persons WHERE id::text LIKE 'c0220000-%'$q$)),
 ('AC-61 tenancy: org A sees 0 of org B''s persons', '0',
  pg_temp.val('vein_app', '#00a1', $q$SELECT count(*)::text FROM persons WHERE org_id = #00b1$q$)),
 ('AC-61 tenancy: org A reads no person of another org (must be 0)', '0',
  pg_temp.val('vein_app', '#00a1', $q$SELECT count(*) FILTER (WHERE org_id <> #00a1)::text FROM persons$q$)),
 ('AC-61 tenancy: org A deactivating org B''s 04b1 touches 0 rows', '0',
  pg_temp.touched('vein_app', '#00a1', $q$UPDATE persons SET active = false WHERE org_id = #00b1 AND id = #04b1$q$)),
 ('AC-61 tenancy: org A erasing org B''s 14b1 touches 0 rows', '0',
  pg_temp.touched('vein_app', '#00a1', $q$UPDATE persons SET erased_at = now() WHERE org_id = #00b1 AND id = #14b1$q$)),
 ('AC-61 tenancy: org B deactivating its own 04b1 stamps now()', 'true',
  pg_temp.val('vein_app', '#00b1', $q$SELECT (deactivated_at = now())::text FROM persons WHERE org_id = #00b1 AND id = #04b1$q$,
    ARRAY[$p$UPDATE persons SET active = false WHERE org_id = #00b1 AND id = #04b1$p$])),
 ('AC-61 tenancy: org A moving its person to org B refused by WITH CHECK', 'ERR 42501',
  pg_temp.touched('vein_app', '#00a1', $q$UPDATE persons SET org_id = #00b1 WHERE org_id = #00a1 AND id = #14a1$q$)),
 ('AC-61 tenancy: org A inserting an inactive person for org B refused by WITH CHECK', 'ERR 42501',
  pg_temp.ok('vein_app', '#00a1', pg_temp.np('false', ', org_id', ', #00b1'))),
 ('AC-61 tenancy: vein_app with no org set cannot insert (any error)', 'ERR',
  left(pg_temp.ok('vein_app', '', pg_temp.np('false')), 3)),
 ('AC-61 tenancy: persons has row-level security with a current_org_id() policy on every policy', 'true|true',
  pg_temp.val(NULL, NULL, $q$SELECT (SELECT relrowsecurity FROM pg_class WHERE oid = 'public.persons'::regclass)::text || '|'
     || (SELECT bool_and(qual LIKE '%current_org_id()%') FROM pg_policies WHERE schemaname = 'public' AND tablename = 'persons')::text$q$)),
 ('AC-61 tenancy: vein_app is neither superuser nor BYPASSRLS', 'true',
  pg_temp.val(NULL, NULL, $q$SELECT (NOT rolsuper AND NOT rolbypassrls)::text FROM pg_roles WHERE rolname = 'vein_app'$q$));

SELECT n, name, expected, actual, CASE WHEN actual IS NOT DISTINCT FROM expected THEN 'PASS' ELSE 'FAIL' END AS result
  FROM checks
UNION ALL
SELECT 9999, 'TOTAL failures (must be 0)', '0', count(*)::text, CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END
  FROM checks WHERE actual IS DISTINCT FROM expected
ORDER BY 1;

-- === teardown ===
-- Everything above (fixtures, temp tables, pg_temp functions) lives in this transaction and is undone here.
ROLLBACK;
