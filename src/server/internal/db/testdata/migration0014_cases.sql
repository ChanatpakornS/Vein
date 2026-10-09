-- The sql-tester case list for migration 0014 (VEIN-035), sections A to G,
-- run by TestAC07AC58Migration0014Cases as the schema owner in one
-- transaction that ends in ROLLBACK. Each case returns one row: PASS, FAIL
-- or INFO <label>. Labels start with the case number of the list. Fixtures
-- use fixed IDs; nothing is kept.
BEGIN;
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
-- probe inserts a step of org (as the current role, so under RLS when
-- scoped) and undoes the insert, so a case leaves nothing.
CREATE FUNCTION pg_temp.probe(s text, org uuid DEFAULT 'a0140000-0000-4000-8000-000000000001') RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
  BEGIN
    INSERT INTO setup_steps (org_id, step, done_at) VALUES (org, s, now());
    RAISE EXCEPTION USING ERRCODE = 'P0099', MESSAGE = 'undo';
  EXCEPTION WHEN SQLSTATE 'P0099' THEN NULL;
  END;
END $$;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA pg_temp TO PUBLIC;

-- fixtures (owner): orgs A and B; C for the foreign-key cases.
INSERT INTO orgs (id, name) VALUES ('a0140000-0000-4000-8000-000000000001','QA 0014 Org A'),('b0140000-0000-4000-8000-000000000001','QA 0014 Org B'),
 ('c0140000-0000-4000-8000-000000000001','QA 0014 Org C');

SELECT '== A columns, defaults and NOT NULL';
SELECT pg_temp.ck('1 setup_steps has exactly org_id, step, done_at', $q$(SELECT array_agg(attname::text ORDER BY attnum) FROM pg_attribute WHERE attrelid='setup_steps'::regclass AND attnum > 0 AND NOT attisdropped) = ARRAY['org_id','step','done_at']$q$);
SELECT pg_temp.ck('1 setup_steps.'||c||' is NOT NULL', format($q$(SELECT attnotnull FROM pg_attribute WHERE attrelid='setup_steps'::regclass AND attname=%L)$q$, c))
  FROM unnest(ARRAY['org_id','step','done_at']) c;
SELECT pg_temp.ck('1 done_at is timestamptz', $q$(SELECT atttypid FROM pg_attribute WHERE attrelid='setup_steps'::regclass AND attname='done_at') = 'timestamptz'::regtype$q$);
SELECT pg_temp.ck('2 org_id defaults to current_org_id()', $q$(SELECT pg_get_expr(adbin, adrelid) FROM pg_attrdef WHERE adrelid='setup_steps'::regclass AND adnum=(SELECT attnum FROM pg_attribute WHERE attrelid='setup_steps'::regclass AND attname='org_id')) = 'current_org_id()'$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0140000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('2 scoped A inserts without org_id', $q$INSERT INTO setup_steps (step, done_at) VALUES ('tree', now())$q$);
SELECT pg_temp.ck('2 it got org A', $q$(SELECT org_id FROM setup_steps WHERE step='tree') = 'a0140000-0000-4000-8000-000000000001'$q$);
SELECT pg_temp.rows('2 undo A''s tree', $q$DELETE FROM setup_steps WHERE step='tree'$q$, 1);
RESET ROLE;
SELECT set_config('app.org_id','',true);
SELECT pg_temp.ex('3 unscoped owner insert without org_id', $q$INSERT INTO setup_steps (step, done_at) VALUES ('tree', now())$q$, '23502');
SELECT pg_temp.ex('3 explicit NULL org_id', $q$INSERT INTO setup_steps (org_id, step, done_at) VALUES (NULL, 'tree', now())$q$, '23502');
SELECT pg_temp.ck('4 done_at has no default', $q$NOT EXISTS (SELECT 1 FROM pg_attrdef WHERE adrelid='setup_steps'::regclass AND adnum=(SELECT attnum FROM pg_attribute WHERE attrelid='setup_steps'::regclass AND attname='done_at'))$q$);
SELECT pg_temp.ex('4 insert without done_at', $q$INSERT INTO setup_steps (org_id, step) VALUES ('a0140000-0000-4000-8000-000000000001', 'tree')$q$, '23502');
SELECT pg_temp.ex('4 explicit NULL done_at', $q$INSERT INTO setup_steps (org_id, step, done_at) VALUES ('a0140000-0000-4000-8000-000000000001', 'tree', NULL)$q$, '23502');
SELECT pg_temp.ck('5 RLS enabled, not forced, with one tenant_isolation policy', $q$(SELECT relrowsecurity AND NOT relforcerowsecurity FROM pg_class WHERE oid='setup_steps'::regclass) AND (SELECT count(*) FROM pg_policy WHERE polrelid='setup_steps'::regclass) = 1 AND EXISTS (SELECT 1 FROM pg_policy WHERE polrelid='setup_steps'::regclass AND polname='tenant_isolation' AND polcmd='*' AND pg_get_expr(polqual, polrelid)='(org_id = current_org_id())' AND pg_get_expr(polwithcheck, polrelid)='(org_id = current_org_id())')$q$);
SELECT pg_temp.ck('5 vein_app does not bypass RLS', $q$NOT (SELECT rolbypassrls FROM pg_roles WHERE rolname='vein_app')$q$);

SELECT '== B step names';
SELECT pg_temp.ex('6 step '||s, format($q$SELECT pg_temp.probe(%L)$q$, s))
  FROM unnest(ARRAY['tree','tracks','shift_types','people','roles','rules','settings']) s;
SELECT pg_temp.ck('6 the check allows exactly the seven steps', $q$(SELECT count(*) FROM pg_constraint WHERE conrelid='setup_steps'::regclass AND contype='c') = 1$q$);
SELECT pg_temp.ex('7 step bogus', $q$SELECT pg_temp.probe('bogus')$q$, '23514', 'setup_steps_step_check');
SELECT pg_temp.ex('7 step empty', $q$SELECT pg_temp.probe('')$q$, '23514', 'setup_steps_step_check');
SELECT pg_temp.ex('7 step TREE', $q$SELECT pg_temp.probe('TREE')$q$, '23514', 'setup_steps_step_check');
SELECT pg_temp.ex('7 step tree with a trailing space', $q$SELECT pg_temp.probe('tree ')$q$, '23514', 'setup_steps_step_check');
SELECT pg_temp.ex('7 step shift-types', $q$SELECT pg_temp.probe('shift-types')$q$, '23514', 'setup_steps_step_check');
SELECT pg_temp.ex('8 NULL step', $q$SELECT pg_temp.probe(NULL)$q$, '23502');

SELECT '== C keys';
INSERT INTO setup_steps (org_id, step, done_at) VALUES ('a0140000-0000-4000-8000-000000000001','tree','2026-10-08 09:00:00+00');
SELECT pg_temp.ex('9 a second tree of A', $q$INSERT INTO setup_steps (org_id, step, done_at) VALUES ('a0140000-0000-4000-8000-000000000001','tree', now())$q$, '23505', 'setup_steps_pkey');
SELECT pg_temp.ck('9 the primary key is (org_id, step)', $q$(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='setup_steps'::regclass AND contype='p' AND conname='setup_steps_pkey') = 'PRIMARY KEY (org_id, step)'$q$);
SELECT pg_temp.ex('10 B marks the tree A has', $q$INSERT INTO setup_steps (org_id, step, done_at) VALUES ('b0140000-0000-4000-8000-000000000001','tree','2026-10-08 10:00:00+00')$q$);
SELECT pg_temp.rows('11 ON CONFLICT DO NOTHING inserts nothing', $q$INSERT INTO setup_steps (org_id, step, done_at) VALUES ('a0140000-0000-4000-8000-000000000001','tree','2026-10-09 09:00:00+00') ON CONFLICT (org_id, step) DO NOTHING$q$, 0);
SELECT pg_temp.ck('11 A''s tree keeps its first done_at', $q$(SELECT done_at FROM setup_steps WHERE org_id='a0140000-0000-4000-8000-000000000001' AND step='tree') = '2026-10-08 09:00:00+00'::timestamptz$q$);

SELECT '== D foreign keys';
SELECT pg_temp.ex('12 step of an unknown org', $q$SELECT pg_temp.probe('tree', 'd0140000-0000-4000-8000-000000000001')$q$, '23503', 'setup_steps_org_id_fkey');
SELECT pg_temp.ck('13 the foreign key is setup_steps_org_id_fkey to orgs(id)', $q$(SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='setup_steps'::regclass AND contype='f' AND conname='setup_steps_org_id_fkey') = 'FOREIGN KEY (org_id) REFERENCES orgs(id)'$q$);
SELECT pg_temp.ck('13 it is the only foreign key', $q$(SELECT count(*) FROM pg_constraint WHERE conrelid='setup_steps'::regclass AND contype='f') = 1$q$);

SELECT '== E row-level security';
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0140000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('14 A sees only its own step', $q$(SELECT count(*) FROM setup_steps) = 1 AND (SELECT org_id FROM setup_steps) = 'a0140000-0000-4000-8000-000000000001'$q$);
SELECT pg_temp.ex('16 A inserts a step of B', $q$INSERT INTO setup_steps (org_id, step, done_at) VALUES ('b0140000-0000-4000-8000-000000000001','people', now())$q$, '42501');
SELECT pg_temp.rows('17 A updates B''s step', $q$UPDATE setup_steps SET done_at = now() WHERE org_id='b0140000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.rows('17 A deletes B''s step', $q$DELETE FROM setup_steps WHERE org_id='b0140000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.ex('18 A moves its step to B', $q$UPDATE setup_steps SET org_id='b0140000-0000-4000-8000-000000000001'$q$, '42501|23505');
SELECT pg_temp.ex('18 A moves its step to C', $q$UPDATE setup_steps SET org_id='c0140000-0000-4000-8000-000000000001'$q$, '42501');
SELECT pg_temp.ex('7 a bad step as vein_app', $q$UPDATE setup_steps SET step='bogus'$q$, '23514', 'setup_steps_step_check');
SELECT set_config('app.org_id','b0140000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('14 B sees only its own step', $q$(SELECT count(*) FROM setup_steps) = 1 AND (SELECT done_at FROM setup_steps) = '2026-10-08 10:00:00+00'::timestamptz$q$);
SELECT set_config('app.org_id','',true);
SELECT pg_temp.ck('15 an empty scope sees no step', $q$(SELECT count(*) FROM setup_steps) = 0$q$);
SELECT pg_temp.ex('15 an empty scope inserts no step', $q$INSERT INTO setup_steps (org_id, step, done_at) VALUES ('a0140000-0000-4000-8000-000000000001','rules', now())$q$, '42501|23502');
RESET ROLE;
SET LOCAL ROLE vein_app;
SELECT pg_temp.ck('15 an unset scope after a role reset sees no step', $q$coalesce(current_setting('app.org_id', true), '') = '' AND (SELECT count(*) FROM setup_steps) = 0$q$);
RESET ROLE;
SELECT pg_temp.ck('17 B''s step is untouched by A', $q$(SELECT done_at FROM setup_steps WHERE org_id='b0140000-0000-4000-8000-000000000001' AND step='tree') = '2026-10-08 10:00:00+00'::timestamptz$q$);
SELECT pg_temp.ck('18 A''s step is still A''s', $q$EXISTS (SELECT 1 FROM setup_steps WHERE org_id='a0140000-0000-4000-8000-000000000001' AND step='tree')$q$);

SELECT '== F privileges';
SELECT pg_temp.ck('19 vein_app '||p, format('has_table_privilege(%L,%L,%L)', 'vein_app', 'setup_steps', p)) FROM unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE']) p;
SELECT pg_temp.ck('20 vein_app no '||p, format('NOT has_table_privilege(%L,%L,%L)', 'vein_app', 'setup_steps', p)) FROM unnest(ARRAY['TRUNCATE','REFERENCES','TRIGGER']) p;
SELECT pg_temp.ck('20 vein_app is not the owner', $q$pg_get_userbyid((SELECT relowner FROM pg_class WHERE oid='setup_steps'::regclass)) <> 'vein_app'$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0140000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('20 vein_app truncates', $q$TRUNCATE setup_steps$q$, '42501');
SELECT pg_temp.ex('20 vein_app disables row-level security', $q$ALTER TABLE setup_steps DISABLE ROW LEVEL SECURITY$q$, '42501');
SELECT pg_temp.ex('20 vein_app drops the check', $q$ALTER TABLE setup_steps DROP CONSTRAINT setup_steps_step_check$q$, '42501');
SELECT pg_temp.ex('20 vein_app drops the table', $q$DROP TABLE setup_steps$q$, '42501');

SELECT '== G reopen and deleting an organisation';
SELECT pg_temp.rows('21 A reopens its tree', $q$DELETE FROM setup_steps WHERE step='tree'$q$, 1);
SELECT pg_temp.rows('21 A reopens it again', $q$DELETE FROM setup_steps WHERE step='tree'$q$, 0);
RESET ROLE;
SELECT set_config('app.org_id','',true);
SELECT pg_temp.ck('21 B''s tree survived A''s reopen', $q$EXISTS (SELECT 1 FROM setup_steps WHERE org_id='b0140000-0000-4000-8000-000000000001' AND step='tree')$q$);
INSERT INTO setup_steps (org_id, step, done_at) VALUES ('c0140000-0000-4000-8000-000000000001','settings', now());
SELECT pg_temp.ex('22 delete org C, which has a step', $q$DELETE FROM orgs WHERE id='c0140000-0000-4000-8000-000000000001'$q$, '23503', 'setup_steps_org_id_fkey');
SELECT pg_temp.ex('23 delete C''s steps', $q$DELETE FROM setup_steps WHERE org_id='c0140000-0000-4000-8000-000000000001'$q$);
SELECT pg_temp.ex('23 then delete org C', $q$DELETE FROM orgs WHERE id='c0140000-0000-4000-8000-000000000001'$q$);
SELECT pg_temp.ck('23 no foreign key references setup_steps', $q$NOT EXISTS (SELECT 1 FROM pg_constraint WHERE confrelid='setup_steps'::regclass)$q$);
SELECT pg_temp.ck('23 no trigger on setup_steps', $q$NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid='setup_steps'::regclass AND NOT tgisinternal)$q$);
ROLLBACK;
