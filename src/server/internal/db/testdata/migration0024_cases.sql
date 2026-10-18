-- dialect: postgres   (source: src/server/internal/db/migrations/0024_roster_change_notices.sql; style from
--   migration0023_cases.sql)
--
-- Part two of the case list for migration 0024, run by TestAC64Migration0024Cases as the schema owner on the session
-- that ran migration0024_before.sql, after the migrator applied 0024. It reads that part's fixtures, functions and
-- temporary tables, adds cases 4 to 25 (3 and 26 are the Go test's own), reports every case and ends in ROLLBACK.
-- Every case name starts with the acceptance criterion it proves.

BEGIN;

-- === cases after 0024: the constraint ===
INSERT INTO checks VALUES
 (4, 'AC-64 C4 after 0024 notifications_payload_check is validated and names roster_changed', 'true,true',
    (SELECT convalidated || ',' || (pg_get_constraintdef(oid) LIKE '%roster_changed%')
       FROM pg_constraint WHERE conrelid = 'public.notifications'::regclass AND conname = 'notifications_payload_check'));
-- Every constraint of 0023 is there with the same definition and validation, and there is no new one, except that
-- notifications_payload_check's definition changed.
INSERT INTO checks VALUES
 (5, 'AC-64 C5 the constraints on notifications are unchanged but payload_check''s definition',
    'notifications_payload_check',
    (SELECT coalesce(string_agg(DISTINCT coalesce(o.conname, n.conname), ',' ORDER BY coalesce(o.conname, n.conname)), '')
       FROM constraints_0023 o
       FULL JOIN (SELECT conname::text, contype::text, convalidated, pg_get_constraintdef(oid) AS def
                    FROM pg_constraint WHERE conrelid = 'public.notifications'::regclass) n ON n.conname = o.conname
      WHERE (o.conname, o.contype, o.convalidated, o.def) IS DISTINCT FROM (n.conname, n.contype, n.convalidated, n.def)));
INSERT INTO checks VALUES
 (6, 'AC-64 C6 notices from before 0024 survive unchanged',
    'trade.cancelled|true,trade.requested|true,digest.daily|true',
    (SELECT string_agg(kind || '|' || CASE id WHEN pg_temp.a('e3')
                                       THEN (payload = jsonb_build_object('shiftIds', jsonb_build_array(pg_temp.a('07')), 'total', 1))::text
                                       ELSE (payload IS NULL)::text END, ',' ORDER BY id)
       FROM notifications WHERE org_id = pg_temp.a('00') AND id IN (pg_temp.a('e1'), pg_temp.a('e2'), pg_temp.a('e3'))));

-- === what payload a notice may carry (as the owner, in a1) ===
INSERT INTO checks VALUES
 (7, 'AC-64 C7 trade.cancelled with the roster-change payload as notice.RosterChanged builds it is accepted', 'ok:1',
    pg_temp.run(NULL, NULL, pg_temp.notice(pg_temp.a('00'), pg_temp.a('04'), 'trade.cancelled', pg_temp.change_payload(),
                                           pg_temp.a('07'), NULL)));
INSERT INTO checks VALUES
 (8, 'AC-64 C8 trade.cancelled with no payload is accepted', 'ok:1',
    pg_temp.run(NULL, NULL, pg_temp.notice(pg_temp.a('00'), pg_temp.a('04'), 'trade.cancelled', NULL, pg_temp.a('07'), NULL)));
INSERT INTO checks
SELECT n, 'AC-64 C' || n || ' trade.cancelled with ' || what || ' is refused',
       'err:23514 notifications_payload_check on notifications',
       pg_temp.run(NULL, NULL, pg_temp.notice(pg_temp.a('00'), pg_temp.a('04'), 'trade.cancelled', payload, pg_temp.a('07'), NULL))
  FROM (VALUES
   (9, 'cause other', '{"cause": "other", "date": "2030-01-11", "code": "TST", "label": "test-shift-a1", "unit": "test-unit-a1"}'),
   (10, 'no cause', '{"date": "2030-01-11", "code": "TST", "label": "test-shift-a1", "unit": "test-unit-a1"}'),
   (11, 'the unit missing', '{"cause": "roster_changed", "date": "2030-01-11", "code": "TST", "label": "test-shift-a1"}'),
   (12, 'a JSON array', '[{"cause": "roster_changed", "date": "2030-01-11", "code": "TST", "label": "test-shift-a1", "unit": "test-unit-a1"}]'),
   (13, 'JSON null', 'null')) v(n, what, payload);
INSERT INTO checks VALUES
 (14, 'AC-64 C14 trade.approved carrying the roster-change payload is refused',
    'err:23514 notifications_payload_check on notifications',
    pg_temp.run(NULL, NULL, pg_temp.notice(pg_temp.a('00'), pg_temp.a('04'), 'trade.approved', pg_temp.change_payload(),
                                           pg_temp.a('07'), NULL)));
INSERT INTO checks VALUES
 (15, 'AC-64 C15 roster.published carrying the roster-change payload is refused',
    'err:23514 notifications_payload_check on notifications',
    pg_temp.run(NULL, NULL, pg_temp.notice(pg_temp.a('00'), pg_temp.a('04'), 'roster.published', pg_temp.change_payload(),
                                           NULL, pg_temp.a('05'))));
INSERT INTO checks VALUES
 (16, 'AC-64 C16 every trade.* and shift.* kind with no payload and push_state none is accepted',
    repeat('ok:1,', 11) || 'ok:1',
    (SELECT string_agg(pg_temp.run(NULL, NULL, pg_temp.notice(pg_temp.a('00'), pg_temp.a('04'), k, NULL, pg_temp.a('07'), NULL)),
                       ',' ORDER BY k)
       FROM unnest(ARRAY['trade.requested', 'trade.withdrawn', 'trade.picked', 'trade.approved', 'trade.rejected',
                         'trade.declined', 'trade.cancelled', 'trade.expired', 'trade.fyi', 'trade.reminder',
                         'shift.reassigned', 'shift.flagged']) k));
INSERT INTO checks VALUES
 (17, 'AC-64 C17 roster.published with its roster and no payload is accepted', 'ok:1',
    pg_temp.run(NULL, NULL, pg_temp.notice(pg_temp.a('00'), pg_temp.a('04'), 'roster.published', NULL, NULL, pg_temp.a('05'))));
INSERT INTO checks VALUES
 (18, 'AC-64 C18 digest.daily with shiftIds and total is accepted', 'ok:1',
    pg_temp.run(NULL, NULL, pg_temp.notice(pg_temp.a('00'), pg_temp.a('04'), 'digest.daily',
                                           jsonb_build_object('shiftIds', jsonb_build_array(pg_temp.a('07')), 'total', 1)::text,
                                           NULL, NULL)));
INSERT INTO checks VALUES
 (19, 'AC-64 C19 digest.daily with no payload is refused', 'err:23514 notifications_payload_check on notifications',
    pg_temp.run(NULL, NULL, pg_temp.notice(pg_temp.a('00'), pg_temp.a('04'), 'digest.daily', NULL, NULL, NULL)));

-- === the application role and tenancy ===
-- B's own roster-change notice, written as the owner, for the reads and the update below.
INSERT INTO notifications (id, org_id, person_id, kind, payload, push_state)
VALUES (pg_temp.b('e4'), pg_temp.b('00'), pg_temp.b('04'), 'trade.cancelled',
        '{"cause": "roster_changed", "date": "2030-01-11", "code": "TST", "label": "test-shift-b1", "unit": "test-unit-b1"}', 'none');
INSERT INTO checks VALUES
 (20, 'AC-64 C20 vein_app in org A inserts a roster-change notice', 'ok:1',
    pg_temp.run('vein_app', pg_temp.a('00'), pg_temp.notice(NULL, pg_temp.a('04'), 'trade.cancelled', pg_temp.change_payload(),
                                                            pg_temp.a('07'), NULL)));
INSERT INTO checks VALUES
 (21, 'AC-64 C21 vein_app reads only its org''s notices: A, B, and none without an org', 'a1|b1|none',
    pg_temp.val('vein_app', pg_temp.a('00'), $q$SELECT coalesce(string_agg(DISTINCT right(org_id::text, 2), ','), 'none') FROM notifications$q$)
    || '|' || pg_temp.val('vein_app', pg_temp.b('00'), $q$SELECT coalesce(string_agg(DISTINCT right(org_id::text, 2), ','), 'none') FROM notifications$q$)
    || '|' || pg_temp.val('vein_app', NULL, $q$SELECT coalesce(string_agg(DISTINCT right(org_id::text, 2), ','), 'none') FROM notifications$q$));
INSERT INTO checks VALUES
 (22, 'AC-64 C22 vein_app in org A inserting a notice stamped org B is refused', 'err:42501',
    split_part(pg_temp.run('vein_app', pg_temp.a('00'),
                           pg_temp.notice(pg_temp.b('00'), pg_temp.b('04'), 'trade.cancelled', NULL, NULL, NULL)), ' ', 1));
INSERT INTO checks VALUES
 (23, 'AC-64 C23 vein_app in org A notifying B''s person is refused', 'err:23503 notifications_person_fk on notifications',
    pg_temp.run('vein_app', pg_temp.a('00'), pg_temp.notice(NULL, pg_temp.b('04'), 'trade.cancelled', pg_temp.change_payload(),
                                                            NULL, NULL)));
INSERT INTO checks VALUES
 (24, 'AC-64 C24 vein_app in org A updating B''s notice changes nothing', 'ok:0,unread',
    pg_temp.run('vein_app', pg_temp.a('00'), format('UPDATE notifications SET read_at = now() WHERE id = %L', pg_temp.b('e4')))
    || ',' || (SELECT CASE WHEN read_at IS NULL THEN 'unread' ELSE 'read' END FROM notifications
                WHERE org_id = pg_temp.b('00') AND id = pg_temp.b('e4')));
INSERT INTO checks VALUES
 (25, 'AC-64 C25 RLS on, one tenant_isolation policy, vein_app may select, insert, update and delete but not truncate',
    'true|tenant_isolation|true,true,true,true,false',
    (SELECT relrowsecurity::text FROM pg_class WHERE oid = 'public.notifications'::regclass)
    || '|' || (SELECT string_agg(polname::text, ',') FROM pg_policy WHERE polrelid = 'public.notifications'::regclass)
    || '|' || (SELECT string_agg(has_table_privilege('vein_app', 'public.notifications', p)::text, ',' ORDER BY o)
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
