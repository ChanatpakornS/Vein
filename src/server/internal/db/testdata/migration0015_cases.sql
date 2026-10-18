-- The sql-tester case list for migration 0015 (VEIN-042), sections A to H,
-- run by TestAC13AC15AC58Migration0015Cases as the schema owner in one
-- transaction that ends in ROLLBACK. Each case returns one row: PASS, FAIL
-- or INFO <label>. Labels start with the case number of the list. INFO rows
-- characterise what the schema does today and never fail. Case 37 (a local
-- scope ends with its transaction) is checked by the Go test after the
-- ROLLBACK. Fixtures use fixed IDs; nothing is kept. The months and dates
-- are data inside the 2000 to 2099 range the schema allows; nothing here
-- compares them with the clock.
BEGIN;
-- ex runs q and keeps what it did when it succeeds.
CREATE FUNCTION pg_temp.ex(label text, q text, want_state text DEFAULT NULL, want_con text DEFAULT NULL) RETURNS text
LANGUAGE plpgsql AS $$
DECLARE st text; con text; msg text;
BEGIN
  BEGIN
    EXECUTE q;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, msg = MESSAGE_TEXT;
    IF want_state IS NOT NULL AND st = ANY (string_to_array(want_state, '|'))
       AND (want_con IS NULL OR con = ANY (string_to_array(want_con, '|'))) THEN
      RETURN 'PASS ' || label || ' [' || st || coalesce(' ' || nullif(con,''), '') || ']';
    END IF;
    RETURN 'FAIL ' || label || ': got ' || st || ' ' || coalesce(con,'') || ' ' || msg || '; want ' || coalesce(want_state,'ok') || ' ' || coalesce(want_con,'');
  END;
  IF want_state IS NULL THEN RETURN 'PASS ' || label || ' [ok]'; END IF;
  RETURN 'FAIL ' || label || ': succeeded; want ' || want_state || ' ' || coalesce(want_con,'');
END $$;
-- tr runs q as ex does, then undoes it, so a case leaves nothing.
CREATE FUNCTION pg_temp.tr(label text, q text, want_state text DEFAULT NULL, want_con text DEFAULT NULL) RETURNS text
LANGUAGE plpgsql AS $$
DECLARE st text; con text; msg text;
BEGIN
  BEGIN
    BEGIN
      EXECUTE q;
      RAISE EXCEPTION USING ERRCODE = 'P0099', MESSAGE = 'undo';
    EXCEPTION WHEN SQLSTATE 'P0099' THEN NULL;
    END;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, msg = MESSAGE_TEXT;
    IF want_state IS NOT NULL AND st = ANY (string_to_array(want_state, '|'))
       AND (want_con IS NULL OR con = ANY (string_to_array(want_con, '|'))) THEN
      RETURN 'PASS ' || label || ' [' || st || coalesce(' ' || nullif(con,''), '') || ']';
    END IF;
    RETURN 'FAIL ' || label || ': got ' || st || ' ' || coalesce(con,'') || ' ' || msg || '; want ' || coalesce(want_state,'ok') || ' ' || coalesce(want_con,'');
  END;
  IF want_state IS NULL THEN RETURN 'PASS ' || label || ' [ok]'; END IF;
  RETURN 'FAIL ' || label || ': succeeded; want ' || want_state || ' ' || coalesce(want_con,'');
END $$;
-- info runs q, undoes it and records what happened; it never fails.
CREATE FUNCTION pg_temp.info(label text, q text) RETURNS text
LANGUAGE plpgsql AS $$
DECLARE st text; con text; msg text;
BEGIN
  BEGIN
    BEGIN
      EXECUTE q;
      RAISE EXCEPTION USING ERRCODE = 'P0099', MESSAGE = 'undo';
    EXCEPTION WHEN SQLSTATE 'P0099' THEN NULL;
    END;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, msg = MESSAGE_TEXT;
    RETURN 'INFO ' || label || ': refused ' || st || ' ' || coalesce(con,'') || ' ' || msg;
  END;
  RETURN 'INFO ' || label || ': accepted';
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
-- ins_roster and ins_shift insert one row of org A's ward and month
-- (2026-11) unless told otherwise, as the current role.
CREATE FUNCTION pg_temp.ins_roster(
  p_org uuid DEFAULT 'a0150000-0000-4000-8000-000000000001',
  p_unit uuid DEFAULT 'a0150000-0000-4000-8000-000000000013',
  p_month date DEFAULT '2026-12-01',
  p_status text DEFAULT 'draft',
  p_revision integer DEFAULT 1,
  p_published timestamptz DEFAULT NULL,
  p_id uuid DEFAULT gen_random_uuid()) RETURNS void
LANGUAGE sql AS $$
  INSERT INTO rosters (id, org_id, unit_id, month, status, revision, published_at)
  VALUES (p_id, p_org, p_unit, p_month, p_status, p_revision, p_published)
$$;
CREATE FUNCTION pg_temp.ins_shift(
  p_org uuid DEFAULT 'a0150000-0000-4000-8000-000000000001',
  p_roster uuid DEFAULT 'a0150000-0000-4000-8000-000000000061',
  p_unit uuid DEFAULT 'a0150000-0000-4000-8000-000000000012',
  p_month date DEFAULT '2026-11-01',
  p_date date DEFAULT '2026-11-03',
  p_type uuid DEFAULT 'a0150000-0000-4000-8000-000000000051',
  p_track uuid DEFAULT 'a0150000-0000-4000-8000-000000000021',
  p_rank uuid DEFAULT 'a0150000-0000-4000-8000-000000000032',
  p_holder uuid DEFAULT 'a0150000-0000-4000-8000-000000000041',
  p_rholder uuid DEFAULT 'a0150000-0000-4000-8000-000000000041',
  p_start timestamptz DEFAULT '2026-11-03 01:00:00+00',
  p_end timestamptz DEFAULT '2026-11-03 09:00:00+00',
  p_id uuid DEFAULT gen_random_uuid()) RETURNS void
LANGUAGE sql AS $$
  INSERT INTO shifts (id, org_id, roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id,
                      holder_id, rostered_holder_id, starts_at, ends_at)
  VALUES (p_id, p_org, p_roster, p_unit, p_month, p_date, p_type, p_track, p_rank, p_holder, p_rholder, p_start, p_end)
$$;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA pg_temp TO PUBLIC;

SELECT '== 34 an unset scope, before any fixture';
SET LOCAL ROLE vein_app;
SELECT pg_temp.ck('34 an unset scope sees no roster and no shift', $q$coalesce(current_setting('app.org_id', true), '') = '' AND (SELECT count(*) FROM rosters) = 0 AND (SELECT count(*) FROM shifts) = 0$q$);
RESET ROLE;

-- fixtures (owner). Org A: root 11, ward 12, spare unit 13; Nursing track
-- 21 (ranks 31 level 1, 32 level 2, 34 level 3 that nobody holds) and
-- Medicine track 22 (rank 33); Ann 41 (RN), Ben 42 (PN), Mia 43 (Medicine),
-- Dan 44 (PN); types 51 (Nursing), 52 (Medicine), 53 (Nursing); the ward's
-- 2026-11 roster 61 and the spare unit's empty 2026-11 roster 62; shift 71.
-- Org B: the same shape with a b prefix. Org C: a root unit and a roster.
INSERT INTO orgs (id, name) VALUES
 ('a0150000-0000-4000-8000-000000000001','QA 0015 Org A'),('b0150000-0000-4000-8000-000000000001','QA 0015 Org B'),
 ('c0150000-0000-4000-8000-000000000001','QA 0015 Org C');
INSERT INTO units (id, org_id, parent_id, name, is_trading_boundary) VALUES
 ('a0150000-0000-4000-8000-000000000011','a0150000-0000-4000-8000-000000000001',NULL,'Hospital A',true),
 ('a0150000-0000-4000-8000-000000000012','a0150000-0000-4000-8000-000000000001','a0150000-0000-4000-8000-000000000011','Ward A',false),
 ('a0150000-0000-4000-8000-000000000013','a0150000-0000-4000-8000-000000000001','a0150000-0000-4000-8000-000000000011','Spare A',false),
 ('b0150000-0000-4000-8000-000000000011','b0150000-0000-4000-8000-000000000001',NULL,'Hospital B',true),
 ('c0150000-0000-4000-8000-000000000011','c0150000-0000-4000-8000-000000000001',NULL,'Hospital C',true);
INSERT INTO tracks (id, org_id, name) VALUES
 ('a0150000-0000-4000-8000-000000000021','a0150000-0000-4000-8000-000000000001','Nursing'),
 ('a0150000-0000-4000-8000-000000000022','a0150000-0000-4000-8000-000000000001','Medicine'),
 ('b0150000-0000-4000-8000-000000000021','b0150000-0000-4000-8000-000000000001','Nursing');
INSERT INTO ranks (id, org_id, track_id, name, level) VALUES
 ('a0150000-0000-4000-8000-000000000031','a0150000-0000-4000-8000-000000000001','a0150000-0000-4000-8000-000000000021','PN',1),
 ('a0150000-0000-4000-8000-000000000032','a0150000-0000-4000-8000-000000000001','a0150000-0000-4000-8000-000000000021','RN',2),
 ('a0150000-0000-4000-8000-000000000034','a0150000-0000-4000-8000-000000000001','a0150000-0000-4000-8000-000000000021','Head',3),
 ('a0150000-0000-4000-8000-000000000033','a0150000-0000-4000-8000-000000000001','a0150000-0000-4000-8000-000000000022','Intern',1),
 ('b0150000-0000-4000-8000-000000000031','b0150000-0000-4000-8000-000000000001','b0150000-0000-4000-8000-000000000021','RN',1);
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id) VALUES
 ('a0150000-0000-4000-8000-000000000041','a0150000-0000-4000-8000-000000000001','A041','Ann','a0150000-0000-4000-8000-000000000021','a0150000-0000-4000-8000-000000000032'),
 ('a0150000-0000-4000-8000-000000000042','a0150000-0000-4000-8000-000000000001','A042','Ben','a0150000-0000-4000-8000-000000000021','a0150000-0000-4000-8000-000000000031'),
 ('a0150000-0000-4000-8000-000000000043','a0150000-0000-4000-8000-000000000001','A043','Mia','a0150000-0000-4000-8000-000000000022','a0150000-0000-4000-8000-000000000033'),
 ('a0150000-0000-4000-8000-000000000044','a0150000-0000-4000-8000-000000000001','A044','Dan','a0150000-0000-4000-8000-000000000021','a0150000-0000-4000-8000-000000000031'),
 ('b0150000-0000-4000-8000-000000000041','b0150000-0000-4000-8000-000000000001','B041','Bea','b0150000-0000-4000-8000-000000000021','b0150000-0000-4000-8000-000000000031');
INSERT INTO shift_types (id, org_id, code, label, start_minute, length_minutes, colour, track_id) VALUES
 ('a0150000-0000-4000-8000-000000000051','a0150000-0000-4000-8000-000000000001','M','Morning',480,480,'#ffd700','a0150000-0000-4000-8000-000000000021'),
 ('a0150000-0000-4000-8000-000000000052','a0150000-0000-4000-8000-000000000001','M','Morning',480,480,'#ffd700','a0150000-0000-4000-8000-000000000022'),
 ('a0150000-0000-4000-8000-000000000053','a0150000-0000-4000-8000-000000000001','N','Night',1200,720,'#000080','a0150000-0000-4000-8000-000000000021'),
 ('b0150000-0000-4000-8000-000000000051','b0150000-0000-4000-8000-000000000001','M','Morning',480,480,'#ffd700','b0150000-0000-4000-8000-000000000021');
INSERT INTO rosters (id, org_id, unit_id, month) VALUES
 ('a0150000-0000-4000-8000-000000000061','a0150000-0000-4000-8000-000000000001','a0150000-0000-4000-8000-000000000012','2026-11-01'),
 ('a0150000-0000-4000-8000-000000000062','a0150000-0000-4000-8000-000000000001','a0150000-0000-4000-8000-000000000013','2026-11-01'),
 ('b0150000-0000-4000-8000-000000000061','b0150000-0000-4000-8000-000000000001','b0150000-0000-4000-8000-000000000011','2026-11-01'),
 ('c0150000-0000-4000-8000-000000000061','c0150000-0000-4000-8000-000000000001','c0150000-0000-4000-8000-000000000011','2026-11-01');
SELECT pg_temp.ins_shift(p_id => 'a0150000-0000-4000-8000-000000000071', p_date => '2026-11-02',
  p_start => '2026-11-02 01:00:00+00', p_end => '2026-11-02 09:00:00+00');
SELECT pg_temp.ins_shift(p_org => 'b0150000-0000-4000-8000-000000000001', p_roster => 'b0150000-0000-4000-8000-000000000061',
  p_unit => 'b0150000-0000-4000-8000-000000000011', p_type => 'b0150000-0000-4000-8000-000000000051',
  p_track => 'b0150000-0000-4000-8000-000000000021', p_rank => 'b0150000-0000-4000-8000-000000000031',
  p_holder => 'b0150000-0000-4000-8000-000000000041', p_rholder => 'b0150000-0000-4000-8000-000000000041',
  p_id => 'b0150000-0000-4000-8000-000000000071');
-- for section E: shift 72 has the minimum rank nobody holds, 73 is Dan's,
-- and 74 is Ann's, rostered to Ben.
SELECT pg_temp.ins_shift(p_id => 'a0150000-0000-4000-8000-000000000072', p_type => 'a0150000-0000-4000-8000-000000000053',
  p_rank => 'a0150000-0000-4000-8000-000000000034', p_date => '2026-11-05',
  p_start => '2026-11-05 13:00:00+00', p_end => '2026-11-06 01:00:00+00');
SELECT pg_temp.ins_shift(p_id => 'a0150000-0000-4000-8000-000000000073', p_rank => 'a0150000-0000-4000-8000-000000000031',
  p_holder => 'a0150000-0000-4000-8000-000000000044', p_rholder => 'a0150000-0000-4000-8000-000000000044');
SELECT pg_temp.ins_shift(p_id => 'a0150000-0000-4000-8000-000000000074', p_date => '2026-11-07',
  p_start => '2026-11-07 01:00:00+00', p_end => '2026-11-07 09:00:00+00',
  p_rholder => 'a0150000-0000-4000-8000-000000000042');

SELECT '== A defaults';
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0150000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('1 scoped A inserts a roster with unit_id and month only', $q$INSERT INTO rosters (unit_id, month) VALUES ('a0150000-0000-4000-8000-000000000011', '2026-11-01')$q$);
SELECT pg_temp.ck('1 it is org A''s, a draft at revision 1, not published', $q$(SELECT org_id = 'a0150000-0000-4000-8000-000000000001' AND status = 'draft' AND revision = 1 AND published_at IS NULL AND id IS NOT NULL AND created_at IS NOT NULL FROM rosters WHERE unit_id = 'a0150000-0000-4000-8000-000000000011')$q$);
SELECT pg_temp.ex('2 scoped A inserts a shift with the required columns only', $q$INSERT INTO shifts (roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id, starts_at, ends_at) SELECT id, unit_id, month, '2026-11-10', 'a0150000-0000-4000-8000-000000000051', 'a0150000-0000-4000-8000-000000000021', 'a0150000-0000-4000-8000-000000000031', '2026-11-10 01:00:00+00', '2026-11-10 09:00:00+00' FROM rosters WHERE unit_id = 'a0150000-0000-4000-8000-000000000011'$q$);
SELECT pg_temp.ck('2 it is org A''s, a vacancy never rostered or traded', $q$(SELECT org_id = 'a0150000-0000-4000-8000-000000000001' AND holder_id IS NULL AND rostered_holder_id IS NULL AND traded_at IS NULL AND id IS NOT NULL FROM shifts WHERE shift_date = '2026-11-10')$q$);
SELECT pg_temp.rows('2 undo the shift', $q$DELETE FROM shifts WHERE shift_date = '2026-11-10'$q$, 1);
SELECT pg_temp.rows('1 undo the roster', $q$DELETE FROM rosters WHERE unit_id = 'a0150000-0000-4000-8000-000000000011'$q$, 1);
RESET ROLE;
SELECT set_config('app.org_id','',true);
SELECT pg_temp.tr('3 unscoped owner inserts a roster without org_id', $q$INSERT INTO rosters (unit_id, month) VALUES ('a0150000-0000-4000-8000-000000000011', '2026-11-01')$q$, '23502');
SELECT pg_temp.tr('3 unscoped owner inserts a shift without org_id', $q$INSERT INTO shifts (roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id, starts_at, ends_at) VALUES ('a0150000-0000-4000-8000-000000000061', 'a0150000-0000-4000-8000-000000000012', '2026-11-01', '2026-11-10', 'a0150000-0000-4000-8000-000000000051', 'a0150000-0000-4000-8000-000000000021', 'a0150000-0000-4000-8000-000000000031', '2026-11-10 01:00:00+00', '2026-11-10 09:00:00+00')$q$, '23502');
SET LOCAL ROLE vein_app;
SELECT pg_temp.tr('3 unscoped vein_app inserts a roster without org_id', $q$INSERT INTO rosters (unit_id, month) VALUES ('a0150000-0000-4000-8000-000000000011', '2026-11-01')$q$, '23502|42501');
RESET ROLE;
SELECT pg_temp.tr('4 a roster of an unknown org', $q$SELECT pg_temp.ins_roster(p_org => 'd0150000-0000-4000-8000-000000000001')$q$, '23503', 'rosters_org_id_fkey|rosters_unit_fk');
SELECT pg_temp.tr('4 a shift of an unknown org', $q$SELECT pg_temp.ins_shift(p_org => 'd0150000-0000-4000-8000-000000000001')$q$, '23503', 'shifts_org_id_fkey|shifts_roster_fk|shifts_type_fk|shifts_min_rank_fk|shifts_holder_fk|shifts_rostered_holder_fk');
SELECT pg_temp.ck('4 rosters_org_id_fkey is FOREIGN KEY (org_id) REFERENCES orgs(id)', $q$(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='rosters'::regclass AND conname='rosters_org_id_fkey') = 'FOREIGN KEY (org_id) REFERENCES orgs(id)'$q$);
SELECT pg_temp.ck('4 shifts_org_id_fkey is FOREIGN KEY (org_id) REFERENCES orgs(id)', $q$(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='shifts'::regclass AND conname='shifts_org_id_fkey') = 'FOREIGN KEY (org_id) REFERENCES orgs(id)'$q$);

SELECT '== B checks';
SELECT pg_temp.tr('5 status archived', $q$SELECT pg_temp.ins_roster(p_status => 'archived')$q$, '23514', 'rosters_status_check');
SELECT pg_temp.tr('5 status Draft', $q$SELECT pg_temp.ins_roster(p_status => 'Draft')$q$, '23514', 'rosters_status_check');
SELECT pg_temp.tr('5 status none', $q$SELECT pg_temp.ins_roster(p_status => 'none')$q$, '23514', 'rosters_status_check');
SELECT pg_temp.tr('6 revision 0', $q$SELECT pg_temp.ins_roster(p_revision => 0)$q$, '23514', 'rosters_revision_check');
SELECT pg_temp.tr('6 revision -1', $q$SELECT pg_temp.ins_roster(p_revision => -1)$q$, '23514', 'rosters_revision_check');
SELECT pg_temp.tr('6 revision 1', $q$SELECT pg_temp.ins_roster(p_revision => 1)$q$);
SELECT pg_temp.tr('7 month '||m, format($q$SELECT pg_temp.ins_roster(p_month => %L)$q$, m), '23514', 'rosters_month_check')
  FROM unnest(ARRAY['2026-10-15','1999-12-01','2100-01-01','2026-12-31']) m;
SELECT pg_temp.tr('7 month '||m, format($q$SELECT pg_temp.ins_roster(p_month => %L)$q$, m))
  FROM unnest(ARRAY['2026-10-01','2000-01-01','2099-12-01']) m;
SELECT pg_temp.tr('8 published with no published_at', $q$SELECT pg_temp.ins_roster(p_status => 'published')$q$, '23514', 'rosters_published_check');
SELECT pg_temp.tr('8 draft with a published_at', $q$SELECT pg_temp.ins_roster(p_published => now())$q$, '23514', 'rosters_published_check');
SELECT pg_temp.tr('8 published with a published_at', $q$SELECT pg_temp.ins_roster(p_status => 'published', p_published => now())$q$);
SELECT pg_temp.tr('9 NULL status', $q$SELECT pg_temp.ins_roster(p_status => NULL)$q$, '23502');
SELECT pg_temp.tr('9 NULL month', $q$SELECT pg_temp.ins_roster(p_month => NULL)$q$, '23502');
SELECT pg_temp.tr('9 NULL unit_id', $q$SELECT pg_temp.ins_roster(p_unit => NULL)$q$, '23502');
SELECT pg_temp.tr('9 NULL revision', $q$SELECT pg_temp.ins_roster(p_revision => NULL)$q$, '23502');
SELECT pg_temp.tr('10 shift_date the day before the month', $q$SELECT pg_temp.ins_shift(p_date => '2026-10-31')$q$, '23514', 'shifts_date_in_month');
SELECT pg_temp.tr('10 shift_date the first of the next month', $q$SELECT pg_temp.ins_shift(p_date => '2026-12-01')$q$, '23514', 'shifts_date_in_month');
SELECT pg_temp.tr('10 shift_date the first day of the month', $q$SELECT pg_temp.ins_shift(p_date => '2026-11-01', p_start => '2026-11-01 01:00:00+00', p_end => '2026-11-01 09:00:00+00')$q$);
SELECT pg_temp.tr('10 shift_date the last day of the month, ending in the next', $q$SELECT pg_temp.ins_shift(p_date => '2026-11-30', p_type => 'a0150000-0000-4000-8000-000000000053', p_start => '2026-11-30 13:00:00+00', p_end => '2026-12-01 01:00:00+00')$q$);
SELECT pg_temp.tr('11 ends_at = starts_at', $q$SELECT pg_temp.ins_shift(p_end => '2026-11-03 01:00:00+00')$q$, '23514', 'shifts_times_check');
SELECT pg_temp.tr('11 ends_at before starts_at', $q$SELECT pg_temp.ins_shift(p_end => '2026-11-03 00:59:59+00')$q$, '23514', 'shifts_times_check');
SELECT pg_temp.tr('11 a day and a second', $q$SELECT pg_temp.ins_shift(p_end => '2026-11-04 01:00:01+00')$q$, '23514', 'shifts_times_check');
SELECT pg_temp.tr('11 exactly a day', $q$SELECT pg_temp.ins_shift(p_end => '2026-11-04 01:00:00+00')$q$);
SELECT pg_temp.tr('11 one second', $q$SELECT pg_temp.ins_shift(p_end => '2026-11-03 01:00:01+00')$q$);
SELECT pg_temp.tr('12 NULL '||c, format($q$SELECT pg_temp.ins_shift(%s => NULL)$q$, c), '23502')
  FROM unnest(ARRAY['p_date','p_start','p_end','p_type','p_track','p_rank','p_roster','p_unit','p_month']) c;

SELECT '== C keys';
SELECT pg_temp.tr('13 a roster with A''s roster id', $q$SELECT pg_temp.ins_roster(p_id => 'a0150000-0000-4000-8000-000000000061')$q$, '23505', 'rosters_pkey');
SELECT pg_temp.tr('13 a shift with A''s shift id', $q$SELECT pg_temp.ins_shift(p_id => 'a0150000-0000-4000-8000-000000000071')$q$, '23505', 'shifts_pkey');
SELECT pg_temp.ck('13 rosters_pkey is (org_id, id)', $q$(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='rosters'::regclass AND conname='rosters_pkey') = 'PRIMARY KEY (org_id, id)'$q$);
SELECT pg_temp.ck('13 shifts_pkey is (org_id, id)', $q$(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='shifts'::regclass AND conname='shifts_pkey') = 'PRIMARY KEY (org_id, id)'$q$);
SELECT pg_temp.tr('14 a second roster of the ward for 2026-11', $q$SELECT pg_temp.ins_roster(p_unit => 'a0150000-0000-4000-8000-000000000012', p_month => '2026-11-01')$q$, '23505', 'rosters_unit_month_unique');
SELECT pg_temp.tr('14 the ward''s roster for another month', $q$SELECT pg_temp.ins_roster(p_unit => 'a0150000-0000-4000-8000-000000000012', p_month => '2026-12-01')$q$);
SELECT pg_temp.ck('14 A and B both have a roster for 2026-11', $q$(SELECT count(DISTINCT org_id) FROM rosters WHERE month = '2026-11-01' AND org_id IN ('a0150000-0000-4000-8000-000000000001','b0150000-0000-4000-8000-000000000001')) = 2$q$);
SELECT pg_temp.tr('15 B''s roster with A''s roster id', $q$SELECT pg_temp.ins_roster(p_org => 'b0150000-0000-4000-8000-000000000001', p_unit => 'b0150000-0000-4000-8000-000000000011', p_id => 'a0150000-0000-4000-8000-000000000061')$q$);
SELECT pg_temp.tr('15 B''s shift with A''s shift id', $q$SELECT pg_temp.ins_shift(p_org => 'b0150000-0000-4000-8000-000000000001', p_roster => 'b0150000-0000-4000-8000-000000000061', p_unit => 'b0150000-0000-4000-8000-000000000011', p_type => 'b0150000-0000-4000-8000-000000000051', p_track => 'b0150000-0000-4000-8000-000000000021', p_rank => 'b0150000-0000-4000-8000-000000000031', p_holder => 'b0150000-0000-4000-8000-000000000041', p_rholder => 'b0150000-0000-4000-8000-000000000041', p_id => 'a0150000-0000-4000-8000-000000000071')$q$);
SELECT pg_temp.tr('16 two more of Ann''s mornings on 2 November', $q$SELECT pg_temp.ins_shift(p_date => '2026-11-02', p_start => '2026-11-02 01:00:00+00', p_end => '2026-11-02 09:00:00+00'), pg_temp.ins_shift(p_date => '2026-11-02', p_start => '2026-11-02 01:00:00+00', p_end => '2026-11-02 09:00:00+00')$q$);
SELECT pg_temp.ck('16 no exclusion constraint on shifts', $q$NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='shifts'::regclass AND contype='x')$q$);

SELECT '== D foreign keys';
SELECT pg_temp.tr('17 A''s roster for B''s unit', $q$SELECT pg_temp.ins_roster(p_unit => 'b0150000-0000-4000-8000-000000000011')$q$, '23503', 'rosters_unit_fk');
SELECT pg_temp.tr('18 a shift of the ward''s roster at the spare unit', $q$SELECT pg_temp.ins_shift(p_unit => 'a0150000-0000-4000-8000-000000000013')$q$, '23503', 'shifts_roster_fk');
SELECT pg_temp.tr('18 a shift of the ward''s 2026-11 roster in 2026-12', $q$SELECT pg_temp.ins_shift(p_month => '2026-12-01', p_date => '2026-12-03')$q$, '23503', 'shifts_roster_fk');
SELECT pg_temp.tr('18 A''s shift in B''s roster', $q$SELECT pg_temp.ins_shift(p_roster => 'b0150000-0000-4000-8000-000000000061')$q$, '23503', 'shifts_roster_fk');
SELECT pg_temp.tr('18 a shift of an unknown roster', $q$SELECT pg_temp.ins_shift(p_roster => 'a0150000-0000-4000-8000-000000000069')$q$, '23503', 'shifts_roster_fk');
SELECT pg_temp.tr('19 a Medicine type on a Nursing shift', $q$SELECT pg_temp.ins_shift(p_type => 'a0150000-0000-4000-8000-000000000052')$q$, '23503', 'shifts_type_fk');
SELECT pg_temp.tr('19 B''s type on A''s shift', $q$SELECT pg_temp.ins_shift(p_type => 'b0150000-0000-4000-8000-000000000051')$q$, '23503', 'shifts_type_fk');
SELECT pg_temp.tr('20 a Medicine rank on a Nursing shift', $q$SELECT pg_temp.ins_shift(p_rank => 'a0150000-0000-4000-8000-000000000033')$q$, '23503', 'shifts_min_rank_fk');
SELECT pg_temp.tr('20 B''s rank on A''s shift', $q$SELECT pg_temp.ins_shift(p_rank => 'b0150000-0000-4000-8000-000000000031')$q$, '23503', 'shifts_min_rank_fk');
SELECT pg_temp.tr('21 B''s person holds A''s shift', $q$SELECT pg_temp.ins_shift(p_holder => 'b0150000-0000-4000-8000-000000000041')$q$, '23503', 'shifts_holder_fk');
SELECT pg_temp.tr('21 B''s person is rostered on A''s shift', $q$SELECT pg_temp.ins_shift(p_rholder => 'b0150000-0000-4000-8000-000000000041')$q$, '23503', 'shifts_rostered_holder_fk');
SELECT pg_temp.tr('21 no holder and no rostered holder', $q$SELECT pg_temp.ins_shift(p_holder => NULL, p_rholder => NULL)$q$);
SELECT pg_temp.ck('22 shift_types_id_track_unique is UNIQUE (org_id, id, track_id)', $q$(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='shift_types'::regclass AND conname='shift_types_id_track_unique' AND contype='u') = 'UNIQUE (org_id, id, track_id)'$q$);
SELECT pg_temp.info('23 (characterise) a Medicine person holds a Nursing shift', $q$SELECT pg_temp.ins_shift(p_holder => 'a0150000-0000-4000-8000-000000000043', p_rholder => 'a0150000-0000-4000-8000-000000000043')$q$);

SELECT '== E deletes';
SELECT pg_temp.tr('24 delete the spare unit, which has a roster', $q$DELETE FROM units WHERE id = 'a0150000-0000-4000-8000-000000000013'$q$, '23503', 'rosters_unit_fk');
SELECT pg_temp.tr('25 delete the ward''s roster, which has shifts', $q$DELETE FROM rosters WHERE id = 'a0150000-0000-4000-8000-000000000061'$q$, '23503', 'shifts_roster_fk');
SELECT pg_temp.tr('25 delete the spare unit''s empty roster', $q$DELETE FROM rosters WHERE id = 'a0150000-0000-4000-8000-000000000062'$q$);
SELECT pg_temp.tr('26 delete the morning type, which shifts use', $q$DELETE FROM shift_types WHERE id = 'a0150000-0000-4000-8000-000000000051'$q$, '23503', 'shifts_type_fk');
SELECT pg_temp.tr('26 delete the rank only shift 72 uses', $q$DELETE FROM ranks WHERE id = 'a0150000-0000-4000-8000-000000000034'$q$, '23503', 'shifts_min_rank_fk');
SELECT pg_temp.tr('26 delete Dan, who holds shift 73', $q$DELETE FROM persons WHERE id = 'a0150000-0000-4000-8000-000000000044'$q$, '23503', 'shifts_holder_fk|shifts_rostered_holder_fk');
SELECT pg_temp.tr('26 delete Ben, only rostered on shift 74', $q$DELETE FROM persons WHERE id = 'a0150000-0000-4000-8000-000000000042'$q$, '23503', 'shifts_rostered_holder_fk');
SELECT pg_temp.tr('26 delete the Nursing track (records which key fires)', $q$DELETE FROM tracks WHERE id = 'a0150000-0000-4000-8000-000000000021'$q$, '23503');
SELECT pg_temp.tr('27 delete org C, which has a roster (records which key fires)', $q$DELETE FROM orgs WHERE id = 'c0150000-0000-4000-8000-000000000001'$q$, '23503');
SELECT pg_temp.tr('27 delete org C''s roster, then org C still has its unit', $q$DELETE FROM rosters WHERE org_id = 'c0150000-0000-4000-8000-000000000001'$q$);
SELECT pg_temp.tr('28 move the ward''s roster, which has shifts, to the root unit', $q$UPDATE rosters SET unit_id = 'a0150000-0000-4000-8000-000000000011' WHERE id = 'a0150000-0000-4000-8000-000000000061'$q$, '23503', 'shifts_roster_fk');
SELECT pg_temp.tr('28 move the ward''s roster, which has shifts, to 2026-12', $q$UPDATE rosters SET month = '2026-12-01' WHERE id = 'a0150000-0000-4000-8000-000000000061'$q$, '23503', 'shifts_roster_fk');
SELECT pg_temp.tr('28 move the empty roster to 2027-01', $q$UPDATE rosters SET month = '2027-01-01' WHERE id = 'a0150000-0000-4000-8000-000000000062'$q$);
SELECT pg_temp.ck('27 every foreign key of rosters and shifts is NO ACTION on delete and update', $q$NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid IN ('rosters'::regclass, 'shifts'::regclass) AND contype='f' AND (confdeltype <> 'a' OR confupdtype <> 'a')) AND (SELECT count(*) FROM pg_constraint WHERE conrelid IN ('rosters'::regclass, 'shifts'::regclass) AND contype='f') = 8$q$);
SELECT pg_temp.ex('29 shift 71 becomes a vacancy', $q$UPDATE shifts SET holder_id = NULL WHERE id = 'a0150000-0000-4000-8000-000000000071'$q$);
SELECT pg_temp.ck('29 it is still rostered to Ann', $q$(SELECT holder_id IS NULL AND rostered_holder_id = 'a0150000-0000-4000-8000-000000000041' FROM shifts WHERE id = 'a0150000-0000-4000-8000-000000000071')$q$);
UPDATE shifts SET holder_id = 'a0150000-0000-4000-8000-000000000041' WHERE id = 'a0150000-0000-4000-8000-000000000071';

SELECT '== F triggers';
SELECT pg_temp.ck('30 no trigger of its own on rosters or shifts but 0023''s shifts_keep_trades', $q$NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid IN ('rosters'::regclass, 'shifts'::regclass) AND NOT tgisinternal AND tgname <> 'shifts_keep_trades')$q$);
SELECT pg_temp.ck('30 no exclusion constraint on rosters or shifts', $q$NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid IN ('rosters'::regclass, 'shifts'::regclass) AND contype='x')$q$);
SELECT pg_temp.ex('30 publish the empty roster', $q$UPDATE rosters SET status = 'published', published_at = now() WHERE id = 'a0150000-0000-4000-8000-000000000062'$q$);
SELECT pg_temp.info('30 (characterise) a published roster goes back to draft', $q$UPDATE rosters SET status = 'draft', published_at = NULL WHERE id = 'a0150000-0000-4000-8000-000000000062'$q$);
SELECT pg_temp.info('31 (characterise) the empty roster''s id changes', $q$UPDATE rosters SET id = gen_random_uuid() WHERE id = 'a0150000-0000-4000-8000-000000000062'$q$);
SELECT pg_temp.info('31 (characterise) a shift''s id changes', $q$UPDATE shifts SET id = gen_random_uuid() WHERE id = 'a0150000-0000-4000-8000-000000000071'$q$);

SELECT '== G row-level security';
SELECT pg_temp.ck('32 RLS on rosters with one tenant_isolation policy', $q$(SELECT relrowsecurity FROM pg_class WHERE oid='rosters'::regclass) AND (SELECT count(*) FROM pg_policy WHERE polrelid='rosters'::regclass) = 1 AND EXISTS (SELECT 1 FROM pg_policy WHERE polrelid='rosters'::regclass AND polname='tenant_isolation' AND polcmd='*' AND pg_get_expr(polqual, polrelid)='(org_id = current_org_id())' AND pg_get_expr(polwithcheck, polrelid)='(org_id = current_org_id())')$q$);
SELECT pg_temp.ck('32 RLS on shifts with one tenant_isolation policy', $q$(SELECT relrowsecurity FROM pg_class WHERE oid='shifts'::regclass) AND (SELECT count(*) FROM pg_policy WHERE polrelid='shifts'::regclass) = 1 AND EXISTS (SELECT 1 FROM pg_policy WHERE polrelid='shifts'::regclass AND polname='tenant_isolation' AND polcmd='*' AND pg_get_expr(polqual, polrelid)='(org_id = current_org_id())' AND pg_get_expr(polwithcheck, polrelid)='(org_id = current_org_id())')$q$);
SELECT pg_temp.ck('38 RLS is not forced on rosters or shifts', $q$NOT EXISTS (SELECT 1 FROM pg_class WHERE oid IN ('rosters'::regclass, 'shifts'::regclass) AND relforcerowsecurity)$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0150000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('33 A sees only its two rosters', $q$(SELECT count(*) FROM rosters) = 2 AND NOT EXISTS (SELECT 1 FROM rosters WHERE org_id <> 'a0150000-0000-4000-8000-000000000001')$q$);
SELECT pg_temp.ck('33 A sees only its four shifts', $q$(SELECT count(*) FROM shifts) = 4 AND NOT EXISTS (SELECT 1 FROM shifts WHERE org_id <> 'a0150000-0000-4000-8000-000000000001')$q$);
SELECT pg_temp.tr('35 A inserts a roster of B', $q$SELECT pg_temp.ins_roster(p_org => 'b0150000-0000-4000-8000-000000000001', p_unit => 'b0150000-0000-4000-8000-000000000011')$q$, '42501');
SELECT pg_temp.tr('35 A inserts a shift of B', $q$SELECT pg_temp.ins_shift(p_org => 'b0150000-0000-4000-8000-000000000001', p_roster => 'b0150000-0000-4000-8000-000000000061', p_unit => 'b0150000-0000-4000-8000-000000000011', p_type => 'b0150000-0000-4000-8000-000000000051', p_track => 'b0150000-0000-4000-8000-000000000021', p_rank => 'b0150000-0000-4000-8000-000000000031', p_holder => 'b0150000-0000-4000-8000-000000000041', p_rholder => 'b0150000-0000-4000-8000-000000000041')$q$, '42501');
SELECT pg_temp.rows('36 A updates B''s roster', $q$UPDATE rosters SET revision = revision + 1 WHERE org_id = 'b0150000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.rows('36 A updates B''s shift', $q$UPDATE shifts SET holder_id = NULL WHERE id = 'b0150000-0000-4000-8000-000000000071'$q$, 0);
SELECT pg_temp.rows('36 A deletes B''s shift', $q$DELETE FROM shifts WHERE id = 'b0150000-0000-4000-8000-000000000071'$q$, 0);
SELECT pg_temp.rows('36 A deletes B''s roster', $q$DELETE FROM rosters WHERE id = 'b0150000-0000-4000-8000-000000000061'$q$, 0);
SELECT pg_temp.tr('36 A moves its roster to B', $q$UPDATE rosters SET org_id = 'b0150000-0000-4000-8000-000000000001' WHERE id = 'a0150000-0000-4000-8000-000000000062'$q$, '42501');
SELECT pg_temp.tr('36 A moves its shift to B', $q$UPDATE shifts SET org_id = 'b0150000-0000-4000-8000-000000000001' WHERE id = 'a0150000-0000-4000-8000-000000000071'$q$, '42501');
SELECT set_config('app.org_id','b0150000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('33 B sees only its roster', $q$(SELECT count(*) FROM rosters) = 1 AND (SELECT id FROM rosters) = 'b0150000-0000-4000-8000-000000000061'$q$);
SELECT pg_temp.ck('33 B sees only its shift', $q$(SELECT count(*) FROM shifts) = 1 AND (SELECT id FROM shifts) = 'b0150000-0000-4000-8000-000000000071'$q$);
SELECT pg_temp.ck('33 B''s shift A tried to change is untouched', $q$(SELECT holder_id FROM shifts) = 'b0150000-0000-4000-8000-000000000041' AND (SELECT revision FROM rosters) = 1$q$);
SELECT set_config('app.org_id','',true);
SELECT pg_temp.ck('34 an empty scope sees no roster and no shift', $q$(SELECT count(*) FROM rosters) = 0 AND (SELECT count(*) FROM shifts) = 0$q$);
SELECT pg_temp.tr('34 an empty scope inserts no roster', $q$SELECT pg_temp.ins_roster()$q$, '42501|23502');

SELECT '== H privileges';
RESET ROLE;
SELECT pg_temp.ck('39 vein_app '||p||' on '||t, format('has_table_privilege(%L,%L,%L)', 'vein_app', t, p))
  FROM unnest(ARRAY['rosters','shifts']) t, unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE']) p;
SELECT pg_temp.ck('39 vein_app no '||p||' on '||t, format('NOT has_table_privilege(%L,%L,%L)', 'vein_app', t, p))
  FROM unnest(ARRAY['rosters','shifts']) t, unnest(ARRAY['TRUNCATE','REFERENCES','TRIGGER']) p;
SELECT pg_temp.ck('40 vein_app owns neither table', $q$NOT EXISTS (SELECT 1 FROM pg_class WHERE oid IN ('rosters'::regclass, 'shifts'::regclass) AND pg_get_userbyid(relowner) = 'vein_app')$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0150000-0000-4000-8000-000000000001',true);
SELECT pg_temp.tr('40 vein_app disables RLS on '||t, format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', t), '42501') FROM unnest(ARRAY['rosters','shifts']) t;
SELECT pg_temp.tr('40 vein_app drops a constraint', $q$ALTER TABLE shifts DROP CONSTRAINT shifts_times_check$q$, '42501');
SELECT pg_temp.tr('40 vein_app drops '||t, format('DROP TABLE %I', t), '42501') FROM unnest(ARRAY['shifts','rosters']) t;
SELECT pg_temp.tr('40 vein_app truncates '||t, format('TRUNCATE %I', t), '42501') FROM unnest(ARRAY['shifts','rosters']) t;
-- The scope set last stays set until the ROLLBACK; the Go test checks
-- case 37 on the same connection afterwards.
ROLLBACK;
