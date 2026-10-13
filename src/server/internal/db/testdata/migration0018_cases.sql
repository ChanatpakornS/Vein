-- The sql-tester case list for migration 0018 (VEIN-076), sections A to H,
-- run by TestAC43AC44AC58Migration0018Cases as the schema owner in one
-- transaction that ends in ROLLBACK. Each case returns one row: PASS or FAIL
-- <label>, showing the expected and actual value or the SQLSTATE and
-- constraint. Labels start with the case id (A1 to H17). Every case runs in
-- a sub-transaction that is undone, so it leaves nothing behind; fixtures
-- use fixed IDs and the ROLLBACK removes them. It needs migrations 0001 to
-- 0018 applied and an owner allowed to SET ROLE vein_app.
--
-- Tokens in a case query are replaced by fixture UUID literals:
--   :orgA :orgB   :rootA :childA :rootB   :trackA1 :trackA2 :trackB1   :none (a UUID no row has)
--
-- C16 and C17 show the table accepts a type quota of [] and an entry with
-- no codes; the Go side must refuse both: rules.Validate before Set writes,
-- rules.validRow when a stored row is resolved (TestAC43QAStoredRowsTheShapeAllows).

BEGIN;

-- === setup ===
CREATE FUNCTION pg_temp.tok(s text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(s,
    ':trackA1', quote_literal('b0180000-0000-4000-8000-000000002a01')),
    ':trackA2', quote_literal('b0180000-0000-4000-8000-000000002a02')),
    ':trackB1', quote_literal('b0180000-0000-4000-8000-000000002b01')),
    ':childA',  quote_literal('b0180000-0000-4000-8000-000000001a02')),
    ':rootA',   quote_literal('b0180000-0000-4000-8000-000000001a01')),
    ':rootB',   quote_literal('b0180000-0000-4000-8000-000000001b01')),
    ':orgA',    quote_literal('b0180000-0000-4000-8000-000000000a01')),
    ':orgB',    quote_literal('b0180000-0000-4000-8000-000000000b01')),
    ':none',    quote_literal('b0180000-0000-4000-8000-000000009999')),
    '::::', '::')
$$;

-- chk runs q (a statement returning one text value) as as_role with app.org_id = as_org, always undoes
-- it, and compares. want_states (a '|' list of SQLSTATEs) means "must fail"; otherwise q's value must equal want_val.
CREATE FUNCTION pg_temp.chk(label text, as_role text, as_org text, q text,
                            want_val text DEFAULT NULL, want_states text DEFAULT NULL, want_con text DEFAULT NULL)
RETURNS text LANGUAGE plpgsql AS $$
DECLARE v text; st text; con text; msg text;
BEGIN
  BEGIN
    BEGIN
      IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
      IF as_org IS NOT NULL THEN PERFORM set_config('app.org_id', trim(both '''' from pg_temp.tok(as_org)), true); END IF;
      EXECUTE pg_temp.tok(q) INTO v;
      RAISE EXCEPTION 'undo' USING ERRCODE = 'P0099';
    EXCEPTION WHEN SQLSTATE 'P0099' THEN NULL;
    END;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, msg = MESSAGE_TEXT;
    IF want_states IS NOT NULL AND st = ANY (string_to_array(want_states, '|'))
       AND (want_con IS NULL OR con = ANY (string_to_array(want_con, '|'))) THEN
      RETURN 'PASS ' || label || ' [error ' || st || ' ' || coalesce(con, '') || ']';
    END IF;
    RETURN 'FAIL ' || label || ': got error ' || st || ' ' || coalesce(con, '') || ' ' || msg
           || '; want ' || coalesce('error ' || want_states || ' ' || coalesce(want_con, ''), 'value ' || coalesce(want_val, 'NULL'));
  END;
  IF want_states IS NOT NULL THEN
    RETURN 'FAIL ' || label || ': succeeded with ' || coalesce(v, 'NULL') || '; want error ' || want_states || ' ' || coalesce(want_con, '');
  END IF;
  IF v IS NOT DISTINCT FROM want_val THEN
    RETURN 'PASS ' || label || ' [expected=' || coalesce(want_val, 'NULL') || ' actual=' || coalesce(v, 'NULL') || ']';
  END IF;
  RETURN 'FAIL ' || label || ': expected=' || coalesce(want_val, 'NULL') || ' actual=' || coalesce(v, 'NULL');
END $$;

-- ins: one INSERT into rule_settings (org_id comes from the column default); value is the row count.
-- vals order: track_id, unit_id, rule, severity, limit_value, quotas, enabled, locked
CREATE FUNCTION pg_temp.ins(label text, as_role text, as_org text, vals text,
                            want_states text DEFAULT NULL, want_con text DEFAULT NULL)
RETURNS text LANGUAGE sql AS $$
  SELECT pg_temp.chk(label, as_role, as_org,
    format('WITH i AS (INSERT INTO rule_settings (track_id, unit_id, rule, severity, limit_value, quotas, enabled, locked) VALUES (%s) RETURNING 1) SELECT count(*)::text FROM i', vals),
    '1', want_states, want_con)
$$;

-- === fixtures ===
-- Org A: units root + child, tracks A1 and A2. Org B: root unit, track B1.
INSERT INTO orgs (id, name) VALUES
  ('b0180000-0000-4000-8000-000000000a01', 'test-org-a'),
  ('b0180000-0000-4000-8000-000000000b01', 'test-org-b');
INSERT INTO units (id, org_id, parent_id, name, is_trading_boundary) VALUES
  ('b0180000-0000-4000-8000-000000001a01', 'b0180000-0000-4000-8000-000000000a01', NULL, 'test-unit-a-root', true),
  ('b0180000-0000-4000-8000-000000001b01', 'b0180000-0000-4000-8000-000000000b01', NULL, 'test-unit-b-root', true);
INSERT INTO units (id, org_id, parent_id, name, is_trading_boundary) VALUES
  ('b0180000-0000-4000-8000-000000001a02', 'b0180000-0000-4000-8000-000000000a01',
   'b0180000-0000-4000-8000-000000001a01', 'test-unit-a-child', false);
-- rule_defaults is left out on purpose: case F1 reads the column default.
INSERT INTO tracks (id, org_id, name) VALUES
  ('b0180000-0000-4000-8000-000000002a01', 'b0180000-0000-4000-8000-000000000a01', 'test-track-a1'),
  ('b0180000-0000-4000-8000-000000002a02', 'b0180000-0000-4000-8000-000000000a01', 'test-track-a2'),
  ('b0180000-0000-4000-8000-000000002b01', 'b0180000-0000-4000-8000-000000000b01', 'test-track-b1');
-- locked is left out on purpose: case A8 reads the column default.
INSERT INTO rule_settings (org_id, track_id, unit_id, rule, severity, limit_value) VALUES
  ('b0180000-0000-4000-8000-000000000a01', 'b0180000-0000-4000-8000-000000002a01', 'b0180000-0000-4000-8000-000000001a01', 'rest', 'block', 600),
  ('b0180000-0000-4000-8000-000000000b01', 'b0180000-0000-4000-8000-000000002b01', 'b0180000-0000-4000-8000-000000001b01', 'rest', 'warn', 660);
INSERT INTO rule_settings (org_id, track_id, unit_id, rule, enabled, locked) VALUES
  ('b0180000-0000-4000-8000-000000000a01', 'b0180000-0000-4000-8000-000000002a01', 'b0180000-0000-4000-8000-000000001a02', 'on_top', true, true);

-- === verification ===
-- A. Accepted rows, as vein_app in org A. Expect 1 row each.
SELECT pg_temp.ins('A1 rest at childA, limit 30', 'vein_app', ':orgA', ':trackA1, :childA, ''rest'', ''block'', 30, NULL, NULL, false') AS result
UNION ALL SELECT pg_temp.ins('A2 toggle reason enabled=false', 'vein_app', ':orgA', ':trackA1, :rootA, ''reason'', NULL, NULL, NULL, false, false')
UNION ALL SELECT pg_temp.ins('A3 toggle on_top enabled=true', 'vein_app', ':orgA', ':trackA1, :rootA, ''on_top'', NULL, NULL, NULL, true, false')
UNION ALL SELECT pg_temp.ins('A4 type_quota with entries', 'vein_app', ':orgA', ':trackA1, :rootA, ''type_quota'', ''warn'', NULL, ''[{"codes":["N"],"max":2}]'', NULL, false')
UNION ALL SELECT pg_temp.ins('A5 limit lower bound 0', 'vein_app', ':orgA', ':trackA1, :childA, ''duty'', ''off'', 0, NULL, NULL, false')
UNION ALL SELECT pg_temp.ins('A6 limit upper bound 10080', 'vein_app', ':orgA', ':trackA1, :childA, ''week'', ''override'', 10080, NULL, NULL, false')
UNION ALL SELECT pg_temp.ins('A7 days check', 'vein_app', ':orgA', ':trackA1, :rootA, ''days'', ''warn'', 6, NULL, NULL, false')
UNION ALL SELECT pg_temp.ins('A8 trade_quota check', 'vein_app', ':orgA', ':trackA1, :rootA, ''trade_quota'', ''warn'', 3, NULL, NULL, false')
UNION ALL SELECT pg_temp.chk('A9 locked defaults to false', NULL, NULL,
  'SELECT locked::text FROM rule_settings WHERE track_id = :trackA1 AND unit_id = :rootA AND rule = ''rest''', 'false')
UNION ALL SELECT pg_temp.chk('A10 upsert as Set does (ON CONFLICT on the primary key) updates 1 row', 'vein_app', ':orgA',
  'WITH i AS (INSERT INTO rule_settings (track_id, unit_id, rule, severity, limit_value, quotas, enabled, locked) VALUES (:trackA1, :rootA, ''rest'', ''warn'', 480, NULL, NULL, true) ON CONFLICT (org_id, track_id, unit_id, rule) DO UPDATE SET severity = EXCLUDED.severity, limit_value = EXCLUDED.limit_value, quotas = EXCLUDED.quotas, enabled = EXCLUDED.enabled, locked = EXCLUDED.locked RETURNING 1) SELECT count(*)::text FROM i', '1');

-- B. Column constraints and NOT NULL. Expect the named error.
SELECT pg_temp.ins('B1 unknown rule', 'vein_app', ':orgA', ':trackA1, :childA, ''bogus'', ''block'', 30, NULL, NULL, false', '23514', 'rule_settings_rule_check') AS result
UNION ALL SELECT pg_temp.ins('B2 unknown severity', 'vein_app', ':orgA', ':trackA1, :childA, ''rest'', ''fatal'', 30, NULL, NULL, false', '23514', 'rule_settings_severity_check')
UNION ALL SELECT pg_temp.ins('B3 limit -1', 'vein_app', ':orgA', ':trackA1, :childA, ''rest'', ''block'', -1, NULL, NULL, false', '23514', 'rule_settings_limit_check')
UNION ALL SELECT pg_temp.ins('B4 limit 10081', 'vein_app', ':orgA', ':trackA1, :childA, ''rest'', ''block'', 10081, NULL, NULL, false', '23514', 'rule_settings_limit_check')
UNION ALL SELECT pg_temp.ins('B5 track_id NULL', 'vein_app', ':orgA', 'NULL, :childA, ''rest'', ''block'', 30, NULL, NULL, false', '23502')
UNION ALL SELECT pg_temp.ins('B6 unit_id NULL', 'vein_app', ':orgA', ':trackA1, NULL, ''rest'', ''block'', 30, NULL, NULL, false', '23502')
UNION ALL SELECT pg_temp.ins('B7 rule NULL', 'vein_app', ':orgA', ':trackA1, :childA, NULL, ''block'', 30, NULL, NULL, false', '23502')
UNION ALL SELECT pg_temp.ins('B8 locked NULL', 'vein_app', ':orgA', ':trackA1, :childA, ''rest'', ''block'', 30, NULL, NULL, NULL', '23502')
UNION ALL SELECT pg_temp.chk('B9 org_id NULL written explicitly (owner)', NULL, NULL,
  'WITH i AS (INSERT INTO rule_settings (org_id, track_id, unit_id, rule, severity, limit_value) VALUES (NULL, :trackA1, :childA, ''rest'', ''block'', 30) RETURNING 1) SELECT count(*)::text FROM i', NULL, '23502');

-- C. Shape check rule_settings_shape and JSON shape. Rows 1-12 must fail; 13-17 are the JSON cases.
SELECT pg_temp.ins('C1 toggle with severity', 'vein_app', ':orgA', ':trackA1, :rootA, ''reason'', ''block'', NULL, NULL, true, false', '23514', 'rule_settings_shape') AS result
UNION ALL SELECT pg_temp.ins('C2 toggle with enabled NULL', 'vein_app', ':orgA', ':trackA1, :rootA, ''reason'', NULL, NULL, NULL, NULL, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C3 toggle with limit', 'vein_app', ':orgA', ':trackA1, :rootA, ''on_top'', NULL, 9, NULL, true, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C4 toggle with quotas', 'vein_app', ':orgA', ':trackA1, :rootA, ''on_top'', NULL, NULL, ''[]'', true, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C5 limit rule with enabled', 'vein_app', ':orgA', ':trackA1, :childA, ''rest'', ''block'', 30, NULL, true, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C6 limit rule with severity NULL', 'vein_app', ':orgA', ':trackA1, :childA, ''rest'', NULL, 30, NULL, NULL, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C7 limit rule with limit NULL', 'vein_app', ':orgA', ':trackA1, :childA, ''rest'', ''block'', NULL, NULL, NULL, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C8 limit rule with quotas', 'vein_app', ':orgA', ':trackA1, :childA, ''rest'', ''block'', 30, ''[]'', NULL, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C9 type_quota with severity NULL', 'vein_app', ':orgA', ':trackA1, :rootA, ''type_quota'', NULL, NULL, ''[]'', NULL, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C10 type_quota with limit', 'vein_app', ':orgA', ':trackA1, :rootA, ''type_quota'', ''warn'', 5, ''[]'', NULL, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C11 type_quota with enabled', 'vein_app', ':orgA', ':trackA1, :rootA, ''type_quota'', ''warn'', NULL, ''[]'', true, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C12 type_quota with quotas NULL', 'vein_app', ':orgA', ':trackA1, :rootA, ''type_quota'', ''warn'', NULL, NULL, NULL, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C13 quotas is a JSON object', 'vein_app', ':orgA', ':trackA1, :rootA, ''type_quota'', ''warn'', NULL, ''{}'', NULL, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C14 quotas is a JSON string', 'vein_app', ':orgA', ':trackA1, :rootA, ''type_quota'', ''warn'', NULL, ''"x"'', NULL, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C15 quotas is JSON null', 'vein_app', ':orgA', ':trackA1, :rootA, ''type_quota'', ''warn'', NULL, ''null'', NULL, false', '23514', 'rule_settings_shape')
UNION ALL SELECT pg_temp.ins('C16 quotas empty array is accepted by the table', 'vein_app', ':orgA', ':trackA1, :rootA, ''type_quota'', ''warn'', NULL, ''[]'', NULL, false')
UNION ALL SELECT pg_temp.ins('C17 entry with empty codes is accepted by the table (Go validRow refuses it)', 'vein_app', ':orgA', ':trackA1, :rootA, ''type_quota'', ''warn'', NULL, ''[{"codes":[],"max":1}]'', NULL, false');

-- D. Uniqueness: primary key (org_id, track_id, unit_id, rule).
SELECT pg_temp.ins('D1 same track, unit and rule as a fixture', 'vein_app', ':orgA', ':trackA1, :rootA, ''rest'', ''warn'', 5, NULL, NULL, false', '23505', 'rule_settings_pkey') AS result
UNION ALL SELECT pg_temp.ins('D2 same unit and rule, other track of the same org', 'vein_app', ':orgA', ':trackA2, :rootA, ''rest'', ''warn'', 5, NULL, NULL, false')
UNION ALL SELECT pg_temp.chk('D3 same track UUID in another org is another key (org B track with the UUID of trackA1)', NULL, NULL,
  'WITH t AS (INSERT INTO tracks (id, org_id, name) VALUES (:trackA1, :orgB, ''test-track-b-same-id'') RETURNING id), i AS (INSERT INTO rule_settings (org_id, track_id, unit_id, rule, severity, limit_value) SELECT :orgB::uuid, id, :rootB::uuid, ''rest'', ''warn'', 5 FROM t RETURNING 1) SELECT count(*)::text FROM i', '1');

-- E. Foreign keys to org, track and unit; no ON DELETE action.
SELECT pg_temp.ins('E1 org that does not exist (org context :none)', 'vein_app', ':none', ':trackA1, :rootA, ''rest'', ''warn'', 5, NULL, NULL, false', '23503', 'rule_settings_org_id_fkey|rule_settings_track_fk|rule_settings_unit_fk') AS result
UNION ALL SELECT pg_temp.ins('E2 track that does not exist', 'vein_app', ':orgA', ':none, :childA, ''rest'', ''warn'', 5, NULL, NULL, false', '23503', 'rule_settings_track_fk')
UNION ALL SELECT pg_temp.ins('E3 unit that does not exist', 'vein_app', ':orgA', ':trackA1, :none, ''rest'', ''warn'', 5, NULL, NULL, false', '23503', 'rule_settings_unit_fk')
UNION ALL SELECT pg_temp.ins('E4 org B track used from org A', 'vein_app', ':orgA', ':trackB1, :childA, ''rest'', ''warn'', 5, NULL, NULL, false', '23503', 'rule_settings_track_fk')
UNION ALL SELECT pg_temp.ins('E5 org B unit used from org A', 'vein_app', ':orgA', ':trackA1, :rootB, ''rest'', ''warn'', 5, NULL, NULL, false', '23503', 'rule_settings_unit_fk')
UNION ALL SELECT pg_temp.chk('E6 delete a track that has settings (owner)', NULL, NULL,
  'WITH d AS (DELETE FROM tracks WHERE org_id = :orgA AND id = :trackA1 RETURNING 1) SELECT count(*)::text FROM d', NULL, '23503', 'rule_settings_track_fk')
UNION ALL SELECT pg_temp.chk('E7 delete a unit that has settings (owner)', NULL, NULL,
  'WITH d AS (DELETE FROM units WHERE org_id = :orgA AND id = :childA RETURNING 1) SELECT count(*)::text FROM d', NULL, '23503', 'rule_settings_unit_fk');

-- F. tracks.rule_defaults.
SELECT pg_temp.chk('F1 column default is nursing', NULL, NULL,
  'SELECT rule_defaults FROM tracks WHERE org_id = :orgA AND id = :trackA1', 'nursing') AS result
UNION ALL SELECT pg_temp.chk('F2 new track without the column gets nursing', 'vein_app', ':orgA',
  'WITH i AS (INSERT INTO tracks (name) VALUES (''test-track-a-new'') RETURNING rule_defaults) SELECT rule_defaults FROM i', 'nursing')
UNION ALL SELECT pg_temp.chk('F3 new track created as medicine', 'vein_app', ':orgA',
  'WITH i AS (INSERT INTO tracks (name, rule_defaults) VALUES (''test-track-a-med'', ''medicine'') RETURNING rule_defaults) SELECT rule_defaults FROM i', 'medicine')
UNION ALL SELECT pg_temp.chk('F4 update to medicine', 'vein_app', ':orgA',
  'WITH u AS (UPDATE tracks SET rule_defaults = ''medicine'' WHERE org_id = :orgA AND id = :trackA1 RETURNING rule_defaults) SELECT rule_defaults FROM u', 'medicine')
UNION ALL SELECT pg_temp.chk('F5 update back to nursing', 'vein_app', ':orgA',
  'WITH u AS (UPDATE tracks SET rule_defaults = ''nursing'' WHERE org_id = :orgA AND id = :trackA1 RETURNING rule_defaults) SELECT rule_defaults FROM u', 'nursing')
UNION ALL SELECT pg_temp.chk('F6 wrong case Nursing', 'vein_app', ':orgA',
  'WITH u AS (UPDATE tracks SET rule_defaults = ''Nursing'' WHERE org_id = :orgA AND id = :trackA1 RETURNING 1) SELECT count(*)::text FROM u', NULL, '23514', 'tracks_rule_defaults_check')
UNION ALL SELECT pg_temp.chk('F7 unknown profile surgery', 'vein_app', ':orgA',
  'WITH u AS (UPDATE tracks SET rule_defaults = ''surgery'' WHERE org_id = :orgA AND id = :trackA1 RETURNING 1) SELECT count(*)::text FROM u', NULL, '23514', 'tracks_rule_defaults_check')
UNION ALL SELECT pg_temp.chk('F8 empty profile', 'vein_app', ':orgA',
  'WITH u AS (UPDATE tracks SET rule_defaults = '''' WHERE org_id = :orgA AND id = :trackA1 RETURNING 1) SELECT count(*)::text FROM u', NULL, '23514', 'tracks_rule_defaults_check')
UNION ALL SELECT pg_temp.chk('F9 NULL profile', 'vein_app', ':orgA',
  'WITH u AS (UPDATE tracks SET rule_defaults = NULL WHERE org_id = :orgA AND id = :trackA1 RETURNING 1) SELECT count(*)::text FROM u', NULL, '23502')
UNION ALL SELECT pg_temp.chk('F10 org A cannot change org B track profile (0 rows)', 'vein_app', ':orgA',
  'WITH u AS (UPDATE tracks SET rule_defaults = ''medicine'' WHERE id = :trackB1 RETURNING 1) SELECT count(*)::text FROM u', '0');

-- G. Tenant isolation as vein_app across two orgs.
SELECT pg_temp.chk('G1 owner sees all 3 fixture settings (fixtures loaded)', NULL, NULL,
  'SELECT count(*)::text FROM rule_settings WHERE org_id IN (:orgA, :orgB) AND track_id IN (:trackA1, :trackA2, :trackB1)', '3') AS result
UNION ALL SELECT pg_temp.chk('G2 org A sees only its 2', 'vein_app', ':orgA',
  'SELECT count(*)::text FROM rule_settings WHERE track_id IN (:trackA1, :trackA2, :trackB1)', '2')
UNION ALL SELECT pg_temp.chk('G3 org B sees only its 1', 'vein_app', ':orgB',
  'SELECT count(*)::text FROM rule_settings WHERE track_id IN (:trackA1, :trackA2, :trackB1)', '1')
UNION ALL SELECT pg_temp.chk('G4 no org set sees 0', 'vein_app', NULL,
  'SELECT count(*)::text FROM rule_settings WHERE track_id IN (:trackA1, :trackA2, :trackB1)', '0')
UNION ALL SELECT pg_temp.chk('G5 org that does not exist sees 0', 'vein_app', ':none',
  'SELECT count(*)::text FROM rule_settings WHERE track_id IN (:trackA1, :trackA2, :trackB1)', '0')
UNION ALL SELECT pg_temp.chk('G6 org A reading org B track settings (store.Rows) gets 0', 'vein_app', ':orgA',
  'SELECT count(*)::text FROM rule_settings WHERE track_id = :trackB1', '0')
UNION ALL SELECT pg_temp.chk('G7 org A reading org B track profile (store.TrackProfile) gets 0', 'vein_app', ':orgA',
  'SELECT count(*)::text FROM tracks WHERE id = :trackB1', '0')
UNION ALL SELECT pg_temp.chk('G8 org A updating org B setting changes 0 rows', 'vein_app', ':orgA',
  'WITH u AS (UPDATE rule_settings SET locked = true WHERE track_id = :trackB1 AND unit_id = :rootB AND rule = ''rest'' RETURNING 1) SELECT count(*)::text FROM u', '0')
UNION ALL SELECT pg_temp.chk('G9 org A deleting org B setting deletes 0 rows', 'vein_app', ':orgA',
  'WITH d AS (DELETE FROM rule_settings WHERE track_id = :trackB1 AND unit_id = :rootB AND rule = ''rest'' RETURNING 1) SELECT count(*)::text FROM d', '0')
UNION ALL SELECT pg_temp.chk('G10 org A inserting with org_id = org B is refused by WITH CHECK', 'vein_app', ':orgA',
  'WITH i AS (INSERT INTO rule_settings (org_id, track_id, unit_id, rule, severity, limit_value) VALUES (:orgB, :trackB1, :rootB, ''duty'', ''warn'', 5) RETURNING 1) SELECT count(*)::text FROM i', NULL, '42501')
UNION ALL SELECT pg_temp.chk('G11 org A moving its own row to org B is refused by WITH CHECK', 'vein_app', ':orgA',
  'WITH u AS (UPDATE rule_settings SET org_id = :orgB WHERE track_id = :trackA1 AND unit_id = :rootA AND rule = ''rest'' RETURNING 1) SELECT count(*)::text FROM u', NULL, '42501')
UNION ALL SELECT pg_temp.ins('G12 insert with no org set is refused', 'vein_app', NULL, ':trackA1, :childA, ''rest'', ''warn'', 5, NULL, NULL, false', '23502|42501')
UNION ALL SELECT pg_temp.chk('G13 org A updates its own setting (1 row)', 'vein_app', ':orgA',
  'WITH u AS (UPDATE rule_settings SET locked = true WHERE track_id = :trackA1 AND unit_id = :rootA AND rule = ''rest'' RETURNING 1) SELECT count(*)::text FROM u', '1')
UNION ALL SELECT pg_temp.chk('G14 org A deletes its own setting (store.Clear, 1 row)', 'vein_app', ':orgA',
  'WITH d AS (DELETE FROM rule_settings WHERE track_id = :trackA1 AND unit_id = :rootA AND rule = ''rest'' RETURNING 1) SELECT count(*)::text FROM d', '1');

-- H. Grants, ownership, RLS and policy, constraint inventory (read from the catalogs).
SELECT pg_temp.chk('H1 vein_app SELECT on rule_settings', NULL, NULL, 'SELECT has_table_privilege(''vein_app'',''rule_settings'',''SELECT'')::text', 'true') AS result
UNION ALL SELECT pg_temp.chk('H2 vein_app INSERT on rule_settings', NULL, NULL, 'SELECT has_table_privilege(''vein_app'',''rule_settings'',''INSERT'')::text', 'true')
UNION ALL SELECT pg_temp.chk('H3 vein_app UPDATE on rule_settings', NULL, NULL, 'SELECT has_table_privilege(''vein_app'',''rule_settings'',''UPDATE'')::text', 'true')
UNION ALL SELECT pg_temp.chk('H4 vein_app DELETE on rule_settings', NULL, NULL, 'SELECT has_table_privilege(''vein_app'',''rule_settings'',''DELETE'')::text', 'true')
UNION ALL SELECT pg_temp.chk('H5 vein_app no TRUNCATE on rule_settings', NULL, NULL, 'SELECT has_table_privilege(''vein_app'',''rule_settings'',''TRUNCATE'')::text', 'false')
UNION ALL SELECT pg_temp.chk('H6 vein_app no REFERENCES on rule_settings', NULL, NULL, 'SELECT has_table_privilege(''vein_app'',''rule_settings'',''REFERENCES'')::text', 'false')
UNION ALL SELECT pg_temp.chk('H7 vein_app no TRIGGER on rule_settings', NULL, NULL, 'SELECT has_table_privilege(''vein_app'',''rule_settings'',''TRIGGER'')::text', 'false')
UNION ALL SELECT pg_temp.chk('H8 vein_app still UPDATE on tracks (SetTrackProfile)', NULL, NULL, 'SELECT has_table_privilege(''vein_app'',''tracks'',''UPDATE'')::text', 'true')
UNION ALL SELECT pg_temp.chk('H9 PUBLIC has no grant on rule_settings (count must be 0)', NULL, NULL,
  'SELECT count(*)::text FROM pg_class c, aclexplode(c.relacl) a WHERE c.oid = ''rule_settings''::regclass AND a.grantee = 0', '0')
UNION ALL SELECT pg_temp.chk('H10 rule_settings is owned by the schema owner running this, not vein_app', NULL, NULL,
  'SELECT (pg_get_userbyid(relowner) = current_user AND pg_get_userbyid(relowner) <> ''vein_app'')::text FROM pg_class WHERE oid = ''rule_settings''::regclass', 'true')
UNION ALL SELECT pg_temp.chk('H11 vein_app is neither superuser nor BYPASSRLS (else G cases mean nothing)', NULL, NULL,
  'SELECT (NOT rolsuper AND NOT rolbypassrls)::text FROM pg_roles WHERE rolname = ''vein_app''', 'true')
UNION ALL SELECT pg_temp.chk('H12 row level security enabled', NULL, NULL,
  'SELECT relrowsecurity::text FROM pg_class WHERE oid = ''rule_settings''::regclass', 'true')
UNION ALL SELECT pg_temp.chk('H13 exactly one policy on rule_settings', NULL, NULL,
  'SELECT count(*)::text FROM pg_policies WHERE schemaname = ''public'' AND tablename = ''rule_settings''', '1')
UNION ALL SELECT pg_temp.chk('H14 that policy is tenant_isolation, FOR ALL, USING and WITH CHECK org_id = current_org_id()', NULL, NULL,
  'SELECT count(*)::text FROM pg_policies WHERE schemaname = ''public'' AND tablename = ''rule_settings'' AND policyname = ''tenant_isolation'' AND cmd = ''ALL'' AND qual LIKE ''%org_id = current_org_id()%'' AND with_check LIKE ''%org_id = current_org_id()%''', '1')
UNION ALL SELECT pg_temp.chk('H15 the 8 named constraints exist (pkey, org_id_fkey, track_fk, unit_fk, rule/severity/limit checks, shape)', NULL, NULL,
  'SELECT count(*)::text FROM pg_constraint WHERE conrelid = ''rule_settings''::regclass AND conname IN (''rule_settings_pkey'',''rule_settings_org_id_fkey'',''rule_settings_track_fk'',''rule_settings_unit_fk'',''rule_settings_rule_check'',''rule_settings_severity_check'',''rule_settings_limit_check'',''rule_settings_shape'')', '8')
UNION ALL SELECT pg_temp.chk('H16 tracks_rule_defaults_check exists', NULL, NULL,
  'SELECT count(*)::text FROM pg_constraint WHERE conrelid = ''tracks''::regclass AND conname = ''tracks_rule_defaults_check''', '1')
UNION ALL SELECT pg_temp.chk('H17 index rule_settings_unit exists', NULL, NULL,
  'SELECT count(*)::text FROM pg_indexes WHERE schemaname = ''public'' AND tablename = ''rule_settings'' AND indexname = ''rule_settings_unit''', '1');

-- === teardown ===
-- Cases undo themselves. Remove what the fixtures made, keyed by their values. The root units and the
-- orgs cannot be deleted (trigger units_keep_root, and the units still reference the orgs), so the
-- ROLLBACK below is what removes them.
DELETE FROM rule_settings WHERE org_id IN ('b0180000-0000-4000-8000-000000000a01', 'b0180000-0000-4000-8000-000000000b01')
  AND track_id IN ('b0180000-0000-4000-8000-000000002a01', 'b0180000-0000-4000-8000-000000002b01');
DELETE FROM tracks WHERE org_id IN ('b0180000-0000-4000-8000-000000000a01', 'b0180000-0000-4000-8000-000000000b01')
  AND id IN ('b0180000-0000-4000-8000-000000002a01', 'b0180000-0000-4000-8000-000000002a02', 'b0180000-0000-4000-8000-000000002b01');
DELETE FROM units WHERE org_id = 'b0180000-0000-4000-8000-000000000a01' AND id = 'b0180000-0000-4000-8000-000000001a02';
ROLLBACK;
