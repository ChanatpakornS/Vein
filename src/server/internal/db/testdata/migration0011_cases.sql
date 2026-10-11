-- The sql-tester case list for migration 0011 (VEIN-028), sections A to D,
-- F and G, run by TestAC05AC58Migration0011Cases as the schema owner in one
-- transaction that ends in ROLLBACK. Each case returns one row: PASS, FAIL
-- or INFO <label>. Labels start with the case number of the list. Section E
-- (a database migrated only to 0010) is TestAC05Migration0011OnA0010Database.
-- Fixtures use fixed IDs; nothing is kept. Persons have no home unit: the
-- deferred home check runs only at COMMIT, which never comes.
BEGIN;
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
-- keyof inserts staff ID s into org C, returns its staff_id_key, and undoes
-- the insert.
CREATE FUNCTION pg_temp.keyof(s text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE k text; msg text;
BEGIN
  BEGIN
    INSERT INTO persons (org_id, staff_id, name, track_id, rank_id)
      VALUES ('c0110000-0000-4000-8000-000000000001', s, 'Key probe', 'c0110000-0000-4000-8000-000000000201', 'c0110000-0000-4000-8000-000000000301')
      RETURNING staff_id_key INTO k;
    RAISE EXCEPTION USING ERRCODE = 'P0099', MESSAGE = coalesce(k, '<null>');
  EXCEPTION WHEN SQLSTATE 'P0099' THEN
    GET STACKED DIAGNOSTICS msg = MESSAGE_TEXT;
  END;
  RETURN msg;
END $$;
CREATE FUNCTION pg_temp.key(label text, s text, want text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE got text;
BEGIN
  got := pg_temp.keyof(s);
  RETURN CASE WHEN got = want THEN 'PASS ' ELSE 'FAIL ' END || label || ' (' || s || ' -> ' || got || ', want ' || want || ')';
EXCEPTION WHEN OTHERS THEN
  RETURN 'FAIL ' || label || ': ' || SQLSTATE || ' ' || SQLERRM;
END $$;
-- detail runs q, which must fail with 23505, and checks that the error's
-- message and detail do not contain absent.
CREATE FUNCTION pg_temp.detail(label text, q text, absent text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE st text; msg text; det text;
BEGIN
  BEGIN EXECUTE q;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, msg = MESSAGE_TEXT, det = PG_EXCEPTION_DETAIL;
    IF st = '23505' AND position(absent IN coalesce(msg,'') || coalesce(det,'')) = 0 THEN
      RETURN 'PASS ' || label || ' [' || coalesce(det,'') || ']';
    END IF;
    RETURN 'FAIL ' || label || ': ' || st || ' ' || msg || ' / ' || coalesce(det,'');
  END;
  RETURN 'FAIL ' || label || ': succeeded';
END $$;
-- uses_index runs EXPLAIN on q and checks the plan names index idx.
CREATE FUNCTION pg_temp.uses_index(label text, q text, idx text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE line text; plan text := '';
BEGIN
  FOR line IN EXECUTE 'EXPLAIN ' || q LOOP plan := plan || line || ' | '; END LOOP;
  RETURN CASE WHEN position(idx IN plan) > 0 THEN 'PASS ' ELSE 'FAIL ' END || label || ' [' || plan || ']';
END $$;
GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA pg_temp TO PUBLIC;

-- fixtures (owner)
INSERT INTO orgs (id, name) VALUES ('a0110000-0000-4000-8000-000000000001','QA 0011 Org A'),('b0110000-0000-4000-8000-000000000001','QA 0011 Org B'),('c0110000-0000-4000-8000-000000000001','QA 0011 Org C');
INSERT INTO tracks (id, org_id, name) VALUES
 ('a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000001','Nursing'),
 ('b0110000-0000-4000-8000-000000000201','b0110000-0000-4000-8000-000000000001','Nursing'),
 ('c0110000-0000-4000-8000-000000000201','c0110000-0000-4000-8000-000000000001','Nursing');
INSERT INTO ranks (id, org_id, track_id, name, level) VALUES
 ('a0110000-0000-4000-8000-000000000301','a0110000-0000-4000-8000-000000000001','a0110000-0000-4000-8000-000000000201','RN',1),
 ('b0110000-0000-4000-8000-000000000301','b0110000-0000-4000-8000-000000000001','b0110000-0000-4000-8000-000000000201','RN',1),
 ('c0110000-0000-4000-8000-000000000301','c0110000-0000-4000-8000-000000000001','c0110000-0000-4000-8000-000000000201','RN',1);
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id) VALUES
 ('a0110000-0000-4000-8000-000000000401','a0110000-0000-4000-8000-000000000001','N001','Person A1','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301'),
 ('a0110000-0000-4000-8000-000000000402','a0110000-0000-4000-8000-000000000001','P002','Person A2','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301'),
 ('b0110000-0000-4000-8000-000000000401','b0110000-0000-4000-8000-000000000001','BONLY1','Person B1','b0110000-0000-4000-8000-000000000201','b0110000-0000-4000-8000-000000000301');

SELECT '== A generated values';
SELECT pg_temp.key('1 N001 keys as n001', 'N001', 'n001');
SELECT pg_temp.key('1 n001 keys as n001', 'n001', 'n001');
SELECT pg_temp.key('2 AbC-Z9 keys as abc-z9', 'AbC-Z9', 'abc-z9');
SELECT pg_temp.key('3 N001-x_9 keys as n001-x_9', 'N001-x_9', 'n001-x_9');
SELECT pg_temp.key('4 Thai is unchanged', 'สมชาย01', 'สมชาย01');
SELECT pg_temp.ex('5 insert é1 in A', $q$INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ('a0110000-0000-4000-8000-000000000001','é1','E small','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301')$q$);
SELECT pg_temp.ex('5/14 insert É1 beside é1 in A', $q$INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ('a0110000-0000-4000-8000-000000000001','É1','E capital','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301')$q$);
SELECT pg_temp.ck('5 é1 and É1 keep their case and their keys differ', $q$(SELECT staff_id_key FROM persons WHERE org_id='a0110000-0000-4000-8000-000000000001' AND name='E small') = 'é1' AND (SELECT staff_id_key FROM persons WHERE org_id='a0110000-0000-4000-8000-000000000001' AND name='E capital') = 'É1' AND (SELECT staff_id FROM persons WHERE org_id='a0110000-0000-4000-8000-000000000001' AND name='E capital') = 'É1'$q$);
SELECT pg_temp.key('6 ครูABC keys as ครูabc', 'ครูABC', 'ครูabc');
SELECT pg_temp.key('7 İ1 is unchanged', 'İ1', 'İ1');
SELECT pg_temp.ex('8 leading space', $q$SELECT pg_temp.keyof(' N1')$q$, '23514', 'persons_staff_id_one_word');
SELECT pg_temp.ex('8 trailing space', $q$SELECT pg_temp.keyof('N1 ')$q$, '23514', 'persons_staff_id_one_word');
SELECT pg_temp.ex('8 leading tab', $q$SELECT pg_temp.keyof(E'\tN1')$q$, '23514', 'persons_staff_id_one_word');
SELECT pg_temp.ex('8 trailing tab', $q$SELECT pg_temp.keyof(E'N1\t')$q$, '23514', 'persons_staff_id_one_word');
SELECT pg_temp.key('9 64 characters are kept and keyed', repeat('A', 64), repeat('a', 64));
SELECT pg_temp.ex('9 65 characters', $q$SELECT pg_temp.keyof(repeat('A', 65))$q$, '23514', 'persons_staff_id_length');
SELECT pg_temp.ex('10 NULL staff ID', $q$SELECT pg_temp.keyof(NULL)$q$, '23502');
SELECT pg_temp.ck('11 staff_id_key is stored generated as lower(staff_id COLLATE "C")', $q$EXISTS (SELECT 1 FROM pg_attribute a JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum WHERE a.attrelid = 'persons'::regclass AND a.attname = 'staff_id_key' AND a.attgenerated = 's' AND pg_get_expr(d.adbin, d.adrelid) = 'lower((staff_id COLLATE "C"))')$q$);

SELECT '== B unique';
SELECT pg_temp.ex('12 n001 beside N001 in A', $q$INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ('a0110000-0000-4000-8000-000000000001','n001','Dup','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301')$q$, '23505', 'persons_staff_id_key_unique');
SELECT pg_temp.ex('13 nO01 beside N001 in A', $q$INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ('a0110000-0000-4000-8000-000000000001','nO01','Letter O','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301')$q$);
SELECT pg_temp.ex('15 n001 in B while A has N001', $q$INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ('b0110000-0000-4000-8000-000000000001','n001','B n001','b0110000-0000-4000-8000-000000000201','b0110000-0000-4000-8000-000000000301')$q$);
SELECT pg_temp.ex('16 exact duplicate N001 in A (constraint recorded)', $q$INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ('a0110000-0000-4000-8000-000000000001','N001','Exact','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301')$q$, '23505');
SELECT pg_temp.detail('17 the duplicate error names no other organisation', $q$INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ('a0110000-0000-4000-8000-000000000001','n001','Dup','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301')$q$, 'b0110000');
SELECT pg_temp.rows('18 ON CONFLICT (org_id, staff_id_key) DO NOTHING', $q$INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ('a0110000-0000-4000-8000-000000000001','n001','Dup','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301') ON CONFLICT (org_id, staff_id_key) DO NOTHING$q$, 0);

SELECT '== C updates';
SELECT pg_temp.rows('19 change P002 to Q002', $q$UPDATE persons SET staff_id = 'Q002' WHERE id = 'a0110000-0000-4000-8000-000000000402'$q$, 1);
SELECT pg_temp.ck('19 the key follows', $q$(SELECT staff_id_key FROM persons WHERE id = 'a0110000-0000-4000-8000-000000000402') = 'q002'$q$);
SELECT pg_temp.rows('20 rename only', $q$UPDATE persons SET name = 'Renamed' WHERE id = 'a0110000-0000-4000-8000-000000000402'$q$, 1);
SELECT pg_temp.ck('20 the key is unchanged', $q$(SELECT staff_id_key FROM persons WHERE id = 'a0110000-0000-4000-8000-000000000402') = 'q002'$q$);
SELECT pg_temp.rows('21 N001 to n001 on the same row', $q$UPDATE persons SET staff_id = 'n001' WHERE id = 'a0110000-0000-4000-8000-000000000401'$q$, 1);
SELECT pg_temp.ck('21 kept as typed, same key', $q$(SELECT staff_id || '/' || staff_id_key FROM persons WHERE id = 'a0110000-0000-4000-8000-000000000401') = 'n001/n001'$q$);
SELECT pg_temp.rows('21 back to N001', $q$UPDATE persons SET staff_id = 'N001' WHERE id = 'a0110000-0000-4000-8000-000000000401'$q$, 1);
SELECT pg_temp.ex('22 Q002 to n001, a case variant of another person', $q$UPDATE persons SET staff_id = 'n001' WHERE id = 'a0110000-0000-4000-8000-000000000402'$q$, '23505', 'persons_staff_id_key_unique');
SELECT pg_temp.ex('23 blank staff ID', $q$UPDATE persons SET staff_id = '' WHERE id = 'a0110000-0000-4000-8000-000000000402'$q$, '23514');
SELECT pg_temp.ex('23 N 1', $q$UPDATE persons SET staff_id = 'N 1' WHERE id = 'a0110000-0000-4000-8000-000000000402'$q$, '23514', 'persons_staff_id_one_word');

SELECT '== D direct writes';
SELECT pg_temp.ex('24 insert with a staff_id_key', $q$INSERT INTO persons (org_id, staff_id, staff_id_key, name, track_id, rank_id) VALUES ('a0110000-0000-4000-8000-000000000001','S001','zzz','S','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301')$q$, '428C9');
SELECT pg_temp.ex('25 update staff_id_key', $q$UPDATE persons SET staff_id_key = 'zzz' WHERE id = 'a0110000-0000-4000-8000-000000000402'$q$, '428C9');
SELECT pg_temp.ex('26 insert with staff_id_key DEFAULT', $q$INSERT INTO persons (org_id, staff_id, staff_id_key, name, track_id, rank_id) VALUES ('a0110000-0000-4000-8000-000000000001','T001',DEFAULT,'T','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301')$q$);
SELECT pg_temp.ck('26 the key is computed', $q$(SELECT staff_id_key FROM persons WHERE org_id = 'a0110000-0000-4000-8000-000000000001' AND staff_id = 'T001') = 't001'$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0110000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('27 vein_app insert with a staff_id_key', $q$INSERT INTO persons (staff_id, staff_id_key, name, track_id, rank_id) VALUES ('S002','zzz','S','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301')$q$, '428C9');
SELECT pg_temp.ex('27 vein_app update staff_id_key', $q$UPDATE persons SET staff_id_key = 'zzz' WHERE id = 'a0110000-0000-4000-8000-000000000402'$q$, '428C9');
RESET ROLE;
SELECT set_config('app.org_id','',true);

SELECT '== F RLS and privileges';
SELECT pg_temp.ck('35 one tenant_isolation policy, unchanged', $q$(SELECT count(*) FROM pg_policy WHERE polrelid = 'persons'::regclass) = 1 AND EXISTS (SELECT 1 FROM pg_policy WHERE polrelid = 'persons'::regclass AND polname = 'tenant_isolation' AND polcmd = '*' AND pg_get_expr(polqual, polrelid) = '(org_id = current_org_id())' AND pg_get_expr(polwithcheck, polrelid) = '(org_id = current_org_id())')$q$);
SELECT pg_temp.ck('40 vein_app may select, insert, update, delete persons and select staff_id_key', $q$has_table_privilege('vein_app','persons','SELECT') AND has_table_privilege('vein_app','persons','INSERT') AND has_table_privilege('vein_app','persons','UPDATE') AND has_table_privilege('vein_app','persons','DELETE') AND has_column_privilege('vein_app','persons','staff_id_key','SELECT')$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0110000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('36 scoped A sees only A''s keys', $q$NOT EXISTS (SELECT 1 FROM persons WHERE org_id <> 'a0110000-0000-4000-8000-000000000001') AND EXISTS (SELECT 1 FROM persons WHERE staff_id_key = 'n001')$q$);
SELECT pg_temp.ex('37 scoped A inserts with org B''s org_id', $q$INSERT INTO persons (org_id, staff_id, name, track_id, rank_id) VALUES ('b0110000-0000-4000-8000-000000000001','X001','X','b0110000-0000-4000-8000-000000000201','b0110000-0000-4000-8000-000000000301')$q$, '42501');
SELECT pg_temp.ex('38 scoped A inserts R001 without org_id', $q$INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ('R001','R','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301')$q$);
SELECT pg_temp.ck('38 it got org A and key r001', $q$EXISTS (SELECT 1 FROM persons WHERE staff_id = 'R001' AND org_id = 'a0110000-0000-4000-8000-000000000001' AND staff_id_key = 'r001')$q$);
SELECT pg_temp.ex('42 vein_app inserts r001 beside R001 in A', $q$INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ('r001','r','a0110000-0000-4000-8000-000000000201','a0110000-0000-4000-8000-000000000301')$q$, '23505', 'persons_staff_id_key_unique');
SELECT pg_temp.rows('43 scoped A cannot find B''s key', $q$SELECT 1 FROM persons WHERE staff_id_key = 'bonly1'$q$, 0);
SELECT pg_temp.ex('41 vein_app alters persons', $q$ALTER TABLE persons DROP CONSTRAINT persons_staff_id_key_unique$q$, '42501');
SELECT set_config('app.org_id','b0110000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('42 vein_app inserts r001 in B', $q$INSERT INTO persons (staff_id, name, track_id, rank_id) VALUES ('r001','r','b0110000-0000-4000-8000-000000000201','b0110000-0000-4000-8000-000000000301')$q$);
SELECT set_config('app.org_id','',true);
SELECT pg_temp.rows('39 unscoped vein_app sees no rows', $q$SELECT 1 FROM persons$q$, 0);
RESET ROLE;

SELECT '== G index';
SELECT pg_temp.ck('44 persons_staff_id_key_unique is a unique btree on (org_id, staff_id_key)', $q$EXISTS (SELECT 1 FROM pg_constraint c JOIN pg_index i ON i.indexrelid = c.conindid JOIN pg_class ic ON ic.oid = i.indexrelid JOIN pg_am am ON am.oid = ic.relam WHERE c.conrelid = 'persons'::regclass AND c.conname = 'persons_staff_id_key_unique' AND c.contype = 'u' AND i.indisunique AND am.amname = 'btree' AND i.indnatts = 2 AND (SELECT array_agg(a.attname::text ORDER BY k.n) FROM unnest(i.indkey::int2[]) WITH ORDINALITY k(attnum, n) JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum) = ARRAY['org_id','staff_id_key'])$q$);
-- 45 plans on a copy of persons that the script fills itself (VEIN-098), so
-- the plan does not depend on the shared table's statistics: on a young,
-- small persons table, which other packages fill while this one runs, the
-- planner's estimates for persons_staff_id_key_unique and persons_rank tie.
-- The copy has persons' columns, staff_id_key generated as in 0011, and every
-- index of persons under its own name, taken from pg_indexes. Four
-- organisations of 2000 people each, staff IDs N001 to N2000; org A's N001 is
-- the one looked up.
CREATE TEMP TABLE qa098_persons (LIKE persons INCLUDING DEFAULTS INCLUDING GENERATED);
DO $$
DECLARE def text;
BEGIN
  FOR def IN SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename = 'persons' LOOP
    IF position(' ON public.persons USING ' IN def) = 0 THEN
      RAISE EXCEPTION 'case 45: unexpected index definition %', def;
    END IF;
    EXECUTE replace(def, ' ON public.persons USING ', ' ON pg_temp.qa098_persons USING ');
  END LOOP;
END $$;
INSERT INTO qa098_persons (org_id, staff_id, name, track_id, rank_id)
SELECT (o.p || '0110000-0000-4000-8000-000000000001')::uuid, 'N' || lpad(k.n::text, greatest(3, length(k.n::text)), '0'), 'P',
       (o.p || '0110000-0000-4000-8000-000000000201')::uuid, (o.p || '0110000-0000-4000-8000-00000000030' || k.n % 4)::uuid
FROM (VALUES ('a'), ('b'), ('c'), ('d')) AS o(p), generate_series(1, 2000) AS k(n);
ANALYZE qa098_persons;
SELECT CASE
  WHEN (SELECT array_agg(indexname::text) FROM pg_indexes WHERE tablename = 'qa098_persons') @> ARRAY['persons_pkey','persons_rank','persons_staff_id_key_unique','persons_staff_id_unique']
  THEN pg_temp.uses_index('45 a lookup by (org_id, staff_id_key) uses it', $q$SELECT id FROM qa098_persons WHERE org_id = 'a0110000-0000-4000-8000-000000000001' AND staff_id_key = 'n001'$q$, 'persons_staff_id_key_unique')
  ELSE 'FAIL 45 a lookup by (org_id, staff_id_key) uses it: the copy lacks one of persons'' indexes ' || (SELECT string_agg(indexname::text, ',') FROM pg_indexes WHERE tablename = 'qa098_persons')
END;
SELECT pg_temp.ck('46 persons_staff_id_unique from 0004 still exists', $q$EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'persons'::regclass AND conname = 'persons_staff_id_unique' AND contype = 'u')$q$);
ROLLBACK;
