-- dialect: postgres   (source: src/server/internal/db/migrations/0025_erase_audit_reasons.sql; style from
--   migration0024_cases.sql)
--
-- Part two of the case list for migration 0025, run by TestAC65Migration0025Cases as the schema owner on the session
-- that ran migration0025_before.sql, after the migrator applied 0025. It reads that part's fixtures, functions and
-- temporary tables, adds cases 3 to 39 (40 is the Go test's own), reports every case and ends in ROLLBACK.
-- Every case name starts with the acceptance criterion it proves.

BEGIN;

-- An UPDATE of A's event ent setting set_clause (E stands for the one allowed change of after).
CREATE FUNCTION pg_temp.upd(set_clause text, ent text) RETURNS text LANGUAGE sql STABLE AS $$
  SELECT format('UPDATE audit_events SET %s WHERE org_id = %L AND id = %L',
                replace(set_clause, 'E', $e$jsonb_set(after, '{reason}', '"(erased)"')$e$), pg_temp.a('00'), pg_temp.a(ent))
$$;
-- SELECT erase_audit_reasons(person), as SQL text.
CREATE FUNCTION pg_temp.erase(person uuid) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT format('SELECT erase_audit_reasons(%L::uuid)', person)
$$;
-- Events whose row is exactly as part one left it, as key:entity, of org k's events among ents.
CREATE FUNCTION pg_temp.unchanged(k text, ents text[]) RETURNS text LANGUAGE sql STABLE AS $$
  SELECT coalesce(string_agg(k || ':' || substr(a.id::text, 25, 2), ',' ORDER BY a.id), '')
    FROM public.audit_events a JOIN audit_before b ON b.org_id = a.org_id AND b.id = a.id
   WHERE a.org_id = pg_temp.id('00', k) AND substr(a.id::text, 25, 2) = ANY (ents) AND to_jsonb(a) = b.r
$$;

-- H01: as vein_app in A, a temporary table persons shadowing public's marks P3 erased; erase_audit_reasons(P3) must
-- still find P3 active. Reports whether the shadow took and the count; undoes everything.
CREATE FUNCTION pg_temp.hijack_persons() RETURNS text LANGUAGE plpgsql AS $$
DECLARE shadow boolean; n integer; out text; st text; msg text;
BEGIN
  BEGIN
    SET LOCAL ROLE vein_app;
    PERFORM set_config('app.org_id', pg_temp.a('00')::text, true);
    CREATE TEMP TABLE persons AS SELECT * FROM public.persons;
    UPDATE persons SET active = false, erased_at = now() WHERE id = pg_temp.a('13');
    SELECT erased_at IS NOT NULL INTO shadow FROM persons WHERE id = pg_temp.a('13');
    SELECT erase_audit_reasons(pg_temp.a('13')) INTO n;
    RAISE EXCEPTION 'undo:shadow %,n %', shadow, n USING ERRCODE = 'P0099';
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, msg = MESSAGE_TEXT;
    IF st = 'P0099' THEN RETURN substr(msg, 6); END IF;
    RETURN 'err:' || st || ' ' || msg;
  END;
END $$;

-- H02: as vein_app scoped to B, a temporary current_org_id() claims A; erase_audit_reasons(P2) must still act for B.
CREATE FUNCTION pg_temp.hijack_org() RETURNS text LANGUAGE plpgsql AS $$
DECLARE claim uuid; n integer; st text; msg text;
BEGIN
  BEGIN
    SET LOCAL ROLE vein_app;
    PERFORM set_config('app.org_id', pg_temp.b('00')::text, true);
    EXECUTE format('CREATE FUNCTION pg_temp.current_org_id() RETURNS uuid LANGUAGE sql STABLE AS %L',
                   format('SELECT %L::uuid', pg_temp.a('00')));
    EXECUTE 'SELECT pg_temp.current_org_id()' INTO claim;
    SELECT erase_audit_reasons(pg_temp.a('12')) INTO n;
    RAISE EXCEPTION 'undo:claims A %,n %', claim = pg_temp.a('00'), n USING ERRCODE = 'P0099';
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, msg = MESSAGE_TEXT;
    IF st = 'P0099' THEN RETURN substr(msg, 6); END IF;
    RETURN 'err:' || st || ' ' || msg;
  END;
END $$;

-- === applying 0025 ===
INSERT INTO checks VALUES
 (3, 'AC-65 M03 applying 0025 leaves the audit log''s digest as it was', 'true',
    ((SELECT d FROM digest_before) = pg_temp.audit_digest())::text);
INSERT INTO checks VALUES
 (4, 'AC-65 M04 applying 0025 changes no audit event, and 0025 is recorded', '0,true',
    (SELECT count(*) FROM audit_before b FULL JOIN public.audit_events a ON a.org_id = b.org_id AND a.id = b.id
      WHERE to_jsonb(a) IS DISTINCT FROM b.r) || ','
    || EXISTS (SELECT 1 FROM schema_migrations WHERE version = '0025_erase_audit_reasons'));

-- === the schema owner: every change but the one is refused ===
INSERT INTO checks
SELECT n, 'AC-65 ' || id || ' the owner is refused: ' || what, 'err:23514 audit_events_append_only on audit_events',
       pg_temp.run(NULL, NULL, q)
  FROM (VALUES
   (5, 'T01', 'DELETE of an erased person''s event',
       format('DELETE FROM audit_events WHERE org_id = %L AND id = %L', pg_temp.a('00'), pg_temp.a('e1'))),
   (6, 'T02', 'reason to another text', pg_temp.upd($s$after = jsonb_set(after, '{reason}', '"other"')$s$, 'e1')),
   (7, 'T03', 'reason to JSON null', pg_temp.upd($s$after = jsonb_set(after, '{reason}', 'null')$s$, 'e1')),
   (8, 'T04', 'reason erased plus another key', pg_temp.upd($s$after = E || '{"x": "1"}'$s$, 'e1')),
   (9, 'T05', 'reason erased and actor_name changed', pg_temp.upd($s$after = E, actor_name = 'x'$s$, 'e1')),
   (10, 'T06', 'reason erased and before changed', pg_temp.upd($s$after = E, before = before || '{"state": "y"}'$s$, 'e1')),
   (11, 'T07', 'reason erased and action changed', pg_temp.upd($s$after = E, action = 'listing.approved'$s$, 'e1')),
   (12, 'T08', 'reason erased and actor_person_id changed to another erased person',
        pg_temp.upd(format('after = E, actor_person_id = %L', pg_temp.a('12')), 'e1')),
   (13, 'T09', 'reason erased in a kind outside the four (listing.created)', pg_temp.upd('after = E', 'e8')),
   (14, 'T10', 'reason erased added to an event with no reason key', pg_temp.upd('after = E', 'e7')),
   (15, 'T11', 'reason erased in the event of an actor deactivated but not erased', pg_temp.upd('after = E', 'f3')),
   (16, 'T12', 'reason erased in the event of an active actor', pg_temp.upd('after = E', 'f2'))
  ) v(n, id, what, q);
INSERT INTO checks VALUES
 (17, 'AC-65 T13 the owner''s one allowed change, an erased person''s reason to (erased), passes', 'ok:1',
    pg_temp.try(NULL, NULL, pg_temp.upd('after = E', 'e1')));

-- === erase_audit_reasons, as vein_app: wrong scope, or not erased ===
INSERT INTO checks
SELECT n, 'AC-65 ' || id || ' erase_audit_reasons changes nothing when ' || what, '0', pg_temp.val('vein_app', org, pg_temp.erase(person))
  FROM (VALUES
   (18, 'F01', 'org B asks for A''s erased P1', pg_temp.b('00'), pg_temp.a('11')),
   (19, 'F02', 'org A asks for B''s erased PB', pg_temp.a('00'), pg_temp.b('11')),
   (20, 'F03', 'no organisation asks for P1', NULL::uuid, pg_temp.a('11')),
   (21, 'F04', 'asked for P3, who is active', pg_temp.a('00'), pg_temp.a('13')),
   (22, 'F05', 'asked for P4, deactivated but not erased', pg_temp.a('00'), pg_temp.a('14'))
  ) v(n, id, what, org, person);
INSERT INTO checks VALUES
 (23, 'AC-65 H01 a temporary persons table marking P3 erased does not reach erase_audit_reasons', 'shadow t,n 0',
    pg_temp.hijack_persons());
INSERT INTO checks VALUES
 (24, 'AC-65 H02 a temporary current_org_id() claiming A while scoped to B does not reach erase_audit_reasons',
    'claims A t,n 0', pg_temp.hijack_org());

-- === erase_audit_reasons(P1) in A ===
INSERT INTO checks VALUES
 (25, 'AC-65 F06 erase_audit_reasons(P1) in A marks her four reasons and returns 4', '4',
    pg_temp.val('vein_app', pg_temp.a('00'), pg_temp.erase(pg_temp.a('11'))));
INSERT INTO checks VALUES
 (26, 'AC-65 F06 her released, approved, rejected and reassigned events changed in after.reason alone', 'e1,e2,e3,e4',
    (SELECT string_agg(substr(a.id::text, 25, 2), ',' ORDER BY a.id)
       FROM public.audit_events a JOIN audit_before b ON b.org_id = a.org_id AND b.id = a.id
      WHERE to_jsonb(a) IS DISTINCT FROM b.r
        AND a.after = CASE WHEN jsonb_typeof(b.r -> 'after') = 'object'
                           THEN jsonb_set(b.r -> 'after', '{reason}', '"(erased)"') END
        AND (to_jsonb(a) - 'after') = (b.r - 'after')));
INSERT INTO checks VALUES
 (27, 'AC-65 F06 every other key is kept: e1''s after keeps listingId, state and detail.reason, and before is kept',
    'true,true',
    (SELECT (after = '{"listingId": "L1", "state": "open", "reason": "(erased)", "detail": {"reason": "nested-r1"}}')
            || ',' || (before = '{"state": "none", "reason": "before-r1"}')
       FROM public.audit_events WHERE org_id = pg_temp.a('00') AND id = pg_temp.a('e1')));
INSERT INTO checks VALUES
 (28, 'AC-65 F06 P1''s events stay: after NULL, reason JSON null, no reason key, listing.created, already (erased)',
    'a1:e5,a1:e6,a1:e7,a1:e8,a1:e9', pg_temp.unchanged('a1', ARRAY['e5', 'e6', 'e7', 'e8', 'e9']));
INSERT INTO checks VALUES
 (29, 'AC-65 F06 other actors'' events stay: P2 erased but not asked, P3''s about P1, P4, system, and org B''s',
    'a1:f1,a1:f2,a1:f3,a1:f4|b1:e1', pg_temp.unchanged('a1', ARRAY['f1', 'f2', 'f3', 'f4']) || '|' || pg_temp.unchanged('b1', ARRAY['e1']));
INSERT INTO checks VALUES
 (30, 'AC-65 F07 a second erase_audit_reasons(P1) in A returns 0', '0',
    pg_temp.val('vein_app', pg_temp.a('00'), pg_temp.erase(pg_temp.a('11'))));
INSERT INTO checks VALUES
 (31, 'AC-65 F08 erase_audit_reasons(NULL) returns NULL', '<null>',
    pg_temp.val('vein_app', pg_temp.a('00'), 'SELECT erase_audit_reasons(NULL)'));

-- === the trigger function on other tables ===
CREATE TABLE public.test_ao_scratch (x int);
INSERT INTO public.test_ao_scratch VALUES (1);
CREATE TRIGGER test_ao_scratch BEFORE UPDATE OR DELETE ON public.test_ao_scratch
    FOR EACH ROW EXECUTE FUNCTION public.audit_events_append_only();
CREATE SCHEMA test_ao;
-- A lookalike with audit_events' columns and a copy of P1's eligible event e1, as it was before F06.
CREATE TABLE test_ao.audit_events (LIKE public.audit_events);
INSERT INTO test_ao.audit_events SELECT (jsonb_populate_record(NULL::public.audit_events, r)).*
  FROM audit_before WHERE org_id = pg_temp.a('00') AND id = pg_temp.a('e1');
CREATE TRIGGER test_ao BEFORE UPDATE OR DELETE ON test_ao.audit_events
    FOR EACH ROW EXECUTE FUNCTION public.audit_events_append_only();
INSERT INTO checks VALUES
 (32, 'AC-65 T15 the trigger function on a scratch table without audit_events'' columns refuses an UPDATE',
    'err:23514 audit_events_append_only on test_ao_scratch',
    pg_temp.run(NULL, NULL, 'UPDATE public.test_ao_scratch SET x = 2'));
INSERT INTO checks VALUES
 (33, 'AC-65 T16 the trigger function on a lookalike test_ao.audit_events refuses the narrow change',
    'err:23514 audit_events_append_only on audit_events',
    pg_temp.run(NULL, NULL, $q$UPDATE test_ao.audit_events SET after = jsonb_set(after, '{reason}', '"(erased)"')$q$));

-- === the application role ===
INSERT INTO checks
SELECT n, 'AC-65 ' || id || ' vein_app in A is refused ' || what, 'err:42501',
       split_part(pg_temp.run('vein_app', pg_temp.a('00'), q), ' ', 1)
  FROM (VALUES
   (34, 'A01', 'a direct UPDATE of the narrow change', pg_temp.upd('after = E', 'f1')),
   (35, 'A02', 'a direct DELETE', format('DELETE FROM audit_events WHERE org_id = %L AND id = %L', pg_temp.a('00'), pg_temp.a('f1')))
  ) v(n, id, what, q);

-- === the catalog ===
INSERT INTO checks VALUES
 (36, 'AC-65 erase_audit_reasons is SECURITY DEFINER, VOLATILE, STRICT, sql, returns integer, search_path pinned, '
      'owned by the owner of orgs, executable by its owner and vein_app alone',
    'true|v|true|sql|integer|search_path=pg_catalog, pg_temp|true|owner,vein_app',
    (SELECT p.prosecdef || '|' || p.provolatile::text || '|' || p.proisstrict || '|' || l.lanname || '|'
            || format_type(p.prorettype, NULL) || '|' || array_to_string(p.proconfig, ';') || '|'
            || (p.proowner = (SELECT relowner FROM pg_class WHERE oid = 'public.orgs'::regclass)) || '|'
            || (SELECT string_agg(CASE WHEN x.grantee = 0 THEN 'PUBLIC' WHEN x.grantee = p.proowner THEN 'owner'
                                       ELSE pg_get_userbyid(x.grantee)::text END, ',' ORDER BY x.grantee <> p.proowner, x.grantee)
                  FROM aclexplode(p.proacl) x WHERE x.privilege_type = 'EXECUTE')
       FROM pg_proc p JOIN pg_language l ON l.oid = p.prolang
      WHERE p.oid = 'public.erase_audit_reasons(uuid)'::regprocedure));
INSERT INTO checks VALUES
 (37, 'AC-65 audit_events_append_only stays SECURITY INVOKER with search_path pinned', 'false|search_path=pg_catalog, pg_temp',
    (SELECT prosecdef || '|' || array_to_string(proconfig, ';') FROM pg_proc
      WHERE oid = 'public.audit_events_append_only()'::regprocedure));
INSERT INTO checks VALUES
 (38, 'AC-65 both audit_events triggers are enabled, BEFORE, with no WHEN, calling audit_events_append_only',
    'audit_events_append_only:O:true:true:true,audit_events_no_truncate:O:true:true:true',
    (SELECT string_agg(tgname || ':' || tgenabled::text || ':' || (tgtype & 2 <> 0) || ':' || (tgqual IS NULL) || ':'
                       || (tgfoid = 'public.audit_events_append_only()'::regprocedure), ',' ORDER BY tgname)
       FROM pg_trigger WHERE tgrelid = 'public.audit_events'::regclass AND NOT tgisinternal));
INSERT INTO checks VALUES
 (39, 'AC-65 vein_app on audit_events: SELECT and INSERT, no UPDATE, DELETE or TRUNCATE', 'true,true,false,false,false',
    (SELECT string_agg(has_table_privilege('vein_app', 'public.audit_events', p)::text, ',' ORDER BY o)
       FROM unnest(ARRAY['SELECT', 'INSERT', 'UPDATE', 'DELETE', 'TRUNCATE']) WITH ORDINALITY u(p, o)));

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
