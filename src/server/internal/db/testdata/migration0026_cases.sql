-- dialect: postgres   (source: src/server/internal/db/migrations/0026_check_time_zones.sql; style from
--   migration0025_cases.sql)
--
-- Part two of the case list for migration 0026, run by TestAC66Migration0026Cases as the schema owner on the session
-- that ran migration0026_before.sql, after the migrator applied 0026. It reads that part's fixtures, functions and
-- temporary table, adds cases 3 to 40 (41 is the Go test's own), reports every case and ends in ROLLBACK.
-- Every case name starts with the acceptance criterion it proves. Refused means SQLSTATE 23514 naming the constraint
-- orgs_time_zone_check on orgs, which org.Insert maps to org.ErrInvalidTimeZone.
-- Keys of part two's organisations: b1 no zone given; b2..b4 IANA zones; b5 EST5EDT; c0..cb and d0..d1 refused names;
--   cc an explicit NULL; d0, d1 zoneinfo files; e1 vein_app's; e2 the search_path probe's; f1, f2 probes, always undone.

BEGIN;

-- S01: as vein_app in organisation e2, a temporary table pg_timezone_names that lists Not/AZone shadows the catalog's
-- for an unqualified name; inserting e2 in Not/AZone must still be refused. Reports whether the shadow took and the
-- insert's result; undoes everything.
CREATE FUNCTION pg_temp.shadow_zones() RETURNS text LANGUAGE plpgsql AS $$
DECLARE shadow boolean; res text; st text; con text; tbl text; msg text;
BEGIN
  BEGIN
    SET LOCAL ROLE vein_app;
    PERFORM set_config('app.org_id', pg_temp.o('e2')::text, true);
    CREATE TEMP TABLE pg_timezone_names (name text, abbrev text, utc_offset interval, is_dst boolean);
    INSERT INTO pg_timezone_names VALUES ('Not/AZone', 'NAZ', '07:00', false);
    SELECT EXISTS (SELECT 1 FROM pg_timezone_names WHERE name = 'Not/AZone') INTO shadow;
    BEGIN
      INSERT INTO public.orgs (id, name, time_zone) VALUES (current_org_id(), 'test-org-e2', 'Not/AZone');
      res := 'ok';
    EXCEPTION WHEN OTHERS THEN
      GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, tbl = TABLE_NAME;
      res := 'err:' || st || ' ' || coalesce(con, '') || ' on ' || coalesce(tbl, '');
    END;
    RAISE EXCEPTION 'undo:shadow %,%', shadow::text, res USING ERRCODE = 'P0099';
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, msg = MESSAGE_TEXT;
    IF st = 'P0099' THEN RETURN substr(msg, 6); END IF;
    RETURN 'err:' || st || ' ' || msg;
  END;
END $$;

-- The message of the error q raises, undone (<none> if q succeeds).
CREATE FUNCTION pg_temp.message(q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE msg text;
BEGIN
  BEGIN
    EXECUTE q;
    RAISE EXCEPTION '<none>' USING ERRCODE = 'P0099';
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS msg = MESSAGE_TEXT;
    RETURN msg;
  END;
END $$;

-- The organisation k's name; VOLATILE, so that it sees an earlier pg_temp.run in the same statement.
CREATE FUNCTION pg_temp.name_of(k text) RETURNS text LANGUAGE sql VOLATILE AS $$
  SELECT name FROM public.orgs WHERE id = pg_temp.o(k)
$$;

-- === forward-only, and the legacy rows ===
INSERT INTO checks VALUES
 (3, 'AC-66 F01 0026 is recorded exactly once', '1',
    (SELECT count(*)::text FROM schema_migrations WHERE version LIKE '0026%'));
INSERT INTO checks VALUES
 (4, 'AC-66 L01 legacy zones stored before 0026 survive it unchanged', 'Not/A_Zone_Legacy,ICT,Asia/Bangkok',
    pg_temp.zone('a2') || ',' || pg_temp.zone('a3') || ',' || pg_temp.zone('a1'));
INSERT INTO checks VALUES
 (5, 'AC-66 L02 a name-only UPDATE of a legacy organisation works and leaves its zone', 'ok:1,ok:1,Not/A_Zone_Legacy,ICT',
    pg_temp.run(NULL, NULL, format('UPDATE orgs SET name = %L WHERE id = %L', 'renamed-a2', pg_temp.o('a2'))) || ','
    || pg_temp.run(NULL, NULL, format('UPDATE orgs SET name = %L WHERE id = %L', 'renamed-a3', pg_temp.o('a3'))) || ','
    || pg_temp.zone('a2') || ',' || pg_temp.zone('a3'));
INSERT INTO checks VALUES
 (6, 'AC-66 L03 UPDATE SET time_zone = time_zone of a legacy organisation is refused',
    'err:23514 orgs_time_zone_check on orgs,err:23514 orgs_time_zone_check on orgs,Not/A_Zone_Legacy,ICT',
    pg_temp.run(NULL, NULL, format('UPDATE orgs SET time_zone = time_zone WHERE id = %L', pg_temp.o('a2'))) || ','
    || pg_temp.run(NULL, NULL, format('UPDATE orgs SET time_zone = time_zone WHERE id = %L', pg_temp.o('a3'))) || ','
    || pg_temp.zone('a2') || ',' || pg_temp.zone('a3'));
INSERT INTO checks VALUES
 (7, 'AC-66 L04 a legacy organisation can be moved to an IANA zone', 'ok:1,ok:1,Asia/Bangkok,Asia/Tokyo',
    pg_temp.run(NULL, NULL, format('UPDATE orgs SET time_zone = %L WHERE id = %L', 'Asia/Bangkok', pg_temp.o('a2'))) || ','
    || pg_temp.run(NULL, NULL, format('UPDATE orgs SET time_zone = %L WHERE id = %L', 'Asia/Tokyo', pg_temp.o('a3'))) || ','
    || pg_temp.zone('a2') || ',' || pg_temp.zone('a3'));

-- === INSERT ===
INSERT INTO checks VALUES
 (8, 'AC-66 I01 an organisation inserted without a time zone is in Asia/Bangkok', 'ok:1,Asia/Bangkok',
    pg_temp.run(NULL, NULL, format('INSERT INTO orgs (id, name) VALUES (%L, %L)', pg_temp.o('b1'), 'test-org-b1')) || ','
    || pg_temp.zone('b1'));
INSERT INTO checks
SELECT n, 'AC-66 I02 an organisation in ' || z || ' is accepted', 'ok:1,' || z, pg_temp.run(NULL, NULL, pg_temp.ins(k, z)) || ','
       || pg_temp.zone(k)
  FROM (VALUES (9, 'b2', 'Asia/Bangkok'), (10, 'b3', 'UTC'), (11, 'b4', 'America/Argentina/Buenos_Aires')) v(n, k, z);
INSERT INTO checks VALUES
 (12, 'AC-66 I03 EST5EDT, a tz database name, is accepted exactly when this server''s pg_timezone_names lists it (the AC is silent)',
    'true', ((pg_temp.run(NULL, NULL, pg_temp.ins('b5', 'EST5EDT')) || ',' || pg_temp.zone('b5'))
             = CASE WHEN EXISTS (SELECT 1 FROM pg_catalog.pg_timezone_names WHERE name = 'EST5EDT') THEN 'ok:1,EST5EDT'
                    ELSE 'err:23514 orgs_time_zone_check on orgs,<none>' END)::text);
INSERT INTO checks
SELECT n, 'AC-66 I04 an organisation in ' || quote_literal(z) || ' is refused and no row is left',
       'err:23514 orgs_time_zone_check on orgs,<none>', pg_temp.run(NULL, NULL, pg_temp.ins(k, z)) || ',' || pg_temp.zone(k)
  FROM (VALUES (13, 'c0', 'Asia/Bangkock'), (14, 'c1', 'Mars/Olympus_Mons'), (15, 'c2', 'ICT'), (16, 'c3', 'UTC+7'),
               (17, 'c4', 'GMT+7'), (18, 'c5', ''), (19, 'c6', 'asia/bangkok'), (20, 'c7', 'ASIA/BANGKOK'),
               (21, 'c8', 'utc'), (22, 'c9', ' Asia/Bangkok'), (23, 'ca', 'Asia/Bangkok '), (24, 'cb', 'Local')) v(n, k, z);
INSERT INTO checks VALUES
 (25, 'AC-66 I05 an explicit NULL zone is refused by the trigger, before NOT NULL', 'err:23514 orgs_time_zone_check on orgs,<none>',
    pg_temp.run(NULL, NULL, pg_temp.ins('cc', NULL)) || ',' || pg_temp.zone('cc'));

-- === UPDATE ===
INSERT INTO checks VALUES
 (26, 'AC-66 U01 a name-only UPDATE works and leaves the zone', 'ok:1,Asia/Bangkok,renamed-a1',
    pg_temp.run(NULL, NULL, format('UPDATE orgs SET name = %L WHERE id = %L', 'renamed-a1', pg_temp.o('a1'))) || ','
    || pg_temp.zone('a1') || ',' || pg_temp.name_of('a1'));
INSERT INTO checks VALUES
 (27, 'AC-66 U02 an UPDATE of the zone to UTC works', 'ok:1,UTC',
    pg_temp.run(NULL, NULL, format('UPDATE orgs SET time_zone = %L WHERE id = %L', 'UTC', pg_temp.o('a1'))) || ','
    || pg_temp.zone('a1'));
INSERT INTO checks
SELECT n, 'AC-66 U03 an UPDATE of the zone to ' || coalesce(quote_literal(z), 'NULL') || ' is refused and it stays UTC',
       'err:23514 orgs_time_zone_check on orgs,UTC',
       pg_temp.run(NULL, NULL, format('UPDATE orgs SET time_zone = %L WHERE id = %L', z, pg_temp.o('a1'))) || ','
       || pg_temp.zone('a1')
  FROM (VALUES (28, 'Asia/Bangkock'), (29, 'asia/bangkok'), (30, NULL)) v(n, z);

-- === vein_app, scoped by app.org_id ===
INSERT INTO checks VALUES
 (31, 'AC-66 V01 vein_app in its organisation is refused Mars/Olympus_Mons', 'err:23514 orgs_time_zone_check on orgs,<none>',
    pg_temp.run('vein_app', pg_temp.o('e1'),
                'INSERT INTO orgs (id, name, time_zone) VALUES (current_org_id(), ''test-org-e1'', ''Mars/Olympus_Mons'')')
    || ',' || pg_temp.zone('e1'));
INSERT INTO checks VALUES
 (32, 'AC-66 V02 vein_app in its organisation is accepted in Asia/Tokyo', 'ok:1,Asia/Tokyo',
    pg_temp.run('vein_app', pg_temp.o('e1'),
                'INSERT INTO orgs (id, name, time_zone) VALUES (current_org_id(), ''test-org-e1'', ''Asia/Tokyo'')')
    || ',' || pg_temp.zone('e1'));
INSERT INTO checks VALUES
 (33, 'AC-66 V03 vein_app is refused moving its organisation to Mars/Olympus_Mons', 'err:23514 orgs_time_zone_check on orgs,Asia/Tokyo',
    pg_temp.run('vein_app', pg_temp.o('e1'), 'UPDATE orgs SET time_zone = ''Mars/Olympus_Mons'' WHERE id = current_org_id()')
    || ',' || pg_temp.zone('e1'));

-- === search_path safety and the trigger's shape ===
INSERT INTO checks VALUES
 (34, 'AC-66 S01 a temporary pg_timezone_names listing Not/AZone does not let it through',
    'shadow true,err:23514 orgs_time_zone_check on orgs', pg_temp.shadow_zones());
INSERT INTO checks VALUES
 (35, 'AC-66 S02 orgs_time_zone_known is enabled, BEFORE ROW INSERT OR UPDATE OF time_zone, no WHEN, no DELETE',
    'O:row:before:insert:update:nodelete:notruncate:time_zone:true:orgs_time_zone_known',
    (SELECT tgenabled::text || ':' || CASE WHEN tgtype & 1 <> 0 THEN 'row' ELSE 'statement' END || ':'
            || CASE WHEN tgtype & 2 <> 0 THEN 'before' ELSE 'after' END || ':'
            || CASE WHEN tgtype & 4 <> 0 THEN 'insert' ELSE 'noinsert' END || ':'
            || CASE WHEN tgtype & 16 <> 0 THEN 'update' ELSE 'noupdate' END || ':'
            || CASE WHEN tgtype & 8 <> 0 THEN 'delete' ELSE 'nodelete' END || ':'
            || CASE WHEN tgtype & 32 <> 0 THEN 'truncate' ELSE 'notruncate' END || ':'
            || (SELECT string_agg(a.attname, ',' ORDER BY a.attnum) FROM pg_attribute a
                 WHERE a.attrelid = t.tgrelid AND a.attnum = ANY (t.tgattr::int2[])) || ':'
            || (tgqual IS NULL) || ':' || tgfoid::regproc::text
       FROM pg_trigger t WHERE tgrelid = 'public.orgs'::regclass AND tgname = 'orgs_time_zone_known'));
INSERT INTO checks VALUES
 (36, 'AC-66 S03 orgs_time_zone_known() is plpgsql, not SECURITY DEFINER, search_path pinned to pg_catalog, pg_temp',
    'plpgsql|false|search_path=pg_catalog, pg_temp',
    (SELECT l.lanname || '|' || p.prosecdef || '|' || array_to_string(p.proconfig, ';')
       FROM pg_proc p JOIN pg_language l ON l.oid = p.prolang
      WHERE p.oid = 'public.orgs_time_zone_known()'::regprocedure));

-- === QA's own: names in a zoneinfo directory that are not IANA zones ===
-- 'localtime' is the host's /etc/localtime, so the database server's zone, as Go's "Local" is the API host's;
-- 'posixrules' is zic's default-rules file. Neither is a zone or link in the tz database, and Go's embedded tz
-- database (time/tzdata, which roster imports) cannot load either.
INSERT INTO checks
SELECT n, 'AC-66 Q01 an organisation in ' || z || ', a zoneinfo file but not an IANA zone, is refused',
       'err:23514 orgs_time_zone_check on orgs,<none>', pg_temp.run(NULL, NULL, pg_temp.ins(k, z)) || ',' || pg_temp.zone(k)
  FROM (VALUES (37, 'd0', 'localtime'), (38, 'd1', 'posixrules')) v(n, k, z);
INSERT INTO checks VALUES
 (39, 'AC-66 Q02 refusing a zone leaves the transaction usable, and every refused key has no row', '0',
    (SELECT count(*)::text FROM orgs WHERE id IN (SELECT pg_temp.o(k)
       FROM unnest(ARRAY['c0','c1','c2','c3','c4','c5','c6','c7','c8','c9','ca','cb','cc','e2','f1']) k)));
INSERT INTO checks VALUES
 (40, 'AC-66 Q03 the refusal names the zone it refused', 'time zone Mars/Olympus_Mons is not an IANA time zone',
    pg_temp.message(pg_temp.ins('f2', 'Mars/Olympus_Mons')));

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
