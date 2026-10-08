-- The sql-tester case list for migration 0009 (VEIN-020), run by
-- TestAC06AC58Migration0009Cases as the schema owner in one transaction that
-- ends in ROLLBACK. Each case returns one row: PASS, FAIL or INFO <label>.
-- Fixtures use fixed IDs; nothing is kept.
BEGIN;
-- helpers (pg_temp, invoker rights); each EXECUTE inside an exception block is a savepoint
CREATE FUNCTION pg_temp.ex(label text, q text, want_state text DEFAULT NULL, want_con text DEFAULT NULL) RETURNS text
LANGUAGE plpgsql AS $$
DECLARE st text; con text; msg text;
BEGIN
  BEGIN
    EXECUTE q;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, msg = MESSAGE_TEXT;
    IF want_state IS NOT NULL AND st = want_state AND (want_con IS NULL OR con = want_con) THEN
      RETURN 'PASS ' || label || ' [' || st || coalesce(' ' || nullif(con,''), '') || ']';
    END IF;
    RETURN 'FAIL ' || label || ': got ' || st || ' ' || coalesce(con,'') || ' ' || msg || '; want ' || coalesce(want_state,'ok') || ' ' || coalesce(want_con,'');
  END;
  IF want_state IS NULL THEN RETURN 'PASS ' || label || ' [ok]'; END IF;
  RETURN 'FAIL ' || label || ': succeeded; want ' || want_state || ' ' || coalesce(want_con,'');
END $$;
-- like ex but the statement must be refused, and the actual outcome is recorded
CREATE FUNCTION pg_temp.rec(label text, q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE st text; con text; msg text;
BEGIN
  BEGIN EXECUTE q;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, msg = MESSAGE_TEXT;
    RETURN 'INFO ' || label || ': ' || st || ' ' || coalesce(con,'') || ' ' || msg;
  END;
  RETURN 'FAIL ' || label || ': succeeded';
END $$;
CREATE FUNCTION pg_temp.ck(label text, cond text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE b boolean;
BEGIN
  EXECUTE 'SELECT (' || cond || ')' INTO b;
  RETURN CASE WHEN b THEN 'PASS ' ELSE 'FAIL ' END || label;
END $$;
CREATE FUNCTION pg_temp.rows(label text, q text, want int) RETURNS text LANGUAGE plpgsql AS $$
DECLARE n int;
BEGIN
  EXECUTE q; GET DIAGNOSTICS n = ROW_COUNT;
  RETURN CASE WHEN n = want THEN 'PASS ' ELSE 'FAIL ' END || label || ' (' || n || ' rows)';
END $$;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA pg_temp TO PUBLIC;

-- fixtures (owner)
INSERT INTO orgs (id, name) VALUES ('a0000000-0000-4000-8000-000000000001','QA Org A'),('b0000000-0000-4000-8000-000000000001','QA Org B');
INSERT INTO units (id, org_id, parent_id, name, is_trading_boundary) VALUES
 ('a0000000-0000-4000-8000-000000000101','a0000000-0000-4000-8000-000000000001',NULL,'Root A',true),
 ('a0000000-0000-4000-8000-000000000102','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000101','A1',false),
 ('a0000000-0000-4000-8000-000000000103','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000101','A2',false),
 ('b0000000-0000-4000-8000-000000000101','b0000000-0000-4000-8000-000000000001',NULL,'Root B',true),
 ('b0000000-0000-4000-8000-000000000102','b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000101','B1',false);
INSERT INTO tracks (id, org_id, name) VALUES ('a0000000-0000-4000-8000-000000000201','a0000000-0000-4000-8000-000000000001','Nursing'),('b0000000-0000-4000-8000-000000000201','b0000000-0000-4000-8000-000000000001','Nursing');
INSERT INTO ranks (id, org_id, track_id, name, level) VALUES ('a0000000-0000-4000-8000-000000000301','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000201','RN',1),('b0000000-0000-4000-8000-000000000301','b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000201','RN',1);
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id) VALUES
 ('a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000001','A001','Person A1','a0000000-0000-4000-8000-000000000201','a0000000-0000-4000-8000-000000000301'),
 ('a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000001','A002','Person A2','a0000000-0000-4000-8000-000000000201','a0000000-0000-4000-8000-000000000301'),
 ('b0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000001','B001','Person B1','b0000000-0000-4000-8000-000000000201','b0000000-0000-4000-8000-000000000301');
INSERT INTO memberships (org_id, person_id, unit_id, is_home) VALUES
 ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000102',true),
 ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000102',true),
 ('b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000102',true);
INSERT INTO roles (id, org_id, name) VALUES
 ('a0000000-0000-4000-8000-000000000501','a0000000-0000-4000-8000-000000000001','Charge Nurse'),
 ('a0000000-0000-4000-8000-000000000502','a0000000-0000-4000-8000-000000000001','Ward Clerk'),
 ('b0000000-0000-4000-8000-000000000501','b0000000-0000-4000-8000-000000000001','Charge Nurse');
INSERT INTO role_permissions (org_id, role_id, permission) VALUES
 ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000501','roster.view'),
 ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000501','roles.manage'),
 ('b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000501','roster.view');
INSERT INTO role_assignments (id, org_id, person_id, unit_id, builtin_role, role_id) VALUES
 ('a0000000-0000-4000-8000-000000000601','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000102','staff',NULL),
 ('a0000000-0000-4000-8000-000000000602','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000102',NULL,'a0000000-0000-4000-8000-000000000501'),
 ('b0000000-0000-4000-8000-000000000601','b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000102','staff',NULL);

SELECT '== 1 Defaults and structure';
SELECT set_config('app.org_id','a0000000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('1.1 insert role with only a name', $q$INSERT INTO roles (id, name) VALUES ('a0000000-0000-4000-8000-000000000511','Only Name')$q$);
SELECT pg_temp.ck('1.1 role org_id A, id set, created_at now', $q$EXISTS (SELECT 1 FROM roles WHERE id='a0000000-0000-4000-8000-000000000511' AND org_id='a0000000-0000-4000-8000-000000000001' AND abs(extract(epoch FROM created_at - now())) < 5)$q$);
SELECT pg_temp.ex('1.1b role without id gets one', $q$INSERT INTO roles (name) VALUES ('No Id Given')$q$);
SELECT pg_temp.ck('1.1b id generated', $q$(SELECT id IS NOT NULL FROM roles WHERE name='No Id Given' AND org_id='a0000000-0000-4000-8000-000000000001')$q$);
SELECT pg_temp.ex('1.2 builtin assignment with defaults', $q$INSERT INTO role_assignments (person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000101','approver')$q$);
SELECT pg_temp.ck('1.2 assignment org A, id/created_at set, role_id NULL', $q$EXISTS (SELECT 1 FROM role_assignments WHERE person_id='a0000000-0000-4000-8000-000000000401' AND unit_id='a0000000-0000-4000-8000-000000000101' AND builtin_role='approver' AND org_id='a0000000-0000-4000-8000-000000000001' AND id IS NOT NULL AND created_at IS NOT NULL AND role_id IS NULL)$q$);
SELECT pg_temp.ex('1.3 role_permissions without org_id', $q$INSERT INTO role_permissions (role_id, permission) VALUES ('a0000000-0000-4000-8000-000000000511','audit.view')$q$);
SELECT pg_temp.ck('1.3 got org A', $q$EXISTS (SELECT 1 FROM role_permissions WHERE role_id='a0000000-0000-4000-8000-000000000511' AND org_id='a0000000-0000-4000-8000-000000000001')$q$);
SELECT pg_temp.ck('1.4 '||t||' RLS on, not forced', format($q$(SELECT relrowsecurity AND NOT relforcerowsecurity FROM pg_class WHERE oid='public.%s'::regclass)$q$, t)) FROM unnest(ARRAY['roles','role_permissions','role_assignments']) t;
SELECT pg_temp.ck('1.4 '||t||' one permissive ALL tenant_isolation, qual/check org_id = current_org_id()', format($q$(SELECT count(*)=1 AND bool_and(policyname='tenant_isolation' AND permissive='PERMISSIVE' AND cmd='ALL' AND roles='{public}' AND qual='(org_id = current_org_id())' AND with_check='(org_id = current_org_id())') FROM pg_policies WHERE schemaname='public' AND tablename='%s')$q$, t)) FROM unnest(ARRAY['roles','role_permissions','role_assignments']) t;
SELECT pg_temp.ck('1.5 index role_assignments_unit (org_id, unit_id)', $q$(SELECT pg_get_indexdef('role_assignments_unit'::regclass) LIKE '%(org_id, unit_id)')$q$);
SELECT pg_temp.ck('1.5 index role_assignments_role (org_id, role_id)', $q$(SELECT pg_get_indexdef('role_assignments_role'::regclass) LIKE '%(org_id, role_id)')$q$);
SELECT pg_temp.ck('1.5 every PK/unique leads with org_id', $q$NOT EXISTS (SELECT 1 FROM pg_index i JOIN pg_attribute a ON a.attrelid=i.indrelid AND a.attnum=i.indkey[0] WHERE i.indrelid IN ('roles'::regclass,'role_permissions'::regclass,'role_assignments'::regclass) AND i.indisunique AND a.attname <> 'org_id')$q$);
SELECT pg_temp.ck('1.6 no non-internal triggers', $q$NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid IN ('roles'::regclass,'role_permissions'::regclass,'role_assignments'::regclass) AND NOT tgisinternal)$q$);

SELECT '== 2 roles';
SELECT pg_temp.ex('2.7 name '||l, format('INSERT INTO roles (org_id, name) VALUES (%L, %L)', 'a0000000-0000-4000-8000-000000000001', v), '23514', 'roles_name_check')
FROM (VALUES ('empty',''),('spaces','   '),('tab/newline',E'\t\n'),('U+200B',U&'\200B'),('U+00A0',U&'\00A0'),('U+00AD',U&'\00AD'),('U+FEFF',U&'\FEFF')) v(l,v);
SELECT pg_temp.ex('2.8 200 ASCII', format('INSERT INTO roles (org_id, name) VALUES (%L, %L)', 'a0000000-0000-4000-8000-000000000001', repeat('a',200)));
SELECT pg_temp.ex('2.8 200 Thai', format('INSERT INTO roles (org_id, name) VALUES (%L, %L)', 'a0000000-0000-4000-8000-000000000001', repeat('ก',200)));
SELECT pg_temp.ex('2.9 201 ASCII', format('INSERT INTO roles (org_id, name) VALUES (%L, %L)', 'a0000000-0000-4000-8000-000000000001', repeat('b',201)), '23514', 'roles_name_length');
SELECT pg_temp.ex('2.9 201 Thai', format('INSERT INTO roles (org_id, name) VALUES (%L, %L)', 'a0000000-0000-4000-8000-000000000001', repeat('ข',201)), '23514', 'roles_name_length');
SELECT pg_temp.ex('2.10 NULL name', $q$INSERT INTO roles (org_id, name) VALUES ('a0000000-0000-4000-8000-000000000001', NULL)$q$, '23502');
SELECT pg_temp.ex('2.11 same name twice in A', $q$INSERT INTO roles (org_id, name) VALUES ('a0000000-0000-4000-8000-000000000001','Charge Nurse')$q$, '23505', 'roles_name_unique');
SELECT pg_temp.ex('2.12 same name in B ok', $q$INSERT INTO roles (org_id, name) VALUES ('b0000000-0000-4000-8000-000000000001','Ward Clerk')$q$);
SELECT pg_temp.ex('2.12 case-different name ok', $q$INSERT INTO roles (org_id, name) VALUES ('a0000000-0000-4000-8000-000000000001','charge nurse')$q$);
SELECT pg_temp.ex('2.13 duplicate (org_id,id)', $q$INSERT INTO roles (id, org_id, name) VALUES ('a0000000-0000-4000-8000-000000000501','a0000000-0000-4000-8000-000000000001','Dup Id')$q$, '23505', 'roles_pkey');
SELECT pg_temp.ex('2.14 same id in B ok', $q$INSERT INTO roles (id, org_id, name) VALUES ('a0000000-0000-4000-8000-000000000501','b0000000-0000-4000-8000-000000000001','Shared Id')$q$);
SELECT pg_temp.ex('2.15 rename A2 to A1 name', $q$UPDATE roles SET name='Charge Nurse' WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000502'$q$, '23505', 'roles_name_unique');
SELECT pg_temp.ex('2.15 rename to fresh name ok', $q$UPDATE roles SET name='Ward Clerk II' WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000502'$q$);
SELECT pg_temp.ex('2.16 unknown org', $q$INSERT INTO roles (org_id, name) VALUES ('c0000000-0000-4000-8000-000000000001','Nowhere')$q$, '23503', 'roles_org_id_fkey');

SELECT '== 3 role_permissions';
SELECT pg_temp.ex('3.17 '||v, format('INSERT INTO role_permissions (org_id, role_id, permission) VALUES (%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000502', v))
FROM unnest(ARRAY['roster.view','roles.manage','a.b_c']) v;
SELECT pg_temp.ex('3.18 '||quote_literal(v), format('INSERT INTO role_permissions (org_id, role_id, permission) VALUES (%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000502', v), '23514', 'role_permissions_permission_format')
FROM unnest(ARRAY['Roster.view','roster','roster.','.view','roster.view.x','roster.view2','roster-x.view',E'roster.view\n','',' roster.view']) v;
SELECT pg_temp.ex('3.19 NULL permission', $q$INSERT INTO role_permissions (org_id, role_id, permission) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000502',NULL)$q$, '23502');
SELECT pg_temp.ex('3.20 duplicate permission', $q$INSERT INTO role_permissions (org_id, role_id, permission) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000501','roster.view')$q$, '23505', 'role_permissions_pkey');
SELECT pg_temp.ex('3.20 same permission on another role ok', $q$INSERT INTO role_permissions (org_id, role_id, permission) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000511','roster.view')$q$);
SELECT pg_temp.ex('3.21 unknown role', $q$INSERT INTO role_permissions (org_id, role_id, permission) VALUES ('a0000000-0000-4000-8000-000000000001','c0000000-0000-4000-8000-000000000501','roster.view')$q$, '23503', 'role_permissions_role_fk');
SELECT pg_temp.ex('3.22 A row pointing at role B1', $q$INSERT INTO role_permissions (org_id, role_id, permission) VALUES ('a0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000501','audit.view')$q$, '23503', 'role_permissions_role_fk');
SELECT pg_temp.ex('3.23 update roles.id with permissions', $q$UPDATE roles SET id='a0000000-0000-4000-8000-000000000599' WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000511'$q$, '23503');

SELECT '== 4 role_assignments checks';
SELECT pg_temp.ex('4.24 neither builtin nor role', $q$INSERT INTO role_assignments (org_id, person_id, unit_id) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000103')$q$, '23514', 'role_assignments_one_role');
SELECT pg_temp.ex('4.25 both', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role, role_id) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000103','staff','a0000000-0000-4000-8000-000000000501')$q$, '23514', 'role_assignments_one_role');
SELECT pg_temp.ex('4.26 builtin '||v, format('INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES (%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000103', v))
FROM unnest(ARRAY['staff','approver','rule_override','roster_manager','org_admin']) v;
SELECT pg_temp.ex('4.27 builtin '||quote_literal(v), format('INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES (%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000101', v), '23514', 'role_assignments_builtin_role_check')
FROM unnest(ARRAY['admin','Staff','']) v;
SELECT pg_temp.ex('4.28 custom role assignment', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, role_id) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000103','a0000000-0000-4000-8000-000000000501')$q$);
SELECT pg_temp.ex('4.29 NULL person_id', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000001',NULL,'a0000000-0000-4000-8000-000000000103','staff')$q$, '23502');
SELECT pg_temp.ex('4.29 NULL unit_id', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402',NULL,'staff')$q$, '23502');
SELECT pg_temp.ex('4.30 update to both', $q$UPDATE role_assignments SET role_id='a0000000-0000-4000-8000-000000000501' WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000601'$q$, '23514', 'role_assignments_one_role');
SELECT pg_temp.ex('4.30 builtin to custom in one update', $q$UPDATE role_assignments SET builtin_role=NULL, role_id='a0000000-0000-4000-8000-000000000502' WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000601'$q$);
SELECT pg_temp.ex('4.30 restore', $q$UPDATE role_assignments SET builtin_role='staff', role_id=NULL WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000601'$q$);

SELECT '== 5 uniqueness';
SELECT pg_temp.ex('5.31 same person/unit/builtin twice', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000102','staff')$q$, '23505', 'role_assignments_builtin_unique');
SELECT pg_temp.ex('5.32 same person/unit/custom twice', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, role_id) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000102','a0000000-0000-4000-8000-000000000501')$q$, '23505', 'role_assignments_custom_unique');
SELECT pg_temp.ex('5.33 differs in person', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000102','staff')$q$);
SELECT pg_temp.ex('5.33 differs in unit', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000103','staff')$q$);
SELECT pg_temp.ex('5.33 differs in builtin', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000102','roster_manager')$q$);
SELECT pg_temp.ex('5.33 differs in custom role', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, role_id) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000102','a0000000-0000-4000-8000-000000000502')$q$);
SELECT pg_temp.ex('5.33 same person/unit, builtin and custom', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, role_id) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000102','a0000000-0000-4000-8000-000000000501')$q$);
SELECT pg_temp.ex('5.34 duplicate (org_id,id)', $q$INSERT INTO role_assignments (id, org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000601','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000101','approver')$q$, '23505', 'role_assignments_pkey');
SELECT pg_temp.ex('5.34 same id in B ok', $q$INSERT INTO role_assignments (id, org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000601','b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000101','approver')$q$);

SELECT '== 6 composite FKs';
SELECT pg_temp.ex('6.35 unknown person', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000001','c0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000102','staff')$q$, '23503', 'role_assignments_person_fk');
SELECT pg_temp.ex('6.36 person B1 in A', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000102','staff')$q$, '23503', 'role_assignments_person_fk');
SELECT pg_temp.ex('6.37 unknown unit', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','c0000000-0000-4000-8000-000000000102','staff')$q$, '23503', 'role_assignments_unit_fk');
SELECT pg_temp.ex('6.37 unit B1', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000102','staff')$q$, '23503', 'role_assignments_unit_fk');
SELECT pg_temp.ex('6.38 unknown role', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, role_id) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000103','c0000000-0000-4000-8000-000000000501')$q$, '23503', 'role_assignments_role_fk');
SELECT pg_temp.ex('6.38 role B1', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, role_id) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000103','b0000000-0000-4000-8000-000000000501')$q$, '23503', 'role_assignments_role_fk');
SELECT pg_temp.ex('6.39 builtin with role_id NULL', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role, role_id) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000103','approver',NULL)$q$);
SELECT pg_temp.ex('6.40 update person to B1', $q$UPDATE role_assignments SET person_id='b0000000-0000-4000-8000-000000000401' WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000601'$q$, '23503', 'role_assignments_person_fk');
SELECT pg_temp.ex('6.40 update unit to B1', $q$UPDATE role_assignments SET unit_id='b0000000-0000-4000-8000-000000000102' WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000601'$q$, '23503', 'role_assignments_unit_fk');
SELECT pg_temp.ex('6.40 update role to B1', $q$UPDATE role_assignments SET role_id='b0000000-0000-4000-8000-000000000501' WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000602'$q$, '23503', 'role_assignments_role_fk');

SELECT '== 7 RLS as vein_app';
SELECT set_config('app.org_id','',true);
SET LOCAL ROLE vein_app;
SELECT pg_temp.ck('7.41 unscoped: 0 rows on '||t, format('(SELECT count(*)=0 FROM %I)', t)) FROM unnest(ARRAY['roles','role_permissions','role_assignments']) t;
SELECT pg_temp.rec('7.43 unscoped insert into roles (record)', $q$INSERT INTO roles (name) VALUES ('Unscoped')$q$);
SELECT pg_temp.rec('7.43 unscoped insert into role_assignments (record)', $q$INSERT INTO role_assignments (person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000101','staff')$q$);
SELECT pg_temp.rec('7.43 unscoped insert into roles with explicit org A (record)', $q$INSERT INTO roles (org_id, name) VALUES ('a0000000-0000-4000-8000-000000000001','Unscoped')$q$);
SELECT set_config('app.org_id','a0000000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('7.42 scoped A sees only A on '||t, format($f$(SELECT count(*)>0 AND bool_and(org_id='a0000000-0000-4000-8000-000000000001') FROM %I)$f$, t)) FROM unnest(ARRAY['roles','role_permissions','role_assignments']) t;
SELECT pg_temp.ex('7.44 scoped A insert role org B', $q$INSERT INTO roles (org_id, name) VALUES ('b0000000-0000-4000-8000-000000000001','Sneaky')$q$, '42501');
SELECT pg_temp.ex('7.44 scoped A insert role_permission org B', $q$INSERT INTO role_permissions (org_id, role_id, permission) VALUES ('b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000501','audit.view')$q$, '42501');
SELECT pg_temp.ex('7.44 scoped A insert assignment org B', $q$INSERT INTO role_assignments (org_id, person_id, unit_id, builtin_role) VALUES ('b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000101','org_admin')$q$, '42501');
SELECT pg_temp.rows('7.45 update B roles', $q$UPDATE roles SET name='Hacked' WHERE org_id='b0000000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.rows('7.45 delete B role_permissions', $q$DELETE FROM role_permissions WHERE org_id='b0000000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.rows('7.45 update B assignments', $q$UPDATE role_assignments SET builtin_role='org_admin' WHERE org_id='b0000000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.rows('7.45 delete B assignments', $q$DELETE FROM role_assignments WHERE org_id='b0000000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.rows('7.45 delete B roles', $q$DELETE FROM roles WHERE org_id='b0000000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.ex('7.46 update A role to org B', $q$UPDATE roles SET org_id='b0000000-0000-4000-8000-000000000001' WHERE id='a0000000-0000-4000-8000-000000000502'$q$, '42501');
SELECT pg_temp.ex('7.46 update A assignment to org B', $q$UPDATE role_assignments SET org_id='b0000000-0000-4000-8000-000000000001' WHERE id='a0000000-0000-4000-8000-000000000602'$q$, '42501');
SELECT pg_temp.ex('7.46 update A role_permission to org B', $q$UPDATE role_permissions SET org_id='b0000000-0000-4000-8000-000000000001' WHERE role_id='a0000000-0000-4000-8000-000000000501'$q$, '42501');
SELECT pg_temp.ex('7.47 A row referencing B person', $q$INSERT INTO role_assignments (person_id, unit_id, builtin_role) VALUES ('b0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000101','staff')$q$, '23503', 'role_assignments_person_fk');
SELECT pg_temp.ex('7.47 A row referencing B unit', $q$INSERT INTO role_assignments (person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000101','staff')$q$, '23503', 'role_assignments_unit_fk');
SELECT pg_temp.ex('7.47 A row referencing B role', $q$INSERT INTO role_assignments (person_id, unit_id, role_id) VALUES ('a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000101','b0000000-0000-4000-8000-000000000501')$q$, '23503', 'role_assignments_role_fk');
SELECT pg_temp.ex('7.47 A permission on B role', $q$INSERT INTO role_permissions (role_id, permission) VALUES ('b0000000-0000-4000-8000-000000000501','audit.view')$q$, '23503', 'role_permissions_role_fk');
SELECT set_config('app.org_id','b0000000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('7.42 scoped B sees only B on '||t, format($f$(SELECT count(*)>0 AND bool_and(org_id='b0000000-0000-4000-8000-000000000001') FROM %I)$f$, t)) FROM unnest(ARRAY['roles','role_permissions','role_assignments']) t;
SELECT pg_temp.ck('7.45 B unchanged', $q$(SELECT count(*) FROM roles WHERE name='Charge Nurse')=1 AND (SELECT count(*) FROM role_permissions)=1 AND NOT EXISTS (SELECT 1 FROM role_assignments WHERE builtin_role='org_admin')$q$);
RESET ROLE;
SELECT pg_temp.ck('7.48 owner sees both orgs', $q$(SELECT count(DISTINCT org_id)=2 FROM roles WHERE org_id IN ('a0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000001')) AND (SELECT count(DISTINCT org_id)=2 FROM role_permissions WHERE org_id IN ('a0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000001')) AND (SELECT count(DISTINCT org_id)=2 FROM role_assignments WHERE org_id IN ('a0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000001'))$q$);

SELECT '== 8 privileges';
SELECT pg_temp.ck('8.49 vein_app '||p||' on '||t, format('has_table_privilege(%L,%L,%L)', 'vein_app', t, p)) FROM unnest(ARRAY['roles','role_permissions','role_assignments']) t, unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE']) p;
SELECT pg_temp.ck('8.50 vein_app no '||p||' on '||t, format('NOT has_table_privilege(%L,%L,%L)', 'vein_app', t, p)) FROM unnest(ARRAY['roles','role_permissions','role_assignments']) t, unnest(ARRAY['TRUNCATE','REFERENCES','TRIGGER']) p;
SELECT 'INFO 8.50 server_version_num '||current_setting('server_version_num')||' (MAINTAIN n/a before 17)';
SET LOCAL ROLE vein_app;
SELECT pg_temp.ex('8.51 TRUNCATE '||t, format('TRUNCATE %I CASCADE', t), '42501') FROM unnest(ARRAY['roles','role_permissions','role_assignments']) t;
SELECT pg_temp.ex('8.51 ALTER '||t, format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', t), '42501') FROM unnest(ARRAY['roles','role_permissions','role_assignments']) t;
SELECT pg_temp.ex('8.51 DROP '||t, format('DROP TABLE %I CASCADE', t), '42501') FROM unnest(ARRAY['roles','role_permissions','role_assignments']) t;
RESET ROLE;

SELECT '== 9 deletes and cascades';
SELECT pg_temp.ex('9.52 delete role A1 while assigned', $q$DELETE FROM roles WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000501'$q$, '23503', 'role_assignments_role_fk');
SELECT pg_temp.ex('9.53 delete assignments of role A1', $q$DELETE FROM role_assignments WHERE org_id='a0000000-0000-4000-8000-000000000001' AND role_id='a0000000-0000-4000-8000-000000000501'$q$);
SELECT pg_temp.ex('9.53 then delete role A1', $q$DELETE FROM roles WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000501'$q$);
SELECT pg_temp.ck('9.53 its permissions cascaded, others stay', $q$NOT EXISTS (SELECT 1 FROM role_permissions WHERE org_id='a0000000-0000-4000-8000-000000000001' AND role_id='a0000000-0000-4000-8000-000000000501') AND EXISTS (SELECT 1 FROM role_permissions WHERE org_id='a0000000-0000-4000-8000-000000000001' AND role_id='a0000000-0000-4000-8000-000000000502') AND EXISTS (SELECT 1 FROM role_permissions WHERE org_id='b0000000-0000-4000-8000-000000000001')$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0000000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('9.54 vein_app clear assignments of role A2', $q$DELETE FROM role_assignments WHERE role_id='a0000000-0000-4000-8000-000000000502'$q$);
SELECT pg_temp.rows('9.54 vein_app delete role A2 with permissions', $q$DELETE FROM roles WHERE id='a0000000-0000-4000-8000-000000000502'$q$, 1);
SELECT pg_temp.ck('9.54 its permissions cascaded', $q$NOT EXISTS (SELECT 1 FROM role_permissions WHERE role_id='a0000000-0000-4000-8000-000000000502')$q$);
RESET ROLE;
SELECT pg_temp.ck('9.54 B untouched', $q$(SELECT count(*) FROM roles WHERE org_id='b0000000-0000-4000-8000-000000000001')>=1 AND EXISTS (SELECT 1 FROM role_permissions WHERE org_id='b0000000-0000-4000-8000-000000000001' AND role_id='b0000000-0000-4000-8000-000000000501')$q$);
SELECT pg_temp.ex('9.55 delete person A1', $q$DELETE FROM persons WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000401'$q$);
SELECT pg_temp.ck('9.55 assignments and memberships cascaded', $q$NOT EXISTS (SELECT 1 FROM role_assignments WHERE person_id='a0000000-0000-4000-8000-000000000401') AND NOT EXISTS (SELECT 1 FROM memberships WHERE person_id='a0000000-0000-4000-8000-000000000401')$q$);
SELECT pg_temp.ex('9.56 setup assignment at leaf A2', $q$INSERT INTO role_assignments (id, org_id, person_id, unit_id, builtin_role) VALUES ('a0000000-0000-4000-8000-000000000699','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000103','roster_manager') ON CONFLICT DO NOTHING$q$);
SELECT pg_temp.ex('9.56 delete leaf unit A2 (assignments there)', $q$DELETE FROM units WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000103'$q$, '23503', 'role_assignments_unit_fk');
SELECT pg_temp.ex('9.56 remove its assignments', $q$DELETE FROM role_assignments WHERE org_id='a0000000-0000-4000-8000-000000000001' AND unit_id='a0000000-0000-4000-8000-000000000103'$q$);
SELECT pg_temp.ex('9.56 then delete leaf A2', $q$DELETE FROM units WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000103'$q$);
SELECT pg_temp.ex('9.57 delete root unit', $q$DELETE FROM units WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000101'$q$, '23514', 'units_keep_root');
SELECT pg_temp.ex('9.58 delete org A', $q$DELETE FROM orgs WHERE id='a0000000-0000-4000-8000-000000000001'$q$, '23503');
SELECT pg_temp.ex('9.59 update persons.id', $q$UPDATE persons SET id='a0000000-0000-4000-8000-000000000499' WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000402'$q$, '23514', 'persons_id_immutable');
SELECT pg_temp.ex('9.59 update units.id', $q$UPDATE units SET id='a0000000-0000-4000-8000-000000000199' WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000102'$q$, '23514', 'units_id_immutable');
SELECT pg_temp.ex('9.60 deactivate person A2', $q$UPDATE persons SET active=false WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000402'$q$);
SELECT pg_temp.ck('9.60 assignments kept', $q$EXISTS (SELECT 1 FROM role_assignments WHERE person_id='a0000000-0000-4000-8000-000000000402')$q$);
ROLLBACK;
