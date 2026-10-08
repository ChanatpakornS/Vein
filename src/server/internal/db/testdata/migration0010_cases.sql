-- The sql-tester case list for migration 0010 (VEIN-024), run by
-- TestAC09AC58Migration0010Cases as the schema owner in one transaction that
-- ends in ROLLBACK. Each case returns one row: PASS, FAIL or INFO <label>.
-- Labels start with the case number of the list. A label containing
-- "documents" asserts what the schema allows today rather than a rule: the
-- rule, if any, belongs to the application (internal/line).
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
 ('b0000000-0000-4000-8000-000000000101','b0000000-0000-4000-8000-000000000001',NULL,'Root B',true);
INSERT INTO tracks (id, org_id, name) VALUES ('a0000000-0000-4000-8000-000000000201','a0000000-0000-4000-8000-000000000001','Nursing'),('b0000000-0000-4000-8000-000000000201','b0000000-0000-4000-8000-000000000001','Nursing');
INSERT INTO ranks (id, org_id, track_id, name, level) VALUES ('a0000000-0000-4000-8000-000000000301','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000201','RN',1),('b0000000-0000-4000-8000-000000000301','b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000201','RN',1);
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id) VALUES
 ('a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000001','A001','Person A1','a0000000-0000-4000-8000-000000000201','a0000000-0000-4000-8000-000000000301'),
 ('a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000001','A002','Person A2','a0000000-0000-4000-8000-000000000201','a0000000-0000-4000-8000-000000000301'),
 ('b0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000001','B001','Person B1','b0000000-0000-4000-8000-000000000201','b0000000-0000-4000-8000-000000000301');
INSERT INTO memberships (org_id, person_id, unit_id, is_home) VALUES
 ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000101',true),
 ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000101',true),
 ('b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000101',true);
INSERT INTO sessions (id, org_id, person_id, token_hash, created_at, expires_at) VALUES
 ('a0000000-0000-4000-8000-000000000701','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401',sha256('tok A1'),'2026-10-04 09:00+00','2026-10-05 09:00+00'),
 ('a0000000-0000-4000-8000-000000000702','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402',sha256('tok A2'),'2026-10-04 09:00+00','2026-10-05 09:00+00'),
 ('b0000000-0000-4000-8000-000000000701','b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401',sha256('tok B1'),'2026-10-04 09:00+00','2026-10-05 09:00+00');

SELECT '== B defaults and NOT NULL';
SELECT set_config('app.org_id','a0000000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ex('5 scoped A request without org_id or id', $q$INSERT INTO line_link_requests (person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',sha256('st5'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ck('5 request got org A and an id', $q$EXISTS (SELECT 1 FROM line_link_requests WHERE state_hash=sha256('st5') AND org_id='a0000000-0000-4000-8000-000000000001' AND id IS NOT NULL)$q$);
SELECT pg_temp.ex('6 scoped A link without org_id', $q$INSERT INTO line_links (person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000402','U00000000000000000000000000000002','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ck('6 link got org A', $q$EXISTS (SELECT 1 FROM line_links WHERE person_id='a0000000-0000-4000-8000-000000000402' AND org_id='a0000000-0000-4000-8000-000000000001')$q$);
SELECT pg_temp.ex('6 cleanup', $q$DELETE FROM line_links WHERE person_id='a0000000-0000-4000-8000-000000000402'$q$);
SELECT set_config('app.org_id','',true);
SELECT pg_temp.ex('7 owner unscoped request without org_id', $q$INSERT INTO line_link_requests (person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',sha256('st7'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23502');
SELECT pg_temp.ex('7 owner unscoped link without org_id', $q$INSERT INTO line_links (person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000401','U00000000000000000000000000000001','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23502');
SELECT pg_temp.ex('8 request NULL person_id', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001', NULL, 'a0000000-0000-4000-8000-000000000701', sha256('st8'), '2026-10-04 09:00+00', '2026-10-04 09:10+00')$q$, '23502');
SELECT pg_temp.ex('8 request NULL session_id', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000401', NULL, sha256('st8'), '2026-10-04 09:00+00', '2026-10-04 09:10+00')$q$, '23502');
SELECT pg_temp.ex('8 request NULL state_hash', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000401', 'a0000000-0000-4000-8000-000000000701', NULL, '2026-10-04 09:00+00', '2026-10-04 09:10+00')$q$, '23502');
SELECT pg_temp.ex('9 NULL consented_at: no request without consent', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000401', 'a0000000-0000-4000-8000-000000000701', sha256('st8'), NULL, '2026-10-04 09:10+00')$q$, '23502');
SELECT pg_temp.ex('8 request NULL expires_at', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000401', 'a0000000-0000-4000-8000-000000000701', sha256('st8'), '2026-10-04 09:00+00', NULL)$q$, '23502');
SELECT pg_temp.ex('8 request NULL id', $q$INSERT INTO line_link_requests (id, org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES (NULL,'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',sha256('st8'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23502');
SELECT pg_temp.ex('8 link NULL person_id', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001', NULL, 'U00000000000000000000000000000001', '2026-10-04 09:00+00', '2026-10-04 09:10+00')$q$, '23502');
SELECT pg_temp.ex('8 link NULL line_user_id', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000401', NULL, '2026-10-04 09:00+00', '2026-10-04 09:10+00')$q$, '23502');
SELECT pg_temp.ex('8 link NULL consented_at', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000401', 'U00000000000000000000000000000001', NULL, '2026-10-04 09:10+00')$q$, '23502');
SELECT pg_temp.ex('8 link NULL linked_at', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001', 'a0000000-0000-4000-8000-000000000401', 'U00000000000000000000000000000001', '2026-10-04 09:00+00', NULL)$q$, '23502');

SELECT '== C checks';
SELECT pg_temp.ex('10 state_hash of 31 bytes', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',decode(repeat('ab',31),'hex'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23514', 'line_link_requests_state_hash_length');
SELECT pg_temp.ex('10 state_hash of 33 bytes', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',decode(repeat('ab',33),'hex'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23514', 'line_link_requests_state_hash_length');
SELECT pg_temp.ex('10 state_hash of 0 bytes', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',decode(repeat('ab',0),'hex'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23514', 'line_link_requests_state_hash_length');
SELECT pg_temp.ex('10 state_hash of 32 bytes', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',decode(repeat('ab',32),'hex'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('11 user ID U + 32 lowercase hex', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','U0123456789abcdef0123456789abcdef','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('11 cleanup', $q$DELETE FROM line_links WHERE person_id='a0000000-0000-4000-8000-000000000401'$q$);
SELECT pg_temp.ex('12 user ID no U', format('INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES (%L,%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401', '000000000000000000000000000000000', '2026-10-04 09:00+00'::timestamptz, '2026-10-04 09:10+00'::timestamptz), '23514', 'line_links_user_id_format');
SELECT pg_temp.ex('12 user ID lowercase u', format('INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES (%L,%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401', 'u00000000000000000000000000000000', '2026-10-04 09:00+00'::timestamptz, '2026-10-04 09:10+00'::timestamptz), '23514', 'line_links_user_id_format');
SELECT pg_temp.ex('12 user ID uppercase hex', format('INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES (%L,%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401', 'UAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA', '2026-10-04 09:00+00'::timestamptz, '2026-10-04 09:10+00'::timestamptz), '23514', 'line_links_user_id_format');
SELECT pg_temp.ex('12 user ID 31 digits', format('INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES (%L,%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401', 'U0000000000000000000000000000000', '2026-10-04 09:00+00'::timestamptz, '2026-10-04 09:10+00'::timestamptz), '23514', 'line_links_user_id_format');
SELECT pg_temp.ex('12 user ID 33 digits', format('INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES (%L,%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401', 'U000000000000000000000000000000000', '2026-10-04 09:00+00'::timestamptz, '2026-10-04 09:10+00'::timestamptz), '23514', 'line_links_user_id_format');
SELECT pg_temp.ex('12 user ID non-hex g', format('INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES (%L,%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401', 'U0000000000000000000000000000000g', '2026-10-04 09:00+00'::timestamptz, '2026-10-04 09:10+00'::timestamptz), '23514', 'line_links_user_id_format');
SELECT pg_temp.ex('12 user ID trailing newline', format('INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES (%L,%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401', E'U00000000000000000000000000000000\n', '2026-10-04 09:00+00'::timestamptz, '2026-10-04 09:10+00'::timestamptz), '23514', 'line_links_user_id_format');
SELECT pg_temp.ex('12 user ID leading space', format('INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES (%L,%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401', ' U00000000000000000000000000000000', '2026-10-04 09:00+00'::timestamptz, '2026-10-04 09:10+00'::timestamptz), '23514', 'line_links_user_id_format');
SELECT pg_temp.ex('12 user ID inner space', format('INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES (%L,%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401', 'U000000000000000 0000000000000000', '2026-10-04 09:00+00'::timestamptz, '2026-10-04 09:10+00'::timestamptz), '23514', 'line_links_user_id_format');
SELECT pg_temp.ex('12 user ID empty', format('INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES (%L,%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401', '', '2026-10-04 09:00+00'::timestamptz, '2026-10-04 09:10+00'::timestamptz), '23514', 'line_links_user_id_format');
SELECT pg_temp.ex('13 user ID with trailing newline via chr(10)', format('INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES (%L,%L,%L,%L,%L)', 'a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401', 'U'||repeat('0',32)||chr(10), '2026-10-04 09:00+00'::timestamptz, '2026-10-04 09:10+00'::timestamptz), '23514', 'line_links_user_id_format');

SELECT '== D keys';
SELECT pg_temp.ex('14 setup request R1', $q$INSERT INTO line_link_requests (id, org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000801','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',sha256('st14'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('14 duplicate (org_id, id)', $q$INSERT INTO line_link_requests (id, org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000801','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000702',sha256('st14b'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23505', 'line_link_requests_pkey');
SELECT pg_temp.ex('16 same id in B ok', $q$INSERT INTO line_link_requests (id, org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000801','b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000701',sha256('st14c'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('15 same state twice in A', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000702',sha256('st14'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23505', 'line_link_requests_state_unique');
SELECT pg_temp.ex('16 same state in B ok', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000701',sha256('st14'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('17 documents: a second pending request for the same person and session is allowed', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',sha256('st17'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ck('17 documents: person A1 has two or more pending requests', $q$(SELECT count(*) FROM line_link_requests WHERE org_id='a0000000-0000-4000-8000-000000000001' AND person_id='a0000000-0000-4000-8000-000000000401') >= 2$q$);
SELECT pg_temp.ex('18 setup link A1', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','U00000000000000000000000000000001','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('18 second link for person A1', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','U00000000000000000000000000000003','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23505', 'line_links_pkey');
SELECT pg_temp.ex('40 second link for a linked person (same account)', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','U00000000000000000000000000000001','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23505', 'line_links_pkey');
SELECT pg_temp.ex('19 same LINE user for person A2', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','U00000000000000000000000000000001','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23505', 'line_links_user_unique');
SELECT pg_temp.ex('20 same LINE user in B ok', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','U00000000000000000000000000000001','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ck('21 constraint names exist as named', $q$(SELECT count(*) FROM pg_constraint WHERE conname IN ('line_link_requests_pkey','line_link_requests_state_unique','line_link_requests_person_fk','line_link_requests_session_fk','line_link_requests_org_id_fkey','line_link_requests_state_hash_length','line_links_pkey','line_links_user_unique','line_links_person_fk','line_links_org_id_fkey','line_links_user_id_format')) = 11$q$);
SELECT pg_temp.ck('21 every PK/unique leads with org_id', $q$NOT EXISTS (SELECT 1 FROM pg_index i JOIN pg_attribute a ON a.attrelid=i.indrelid AND a.attnum=i.indkey[0] WHERE i.indrelid IN ('line_link_requests'::regclass,'line_links'::regclass) AND i.indisunique AND a.attname <> 'org_id')$q$);
SELECT pg_temp.ck('21 indexes for the foreign keys', $q$pg_get_indexdef('line_link_requests_person'::regclass) LIKE '%(org_id, person_id)' AND pg_get_indexdef('line_link_requests_session'::regclass) LIKE '%(org_id, session_id)'$q$);

SELECT '== E foreign keys';
SELECT pg_temp.ex('22 request in unknown org', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('c0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',sha256('st22'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23503', 'line_link_requests_org_id_fkey');
SELECT pg_temp.ex('22 link in unknown org', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('c0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','U00000000000000000000000000000003','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23503', 'line_links_org_id_fkey');
SELECT pg_temp.ex('23 request for unknown person', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000499','a0000000-0000-4000-8000-000000000701',sha256('st23'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23503', 'line_link_requests_person_fk');
SELECT pg_temp.ex('24 request in A for B''s person', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',sha256('st24'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23503', 'line_link_requests_person_fk');
SELECT pg_temp.ex('25 request with unknown session', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000799',sha256('st25'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23503', 'line_link_requests_session_fk');
SELECT pg_temp.ex('26 request in A with B''s session', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000701',sha256('st26'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23503', 'line_link_requests_session_fk');
SELECT pg_temp.ex('27 link for unknown person', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000499','U00000000000000000000000000000003','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23503', 'line_links_person_fk');
SELECT pg_temp.ex('28 link in A for B''s person', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','U00000000000000000000000000000003','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23503', 'line_links_person_fk');
SELECT pg_temp.ex('29 documents: A1''s request bound to A2''s session inserts (the app binds session to person)', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000702',sha256('st29'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('29 cleanup', $q$DELETE FROM line_link_requests WHERE state_hash=sha256('st29')$q$);

SELECT '== G single use, short lived, session bound';
SELECT pg_temp.ex('36 setup', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000702',sha256('st36'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.rows('37 found at +9:59', $q$SELECT 1 FROM line_link_requests WHERE state_hash=sha256('st36') AND session_id='a0000000-0000-4000-8000-000000000702' AND expires_at > '2026-10-04 09:09:59+00'$q$, 1);
SELECT pg_temp.rows('37 not found at +10:00', $q$SELECT 1 FROM line_link_requests WHERE state_hash=sha256('st36') AND session_id='a0000000-0000-4000-8000-000000000702' AND expires_at > '2026-10-04 09:10:00+00'$q$, 0);
SELECT pg_temp.rows('38 wrong session finds nothing', $q$SELECT 1 FROM line_link_requests WHERE state_hash=sha256('st36') AND session_id='a0000000-0000-4000-8000-000000000701'$q$, 0);
SELECT pg_temp.rows('38 right session finds it', $q$SELECT 1 FROM line_link_requests WHERE state_hash=sha256('st36') AND session_id='a0000000-0000-4000-8000-000000000702'$q$, 1);
SELECT pg_temp.rows('36 claim deletes once', $q$DELETE FROM line_link_requests WHERE org_id='a0000000-0000-4000-8000-000000000001' AND state_hash=sha256('st36') RETURNING person_id$q$, 1);
SELECT pg_temp.rows('36 second claim finds nothing', $q$DELETE FROM line_link_requests WHERE org_id='a0000000-0000-4000-8000-000000000001' AND state_hash=sha256('st36') RETURNING person_id$q$, 0);
SELECT pg_temp.ex('39 documents: expires_at before consented_at inserts (lifetime is an app rule)', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000702',sha256('st39a'),'2026-10-04 09:00+00','2026-10-04 08:00+00')$q$);
SELECT pg_temp.ex('39 documents: expires_at a day after consent inserts', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000702',sha256('st39b'),'2026-10-04 09:00+00','2026-10-05 09:00+00')$q$);
SELECT pg_temp.ex('39 cleanup', $q$DELETE FROM line_link_requests WHERE state_hash IN (sha256('st39a'), sha256('st39b'))$q$);

SELECT '== H RLS as vein_app';
SELECT pg_temp.ck('41 RLS on, not forced, both tables', $q$(SELECT bool_and(relrowsecurity AND NOT relforcerowsecurity) FROM pg_class WHERE oid IN ('public.line_link_requests'::regclass,'public.line_links'::regclass))$q$);
SELECT pg_temp.ck('41 '||t||' one permissive ALL tenant_isolation on org_id = current_org_id()', format($q$(SELECT count(*)=1 AND bool_and(policyname='tenant_isolation' AND permissive='PERMISSIVE' AND cmd='ALL' AND roles='{public}' AND qual='(org_id = current_org_id())' AND with_check='(org_id = current_org_id())') FROM pg_policies WHERE schemaname='public' AND tablename='%s')$q$, t)) FROM unnest(ARRAY['line_link_requests','line_links']) t;
SELECT pg_temp.ck('41 vein_app is not superuser, not BYPASSRLS, not owner', $q$(SELECT NOT rolsuper AND NOT rolbypassrls FROM pg_roles WHERE rolname='vein_app') AND (SELECT bool_and(pg_get_userbyid(relowner) <> 'vein_app') FROM pg_class WHERE oid IN ('line_link_requests'::regclass,'line_links'::regclass))$q$);
SELECT pg_temp.ck('41 no non-internal triggers', $q$NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid IN ('line_link_requests'::regclass,'line_links'::regclass) AND NOT tgisinternal)$q$);
SELECT pg_temp.ex('H setup B request', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000701',sha256('stHB'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT set_config('app.org_id','',true);
SET LOCAL ROLE vein_app;
SELECT pg_temp.ck('44 unscoped: 0 rows on '||t, format('(SELECT count(*)=0 FROM %I)', t)) FROM unnest(ARRAY['line_link_requests','line_links']) t;
SELECT pg_temp.rec('45 unscoped request without org_id is refused (records the error)', $q$INSERT INTO line_link_requests (person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000702',sha256('st45'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.rec('45 unscoped link without org_id is refused (records the error)', $q$INSERT INTO line_links (person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000402','U00000000000000000000000000000002','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('46 unscoped request with org A', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000702',sha256('st46'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '42501');
SELECT pg_temp.ex('46 unscoped link with org A', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','U00000000000000000000000000000002','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '42501');
SELECT set_config('app.org_id','a0000000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('42 scoped A sees only A on '||t, format($f$(SELECT count(*)>0 AND bool_and(org_id='a0000000-0000-4000-8000-000000000001') FROM %I)$f$, t)) FROM unnest(ARRAY['line_link_requests','line_links']) t;
SELECT pg_temp.ex('47 scoped A request for org B', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000701',sha256('st47'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '42501');
SELECT pg_temp.ex('47 scoped A link for org B', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('b0000000-0000-4000-8000-000000000001','b0000000-0000-4000-8000-000000000401','U00000000000000000000000000000003','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '42501');
SELECT pg_temp.ex('48 A request with B''s person', $q$INSERT INTO line_link_requests (person_id, session_id, state_hash, consented_at, expires_at) VALUES ('b0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000701',sha256('st48'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23503', 'line_link_requests_person_fk');
SELECT pg_temp.ex('48 A request with B''s session', $q$INSERT INTO line_link_requests (person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000401','b0000000-0000-4000-8000-000000000701',sha256('st48b'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23503', 'line_link_requests_session_fk');
SELECT pg_temp.ex('48 A link with B''s person', $q$INSERT INTO line_links (person_id, line_user_id, consented_at, linked_at) VALUES ('b0000000-0000-4000-8000-000000000401','U00000000000000000000000000000003','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$, '23503', 'line_links_person_fk');
SELECT pg_temp.ex('49 move A request to org B', $q$UPDATE line_link_requests SET org_id='b0000000-0000-4000-8000-000000000001' WHERE person_id='a0000000-0000-4000-8000-000000000401'$q$, '42501');
SELECT pg_temp.ex('49 move A link to org B', $q$UPDATE line_links SET org_id='b0000000-0000-4000-8000-000000000001' WHERE person_id='a0000000-0000-4000-8000-000000000401'$q$, '42501');
SELECT pg_temp.rows('50 update B requests', $q$UPDATE line_link_requests SET expires_at=expires_at + interval '1 day' WHERE org_id='b0000000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.rows('50 delete B requests', $q$DELETE FROM line_link_requests WHERE org_id='b0000000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.rows('50 update B links', $q$UPDATE line_links SET line_user_id='U00000000000000000000000000000003' WHERE org_id='b0000000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.rows('50 delete B links', $q$DELETE FROM line_links WHERE org_id='b0000000-0000-4000-8000-000000000001'$q$, 0);
SELECT pg_temp.ex('51 own request insert', $q$INSERT INTO line_link_requests (person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000702',sha256('st51'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.rows('51 own request delete', $q$DELETE FROM line_link_requests WHERE state_hash=sha256('st51') RETURNING id$q$, 1);
SELECT pg_temp.ex('51 own link insert', $q$INSERT INTO line_links (person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000402','U00000000000000000000000000000002','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.rows('51 own link update (relink)', $q$UPDATE line_links SET line_user_id='U00000000000000000000000000000003' WHERE person_id='a0000000-0000-4000-8000-000000000402'$q$, 1);
SELECT pg_temp.rows('51 own link delete', $q$DELETE FROM line_links WHERE person_id='a0000000-0000-4000-8000-000000000402'$q$, 1);
SELECT set_config('app.org_id','b0000000-0000-4000-8000-000000000001',true);
SELECT pg_temp.ck('50 B intact', $q$(SELECT count(*) FROM line_link_requests WHERE org_id='b0000000-0000-4000-8000-000000000001') = 3 AND (SELECT count(*) FROM line_links WHERE org_id='b0000000-0000-4000-8000-000000000001' AND line_user_id='U00000000000000000000000000000001') = 1$q$);
RESET ROLE;

SELECT '== I privileges';
SELECT pg_temp.ck('53 vein_app '||p||' on '||t, format('has_table_privilege(%L,%L,%L)', 'vein_app', t, p)) FROM unnest(ARRAY['line_link_requests','line_links']) t, unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE']) p;
SELECT pg_temp.ck('53 vein_app no '||p||' on '||t, format('NOT has_table_privilege(%L,%L,%L)', 'vein_app', t, p)) FROM unnest(ARRAY['line_link_requests','line_links']) t, unnest(ARRAY['TRUNCATE','REFERENCES','TRIGGER']) p;
SET LOCAL ROLE vein_app;
SELECT pg_temp.ex('54 TRUNCATE '||t, format('TRUNCATE %I', t), '42501') FROM unnest(ARRAY['line_link_requests','line_links']) t;
SELECT pg_temp.ex('55 DISABLE RLS '||t, format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', t), '42501') FROM unnest(ARRAY['line_link_requests','line_links']) t;
SELECT pg_temp.ex('55 DROP POLICY '||t, format('DROP POLICY tenant_isolation ON %I', t), '42501') FROM unnest(ARRAY['line_link_requests','line_links']) t;
SELECT pg_temp.ex('55 DROP TABLE '||t, format('DROP TABLE %I', t), '42501') FROM unnest(ARRAY['line_link_requests','line_links']) t;
SELECT pg_temp.ex('56 CREATE TABLE in public', $q$CREATE TABLE public.qa_line_probe (x int)$q$, '42501');
RESET ROLE;

SELECT '== F cascades';
SELECT pg_temp.ex('30 setup A1 request on S1 and A2 request on S2', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000702',sha256('st30b'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('30 delete A1''s session', $q$DELETE FROM sessions WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000701'$q$);
SELECT pg_temp.ck('30 its requests are gone, A2''s stays', $q$NOT EXISTS (SELECT 1 FROM line_link_requests WHERE session_id='a0000000-0000-4000-8000-000000000701') AND EXISTS (SELECT 1 FROM line_link_requests WHERE state_hash=sha256('st30b'))$q$);
SELECT pg_temp.ck('30 A1''s link is untouched by ending a session', $q$EXISTS (SELECT 1 FROM line_links WHERE org_id='a0000000-0000-4000-8000-000000000001' AND person_id='a0000000-0000-4000-8000-000000000401')$q$);
SELECT pg_temp.ex('32 delete A2''s request', $q$DELETE FROM line_link_requests WHERE state_hash=sha256('st30b')$q$);
SELECT pg_temp.ck('32 other requests stay', $q$EXISTS (SELECT 1 FROM line_link_requests WHERE org_id='b0000000-0000-4000-8000-000000000001')$q$);
SELECT pg_temp.ex('33 setup A2 link', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','U00000000000000000000000000000002','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('33 delete A2''s link', $q$DELETE FROM line_links WHERE org_id='a0000000-0000-4000-8000-000000000001' AND person_id='a0000000-0000-4000-8000-000000000402'$q$);
SELECT pg_temp.ck('33 other links stay', $q$EXISTS (SELECT 1 FROM line_links WHERE org_id='a0000000-0000-4000-8000-000000000001' AND person_id='a0000000-0000-4000-8000-000000000401') AND EXISTS (SELECT 1 FROM line_links WHERE org_id='b0000000-0000-4000-8000-000000000001')$q$);
SELECT pg_temp.ex('34 delete org A with LINE rows', $q$DELETE FROM orgs WHERE id='a0000000-0000-4000-8000-000000000001'$q$, '23503');
SELECT pg_temp.ex('31 setup A1 new session and request', $q$INSERT INTO sessions (id, org_id, person_id, token_hash, created_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000703','a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401',sha256('tok A1b'),'2026-10-04 09:00+00','2026-10-05 09:00+00')$q$);
SELECT pg_temp.ex('31 setup', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000401','a0000000-0000-4000-8000-000000000703',sha256('st31'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('31 delete person A1', $q$DELETE FROM persons WHERE org_id='a0000000-0000-4000-8000-000000000001' AND id='a0000000-0000-4000-8000-000000000401'$q$);
SELECT pg_temp.ck('31 A1''s requests and link are gone', $q$NOT EXISTS (SELECT 1 FROM line_link_requests WHERE person_id='a0000000-0000-4000-8000-000000000401') AND NOT EXISTS (SELECT 1 FROM line_links WHERE person_id='a0000000-0000-4000-8000-000000000401')$q$);
SELECT pg_temp.ck('31 B untouched', $q$(SELECT count(*) FROM line_link_requests WHERE org_id='b0000000-0000-4000-8000-000000000001') = 3 AND EXISTS (SELECT 1 FROM line_links WHERE org_id='b0000000-0000-4000-8000-000000000001' AND person_id='b0000000-0000-4000-8000-000000000401')$q$);
SELECT pg_temp.ex('52 setup A2 link and request', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','U00000000000000000000000000000002','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('52 setup', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('a0000000-0000-4000-8000-000000000001','a0000000-0000-4000-8000-000000000402','a0000000-0000-4000-8000-000000000702',sha256('st52'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SET LOCAL ROLE vein_app;
SELECT set_config('app.org_id','a0000000-0000-4000-8000-000000000001',true);
SELECT pg_temp.rows('52 vein_app deletes person A2', $q$DELETE FROM persons WHERE id='a0000000-0000-4000-8000-000000000402'$q$, 1);
SELECT pg_temp.ck('52 its request and link cascaded under RLS', $q$NOT EXISTS (SELECT 1 FROM line_link_requests WHERE person_id='a0000000-0000-4000-8000-000000000402') AND NOT EXISTS (SELECT 1 FROM line_links WHERE person_id='a0000000-0000-4000-8000-000000000402')$q$);
RESET ROLE;
INSERT INTO orgs (id, name) VALUES ('c0000000-0000-4000-8000-000000000001','QA Org C');
INSERT INTO tracks (id, org_id, name) VALUES ('c0000000-0000-4000-8000-000000000201','c0000000-0000-4000-8000-000000000001','Nursing');
INSERT INTO ranks (id, org_id, track_id, name, level) VALUES ('c0000000-0000-4000-8000-000000000301','c0000000-0000-4000-8000-000000000001','c0000000-0000-4000-8000-000000000201','RN',1);
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id) VALUES ('c0000000-0000-4000-8000-000000000401','c0000000-0000-4000-8000-000000000001','C001','Person C1','c0000000-0000-4000-8000-000000000201','c0000000-0000-4000-8000-000000000301');
INSERT INTO sessions (id, org_id, person_id, token_hash, created_at, expires_at) VALUES ('c0000000-0000-4000-8000-000000000701','c0000000-0000-4000-8000-000000000001','c0000000-0000-4000-8000-000000000401',sha256('tok C1'),'2026-10-04 09:00+00','2026-10-05 09:00+00');
SELECT pg_temp.ex('35 setup C request', $q$INSERT INTO line_link_requests (org_id, person_id, session_id, state_hash, consented_at, expires_at) VALUES ('c0000000-0000-4000-8000-000000000001','c0000000-0000-4000-8000-000000000401','c0000000-0000-4000-8000-000000000701',sha256('st35'),'2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('35 setup C link', $q$INSERT INTO line_links (org_id, person_id, line_user_id, consented_at, linked_at) VALUES ('c0000000-0000-4000-8000-000000000001','c0000000-0000-4000-8000-000000000401','U00000000000000000000000000000003','2026-10-04 09:00+00','2026-10-04 09:10+00')$q$);
SELECT pg_temp.ex('34 delete org C with LINE rows', $q$DELETE FROM orgs WHERE id='c0000000-0000-4000-8000-000000000001'$q$, '23503');
SELECT pg_temp.ex('35 delete C''s LINE rows', $q$DELETE FROM line_link_requests WHERE org_id='c0000000-0000-4000-8000-000000000001'; DELETE FROM line_links WHERE org_id='c0000000-0000-4000-8000-000000000001'$q$);
SELECT pg_temp.ex('35 delete C''s person, rank, track, then org C', $q$DELETE FROM persons WHERE org_id='c0000000-0000-4000-8000-000000000001'; DELETE FROM ranks WHERE org_id='c0000000-0000-4000-8000-000000000001'; DELETE FROM tracks WHERE org_id='c0000000-0000-4000-8000-000000000001'; DELETE FROM orgs WHERE id='c0000000-0000-4000-8000-000000000001'$q$);
SELECT pg_temp.ck('35 org C gone', $q$NOT EXISTS (SELECT 1 FROM orgs WHERE id='c0000000-0000-4000-8000-000000000001')$q$);
ROLLBACK;
