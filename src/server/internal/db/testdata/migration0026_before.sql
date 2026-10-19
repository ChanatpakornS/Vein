-- dialect: postgres   (source: src/server/internal/db/migrations/0026_check_time_zones.sql, which adds the BEFORE
--   INSERT OR UPDATE OF time_zone trigger orgs_time_zone_known on orgs; style from migration0025_before.sql)
--
-- Part one of the case list for migration 0026, run by TestAC66Migration0026Cases as the schema owner (role vein,
-- allowed to SET ROLE vein_app) in a scratch database migrated to 0025 only. It commits a valid organisation and two
-- legacy ones whose zones 0026 would refuse, and records cases 1 and 2 in a temporary table, which outlives the
-- transaction for this session. The test then applies 0026 by the migrator and runs migration0026_cases.sql on the
-- same session, which reports every case and ends in ROLLBACK.
-- Fixture UUIDs: c0260000-0000-4000-8000- || <2 hex entity> || 00000000 || <2 hex key>.
-- Entities: 00 the organisation. Keys: a1 valid (Asia/Bangkok), a2 legacy 'Not/A_Zone_Legacy', a3 legacy 'ICT';
--   part two's own organisations use other keys.

BEGIN;

-- === setup ===
CREATE FUNCTION pg_temp.id(ent text, k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT ('c0260000-0000-4000-8000-' || ent || repeat('0', 10 - length(ent)) || k)::uuid
$$;
CREATE FUNCTION pg_temp.o(k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$ SELECT pg_temp.id('00', k) $$;

-- Runs q as as_role (NULL: the owner) in organisation org (NULL: none), in a subtransaction. Returns ok:<rows> or
-- err:<sqlstate> <constraint> on <table>; an error undoes q, a success keeps it.
CREATE FUNCTION pg_temp.run(as_role text, org uuid, q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE n bigint; st text; con text; tbl text;
BEGIN
  BEGIN
    IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
    PERFORM set_config('app.org_id', coalesce(org::text, ''), true);
    EXECUTE q;
    GET DIAGNOSTICS n = ROW_COUNT;
    EXECUTE 'RESET ROLE';
    PERFORM set_config('app.org_id', '', true);
    RETURN 'ok:' || n;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, tbl = TABLE_NAME;
    RETURN 'err:' || st || ' ' || coalesce(con, '') || ' on ' || coalesce(tbl, '');
  END;
END $$;

-- As run, but the change is always undone: ok:<rows> reports what q did before the undo.
CREATE FUNCTION pg_temp.try(as_role text, org uuid, q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE n bigint; st text; con text; tbl text; msg text;
BEGIN
  BEGIN
    IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
    PERFORM set_config('app.org_id', coalesce(org::text, ''), true);
    EXECUTE q;
    GET DIAGNOSTICS n = ROW_COUNT;
    RAISE EXCEPTION 'undo:%', n USING ERRCODE = 'P0099';
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, tbl = TABLE_NAME, msg = MESSAGE_TEXT;
    IF st = 'P0099' THEN RETURN 'ok:' || substr(msg, 6); END IF;
    RETURN 'err:' || st || ' ' || coalesce(con, '') || ' on ' || coalesce(tbl, '');
  END;
END $$;

-- The organisation k's time zone, as stored (<none> when there is no such organisation, <null> for NULL).
-- VOLATILE, so that it sees what an earlier pg_temp.run in the same statement wrote.
CREATE FUNCTION pg_temp.zone(k text) RETURNS text LANGUAGE sql VOLATILE AS $$
  SELECT coalesce((SELECT coalesce(time_zone, '<null>') FROM public.orgs WHERE id = pg_temp.o(k)), '<none>')
$$;
-- An INSERT of organisation k, named test-org-<k>, in time zone zone (NULL: an explicit NULL), as SQL text.
CREATE FUNCTION pg_temp.ins(k text, zone text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT format('INSERT INTO orgs (id, name, time_zone) VALUES (%L, %L, %L)', pg_temp.o(k), 'test-org-' || k, zone)
$$;

CREATE TEMP TABLE checks (n int PRIMARY KEY, name text NOT NULL, expected text, actual text);

-- === fixtures, at 0025 ===
INSERT INTO orgs (id, name, time_zone) VALUES
  (pg_temp.o('a1'), 'test-org-a1', 'Asia/Bangkok'),
  (pg_temp.o('a2'), 'test-org-a2', 'Not/A_Zone_Legacy'),
  (pg_temp.o('a3'), 'test-org-a3', 'ICT');

-- === cases before 0026 ===
INSERT INTO checks VALUES
 (1, 'AC-66 M01 at 0025 a zone PostgreSQL does not know is written without complaint (how a legacy row came to be)',
    'ok:1,Not/A_Zone_Legacy,ICT',
    pg_temp.try(NULL, NULL, pg_temp.ins('f1', 'Mars/Olympus_Mons')) || ',' || pg_temp.zone('a2') || ',' || pg_temp.zone('a3'));
INSERT INTO checks VALUES
 (2, 'AC-66 M02 at 0025 orgs_time_zone_known is absent, 0025 recorded and 0026 not', 'true,true,false',
    (to_regprocedure('public.orgs_time_zone_known()') IS NULL
       AND NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'orgs_time_zone_known')) || ','
    || EXISTS (SELECT 1 FROM schema_migrations WHERE version = '0025_erase_audit_reasons') || ','
    || EXISTS (SELECT 1 FROM schema_migrations WHERE version LIKE '0026%'));

COMMIT;
