-- dialect: postgres   (source: src/server/internal/db/migrations/0024_roster_change_notices.sql, which redefines
--   notifications_payload_check (0021) so that a trade.cancelled notice may carry the roster-change payload; style from
--   migration0023_cases.sql)
--
-- Part one of the case list for migration 0024, run by TestAC64Migration0024Cases as the schema owner (role vein,
-- allowed to SET ROLE vein_app) in a scratch database migrated to 0023 only. It commits fixtures, among them notices
-- that exist before 0024, and records cases 1 and 2 and the notifications constraints as 0023 left them in temporary
-- tables, which outlive the transaction for this session. The test then applies 0024 by the migrator and runs
-- migration0024_cases.sql on the same session, which reports every case and ends in ROLLBACK.
-- Fixture UUIDs: c0240000-0000-4000-8000- || <2 hex entity> || 00000000 || <2 hex key>; key is the org (a1, b1).
-- Entities: 00 org, 01 unit, 02 track, 03 rank, 04 person, 05 roster, 06 shift type, 07 shift,
--   e1 trade.cancelled (no payload), e2 trade.requested, e3 digest.daily: notices from before 0024.

BEGIN;

-- === setup ===
CREATE FUNCTION pg_temp.id(ent text, k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT ('c0240000-0000-4000-8000-' || ent || repeat('0', 10 - length(ent)) || k)::uuid
$$;
CREATE FUNCTION pg_temp.a(ent text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$ SELECT pg_temp.id(ent, 'a1') $$;
CREATE FUNCTION pg_temp.b(ent text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$ SELECT pg_temp.id(ent, 'b1') $$;

-- Runs q as as_role (NULL: the owner) in organisation org (NULL: none), in a subtransaction. Returns ok:<rows> or
-- err:<sqlstate> <constraint> on <table>; an error undoes q, a success keeps it.
CREATE FUNCTION pg_temp.run(as_role text, org uuid, q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE n bigint; st text; con text; tbl text;
BEGIN
  BEGIN
    IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
    PERFORM set_config('app.org_id', coalesce(org::text, ''), true);
    EXECUTE q;
    GET DIAGNOSTICS n = ROW_COUNT;
    EXECUTE 'RESET ROLE';
    PERFORM set_config('app.org_id', '', true);
    RETURN 'ok:' || n;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, tbl = TABLE_NAME;
    RETURN 'err:' || st || ' ' || coalesce(con, '') || ' on ' || coalesce(tbl, '');
  END;
END $$;

-- Runs the scalar query q as as_role in organisation org and returns its text value; the role and org are reset.
CREATE FUNCTION pg_temp.val(as_role text, org uuid, q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE v text;
BEGIN
  IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
  PERFORM set_config('app.org_id', coalesce(org::text, ''), true);
  EXECUTE q INTO v;
  EXECUTE 'RESET ROLE';
  PERFORM set_config('app.org_id', '', true);
  RETURN v;
END $$;

-- An INSERT of one notice for person, of kind, with payload (SQL text, NULL: none), shift and roster; org NULL leaves
-- org_id to its default, current_org_id().
CREATE FUNCTION pg_temp.notice(org uuid, person uuid, kind text, payload text, shift uuid, roster uuid) RETURNS text
LANGUAGE sql STABLE AS $$
  SELECT format('INSERT INTO notifications (%s person_id, kind, payload, shift_id, roster_id, push_state) '
                'VALUES (%s %L, %L, %L::jsonb, %L, %L, ''none'')',
                CASE WHEN org IS NULL THEN '' ELSE 'org_id,' END,
                CASE WHEN org IS NULL THEN '' ELSE quote_literal(org) || ',' END, person, kind, payload, shift, roster)
$$;

-- The roster-change payload as notice.RosterChanged builds it, for a1's shift 07.
CREATE FUNCTION pg_temp.change_payload() RETURNS text LANGUAGE sql STABLE AS $$
  SELECT jsonb_build_object('cause', 'roster_changed', 'date', s.shift_date::text, 'code', t.code, 'label', t.label,
                            'unit', u.name)::text
    FROM public.shifts s
    JOIN public.shift_types t ON t.org_id = s.org_id AND t.id = s.shift_type_id
    JOIN public.units u ON u.org_id = s.org_id AND u.id = s.unit_id
   WHERE s.org_id = pg_temp.a('00') AND s.id = pg_temp.a('07')
$$;

CREATE TEMP TABLE checks (n int PRIMARY KEY, name text NOT NULL, expected text, actual text);
-- notifications' constraints as 0023 leaves them.
CREATE TEMP TABLE constraints_0023 AS
SELECT conname::text, contype::text, convalidated, pg_get_constraintdef(oid) AS def
  FROM pg_constraint WHERE conrelid = 'public.notifications'::regclass;
CREATE TEMP TABLE fx_orgs (k text);
INSERT INTO fx_orgs VALUES ('a1'), ('b1');

-- === fixtures ===
INSERT INTO orgs (id, name) SELECT pg_temp.id('00', k), 'test-org-' || k FROM fx_orgs;
INSERT INTO units (id, org_id, parent_id, name, is_trading_boundary)
SELECT pg_temp.id('01', k), pg_temp.id('00', k), NULL, 'test-unit-' || k, true FROM fx_orgs;
INSERT INTO tracks (id, org_id, name) SELECT pg_temp.id('02', k), pg_temp.id('00', k), 'test-track-' || k FROM fx_orgs;
INSERT INTO ranks (id, org_id, track_id, name, level)
SELECT pg_temp.id('03', k), pg_temp.id('00', k), pg_temp.id('02', k), 'test-rank-' || k, 1 FROM fx_orgs;
-- A person needs a home unit, checked at commit in a transaction scoped to their organisation: one org at a time.
SELECT set_config('app.org_id', pg_temp.a('00')::text, true);
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id)
VALUES (pg_temp.a('04'), pg_temp.a('00'), 'TS04a1', 'test-person-a1', pg_temp.a('02'), pg_temp.a('03'));
INSERT INTO memberships (org_id, person_id, unit_id, is_home) VALUES (pg_temp.a('00'), pg_temp.a('04'), pg_temp.a('01'), true);
SET CONSTRAINTS ALL IMMEDIATE;
SET CONSTRAINTS ALL DEFERRED;
SELECT set_config('app.org_id', pg_temp.b('00')::text, true);
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id)
VALUES (pg_temp.b('04'), pg_temp.b('00'), 'TS04b1', 'test-person-b1', pg_temp.b('02'), pg_temp.b('03'));
INSERT INTO memberships (org_id, person_id, unit_id, is_home) VALUES (pg_temp.b('00'), pg_temp.b('04'), pg_temp.b('01'), true);
SET CONSTRAINTS ALL IMMEDIATE;
SET CONSTRAINTS ALL DEFERRED;
SELECT set_config('app.org_id', '', true);
INSERT INTO rosters (id, org_id, unit_id, month)
SELECT pg_temp.id('05', k), pg_temp.id('00', k), pg_temp.id('01', k), '2030-01-01' FROM fx_orgs;
INSERT INTO shift_types (id, org_id, code, label, start_minute, length_minutes, colour, track_id)
SELECT pg_temp.id('06', k), pg_temp.id('00', k), 'TST', 'test-shift-' || k, 480, 480, '#112233', pg_temp.id('02', k) FROM fx_orgs;
INSERT INTO shifts (id, org_id, roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id,
                    holder_id, rostered_holder_id, starts_at, ends_at)
SELECT pg_temp.id('07', k), pg_temp.id('00', k), pg_temp.id('05', k), pg_temp.id('01', k), '2030-01-01', date '2030-01-11',
       pg_temp.id('06', k), pg_temp.id('02', k), pg_temp.id('03', k), pg_temp.id('04', k), pg_temp.id('04', k),
       timestamptz '2030-01-11 08:00+00', timestamptz '2030-01-11 16:00+00'
  FROM fx_orgs;

-- Notices from before 0024: a holder's own cancellation, a request, and a digest with its payload.
INSERT INTO notifications (id, org_id, person_id, kind, shift_id, payload, push_state) VALUES
 (pg_temp.a('e1'), pg_temp.a('00'), pg_temp.a('04'), 'trade.cancelled', pg_temp.a('07'), NULL, 'none'),
 (pg_temp.a('e2'), pg_temp.a('00'), pg_temp.a('04'), 'trade.requested', pg_temp.a('07'), NULL, 'none'),
 (pg_temp.a('e3'), pg_temp.a('00'), pg_temp.a('04'), 'digest.daily', NULL,
    jsonb_build_object('shiftIds', jsonb_build_array(pg_temp.a('07')), 'total', 1), 'none');

-- === cases before 0024 ===
INSERT INTO checks VALUES
 (1, 'AC-64 B1 the database is at 0023: 0023 recorded, 0024 not', 'true,false',
    EXISTS (SELECT 1 FROM schema_migrations WHERE version = '0023_keep_traded_shifts') || ','
    || EXISTS (SELECT 1 FROM schema_migrations WHERE version LIKE '0024%'));
INSERT INTO checks VALUES
 (2, 'AC-64 B2 before 0024 a trade.cancelled notice with the roster-change payload is refused',
    'err:23514 notifications_payload_check on notifications',
    pg_temp.run(NULL, NULL, pg_temp.notice(pg_temp.a('00'), pg_temp.a('04'), 'trade.cancelled', pg_temp.change_payload(),
                                           pg_temp.a('07'), NULL)));

COMMIT;
