-- The sql-tester case list for migration 0012 (VEIN-030), sections A to G,
-- run by TestAC04AC58Migration0012Cases as the schema owner in one
-- transaction that ends in ROLLBACK. Each case returns one row: PASS, FAIL
-- or INFO <label>. Labels start with the case number of the list. Fixtures
-- use fixed IDs; nothing is kept.
BEGIN;
-- ex runs q and expects it to succeed (want_state NULL) or to fail with one
-- of the SQLSTATEs in want_state ('|'-separated) and, if given, constraint
-- want_con.
CREATE FUNCTION pg_temp.ex(label text, q text, want_state text DEFAULT NULL, want_con text DEFAULT NULL) RETURNS text
LANGUAGE plpgsql AS $$
DECLARE st text; con text; msg text;
BEGIN
  BEGIN
    EXECUTE q;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, msg = MESSAGE_TEXT;
    IF want_state IS NOT NULL AND st = ANY (string_to_array(want_state, '|')) AND (want_con IS NULL OR con = want_con) THEN
      RETURN 'PASS ' || label || ' [' || st || coalesce(' ' || nullif(con,''), '') || ']';
    END IF;
    RETURN 'FAIL ' || label || ': got ' || st || ' ' || coalesce(con,'') || ' ' || msg || '; want ' || coalesce(want_state,'ok') || ' ' || coalesce(want_con,'');
  END;
  IF want_state IS NULL THEN RETURN 'PASS ' || label || ' [ok]'; END IF;
  RETURN 'FAIL ' || label || ': succeeded; want ' || want_state || ' ' || coalesce(want_con,'');
END $$;
-- rec runs q, which must fail, and reports the SQLSTATE it got as INFO.
CREATE FUNCTION pg_temp.rec(label text, q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE st text; con text;
BEGIN
  BEGIN
    EXECUTE q;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME;
    RETURN 'INFO ' || label || ' refused [' || st || coalesce(' ' || nullif(con,''), '') || ']';
  END;
  RETURN 'FAIL ' || label || ': succeeded';
END $$;
CREATE FUNCTION pg_temp.ck(label text, cond text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE b boolean;
BEGIN
  EXECUTE 'SELECT (' || cond || ')' INTO b;
  RETURN CASE WHEN b THEN 'PASS ' ELSE 'FAIL ' END || label;
EXCEPTION WHEN OTHERS THEN
  RETURN 'FAIL ' || label || ': ' || SQLSTATE || ' ' || SQLERRM;
END $$;
CREATE FUNCTION pg_temp.rows(label text, q text, want int) RETURNS text LANGUAGE plpgsql AS $$
DECLARE n int;
BEGIN
  EXECUTE q; GET DIAGNOSTICS n = ROW_COUNT;
  RETURN CASE WHEN n = want THEN 'PASS ' ELSE 'FAIL ' END || label || ' (' || n || ' rows)';
EXCEPTION WHEN OTHERS THEN
  RETURN 'FAIL ' || label || ': ' || SQLSTATE || ' ' || SQLERRM;
END $$;
-- ins inserts a shift type of org A's track T1 as the owner, with the given
-- code, label, start, length, colour and unit.
CREATE FUNCTION pg_temp.ins(code text, label text DEFAULT 'L', st int DEFAULT 420, len int DEFAULT 480, colour text DEFAULT '#ffd700',
    unit uuid DEFAULT NULL, track uuid DEFAULT 'a0120000-0000-4000-8000-000000000201', org uuid DEFAULT 'a0120000-0000-4000-8000-000000000001') RETURNS void
LANGUAGE sql AS $$
  INSERT INTO shift_types (org_id, code, label, start_minute, length_minutes, colour, track_id, unit_id)
  VALUES (org, code, label, st, len, colour, track, unit)
$$;
-- probe inserts like ins and undoes the insert, so a case leaves nothing.
CREATE FUNCTION pg_temp.probe(code text, label text DEFAULT 'L', st int DEFAULT 420, len int DEFAULT 480, colour text DEFAULT '#ffd700',
    unit uuid DEFAULT NULL) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  BEGIN
    PERFORM pg_temp.ins('P' || code, label, st, len, colour, unit);
    RAISE EXCEPTION USING ERRCODE = 'P0099', MESSAGE = 'undo';
  EXCEPTION WHEN SQLSTATE 'P0099' THEN NULL;
  END;
END $$;
-- probec is probe with the code exactly as given.
CREATE FUNCTION pg_temp.probec(code text) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  BEGIN
    PERFORM pg_temp.ins(code);
    RAISE EXCEPTION USING ERRCODE = 'P0099', MESSAGE = 'undo';
  EXCEPTION WHEN SQLSTATE 'P0099' THEN NULL;
  END;
END $$;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA pg_temp TO PUBLIC;

-- fixtures (owner): orgs A and B, each with a root (x101), children Ward
-- (x102) and Spare (x103), and tracks T1 (x201), T2 (x202) and Empty (x203).
INSERT INTO orgs (id, name) VALUES ('a0120000-0000-4000-8000-000000000001','QA 0012 Org A'),('b0120000-0000-4000-8000-000000000001','QA 0012 Org B');
INSERT INTO units (id, org_id, parent_id, name, is_trading_boundary) VALUES
 ('a0120000-0000-4000-8000-000000000101','a0120000-0000-4000-8000-000000000001',NULL,'Root A',true),
 ('b0120000-0000-4000-8000-000000000101','b0120000-0000-4000-8000-000000000001',NULL,'Root B',true);
INSERT INTO units (id, org_id, parent_id, name) VALUES
 ('a0120000-0000-4000-8000-000000000102','a0120000-0000-4000-8000-000000000001','a0120000-0000-4000-8000-000000000101','Ward'),
 ('a0120000-0000-4000-8000-000000000103','a0120000-0000-4000-8000-000000000001','a0120000-0000-4000-8000-000000000101','Spare'),
 ('b0120000-0000-4000-8000-000000000102','b0120000-0000-4000-8000-000000000001','b0120000-0000-4000-8000-000000000101','Ward'),
 ('b0120000-0000-4000-8000-000000000103','b0120000-0000-4000-8000-000000000001','b0120000-0000-4000-8000-000000000101','Spare');
INSERT INTO tracks (id, org_id, name) VALUES
 ('a0120000-0000-4000-8000-000000000201','a0120000-0000-4000-8000-000000000001','T1'),
 ('a0120000-0000-4000-8000-000000000202','a0120000-0000-4000-8000-000000000001','T2'),
 ('a0120000-0000-4000-8000-000000000203','a0120000-0000-4000-8000-000000000001','Empty'),
 ('b0120000-0000-4000-8000-000000000201','b0120000-0000-4000-8000-000000000001','T1'),
 ('b0120000-0000-4000-8000-000000000202','b0120000-0000-4000-8000-000000000001','T2'),
 ('b0120000-0000-4000-8000-000000000203','b0120000-0000-4000-8000-000000000001','Empty');
-- One type of B, organisation-wide, and its unit type.
INSERT INTO shift_types (id, org_id, code, label, start_minute, length_minutes, colour, track_id, unit_id) VALUES
 ('b0120000-0000-4000-8000-000000000501','b0120000-0000-4000-8000-000000000001','ช','Morning B',420,480,'#ffd700','b0120000-0000-4000-8000-000000000201',NULL);

SELECT '== A defaults and NOT NULL';
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0120000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('1 scoped A insert without org_id, id or created_at', $q$INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id) VALUES ('ช','Morning',420,480,'#ffd700','a0120000-0000-4000-8000-000000000201')$q$);
SELECT pg_temp.ck('1 it got org A, an id and created_at', $q$EXISTS (SELECT 1 FROM shift_types WHERE code='ช' AND unit_id IS NULL AND org_id='a0120000-0000-4000-8000-000000000001' AND id IS NOT NULL AND created_at IS NOT NULL)$q$);
SELECT pg_temp.ck('3 unit_id NULL is accepted (organisation-wide)', $q$(SELECT unit_id FROM shift_types WHERE code='ช') IS NULL$q$);
SELECT pg_temp.ex('2 NULL code', $q$INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id) VALUES (NULL,'L',420,480,'#ffd700','a0120000-0000-4000-8000-000000000201')$q$, '23502');
SELECT pg_temp.ex('2 NULL label', $q$INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id) VALUES ('X2',NULL,420,480,'#ffd700','a0120000-0000-4000-8000-000000000201')$q$, '23502');
SELECT pg_temp.ex('2 NULL start_minute', $q$INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id) VALUES ('X2','L',NULL,480,'#ffd700','a0120000-0000-4000-8000-000000000201')$q$, '23502');
SELECT pg_temp.ex('2 NULL length_minutes', $q$INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id) VALUES ('X2','L',420,NULL,'#ffd700','a0120000-0000-4000-8000-000000000201')$q$, '23502');
SELECT pg_temp.ex('2 NULL colour', $q$INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id) VALUES ('X2','L',420,480,NULL,'a0120000-0000-4000-8000-000000000201')$q$, '23502');
SELECT pg_temp.ex('2 NULL track_id', $q$INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id) VALUES ('X2','L',420,480,'#ffd700',NULL)$q$, '23502');
SELECT set_config('app.org_id','',true);
SELECT pg_temp.ex('4 unscoped vein_app insert without org_id is refused', $q$INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id) VALUES ('X4','L',420,480,'#ffd700','a0120000-0000-4000-8000-000000000201')$q$, '23502|42501');
RESET ROLE;
SELECT pg_temp.ex('4 unscoped owner insert without org_id is refused', $q$INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id) VALUES ('X4','L',420,480,'#ffd700','a0120000-0000-4000-8000-000000000201')$q$, '23502');

SELECT '== B checks';
SELECT pg_temp.ex('5 start 0', $q$SELECT pg_temp.probe('5a', st => 0)$q$);
SELECT pg_temp.ex('5 start 1439', $q$SELECT pg_temp.probe('5b', st => 1439)$q$);
SELECT pg_temp.ex('5 start -1', $q$SELECT pg_temp.probe('5c', st => -1)$q$, '23514', 'shift_types_start_check');
SELECT pg_temp.ex('5 start 1440', $q$SELECT pg_temp.probe('5d', st => 1440)$q$, '23514', 'shift_types_start_check');
SELECT pg_temp.ex('6 length 1', $q$SELECT pg_temp.probe('6a', len => 1)$q$);
SELECT pg_temp.ex('6 length 1440', $q$SELECT pg_temp.probe('6b', len => 1440)$q$);
SELECT pg_temp.ex('6 length 0', $q$SELECT pg_temp.probe('6c', len => 0)$q$, '23514', 'shift_types_length_check');
SELECT pg_temp.ex('6 length 1441', $q$SELECT pg_temp.probe('6d', len => 1441)$q$, '23514', 'shift_types_length_check');
SELECT pg_temp.ex('7 start 1200 length 720 crosses midnight', $q$SELECT pg_temp.probe('7', st => 1200, len => 720)$q$);
SELECT pg_temp.ex('7 start 1439 length 1440', $q$SELECT pg_temp.probe('7b', st => 1439, len => 1440)$q$);
SELECT pg_temp.ex('8 colour #0a1b2c', $q$SELECT pg_temp.probe('8a', colour => '#0a1b2c')$q$);
SELECT pg_temp.ex('8 colour #ffffff', $q$SELECT pg_temp.probe('8b', colour => '#ffffff')$q$);
SELECT pg_temp.ex('8 colour #FFFFFF', $q$SELECT pg_temp.probe('8c', colour => '#FFFFFF')$q$, '23514', 'shift_types_colour_format');
SELECT pg_temp.ex('8 colour #fff', $q$SELECT pg_temp.probe('8d', colour => '#fff')$q$, '23514', 'shift_types_colour_format');
SELECT pg_temp.ex('8 colour #fffffff', $q$SELECT pg_temp.probe('8e', colour => '#fffffff')$q$, '23514', 'shift_types_colour_format');
SELECT pg_temp.ex('8 colour fffffff', $q$SELECT pg_temp.probe('8f', colour => 'fffffff')$q$, '23514', 'shift_types_colour_format');
SELECT pg_temp.ex('8 colour #gggggg', $q$SELECT pg_temp.probe('8g', colour => '#gggggg')$q$, '23514', 'shift_types_colour_format');
SELECT pg_temp.ex('8 colour empty', $q$SELECT pg_temp.probe('8h', colour => '')$q$, '23514', 'shift_types_colour_format');
SELECT pg_temp.ex('8 colour #ffffff newline', $q$SELECT pg_temp.probe('8i', colour => E'#ffffff\n')$q$, '23514', 'shift_types_colour_format');
SELECT pg_temp.ex('9 code empty', $q$SELECT pg_temp.probec('')$q$, '23514', 'shift_types_code_check');
SELECT pg_temp.ex('9 code spaces', $q$SELECT pg_temp.probec('   ')$q$, '23514', 'shift_types_code_check');
SELECT pg_temp.ex('9 code U+3000', $q$SELECT pg_temp.probec(chr(12288))$q$, '23514', 'shift_types_code_check');
SELECT pg_temp.ex('9 code U+200B', $q$SELECT pg_temp.probec(chr(8203))$q$, '23514', 'shift_types_code_check');
SELECT pg_temp.ex('9 code U+00AD', $q$SELECT pg_temp.probec(chr(173))$q$, '23514', 'shift_types_code_check');
SELECT pg_temp.ex('9 code U+2800', $q$SELECT pg_temp.probec(chr(10240))$q$, '23514', 'shift_types_code_check');
SELECT pg_temp.ex('10 code ช', $q$SELECT pg_temp.probec('ด')$q$);
SELECT pg_temp.ex('10 code N1', $q$SELECT pg_temp.probec('N1')$q$);
SELECT pg_temp.ex('11 code of 16 characters', $q$SELECT pg_temp.probec(repeat('A', 16))$q$);
SELECT pg_temp.ex('11 code of 17 characters', $q$SELECT pg_temp.probec(repeat('A', 17))$q$, '23514', 'shift_types_code_length');
SELECT pg_temp.ex('11 code of 16 Thai characters', $q$SELECT pg_temp.probec(repeat('ช', 16))$q$);
SELECT pg_temp.ex('11 code of 17 Thai characters', $q$SELECT pg_temp.probec(repeat('ช', 17))$q$, '23514', 'shift_types_code_length');
SELECT pg_temp.ex('12 label empty', $q$SELECT pg_temp.probe('12a', label => '')$q$, '23514', 'shift_types_label_check');
SELECT pg_temp.ex('12 label spaces', $q$SELECT pg_temp.probe('12b', label => '   ')$q$, '23514', 'shift_types_label_check');
SELECT pg_temp.ex('12 label U+200B', $q$SELECT pg_temp.probe('12c', label => chr(8203))$q$, '23514', 'shift_types_label_check');
SELECT pg_temp.ex('13 label of 200 characters', $q$SELECT pg_temp.probe('13a', label => repeat('ก', 200))$q$);
SELECT pg_temp.ex('13 label of 201 characters', $q$SELECT pg_temp.probe('13b', label => repeat('ก', 201))$q$, '23514', 'shift_types_label_length');
SELECT pg_temp.ex('14 code a b is accepted by the database (documents: one word is shifttype.CleanCode''s rule)', $q$SELECT pg_temp.probec('a b')$q$);

SELECT '== C uniqueness';
SELECT pg_temp.ex('15 setup X at Ward', $q$SELECT pg_temp.ins('X', unit => 'a0120000-0000-4000-8000-000000000102')$q$);
SELECT pg_temp.ex('15 X again at Ward, same track', $q$SELECT pg_temp.ins('X', unit => 'a0120000-0000-4000-8000-000000000102')$q$, '23505', 'shift_types_code_unique');
SELECT pg_temp.ex('16 a second organisation-wide ช of T1', $q$SELECT pg_temp.ins('ช')$q$, '23505', 'shift_types_code_unique');
SELECT pg_temp.ex('17 organisation-wide X beside Ward''s X', $q$SELECT pg_temp.ins('X')$q$);
SELECT pg_temp.ex('18 X at Spare beside Ward''s X', $q$SELECT pg_temp.ins('X', unit => 'a0120000-0000-4000-8000-000000000103')$q$);
SELECT pg_temp.ex('19 organisation-wide ช of T2', $q$SELECT pg_temp.ins('ช', track => 'a0120000-0000-4000-8000-000000000202')$q$);
SELECT pg_temp.ex('20 n', $q$SELECT pg_temp.ins('n')$q$);
SELECT pg_temp.ex('20 N beside n', $q$SELECT pg_temp.ins('N')$q$);
SELECT pg_temp.ex('21 organisation-wide n of B''s T1 while A has one', $q$SELECT pg_temp.ins('n', org => 'b0120000-0000-4000-8000-000000000001', track => 'b0120000-0000-4000-8000-000000000201')$q$);
SELECT pg_temp.ck('21 A and B both have an organisation-wide ช and n of T1', $q$(SELECT count(DISTINCT org_id) FROM shift_types WHERE code IN ('ช','n') AND unit_id IS NULL AND track_id IN ('a0120000-0000-4000-8000-000000000201','b0120000-0000-4000-8000-000000000201') AND org_id IN ('a0120000-0000-4000-8000-000000000001','b0120000-0000-4000-8000-000000000001')) = 2 AND (SELECT count(*) FROM shift_types WHERE code IN ('ช','n') AND unit_id IS NULL AND track_id IN ('a0120000-0000-4000-8000-000000000201','b0120000-0000-4000-8000-000000000201')) = 4$q$);
SELECT pg_temp.ex('22 change N to its sibling''s code n', $q$UPDATE shift_types SET code='n' WHERE org_id='a0120000-0000-4000-8000-000000000001' AND code='N'$q$, '23505', 'shift_types_code_unique');
SELECT pg_temp.ex('22 change Spare''s X to Ward (sibling X there)', $q$UPDATE shift_types SET unit_id='a0120000-0000-4000-8000-000000000102' WHERE unit_id='a0120000-0000-4000-8000-000000000103' AND code='X'$q$, '23505', 'shift_types_code_unique');
SELECT pg_temp.ex('22 change Spare''s X to organisation-wide (an organisation-wide X exists)', $q$UPDATE shift_types SET unit_id=NULL WHERE unit_id='a0120000-0000-4000-8000-000000000103' AND code='X'$q$, '23505', 'shift_types_code_unique');

SELECT '== D composite foreign keys';
SELECT pg_temp.ex('23 A''s track at A''s Ward', $q$SELECT pg_temp.ins('D23', unit => 'a0120000-0000-4000-8000-000000000102', track => 'a0120000-0000-4000-8000-000000000202')$q$);
SELECT pg_temp.ex('24 unknown track', $q$SELECT pg_temp.ins('D24', track => 'a0120000-0000-4000-8000-0000000002ff')$q$, '23503', 'shift_types_track_fk');
SELECT pg_temp.ex('25 B''s track in A', $q$SELECT pg_temp.ins('D25', track => 'b0120000-0000-4000-8000-000000000201')$q$, '23503', 'shift_types_track_fk');
SELECT pg_temp.ex('26 unknown unit', $q$SELECT pg_temp.ins('D26', unit => 'a0120000-0000-4000-8000-0000000001ff')$q$, '23503', 'shift_types_unit_fk');
SELECT pg_temp.ex('27 B''s unit in A', $q$SELECT pg_temp.ins('D27', unit => 'b0120000-0000-4000-8000-000000000102')$q$, '23503', 'shift_types_unit_fk');
SELECT pg_temp.ex('28 unknown org', $q$SELECT pg_temp.ins('D28', org => 'c0120000-0000-4000-8000-000000000001')$q$, '23503');
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0120000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('29 vein_app scoped A with B''s track', $q$INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id) VALUES ('D29','L',420,480,'#ffd700','b0120000-0000-4000-8000-000000000201')$q$, '23503', 'shift_types_track_fk');
SELECT pg_temp.ex('29 vein_app scoped A at B''s unit', $q$INSERT INTO shift_types (code, label, start_minute, length_minutes, colour, track_id, unit_id) VALUES ('D29','L',420,480,'#ffd700','a0120000-0000-4000-8000-000000000201','b0120000-0000-4000-8000-000000000102')$q$, '23503', 'shift_types_unit_fk');
SELECT pg_temp.ex('30 update track_id to B''s', $q$UPDATE shift_types SET track_id='b0120000-0000-4000-8000-000000000201' WHERE code='D23'$q$, '23503', 'shift_types_track_fk');
SELECT pg_temp.ex('30 update unit_id to B''s', $q$UPDATE shift_types SET unit_id='b0120000-0000-4000-8000-000000000102' WHERE code='D23'$q$, '23503', 'shift_types_unit_fk');
SELECT pg_temp.rows('31 unit_id to NULL', $q$UPDATE shift_types SET unit_id=NULL WHERE code='D23'$q$, 1);
RESET ROLE;
SELECT set_config('app.org_id','',true);

SELECT '== E row-level security';
SELECT pg_temp.ck('39 RLS enabled with one tenant_isolation policy', $q$(SELECT relrowsecurity FROM pg_class WHERE oid='shift_types'::regclass) AND (SELECT count(*) FROM pg_policy WHERE polrelid='shift_types'::regclass) = 1 AND EXISTS (SELECT 1 FROM pg_policy WHERE polrelid='shift_types'::regclass AND polname='tenant_isolation' AND polcmd='*' AND pg_get_expr(polqual, polrelid)='(org_id = current_org_id())' AND pg_get_expr(polwithcheck, polrelid)='(org_id = current_org_id())')$q$);
SELECT pg_temp.ck('40 the owner sees both organisations', $q$(SELECT count(DISTINCT org_id) FROM shift_types WHERE org_id IN ('a0120000-0000-4000-8000-000000000001','b0120000-0000-4000-8000-000000000001')) = 2$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0120000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('32 scoped A sees only A''s', $q$NOT EXISTS (SELECT 1 FROM shift_types WHERE org_id <> 'a0120000-0000-4000-8000-000000000001') AND EXISTS (SELECT 1 FROM shift_types)$q$);
SELECT pg_temp.rows('32 scoped A cannot read B''s type by id', $q$SELECT 1 FROM shift_types WHERE id='b0120000-0000-4000-8000-000000000501'$q$, 0);
SELECT pg_temp.ex('35 scoped A inserts with org B', $q$INSERT INTO shift_types (org_id, code, label, start_minute, length_minutes, colour, track_id) VALUES ('b0120000-0000-4000-8000-000000000001','E35','L',420,480,'#ffd700','b0120000-0000-4000-8000-000000000201')$q$, '42501');
SELECT pg_temp.ex('36 scoped A moves its row to org B', $q$UPDATE shift_types SET org_id='b0120000-0000-4000-8000-000000000001' WHERE code='D23'$q$, '42501');
SELECT pg_temp.rows('44 vein_app updates its own row', $q$UPDATE shift_types SET label='Changed' WHERE code='D23'$q$, 1);
SELECT pg_temp.rows('44 vein_app deletes its own row', $q$DELETE FROM shift_types WHERE code='D23'$q$, 1);
SELECT set_config('app.org_id','b0120000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('33 scoped B sees only B''s', $q$NOT EXISTS (SELECT 1 FROM shift_types WHERE org_id <> 'b0120000-0000-4000-8000-000000000001') AND EXISTS (SELECT 1 FROM shift_types WHERE id='b0120000-0000-4000-8000-000000000501')$q$);
SELECT pg_temp.rows('37 B updates A''s rows', $q$UPDATE shift_types SET label='Hijack' WHERE org_id='a0120000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.rows('37 B deletes A''s rows', $q$DELETE FROM shift_types WHERE org_id='a0120000-0000-4000-8000-000000000001'$q$, 0);
SELECT set_config('app.org_id','',true);
SELECT pg_temp.rows('34 unscoped vein_app sees no rows', $q$SELECT 1 FROM shift_types$q$, 0);
SELECT pg_temp.ex('38 unscoped vein_app inserts with org A', $q$INSERT INTO shift_types (org_id, code, label, start_minute, length_minutes, colour, track_id) VALUES ('a0120000-0000-4000-8000-000000000001','E38','L',420,480,'#ffd700','a0120000-0000-4000-8000-000000000201')$q$, '42501');
RESET ROLE;
SELECT pg_temp.ck('37 A''s rows are untouched by B', $q$NOT EXISTS (SELECT 1 FROM shift_types WHERE label='Hijack') AND (SELECT count(*) FROM shift_types WHERE org_id='a0120000-0000-4000-8000-000000000001') >= 7$q$);

SELECT '== F privileges';
SELECT pg_temp.ck('41 vein_app '||p, format('has_table_privilege(%L,%L,%L)', 'vein_app', 'shift_types', p)) FROM unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE']) p;
SELECT pg_temp.ck('42 vein_app no '||p, format('NOT has_table_privilege(%L,%L,%L)', 'vein_app', 'shift_types', p)) FROM unnest(ARRAY['TRUNCATE','REFERENCES','TRIGGER']) p;
SELECT pg_temp.ck('42 vein_app is not the owner', $q$pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid='shift_types'::regclass)) <> 'vein_app'$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0120000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('43 vein_app creates an index', $q$CREATE INDEX qa_0012_probe ON shift_types (label)$q$, '42501');
SELECT pg_temp.ex('43 vein_app alters the table', $q$ALTER TABLE shift_types DROP CONSTRAINT shift_types_code_unique$q$, '42501');
SELECT pg_temp.ex('43 vein_app disables row-level security', $q$ALTER TABLE shift_types DISABLE ROW LEVEL SECURITY$q$, '42501');
SELECT pg_temp.ex('42 vein_app truncates', $q$TRUNCATE shift_types$q$, '42501');
RESET ROLE;
SELECT set_config('app.org_id','',true);

SELECT '== G deletes (owner)';
SELECT pg_temp.ex('45 delete track T1, which has types', $q$DELETE FROM tracks WHERE id='a0120000-0000-4000-8000-000000000201'$q$, '23503', 'shift_types_track_fk');
SELECT pg_temp.ex('46 delete track Empty, which has none', $q$DELETE FROM tracks WHERE id='a0120000-0000-4000-8000-000000000203'$q$);
SELECT pg_temp.ex('47 delete Ward, which has types', $q$DELETE FROM units WHERE id='a0120000-0000-4000-8000-000000000102'$q$, '23503', 'shift_types_unit_fk');
SELECT pg_temp.ex('48 delete B''s Spare, which has none', $q$DELETE FROM units WHERE id='b0120000-0000-4000-8000-000000000103'$q$);
SELECT pg_temp.ex('49 delete org B', $q$DELETE FROM orgs WHERE id='b0120000-0000-4000-8000-000000000001'$q$, '23503');
SELECT pg_temp.ex('50 remove T2''s types', $q$DELETE FROM shift_types WHERE track_id='a0120000-0000-4000-8000-000000000202'$q$);
SELECT pg_temp.ex('50 then delete track T2', $q$DELETE FROM tracks WHERE id='a0120000-0000-4000-8000-000000000202'$q$);
SELECT pg_temp.rows('51 delete the organisation-wide X', $q$DELETE FROM shift_types WHERE org_id='a0120000-0000-4000-8000-000000000001' AND code='X' AND unit_id IS NULL$q$, 1);
SELECT pg_temp.ck('51 Ward''s X is left', $q$EXISTS (SELECT 1 FROM shift_types WHERE code='X' AND unit_id='a0120000-0000-4000-8000-000000000102')$q$);
SELECT pg_temp.ck('52 shift_types_unit index is on (org_id, unit_id)', $q$EXISTS (SELECT 1 FROM pg_indexes WHERE tablename='shift_types' AND indexname='shift_types_unit' AND indexdef LIKE '%(org_id, unit_id)%')$q$);
SELECT pg_temp.ck('53 shift_types_code_unique is NULLS NOT DISTINCT on (org_id, track_id, unit_id, code)', $q$EXISTS (SELECT 1 FROM pg_constraint c JOIN pg_index i ON i.indexrelid = c.conindid WHERE c.conrelid='shift_types'::regclass AND c.conname='shift_types_code_unique' AND c.contype='u' AND i.indnullsnotdistinct AND pg_get_constraintdef(c.oid) = 'UNIQUE NULLS NOT DISTINCT (org_id, track_id, unit_id, code)')$q$);
SELECT 'INFO no immutability trigger guards id or track_id (documents the case list''s note): ' || coalesce((SELECT string_agg(tgname, ',') FROM pg_trigger WHERE tgrelid='shift_types'::regclass AND NOT tgisinternal), 'none');
ROLLBACK;
