-- dialect: postgres   (source: src/server/internal/db/migrations/0028_expired_sign_ins.sql, which adds the expires_at
--   indexes sessions_expiry and line_link_requests_expiry and the definer orgs_with_expired_sign_ins(p_before timestamptz);
--   style from migration0027_cases.sql)
--
-- Case list for migration 0028, run by TestAC67Migration0028Cases as the schema owner (role vein, a superuser, allowed
-- to SET ROLE vein_app) in a scratch database migrated to the head. One transaction that ends in ROLLBACK.
-- The clearing is done as internal/pdpa's ClearExpiredSignIns does it: as vein_app in one organisation, first
-- DELETE FROM line_link_requests WHERE expires_at < cutoff, then DELETE FROM sessions WHERE expires_at < cutoff, each
-- counted by its own row count. Cases 1 to 48 are reported here; the Go test adds its own (49 to 51: the whole
-- migration replayed, no down file, the pin).
-- Every case name starts with the acceptance criterion it proves.
--
-- Times: now N = 2030-03-10 12:00Z; cutoff X = N - 24 h = 2030-03-09 12:00Z.
-- Fixture UUIDs: c0280000-0000-4000-8000- || <2 hex entity> || 00000000 || <2 hex key>. Entities: 00 organisation,
--   01 track, 02 rank, 03 person (keys a0, b0, c0, d0), 04 session, 05 link request. Organisations:
--   a0 A: many sign-ins, both kinds of due      b0 B: one session expired 2 h before X
--   c0 C: one session expiring exactly at X       d0 D: a live session with a link request expired 5 min before X
-- Sessions (04):  a1 X-24h  a2 X-1s  a3 X-30d (gone)   a4 X  a5 X+1s  a6 X+23h (expired 1 h ago)  a7 N+13d (live)
--                 b1 X-2h   c1 X     d1 N+1d (live)
-- Link requests (05), with their session:  a1 on a7, X-1h (gone)   a2 on a7, X   a3 on a7, N+9min (pending)
--                 a4 on a7, X+1h (expired 23 h ago)   a5 on a3, N+9min (pending, on a session that goes)   d1 on d1, X-5min

BEGIN;

-- === setup ===
CREATE FUNCTION pg_temp.id(ent text, k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT ('c0280000-0000-4000-8000-' || ent || repeat('0', 10 - length(ent)) || k)::uuid
$$;
CREATE FUNCTION pg_temp.o(k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$ SELECT pg_temp.id('00', k) $$;
CREATE FUNCTION pg_temp.x() RETURNS timestamptz LANGUAGE sql IMMUTABLE AS $$ SELECT '2030-03-09 12:00+00'::timestamptz $$;
CREATE FUNCTION pg_temp.n() RETURNS timestamptz LANGUAGE sql IMMUTABLE AS $$ SELECT '2030-03-10 12:00+00'::timestamptz $$;

-- The fixture organisations in orgs_with_expired_sign_ins(t), as sorted first letters of their keys.
CREATE FUNCTION pg_temp.due_keys(t timestamptz) RETURNS text LANGUAGE sql VOLATILE AS $$
  SELECT coalesce(string_agg(left(right(x::text, 2), 1), ',' ORDER BY 1), '<none>')
    FROM unnest(public.orgs_with_expired_sign_ins(t)) x
   WHERE x::text LIKE 'c0280000-%'
$$;

-- Runs q, a query of one text value, as as_role (NULL: the owner) in organisation org (NULL: none), and undoes
-- everything it did. Returns its value, or err:<sqlstate> <message>.
CREATE FUNCTION pg_temp.val(as_role text, org uuid, q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE r text; st text; msg text;
BEGIN
  BEGIN
    IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
    PERFORM set_config('app.org_id', coalesce(org::text, ''), true);
    EXECUTE q INTO r;
    RAISE EXCEPTION 'undo:%', coalesce(r, '<null>') USING ERRCODE = 'P0099';
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, msg = MESSAGE_TEXT;
    IF st = 'P0099' THEN RETURN substr(msg, 6); END IF;
    RETURN 'err:' || st || ' ' || msg;
  END;
END $$;

-- Clears organisation org (NULL: none) at cutoff as pdpa does, as vein_app, and keeps the result. Returns
-- '<link requests deleted>,<sessions deleted>'.
CREATE FUNCTION pg_temp.clear(org uuid, cutoff timestamptz) RETURNS text LANGUAGE plpgsql AS $$
DECLARE l bigint; s bigint;
BEGIN
  EXECUTE 'SET LOCAL ROLE vein_app';
  PERFORM set_config('app.org_id', coalesce(org::text, ''), true);
  EXECUTE 'DELETE FROM line_link_requests WHERE expires_at < $1' USING cutoff;
  GET DIAGNOSTICS l = ROW_COUNT;
  EXECUTE 'DELETE FROM sessions WHERE expires_at < $1' USING cutoff;
  GET DIAGNOSTICS s = ROW_COUNT;
  EXECUTE 'RESET ROLE';
  PERFORM set_config('app.org_id', '', true);
  RETURN l::text || ',' || s::text;
END $$;

-- The keys, sorted, of the fixture rows of table (sessions or line_link_requests) in organisation k, as the owner.
CREATE FUNCTION pg_temp.rows(tbl text, k text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE r text;
BEGIN
  EXECUTE format('SELECT coalesce(string_agg(right(id::text, 2), '','' ORDER BY 1), ''<none>'') FROM public.%I
                   WHERE org_id = $1', tbl) INTO r USING pg_temp.o(k);
  RETURN r;
END $$;

-- As vein_app unscoped, a temporary sessions table holding C's session as expired a year before X shadows the table
-- for an unqualified name; orgs_with_expired_sign_ins must still read public's. Reports what the unqualified name
-- reads and the fixture organisations due at X; undoes everything.
CREATE FUNCTION pg_temp.decoy() RETURNS text LANGUAGE plpgsql AS $$
DECLARE shadow text; due text; st text; msg text;
BEGIN
  BEGIN
    SET LOCAL ROLE vein_app;
    PERFORM set_config('app.org_id', '', true);
    EXECUTE 'CREATE TEMP TABLE sessions (id uuid, org_id uuid, expires_at timestamptz)';
    EXECUTE format('INSERT INTO sessions VALUES (%L, %L, %L)', pg_temp.id('04', 'c1'), pg_temp.o('c0'),
                   pg_temp.x() - interval '1 year');
    EXECUTE 'SELECT string_agg(left(right(org_id::text, 2), 1), '','' ORDER BY 1) FROM sessions' INTO shadow;
    due := pg_temp.due_keys(pg_temp.x());
    RAISE EXCEPTION 'undo:shadow %|due %', shadow, due USING ERRCODE = 'P0099';
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, msg = MESSAGE_TEXT;
    IF st = 'P0099' THEN RETURN substr(msg, 6); END IF;
    RETURN 'err:' || st || ' ' || msg;
  END;
END $$;

CREATE TEMP TABLE checks (n int PRIMARY KEY, name text NOT NULL, expected text, actual text);

-- === fixtures ===
INSERT INTO orgs (id, name) SELECT pg_temp.o(k), 'test-org-' || k FROM (VALUES ('a0'), ('b0'), ('c0'), ('d0')) v(k);
INSERT INTO tracks (id, org_id, name) SELECT pg_temp.id('01', right(o.id::text, 2)), o.id, 'RN' FROM orgs o
 WHERE o.id::text LIKE 'c0280000-%';
INSERT INTO ranks (id, org_id, track_id, name, level)
SELECT pg_temp.id('02', right(o.id::text, 2)), o.id, pg_temp.id('01', right(o.id::text, 2)), 'RN', 1 FROM orgs o
 WHERE o.id::text LIKE 'c0280000-%';
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id)
SELECT pg_temp.id('03', right(o.id::text, 2)), o.id, 'N001', 'Ann', pg_temp.id('01', right(o.id::text, 2)),
       pg_temp.id('02', right(o.id::text, 2)) FROM orgs o
 WHERE o.id::text LIKE 'c0280000-%';
INSERT INTO sessions (id, org_id, person_id, token_hash, created_at, expires_at)
SELECT pg_temp.id('04', k), pg_temp.o(left(k, 1) || '0'), pg_temp.id('03', left(k, 1) || '0'),
       sha256(convert_to('session-' || k, 'UTF8')), e - interval '14 days', e
  FROM (VALUES ('a1', pg_temp.x() - interval '24 hours'), ('a2', pg_temp.x() - interval '1 second'),
               ('a3', pg_temp.x() - interval '30 days'), ('a4', pg_temp.x()), ('a5', pg_temp.x() + interval '1 second'),
               ('a6', pg_temp.x() + interval '23 hours'), ('a7', pg_temp.n() + interval '13 days'),
               ('b1', pg_temp.x() - interval '2 hours'), ('c1', pg_temp.x()), ('d1', pg_temp.n() + interval '1 day')) v(k, e);
INSERT INTO line_link_requests (id, org_id, person_id, session_id, state_hash, consented_at, expires_at)
SELECT pg_temp.id('05', k), pg_temp.o(left(k, 1) || '0'), pg_temp.id('03', left(k, 1) || '0'), pg_temp.id('04', s),
       sha256(convert_to('state-' || k, 'UTF8')), e - interval '10 minutes', e
  FROM (VALUES ('a1', 'a7', pg_temp.x() - interval '1 hour'), ('a2', 'a7', pg_temp.x()),
               ('a3', 'a7', pg_temp.n() + interval '9 minutes'), ('a4', 'a7', pg_temp.x() + interval '1 hour'),
               ('a5', 'a3', pg_temp.n() + interval '9 minutes'), ('d1', 'd1', pg_temp.x() - interval '5 minutes')) v(k, s, e);

-- === U: unscoped, vein_app sees and deletes nothing ===
INSERT INTO checks VALUES
 (1, 'AC-67 U1 vein_app unscoped sees 0 fixture sessions and 0 fixture link requests', '0,0',
    pg_temp.val('vein_app', NULL,
      $q$SELECT (SELECT count(*) FROM public.sessions WHERE org_id::text LIKE 'c0280000-%')::text || ','
             || (SELECT count(*) FROM public.line_link_requests WHERE org_id::text LIKE 'c0280000-%')::text$q$)),
 (2, 'AC-67 U2 the cleanup DELETEs unscoped (links, then sessions) remove 0 and 0', '0,0',
    pg_temp.val(NULL, NULL, $q$SELECT pg_temp.clear(NULL, pg_temp.x())$q$)),
 (3, 'AC-67 U2 after the unscoped DELETEs every fixture row is still there', '10,6',
    (SELECT count(*)::text FROM public.sessions WHERE org_id::text LIKE 'c0280000-%') || ','
    || (SELECT count(*)::text FROM public.line_link_requests WHERE org_id::text LIKE 'c0280000-%'));

-- === F: the finder ===
INSERT INTO checks VALUES
 (4, 'AC-67 F1 vein_app unscoped: the finder lists A, B and D (D only by its expired link request)', 'a,b,d',
    pg_temp.val('vein_app', NULL, $q$SELECT pg_temp.due_keys(pg_temp.x())$q$)),
 (5, 'AC-67 F1 vein_app scoped to C gets the same list', 'a,b,d',
    pg_temp.val('vein_app', pg_temp.o('c0'), $q$SELECT pg_temp.due_keys(pg_temp.x())$q$)),
 (6, 'AC-67 F2 C, whose only session expires exactly at the cutoff, is not listed (strict <)', 'false',
    (pg_temp.o('c0') = ANY (public.orgs_with_expired_sign_ins(pg_temp.x())))::text),
 (7, 'AC-67 F2 C is listed one microsecond later', 'true',
    (pg_temp.o('c0') = ANY (public.orgs_with_expired_sign_ins(pg_temp.x() + interval '1 microsecond')))::text),
 (8, 'AC-67 F3 A, with several expired rows of both kinds, is listed once', '1',
    (SELECT count(*)::text FROM unnest(public.orgs_with_expired_sign_ins(pg_temp.x())) x WHERE x = pg_temp.o('a0'))),
 (9, 'AC-67 F3 the result has no duplicate and no id outside orgs', '0,0',
    (SELECT (count(*) - count(DISTINCT x))::text || ',' || count(*) FILTER (WHERE NOT EXISTS
       (SELECT 1 FROM public.orgs o WHERE o.id = x))::text
       FROM unnest(public.orgs_with_expired_sign_ins(pg_temp.x())) x)),
 (10, 'AC-67 F4 nothing due: an empty array, not NULL', '{}',
    coalesce(public.orgs_with_expired_sign_ins('1900-01-01 00:00+00')::text, '<null>')),
 (11, 'AC-67 F5 STRICT: NULL gives NULL', 'true', (public.orgs_with_expired_sign_ins(NULL) IS NULL)::text);

-- === A: clearing A ===
INSERT INTO checks VALUES
 (12, 'AC-67 A1 scoped to A: 1 link request and 3 sessions deleted', '1,3', pg_temp.clear(pg_temp.o('a0'), pg_temp.x()));
INSERT INTO checks VALUES
 (13, 'AC-67 A1 the sessions 48 h expired, cutoff - 1 s and 30 days old are gone', '0',
    (SELECT count(*)::text FROM public.sessions WHERE id IN (pg_temp.id('04', 'a1'), pg_temp.id('04', 'a2'), pg_temp.id('04', 'a3')))),
 (14, 'AC-67 A1 the link request expired 25 h ago is gone', '0',
    (SELECT count(*)::text FROM public.line_link_requests WHERE id = pg_temp.id('05', 'a1'))),
 (15, 'AC-67 A2 A keeps its sessions at the cutoff, cutoff + 1 s, expired 1 h ago and live', 'a4,a5,a6,a7',
    pg_temp.rows('sessions', 'a0')),
 (16, 'AC-67 A2 A keeps its link requests at the cutoff, pending and expired 23 h ago', 'a2,a3,a4',
    pg_temp.rows('line_link_requests', 'a0')),
 (17, 'AC-67 A3 the pending link request on a deleted session went with it (and was not counted above)', '0',
    (SELECT count(*)::text FROM public.line_link_requests WHERE id = pg_temp.id('05', 'a5'))),
 (18, 'AC-67 A4 B, C and D are untouched by A''s run', 'b1|<none>|c1|<none>|d1|d1',
    pg_temp.rows('sessions', 'b0') || '|' || pg_temp.rows('line_link_requests', 'b0') || '|'
    || pg_temp.rows('sessions', 'c0') || '|' || pg_temp.rows('line_link_requests', 'c0') || '|'
    || pg_temp.rows('sessions', 'd0') || '|' || pg_temp.rows('line_link_requests', 'd0'));
INSERT INTO checks VALUES
 (19, 'AC-67 A5 scoped to C: 0 and 0 deleted', '0,0', pg_temp.clear(pg_temp.o('c0'), pg_temp.x()));
INSERT INTO checks VALUES
 (20, 'AC-67 A5 C keeps its session at the cutoff', 'c1', pg_temp.rows('sessions', 'c0'));
INSERT INTO checks VALUES
 (21, 'AC-67 A6 a second pass in A deletes 0 and 0', '0,0', pg_temp.clear(pg_temp.o('a0'), pg_temp.x()));
INSERT INTO checks VALUES
 (22, 'AC-67 A6 after the second pass A still has 4 sessions and 3 link requests', 'a4,a5,a6,a7|a2,a3,a4',
    pg_temp.rows('sessions', 'a0') || '|' || pg_temp.rows('line_link_requests', 'a0')),
 (23, 'AC-67 A7 the finder after A is cleared lists B and D', 'b,d',
    pg_temp.val('vein_app', NULL, $q$SELECT pg_temp.due_keys(pg_temp.x())$q$));

-- === R: the reviewed definer ===
INSERT INTO checks VALUES
 (24, 'AC-67 R1 a temporary sessions decoy ahead on search_path is ignored by the finder', 'shadow c|due b,d',
    pg_temp.decoy());
INSERT INTO checks (n, name, expected, actual)
SELECT 24 + t.i, 'AC-67 R2 orgs_with_expired_sign_ins ' || t.name, t.want, t.got FROM (
  SELECT p.oid, p.prosecdef, p.proisstrict, p.provolatile, p.proretset, p.prorettype, p.proowner, p.proconfig,
         p.prolang, p.prosrc
    FROM pg_proc p WHERE p.oid = 'public.orgs_with_expired_sign_ins(timestamptz)'::regprocedure) f,
  LATERAL (VALUES
   (1, 'is SECURITY DEFINER', 'true', f.prosecdef::text),
   (2, 'is STRICT', 'true', f.proisstrict::text),
   (3, 'is STABLE', 's', f.provolatile::text),
   (4, 'is LANGUAGE sql', 'sql', (SELECT lanname::text FROM pg_language WHERE oid = f.prolang)),
   (5, 'pins search_path to pg_catalog, pg_temp and sets nothing else', 'search_path=pg_catalog, pg_temp',
      coalesce(array_to_string(f.proconfig, ' | '), 'NULL')),
   (6, 'is owned by the owner of public.orgs', 'true',
      (f.proowner = (SELECT relowner FROM pg_class WHERE oid = 'public.orgs'::regclass))::text),
   (7, 'returns uuid[], not a set', 'uuid[] false', format_type(f.prorettype, NULL) || ' ' || f.proretset::text),
   (8, 'qualifies every FROM and JOIN with its schema', '0',
      (SELECT count(*)::text FROM regexp_matches(f.prosrc, '\m(FROM|JOIN)\s+(?!public\.|pg_catalog\.|\()', 'gi'))),
   (9, 'reads public.sessions and public.line_link_requests', 'true,true',
      (f.prosrc LIKE '%public.sessions %')::text || ',' || (f.prosrc LIKE '%public.line_link_requests %')::text)
  ) t(i, name, want, got);
INSERT INTO checks VALUES
 (34, 'AC-67 R3 orgs_with_expired_sign_ins has one overload', '1',
    (SELECT count(*)::text FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
      WHERE n.nspname = 'public' AND p.proname = 'orgs_with_expired_sign_ins')),
 (35, 'AC-67 R4 EXECUTE is held by the owner and vein_app only, not PUBLIC', 'vein,vein_app',
    (SELECT string_agg(DISTINCT pg_get_userbyid(a.grantee)::text, ',' ORDER BY pg_get_userbyid(a.grantee)::text)
       FROM pg_proc p, aclexplode(coalesce(p.proacl, acldefault('f', p.proowner))) a
      WHERE p.oid = 'public.orgs_with_expired_sign_ins(timestamptz)'::regprocedure AND a.privilege_type = 'EXECUTE')),
 (36, 'AC-67 R4 vein_app can execute it', 'true',
    has_function_privilege('vein_app', 'public.orgs_with_expired_sign_ins(timestamptz)', 'EXECUTE')::text);

-- === P: the app role and the tables ===
INSERT INTO checks
SELECT 36 + i, 'AC-67 P1 vein_app has exactly SELECT, INSERT, UPDATE, DELETE on ' || tbl, 'DELETE,INSERT,SELECT,UPDATE',
       (SELECT string_agg(a.privilege_type, ',' ORDER BY a.privilege_type)
          FROM pg_class c, aclexplode(c.relacl) a
         WHERE c.oid = ('public.' || tbl)::regclass AND a.grantee = 'vein_app'::regrole)
  FROM (VALUES (1, 'sessions'), (2, 'line_link_requests')) v(i, tbl);
INSERT INTO checks VALUES
 (39, 'AC-67 P2 vein_app is neither superuser nor BYPASSRLS', 'false,false',
    (SELECT rolsuper::text || ',' || rolbypassrls::text FROM pg_roles WHERE rolname = 'vein_app')),
 (40, 'AC-67 P2 vein_app has no CREATE on schema public', 'false',
    has_schema_privilege('vein_app', 'public', 'CREATE')::text);
INSERT INTO checks
SELECT 40 + i, 'AC-67 P3 ' || tbl || ' has row-level security and one policy, tenant_isolation', 'true|tenant_isolation',
       (SELECT relrowsecurity::text FROM pg_class WHERE oid = ('public.' || tbl)::regclass) || '|'
       || (SELECT string_agg(polname::text, ',') FROM pg_policy WHERE polrelid = ('public.' || tbl)::regclass)
  FROM (VALUES (1, 'sessions'), (2, 'line_link_requests')) v(i, tbl);

-- === I: the indexes ===
INSERT INTO checks
SELECT 42 + i, 'AC-67 I1 ' || idx || ' exists, is valid and ready, and is btree (expires_at) on ' || tbl,
       'true,true|CREATE INDEX ' || idx || ' ON public.' || tbl || ' USING btree (expires_at)',
       (SELECT x.indisvalid::text || ',' || x.indisready::text || '|' || pg_get_indexdef(x.indexrelid)
          FROM pg_index x WHERE x.indexrelid = to_regclass('public.' || idx))
  FROM (VALUES (1, 'sessions_expiry', 'sessions'), (2, 'line_link_requests_expiry', 'line_link_requests')) v(i, idx, tbl);

-- === M: the migration ===
INSERT INTO checks VALUES
 (45, 'AC-67 M1 0027 and 0028 are each recorded once, 0028 not before 0027 and next after it', '1,1,true,0028_expired_sign_ins',
    (SELECT count(*) FILTER (WHERE version LIKE '0027%')::text || ',' || count(*) FILTER (WHERE version LIKE '0028%')::text
            || ',' || ((SELECT applied_at FROM schema_migrations WHERE version = '0027_digest_zone_warning')
                       <= (SELECT applied_at FROM schema_migrations WHERE version = '0028_expired_sign_ins'))::text
            || ',' || (SELECT min(version) FROM schema_migrations WHERE version > '0027_digest_zone_warning')
       FROM schema_migrations)),
 (46, 'AC-67 M2 replaying 0028''s first index is refused', 'err:42P07 relation "sessions_expiry" already exists',
    pg_temp.val(NULL, NULL, $q$CREATE INDEX sessions_expiry ON sessions (expires_at)$q$)),
 (47, 'AC-67 M2 replaying 0028''s second index is refused', 'err:42P07 relation "line_link_requests_expiry" already exists',
    pg_temp.val(NULL, NULL, $q$CREATE INDEX line_link_requests_expiry ON line_link_requests (expires_at)$q$)),
 (48, 'AC-67 M2 replaying 0028''s function is refused', 'err:42723',
    split_part(pg_temp.val(NULL, NULL, $q$CREATE FUNCTION orgs_with_expired_sign_ins(p_before timestamptz) RETURNS uuid[]
      LANGUAGE sql AS $f$ SELECT '{}'::uuid[] $f$$q$), ' ', 1));

-- === report ===
SELECT n::text, name, expected, actual, result
  FROM (SELECT n, name, expected, coalesce(actual, '<null>') AS actual,
               CASE WHEN actual IS NOT DISTINCT FROM expected THEN 'PASS' ELSE 'FAIL' END AS result
          FROM checks
        UNION ALL
        SELECT 9999, 'total', count(*)::text, count(*) FILTER (WHERE actual IS DISTINCT FROM expected)::text,
               CASE WHEN count(*) FILTER (WHERE actual IS DISTINCT FROM expected) = 0 THEN 'PASS' ELSE 'FAIL' END
          FROM checks) report
 ORDER BY report.n;

ROLLBACK;
