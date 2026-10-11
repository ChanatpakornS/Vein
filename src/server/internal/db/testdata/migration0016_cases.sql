-- The sql-tester case list for migration 0016 (VEIN-045), sections A to H,
-- run by TestAC14AC58Migration0016Cases as the schema owner in one
-- transaction that ends in ROLLBACK. Each case returns one row: PASS, FAIL
-- or INFO <label>. Labels start with the case number of the list. INFO rows
-- characterise what the schema does today and never fail. Fixtures use
-- fixed IDs; nothing is kept. Roster months are data inside the 2000 to 2099
-- range the schema allows; nothing here compares them with the clock. Every
-- notice made here shares the transaction's now() as created_at.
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
-- infov records the value of an expression; it never fails.
CREATE FUNCTION pg_temp.infov(label text, q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE v text;
BEGIN
  EXECUTE q INTO v;
  RETURN 'INFO ' || label || ': ' || coalesce(v, 'NULL');
EXCEPTION WHEN OTHERS THEN
  RETURN 'INFO ' || label || ': ' || SQLSTATE || ' ' || SQLERRM;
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
-- ins_notice inserts one notice, Ann's, about org A's roster 61, unless told
-- otherwise, as the current role.
CREATE FUNCTION pg_temp.ins_notice(
  p_org uuid DEFAULT 'a0160000-0000-4000-8000-000000000001',
  p_person uuid DEFAULT 'a0160000-0000-4000-8000-000000000041',
  p_kind text DEFAULT 'roster.published',
  p_roster uuid DEFAULT 'a0160000-0000-4000-8000-000000000061',
  p_read timestamptz DEFAULT NULL,
  p_id uuid DEFAULT gen_random_uuid()) RETURNS void
LANGUAGE sql AS $$
  INSERT INTO notifications (id, org_id, person_id, kind, roster_id, read_at)
  VALUES (p_id, p_org, p_person, p_kind, p_roster, p_read)
$$;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA pg_temp TO PUBLIC;

SELECT '== 34 an unset scope, before any fixture';
SET LOCAL ROLE vein_app;
SELECT pg_temp.ck('34 an unset scope sees no notice', $q$coalesce(current_setting('app.org_id', true), '') = '' AND (SELECT count(*) FROM notifications) = 0$q$);
RESET ROLE;

-- fixtures (owner). Org A: root unit 11, track 21, rank 31; Ann 41, Ben 42;
-- roster 61 (2030-01) and 62 (2030-02) of the root unit; notices 71 (Ann,
-- 61, unread) and 72 (Ann, 61, read). Org B: the same shape with a b prefix:
-- Bea 41, roster 61, notice 71.
INSERT INTO orgs (id, name) VALUES
 ('a0160000-0000-4000-8000-000000000001','QA 0016 Org A'),('b0160000-0000-4000-8000-000000000001','QA 0016 Org B');
INSERT INTO units (id, org_id, parent_id, name, is_trading_boundary) VALUES
 ('a0160000-0000-4000-8000-000000000011','a0160000-0000-4000-8000-000000000001',NULL,'Hospital A',true),
 ('b0160000-0000-4000-8000-000000000011','b0160000-0000-4000-8000-000000000001',NULL,'Hospital B',true);
INSERT INTO tracks (id, org_id, name) VALUES
 ('a0160000-0000-4000-8000-000000000021','a0160000-0000-4000-8000-000000000001','Nursing'),
 ('b0160000-0000-4000-8000-000000000021','b0160000-0000-4000-8000-000000000001','Nursing');
INSERT INTO ranks (id, org_id, track_id, name, level) VALUES
 ('a0160000-0000-4000-8000-000000000031','a0160000-0000-4000-8000-000000000001','a0160000-0000-4000-8000-000000000021','RN',1),
 ('b0160000-0000-4000-8000-000000000031','b0160000-0000-4000-8000-000000000001','b0160000-0000-4000-8000-000000000021','RN',1);
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id) VALUES
 ('a0160000-0000-4000-8000-000000000041','a0160000-0000-4000-8000-000000000001','A041','Ann','a0160000-0000-4000-8000-000000000021','a0160000-0000-4000-8000-000000000031'),
 ('a0160000-0000-4000-8000-000000000042','a0160000-0000-4000-8000-000000000001','A042','Ben','a0160000-0000-4000-8000-000000000021','a0160000-0000-4000-8000-000000000031'),
 ('b0160000-0000-4000-8000-000000000041','b0160000-0000-4000-8000-000000000001','B041','Bea','b0160000-0000-4000-8000-000000000021','b0160000-0000-4000-8000-000000000031');
INSERT INTO rosters (id, org_id, unit_id, month) VALUES
 ('a0160000-0000-4000-8000-000000000061','a0160000-0000-4000-8000-000000000001','a0160000-0000-4000-8000-000000000011','2030-01-01'),
 ('a0160000-0000-4000-8000-000000000062','a0160000-0000-4000-8000-000000000001','a0160000-0000-4000-8000-000000000011','2030-02-01'),
 ('b0160000-0000-4000-8000-000000000061','b0160000-0000-4000-8000-000000000001','b0160000-0000-4000-8000-000000000011','2030-01-01');
SELECT pg_temp.ins_notice(p_id => 'a0160000-0000-4000-8000-000000000071');
SELECT pg_temp.ins_notice(p_id => 'a0160000-0000-4000-8000-000000000072', p_read => now());
SELECT pg_temp.ins_notice(p_org => 'b0160000-0000-4000-8000-000000000001', p_person => 'b0160000-0000-4000-8000-000000000041',
  p_roster => 'b0160000-0000-4000-8000-000000000061', p_id => 'b0160000-0000-4000-8000-000000000071');

SELECT '== A defaults';
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0160000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('1 scoped A inserts a notice with person_id, kind and roster_id only', $q$INSERT INTO notifications (person_id, kind, roster_id) VALUES ('a0160000-0000-4000-8000-000000000042', 'roster.published', 'a0160000-0000-4000-8000-000000000062')$q$);
SELECT pg_temp.ck('1 it is org A''s, with an id and created_at, unread', $q$(SELECT org_id = 'a0160000-0000-4000-8000-000000000001' AND id IS NOT NULL AND created_at IS NOT NULL AND read_at IS NULL FROM notifications WHERE person_id = 'a0160000-0000-4000-8000-000000000042')$q$);
SELECT pg_temp.rows('1 undo the notice', $q$DELETE FROM notifications WHERE person_id = 'a0160000-0000-4000-8000-000000000042'$q$, 1);
RESET ROLE;
SELECT set_config('app.org_id','',true);
SELECT pg_temp.tr('2 unscoped owner inserts a notice without org_id', $q$INSERT INTO notifications (person_id, kind, roster_id) VALUES ('a0160000-0000-4000-8000-000000000042', 'roster.published', 'a0160000-0000-4000-8000-000000000061')$q$, '23502');
SET LOCAL ROLE vein_app;
SELECT pg_temp.tr('3 unscoped vein_app inserts a notice without org_id', $q$INSERT INTO notifications (person_id, kind, roster_id) VALUES ('a0160000-0000-4000-8000-000000000042', 'roster.published', 'a0160000-0000-4000-8000-000000000061')$q$, '23502|42501');
RESET ROLE;
SELECT pg_temp.tr('4 a notice of an unknown org (records which key fires)', $q$SELECT pg_temp.ins_notice(p_org => 'd0160000-0000-4000-8000-000000000001')$q$, '23503', 'notifications_org_id_fkey|notifications_person_fk|notifications_roster_fk');
SELECT pg_temp.ck('5 notifications_org_id_fkey is FOREIGN KEY (org_id) REFERENCES orgs(id)', $q$(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='notifications'::regclass AND conname='notifications_org_id_fkey') = 'FOREIGN KEY (org_id) REFERENCES orgs(id)'$q$);
SELECT pg_temp.ck('6 person_id and kind are NOT NULL; roster_id and read_at nullable', $q$(SELECT string_agg(column_name || '=' || is_nullable, ',' ORDER BY column_name) FROM information_schema.columns WHERE table_name = 'notifications' AND column_name IN ('person_id','kind','roster_id','read_at')) = 'kind=NO,person_id=NO,read_at=YES,roster_id=YES'$q$);
SELECT pg_temp.tr('7 NULL person_id', $q$SELECT pg_temp.ins_notice(p_person => NULL)$q$, '23502');
SELECT pg_temp.tr('7 NULL kind', $q$SELECT pg_temp.ins_notice(p_kind => NULL)$q$, '23502');
SELECT pg_temp.ck('8 the fixtures share created_at, one transaction''s now()', $q$(SELECT count(DISTINCT created_at) FROM notifications WHERE org_id = 'a0160000-0000-4000-8000-000000000001') = 1$q$);
SELECT pg_temp.ck('8 notice.List''s order puts Ann''s 72 before 71 when created_at is equal', $q$(SELECT array_agg(id::text) FROM (SELECT n.id FROM notifications n LEFT JOIN rosters r ON r.org_id = n.org_id AND r.id = n.roster_id WHERE n.person_id = 'a0160000-0000-4000-8000-000000000041' ORDER BY n.created_at DESC, n.id DESC LIMIT 50) s) = ARRAY['a0160000-0000-4000-8000-000000000072','a0160000-0000-4000-8000-000000000071']$q$);
SELECT pg_temp.ck('8 Ann has one unread notice', $q$(SELECT count(*) FROM notifications WHERE person_id = 'a0160000-0000-4000-8000-000000000041' AND read_at IS NULL) = 1$q$);
SELECT pg_temp.ck('9 notifications_person is btree (org_id, person_id, created_at DESC, id)', $q$(SELECT pg_get_indexdef('notifications_person'::regclass)) LIKE '% USING btree (org_id, person_id, created_at DESC, id)'$q$);
SELECT pg_temp.ck('9 notifications_roster is btree (org_id, roster_id)', $q$(SELECT pg_get_indexdef('notifications_roster'::regclass)) LIKE '% USING btree (org_id, roster_id)'$q$);
SELECT pg_temp.infov('9 (record) notifications_person', $q$SELECT pg_get_indexdef('notifications_person'::regclass)$q$);
SELECT pg_temp.infov('9 (record) notifications_roster', $q$SELECT pg_get_indexdef('notifications_roster'::regclass)$q$);

SELECT '== B checks';
SELECT pg_temp.tr('10 roster.published with a roster', $q$SELECT pg_temp.ins_notice()$q$);
SELECT pg_temp.tr('11 kind '||quote_literal(k)||' with no roster', format($q$SELECT pg_temp.ins_notice(p_kind => %L, p_roster => NULL)$q$, k), '23514', 'notifications_kind_check')
  FROM unnest(ARRAY['roster.cancelled','Roster.Published','']) k;
SELECT pg_temp.tr('12 roster.published with no roster', $q$SELECT pg_temp.ins_notice(p_roster => NULL)$q$, '23514', 'notifications_roster_check');
SELECT pg_temp.info('13 (characterise) an unknown kind with a roster', $q$SELECT pg_temp.ins_notice(p_kind => 'shift.changed')$q$);
SELECT pg_temp.info('14 (characterise) read_at before created_at', $q$SELECT pg_temp.ins_notice(p_read => now() - interval '1 day')$q$);

SELECT '== C keys';
SELECT pg_temp.tr('15 a notice with A''s notice id', $q$SELECT pg_temp.ins_notice(p_id => 'a0160000-0000-4000-8000-000000000071')$q$, '23505', 'notifications_pkey');
SELECT pg_temp.tr('16 B''s notice with A''s notice id', $q$SELECT pg_temp.ins_notice(p_org => 'b0160000-0000-4000-8000-000000000001', p_person => 'b0160000-0000-4000-8000-000000000041', p_roster => 'b0160000-0000-4000-8000-000000000061', p_id => 'a0160000-0000-4000-8000-000000000071')$q$);
SELECT pg_temp.ck('17 notifications_pkey is (org_id, id)', $q$(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='notifications'::regclass AND conname='notifications_pkey') = 'PRIMARY KEY (org_id, id)'$q$);
SELECT pg_temp.info('18 (characterise) a second notice of Ann about roster 61', $q$SELECT pg_temp.ins_notice()$q$);

SELECT '== D foreign keys';
SELECT pg_temp.tr('19 B''s person in A''s notice', $q$SELECT pg_temp.ins_notice(p_person => 'b0160000-0000-4000-8000-000000000041')$q$, '23503', 'notifications_person_fk');
SELECT pg_temp.tr('20 an unknown person', $q$SELECT pg_temp.ins_notice(p_person => 'a0160000-0000-4000-8000-000000000049')$q$, '23503', 'notifications_person_fk');
SELECT pg_temp.tr('21 B''s roster in A''s notice', $q$SELECT pg_temp.ins_notice(p_roster => 'b0160000-0000-4000-8000-000000000061')$q$, '23503', 'notifications_roster_fk');
SELECT pg_temp.tr('22 an unknown roster', $q$SELECT pg_temp.ins_notice(p_roster => 'a0160000-0000-4000-8000-000000000069')$q$, '23503', 'notifications_roster_fk');
SELECT pg_temp.ck('23 four foreign keys (0019 adds the shift''s), the person and roster keys composite with org_id', $q$(SELECT count(*) FROM pg_constraint WHERE conrelid='notifications'::regclass AND contype='f') = 4 AND (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='notifications'::regclass AND conname='notifications_person_fk') = 'FOREIGN KEY (org_id, person_id) REFERENCES persons(org_id, id)' AND (SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='notifications'::regclass AND conname='notifications_roster_fk') = 'FOREIGN KEY (org_id, roster_id) REFERENCES rosters(org_id, id)'$q$);

SELECT '== E deletes';
SELECT pg_temp.tr('24 delete Ann, who has notices (records; may change if a cascade is added)', $q$DELETE FROM persons WHERE id = 'a0160000-0000-4000-8000-000000000041'$q$, '23503', 'notifications_person_fk');
SELECT pg_temp.tr('25 delete roster 61, which notices name', $q$DELETE FROM rosters WHERE id = 'a0160000-0000-4000-8000-000000000061'$q$, '23503', 'notifications_roster_fk');
SELECT pg_temp.tr('26 delete Ben, who has no notice', $q$DELETE FROM persons WHERE id = 'a0160000-0000-4000-8000-000000000042'$q$);
SELECT pg_temp.tr('26 delete roster 62, which no notice names', $q$DELETE FROM rosters WHERE id = 'a0160000-0000-4000-8000-000000000062'$q$);
SELECT pg_temp.info('27 (characterise) delete org A, which has notices', $q$DELETE FROM orgs WHERE id = 'a0160000-0000-4000-8000-000000000001'$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0160000-0000-4000-8000-000000000001',true);
SELECT pg_temp.rows('28 notice.MarkRead''s UPDATE marks Ann''s unread 71', $q$UPDATE notifications SET read_at = now() WHERE person_id = 'a0160000-0000-4000-8000-000000000041' AND id = ANY (ARRAY['a0160000-0000-4000-8000-000000000071']::uuid[]) AND read_at IS NULL$q$, 1);
SELECT pg_temp.rows('28 the same again marks nothing', $q$UPDATE notifications SET read_at = now() WHERE person_id = 'a0160000-0000-4000-8000-000000000041' AND id = ANY (ARRAY['a0160000-0000-4000-8000-000000000071']::uuid[]) AND read_at IS NULL$q$, 0);
SELECT pg_temp.rows('28 Ben marks Ann''s 72 and 71', $q$UPDATE notifications SET read_at = now() WHERE person_id = 'a0160000-0000-4000-8000-000000000042' AND id = ANY (ARRAY['a0160000-0000-4000-8000-000000000071','a0160000-0000-4000-8000-000000000072']::uuid[]) AND read_at IS NULL$q$, 0);
RESET ROLE;
UPDATE notifications SET read_at = NULL WHERE id = 'a0160000-0000-4000-8000-000000000071';
SELECT pg_temp.ins_notice(p_id => 'a0160000-0000-4000-8000-000000000073');
SET LOCAL ROLE vein_app;
SELECT pg_temp.rows('29 vein_app deletes its own notice 73', $q$DELETE FROM notifications WHERE id = 'a0160000-0000-4000-8000-000000000073'$q$, 1);
RESET ROLE;

SELECT '== F triggers';
SELECT pg_temp.ck('30 no trigger of its own on notifications', $q$NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid = 'notifications'::regclass AND NOT tgisinternal)$q$);
SELECT pg_temp.ck('30 no exclusion constraint on notifications', $q$NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'notifications'::regclass AND contype = 'x')$q$);
SELECT pg_temp.tr('31 change 71''s kind to x', $q$UPDATE notifications SET kind = 'x' WHERE id = 'a0160000-0000-4000-8000-000000000071' AND org_id = 'a0160000-0000-4000-8000-000000000001'$q$, '23514', 'notifications_kind_check');
SELECT pg_temp.tr('31 clear 71''s roster', $q$UPDATE notifications SET roster_id = NULL WHERE id = 'a0160000-0000-4000-8000-000000000071' AND org_id = 'a0160000-0000-4000-8000-000000000001'$q$, '23514', 'notifications_roster_check');
SELECT pg_temp.tr('32 give 71 to B''s person', $q$UPDATE notifications SET person_id = 'b0160000-0000-4000-8000-000000000041' WHERE id = 'a0160000-0000-4000-8000-000000000071' AND org_id = 'a0160000-0000-4000-8000-000000000001'$q$, '23503', 'notifications_person_fk');
SELECT pg_temp.tr('32 point 71 at B''s roster', $q$UPDATE notifications SET roster_id = 'b0160000-0000-4000-8000-000000000061' WHERE id = 'a0160000-0000-4000-8000-000000000071' AND org_id = 'a0160000-0000-4000-8000-000000000001'$q$, '23503', 'notifications_roster_fk');
SELECT pg_temp.info('33 (characterise) 71''s id changes', $q$UPDATE notifications SET id = gen_random_uuid() WHERE id = 'a0160000-0000-4000-8000-000000000071' AND org_id = 'a0160000-0000-4000-8000-000000000001'$q$);

SELECT '== G row-level security';
SELECT pg_temp.ck('35 RLS on notifications with one tenant_isolation policy for every command', $q$(SELECT relrowsecurity FROM pg_class WHERE oid='notifications'::regclass) AND (SELECT count(*) FROM pg_policy WHERE polrelid='notifications'::regclass) = 1 AND EXISTS (SELECT 1 FROM pg_policy WHERE polrelid='notifications'::regclass AND polname='tenant_isolation' AND polcmd='*' AND pg_get_expr(polqual, polrelid)='(org_id = current_org_id())' AND pg_get_expr(polwithcheck, polrelid)='(org_id = current_org_id())')$q$);
SELECT pg_temp.ck('35 RLS is not forced on notifications', $q$NOT (SELECT relforcerowsecurity FROM pg_class WHERE oid='notifications'::regclass)$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0160000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('36 A sees only its two notices', $q$(SELECT count(*) FROM notifications) = 2 AND NOT EXISTS (SELECT 1 FROM notifications WHERE org_id <> 'a0160000-0000-4000-8000-000000000001')$q$);
SELECT pg_temp.tr('37 A inserts a notice of B', $q$SELECT pg_temp.ins_notice(p_org => 'b0160000-0000-4000-8000-000000000001', p_person => 'b0160000-0000-4000-8000-000000000041', p_roster => 'b0160000-0000-4000-8000-000000000061')$q$, '42501');
SELECT pg_temp.rows('38 A marks B''s notice read', $q$UPDATE notifications SET read_at = now() WHERE id = 'b0160000-0000-4000-8000-000000000071'$q$, 0);
SELECT pg_temp.rows('38 A deletes B''s notice', $q$DELETE FROM notifications WHERE id = 'b0160000-0000-4000-8000-000000000071'$q$, 0);
SELECT pg_temp.tr('39 A moves its notice 71 to B', $q$UPDATE notifications SET org_id = 'b0160000-0000-4000-8000-000000000001' WHERE id = 'a0160000-0000-4000-8000-000000000071'$q$, '42501');
SELECT set_config('app.org_id','b0160000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('36 B sees only its notice 71, unread', $q$(SELECT count(*) FROM notifications) = 1 AND (SELECT id FROM notifications) = 'b0160000-0000-4000-8000-000000000071' AND (SELECT read_at IS NULL FROM notifications)$q$);
SELECT set_config('app.org_id','',true);
SELECT pg_temp.ck('40 an empty scope sees no notice', $q$(SELECT count(*) FROM notifications) = 0$q$);
SELECT pg_temp.tr('40 an empty scope inserts no notice', $q$INSERT INTO notifications (person_id, kind, roster_id) VALUES ('a0160000-0000-4000-8000-000000000042', 'roster.published', 'a0160000-0000-4000-8000-000000000061')$q$, '42501|23502');

SELECT '== H privileges';
RESET ROLE;
SELECT pg_temp.ck('41 vein_app '||p||' on notifications', format('has_table_privilege(%L,%L,%L)', 'vein_app', 'notifications', p))
  FROM unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE']) p;
SELECT pg_temp.ck('41 vein_app no '||p||' on notifications', format('NOT has_table_privilege(%L,%L,%L)', 'vein_app', 'notifications', p))
  FROM unnest(ARRAY['TRUNCATE','REFERENCES','TRIGGER']) p;
SELECT pg_temp.ck('41 vein_app does not own notifications', $q$(SELECT pg_get_userbyid(relowner) FROM pg_class WHERE oid = 'notifications'::regclass) <> 'vein_app'$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0160000-0000-4000-8000-000000000001',true);
SELECT pg_temp.tr('42 vein_app disables RLS on notifications', $q$ALTER TABLE notifications DISABLE ROW LEVEL SECURITY$q$, '42501');
SELECT pg_temp.tr('42 vein_app drops a constraint', $q$ALTER TABLE notifications DROP CONSTRAINT notifications_kind_check$q$, '42501');
SELECT pg_temp.tr('42 vein_app truncates notifications', $q$TRUNCATE notifications$q$, '42501');
SELECT pg_temp.tr('42 vein_app drops notifications', $q$DROP TABLE notifications$q$, '42501');
ROLLBACK;
