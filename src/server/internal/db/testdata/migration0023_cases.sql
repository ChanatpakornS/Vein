-- dialect: postgres   (source: src/server/internal/db/migrations/0023_keep_traded_shifts.sql, a BEFORE DELETE row trigger
--   on shifts raising check_violation with CONSTRAINT shifts_traded; tables from 0015 and 0019; style from migration0020_cases.sql)
--
-- Case list for migration 0023: shifts_keep_trades refuses deleting a shift that has an approved or reassigned decision.
-- Run by TestAC63Migration0023Cases as the schema owner (role vein, allowed to SET ROLE vein_app) in a scratch database
-- migrated to the head. Every case name starts with the acceptance criterion it proves. By hand:
--   psql -v ON_ERROR_STOP=1 -f migration0023_cases.sql "$VEIN_TEST_ADMIN_URL"
-- One transaction that ends in ROLLBACK. Nothing is kept.
-- Fixture UUIDs: c0230000-0000-4000-8000- || <2 hex entity> || 00000000 || <2 hex key>; key is the org (a1, b1),
-- except shift 7c, whose id is the same in both organisations (key cc).
-- Entities: 00 org, 01 unit, 02 track, 03 rank, 04 holder, 41 taker, 05 roster, 06 shift type,
--   7n shift n, 8n listing n, 9n request n, dn decision n.

BEGIN;

-- === setup ===
CREATE FUNCTION pg_temp.id(ent text, k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT ('c0230000-0000-4000-8000-' || ent || repeat('0', 10 - length(ent)) || k)::uuid
$$;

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

-- Shorthands for fixture ids.
CREATE FUNCTION pg_temp.a(ent text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$ SELECT pg_temp.id(ent, 'a1') $$;
CREATE FUNCTION pg_temp.b(ent text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$ SELECT pg_temp.id(ent, 'b1') $$;
CREATE FUNCTION pg_temp.s7c() RETURNS uuid LANGUAGE sql IMMUTABLE AS $$ SELECT pg_temp.id('7c', 'cc') $$;
-- Whether a1's shift ent is there, read as the owner (no RLS).
CREATE FUNCTION pg_temp.shift_in(org uuid, sid uuid) RETURNS boolean LANGUAGE sql AS $$
  SELECT EXISTS (SELECT 1 FROM public.shifts WHERE org_id = org AND id = sid)
$$;
CREATE FUNCTION pg_temp.dec_in(org uuid, did uuid) RETURNS boolean LANGUAGE sql AS $$
  SELECT EXISTS (SELECT 1 FROM public.trade_decisions WHERE org_id = org AND id = did)
$$;

CREATE TEMP TABLE checks (n serial, name text, expected text, actual text);
CREATE TEMP TABLE fx_orgs (k text);
INSERT INTO fx_orgs VALUES ('a1'), ('b1');

-- === fixtures ===
INSERT INTO orgs (id, name) SELECT pg_temp.id('00', k), 'test-org-' || k FROM fx_orgs;
INSERT INTO units (id, org_id, parent_id, name, is_trading_boundary)
SELECT pg_temp.id('01', k), pg_temp.id('00', k), NULL, 'test-unit-' || k, true FROM fx_orgs;
INSERT INTO tracks (id, org_id, name) SELECT pg_temp.id('02', k), pg_temp.id('00', k), 'test-track-' || k FROM fx_orgs;
INSERT INTO ranks (id, org_id, track_id, name, level)
SELECT pg_temp.id('03', k), pg_temp.id('00', k), pg_temp.id('02', k), 'test-rank-' || k, 1 FROM fx_orgs;
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id)
SELECT pg_temp.id(p.e, k), pg_temp.id('00', k), 'TS' || p.e || k, 'test-person-' || p.e || k, pg_temp.id('02', k), pg_temp.id('03', k)
  FROM fx_orgs, (VALUES ('04'), ('41')) p(e);
INSERT INTO rosters (id, org_id, unit_id, month)
SELECT pg_temp.id('05', k), pg_temp.id('00', k), pg_temp.id('01', k), '2030-01-01' FROM fx_orgs;
INSERT INTO shift_types (id, org_id, code, label, start_minute, length_minutes, colour, track_id)
SELECT pg_temp.id('06', k), pg_temp.id('00', k), 'TST', 'test-shift-' || k, 480, 480, '#112233', pg_temp.id('02', k) FROM fx_orgs;

-- a1's shifts 71..79 on days 11..19, 7c on day 20; b1's 7c on day 20. Each held by the holder 04.
INSERT INTO shifts (id, org_id, roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id,
                    holder_id, rostered_holder_id, starts_at, ends_at, traded_at)
SELECT sid, pg_temp.id('00', k), pg_temp.id('05', k), pg_temp.id('01', k), '2030-01-01', d,
       pg_temp.id('06', k), pg_temp.id('02', k), pg_temp.id('03', k), pg_temp.id('04', k), pg_temp.id('04', k),
       (d + time '08:00') AT TIME ZONE 'UTC', (d + time '16:00') AT TIME ZONE 'UTC', traded
  FROM (VALUES ('a1', pg_temp.a('71'), date '2030-01-11', NULL::timestamptz),
               ('a1', pg_temp.a('72'), date '2030-01-12', NULL), ('a1', pg_temp.a('73'), date '2030-01-13', NULL),
               ('a1', pg_temp.a('74'), date '2030-01-14', NULL), ('a1', pg_temp.a('75'), date '2030-01-15', NULL),
               ('a1', pg_temp.a('76'), date '2030-01-16', NULL), ('a1', pg_temp.a('77'), date '2030-01-17', NULL),
               ('a1', pg_temp.a('78'), date '2030-01-18', NULL), ('a1', pg_temp.a('79'), date '2030-01-19', now()),
               ('a1', pg_temp.s7c(), date '2030-01-20', NULL), ('b1', pg_temp.s7c(), date '2030-01-20', NULL)) v(k, sid, d, traded);

-- Listings 81 (71, to be approved), 83 (73, open), 85 (75, open); their requests 91 approved, 93 and 95 rejected.
INSERT INTO listings (id, org_id, shift_id, kind, listed_by, state) VALUES
 (pg_temp.a('81'), pg_temp.a('00'), pg_temp.a('71'), 'release', pg_temp.a('04'), 'open'),
 (pg_temp.a('83'), pg_temp.a('00'), pg_temp.a('73'), 'release', pg_temp.a('04'), 'open'),
 (pg_temp.a('85'), pg_temp.a('00'), pg_temp.a('75'), 'release', pg_temp.a('04'), 'open');
INSERT INTO trade_requests (id, org_id, listing_id, requester_id, state, closed_at) VALUES
 (pg_temp.a('91'), pg_temp.a('00'), pg_temp.a('81'), pg_temp.a('41'), 'approved', now()),
 (pg_temp.a('93'), pg_temp.a('00'), pg_temp.a('83'), pg_temp.a('41'), 'rejected', now()),
 (pg_temp.a('95'), pg_temp.a('00'), pg_temp.a('85'), pg_temp.a('41'), 'rejected', now());
UPDATE listings SET state = 'approved', picked_request_id = pg_temp.a('91'), closed_at = now()
 WHERE org_id = pg_temp.a('00') AND id = pg_temp.a('81');
INSERT INTO trade_decisions (id, org_id, shift_id, listing_id, request_id, outcome, decided_by, holder_id, taker_id, reason, results)
SELECT pg_temp.id(e, k), pg_temp.id('00', k), sid, lid, rid, outcome, pg_temp.id('04', k), pg_temp.id('04', k), pg_temp.id('41', k),
       CASE WHEN outcome = 'reassigned' THEN 'test-reassigned' END, '[]'
  FROM (VALUES ('d1', 'a1', pg_temp.a('71'), pg_temp.a('81'), pg_temp.a('91'), 'approved'),
               ('d2', 'a1', pg_temp.a('72'), NULL, NULL, 'reassigned'),
               ('d3', 'a1', pg_temp.a('73'), pg_temp.a('83'), pg_temp.a('93'), 'rejected'),
               ('d5', 'a1', pg_temp.a('75'), pg_temp.a('85'), pg_temp.a('95'), 'rejected'),
               ('d6', 'a1', pg_temp.a('75'), NULL, NULL, 'reassigned'),
               ('d7', 'a1', pg_temp.a('77'), NULL, NULL, 'reassigned'),
               ('d8', 'a1', pg_temp.a('78'), NULL, NULL, 'reassigned'),
               ('d9', 'b1', pg_temp.s7c(), NULL, NULL, 'reassigned')) v(e, k, sid, lid, rid, outcome);

-- === cases ===
-- A: a shift with an approved or reassigned decision is never deleted, by anyone.
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 A1 vein_app deleting 71 (approved trade) is refused', 'err:23514 shifts_traded on shifts',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.a('71'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 A2 71, decision d1, listing 81 (approved) and request 91 remain', 'true,true,approved,true',
    pg_temp.shift_in(pg_temp.a('00'), pg_temp.a('71')) || ',' || pg_temp.dec_in(pg_temp.a('00'), pg_temp.a('d1')) || ','
    || coalesce((SELECT state FROM listings WHERE org_id = pg_temp.a('00') AND id = pg_temp.a('81')), 'gone') || ','
    || EXISTS (SELECT 1 FROM trade_requests WHERE org_id = pg_temp.a('00') AND id = pg_temp.a('91'))),
 ('AC-63 A3 vein_app deleting 72 (reassigned) is refused', 'err:23514 shifts_traded on shifts',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.a('72'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 A4 72 and decision d2 remain', 'true,true',
    pg_temp.shift_in(pg_temp.a('00'), pg_temp.a('72')) || ',' || pg_temp.dec_in(pg_temp.a('00'), pg_temp.a('d2'))),
 ('AC-63 A5 vein_app deleting 75 (rejected then reassigned) is refused', 'err:23514 shifts_traded on shifts',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.a('75'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 A5 75 and both its decisions d5, d6 remain', 'true,true,true',
    pg_temp.shift_in(pg_temp.a('00'), pg_temp.a('75')) || ',' || pg_temp.dec_in(pg_temp.a('00'), pg_temp.a('d5'))
    || ',' || pg_temp.dec_in(pg_temp.a('00'), pg_temp.a('d6'))),
 ('AC-63 A6 the schema owner deleting 78 (reassigned) is refused too', 'err:23514 shifts_traded on shifts',
    pg_temp.run(NULL, NULL, format('DELETE FROM shifts WHERE org_id = %L AND id = %L', pg_temp.a('00'), pg_temp.a('78'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 A7 78 and decision d8 remain', 'true,true',
    pg_temp.shift_in(pg_temp.a('00'), pg_temp.a('78')) || ',' || pg_temp.dec_in(pg_temp.a('00'), pg_temp.a('d8'))),
 ('AC-63 A8 one statement deleting 76 (untraded) and 77 (reassigned) is refused whole', 'err:23514 shifts_traded on shifts',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM shifts WHERE id IN (%L, %L)', pg_temp.a('76'), pg_temp.a('77'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 A8 both 76 and 77 remain', 'true,true',
    pg_temp.shift_in(pg_temp.a('00'), pg_temp.a('76')) || ',' || pg_temp.shift_in(pg_temp.a('00'), pg_temp.a('77'))),
 ('AC-63 A9 a1 still has 7 decisions, 1 approved (the trade-quota count is unchanged)', '7,1',
    (SELECT count(*) || ',' || count(*) FILTER (WHERE outcome = 'approved') FROM trade_decisions WHERE org_id = pg_temp.a('00'))),
 ('AC-63 A10 b1 deleting its 7c (reassigned) is refused', 'err:23514 shifts_traded on shifts',
    pg_temp.run('vein_app', pg_temp.b('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.s7c())));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 A10 b1''s 7c and decision d9 remain', 'true,true',
    pg_temp.shift_in(pg_temp.b('00'), pg_temp.s7c()) || ',' || pg_temp.dec_in(pg_temp.b('00'), pg_temp.b('d9'))),
 ('AC-63 A11 b1 deleting a1''s 71 by id deletes nothing (another organisation''s shift is not there)', 'ok:0',
    pg_temp.run('vein_app', pg_temp.b('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.a('71'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 A11 a1''s 71 remains', 'true', pg_temp.shift_in(pg_temp.a('00'), pg_temp.a('71'))::text);

-- B: a shift that never changed hands is deleted as before.
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 B0 control: 73, listing 83, request 93 and decision d3 are there', 'true,true,true,true',
    pg_temp.shift_in(pg_temp.a('00'), pg_temp.a('73')) || ','
    || EXISTS (SELECT 1 FROM listings WHERE org_id = pg_temp.a('00') AND id = pg_temp.a('83')) || ','
    || EXISTS (SELECT 1 FROM trade_requests WHERE org_id = pg_temp.a('00') AND id = pg_temp.a('93')) || ','
    || pg_temp.dec_in(pg_temp.a('00'), pg_temp.a('d3'))),
 ('AC-63 B1 vein_app deleting 73 (only a rejection) deletes it', 'ok:1',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.a('73'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 B1 the cascades removed listing 83, request 93 and decision d3', 'false,false,false,false',
    pg_temp.shift_in(pg_temp.a('00'), pg_temp.a('73')) || ','
    || EXISTS (SELECT 1 FROM listings WHERE org_id = pg_temp.a('00') AND id = pg_temp.a('83')) || ','
    || EXISTS (SELECT 1 FROM trade_requests WHERE org_id = pg_temp.a('00') AND id = pg_temp.a('93')) || ','
    || pg_temp.dec_in(pg_temp.a('00'), pg_temp.a('d3'))),
 ('AC-63 B2 vein_app deleting 74 (no decision) deletes it', 'ok:1',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.a('74'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 B3 a1 deleting its 7c deletes it (b1''s decision on the same id does not count)', 'ok:1',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.s7c())));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 B3 a1''s 7c is gone; b1''s 7c and d9 stay', 'false,true,true',
    pg_temp.shift_in(pg_temp.a('00'), pg_temp.s7c()) || ',' || pg_temp.shift_in(pg_temp.b('00'), pg_temp.s7c())
    || ',' || pg_temp.dec_in(pg_temp.b('00'), pg_temp.b('d9'))),
 ('AC-63 B4 deleting a shift that does not exist deletes nothing', 'ok:0',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.a('7f'))));

-- C: the trigger guards DELETE only, and follows the decisions.
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 C1 changing 72''s holder is not refused (DELETE-only trigger)', 'ok:1',
    pg_temp.run('vein_app', pg_temp.a('00'), format('UPDATE shifts SET holder_id = %L, traded_at = NULL WHERE id = %L', pg_temp.a('41'), pg_temp.a('72'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 C1 72 with its holder changed and traded_at cleared is still refused', 'err:23514 shifts_traded on shifts',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.a('72'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 C2 deleting decision d2 is not refused', 'ok:1',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM trade_decisions WHERE id = %L', pg_temp.a('d2'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 C3 72, with no decision left, is then deleted', 'ok:1',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.a('72'))));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 C4 (characterise) 79, traded_at set but no decision, is deleted', 'ok:1',
    pg_temp.run('vein_app', pg_temp.a('00'), format('DELETE FROM shifts WHERE id = %L', pg_temp.a('79'))));

-- D: the trigger and its function as the migration declares them.
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-63 D1 one trigger shifts_keep_trades on shifts: BEFORE DELETE FOR EACH ROW (tgtype 11), enabled, no WHEN', '1|shifts_keep_trades|11|O|true',
    (SELECT count(*) || '|' || string_agg(tgname::text, ',') || '|' || string_agg(tgtype::text, ',') || '|'
            || string_agg(tgenabled::text, ',') || '|' || bool_and(tgqual IS NULL)
       FROM pg_trigger WHERE tgrelid = 'public.shifts'::regclass AND NOT tgisinternal)),
 ('AC-63 D2 shifts_keep_trades(): SECURITY INVOKER, search_path pinned, plpgsql, returns trigger',
    'false|search_path=pg_catalog, pg_temp|plpgsql|trigger',
    (SELECT f.prosecdef || '|' || coalesce(array_to_string(f.proconfig, ' | '), 'NULL') || '|'
            || (SELECT lanname FROM pg_language WHERE oid = f.prolang) || '|' || format_type(f.prorettype, NULL)
       FROM pg_proc f WHERE f.oid = 'public.shifts_keep_trades()'::regprocedure));

SELECT n, name, expected, actual, CASE WHEN actual IS NOT DISTINCT FROM expected THEN 'PASS' ELSE 'FAIL' END AS result
  FROM checks
UNION ALL
SELECT 9999, 'TOTAL failures (must be 0)', '0', count(*)::text, CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END
  FROM checks WHERE actual IS DISTINCT FROM expected
ORDER BY 1;

-- === teardown ===
ROLLBACK;
