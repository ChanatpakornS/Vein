-- dialect: postgres   (source: src/server/internal/db/migrations/0021_notice_delivery.sql, which uses jsonb, SECURITY DEFINER, SET search_path, make_interval and array_agg(DISTINCT ...); RLS via current_org_id() in 0016/0021; style from testdata/migration0020_cases.sql)
--
-- Case list for migration 0021 (VEIN-099): notifications push columns and kinds, listings.reminded_at,
-- digest_subscriptions, orgs_with_notice_work(p_now timestamptz) RETURNS uuid[].
-- Run as the schema owner (role vein, allowed to SET ROLE vein_app) in a FRESH, EMPTY scratch database migrated to
-- the head (0001..0021). It is NOT safe to assume any other database is disposable: one case compares the whole,
-- unfiltered result of the function with '{}', which only an empty schema guarantees. Other cases look only at
-- fixture orgs (ids c0210000-...). By hand:
--   psql -v ON_ERROR_STOP=1 -f migration0021_cases.sql "$VEIN_TEST_ADMIN_URL"
-- Postgres DDL is transactional: one transaction that ends in ROLLBACK. Nothing is kept. Setup creates only
-- pg_temp objects (functions, temp tables); it never alters a real table.
-- Case names start with the acceptance criterion they prove: AC-47 outbox, reminder, push columns; AC-48 in-app
-- only; AC-49 digest; AC-58 tenancy and the reviewed definer.
-- Fixture UUIDs: c0210000-0000-4000-8000- || <2 hex entity> || 00000000 || <2 hex org key>.
--   In case text, #EEKK expands to that literal (EE entity, KK org key).
-- Entities: 00 org, 01 unit, 02 track, 03 rank, 04/14/24/34 persons, 05 roster, 06 shift type, 7n shift n,
--   8n listing n, 9n request n, en notice n.
-- Org keys: a1 tenant A, b1 tenant B (generic cases). Definer scenarios, T = 2030-01-10 12:00 UTC is p_now:
--   notices   c1 pending push_after NULL, c2 pending push_after = T, c3 pending T+1s, c4 sending T-1s, c5 sending T+1s,
--             c6 sent/unlinked/no_channel/failed/none (never due)
--   reminders (cutoff 24h unless noted) d1 start T+36h, d2 T+36h+1s, d3 T+24h, d4 T+24h+1s, d5 pending T+30h,
--             d6 open no request, d7 only a withdrawn request, d8 already reminded, d9 cancelled,
--             da cutoff 48h start T+54h, db cutoff 48h start T+30h, dc vacancy no request, dd vacancy active request
--   digests   (org tz Asia/Bangkok = T local 19:00 on 2030-01-10) e1 send 18:00 never sent, e2 19:00, e3 19:01,
--             e4 sent today, e5 sent yesterday, e6 tz UTC send 18:00, e7 tz UTC send 12:00,
--             e8 tz Pacific/Kiritimati (local 02:00 on 2030-01-11) send 01:00 last sent 2030-01-10
--   f1        one pending notice + one due digest + one reminder (appears once)

BEGIN;

-- === setup ===
CREATE FUNCTION pg_temp.id(ent text, k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT ('c0210000-0000-4000-8000-' || ent || repeat('0', 10 - length(ent)) || k)::uuid
$$;

-- #EEKK -> quoted fixture uuid (quotes around the token are absorbed).
CREATE FUNCTION pg_temp.tok(s text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT regexp_replace(s, '''?#([0-9a-f]{2})([0-9a-f]{2})''?', '''c0210000-0000-4000-8000-\1' || '00000000' || '\2''', 'g')
$$;

-- Runs prep statements then q in a sub-transaction that is always undone. as_role NULL = stay the owner;
-- as_org NULL = leave app.org_id alone, '' = blank. Returns 'ok' (statement) or the single text value (query),
-- or 'ERR <sqlstate> <constraint>' ('ERR 23502 <column>' for NOT NULL).
CREATE FUNCTION pg_temp.t(as_role text, as_org text, prep text[], q text, want_val boolean) RETURNS text
LANGUAGE plpgsql AS $$
DECLARE v text; st text; con text; col text; s text; qq text; pp text[]; org text;
BEGIN
  qq := pg_temp.tok(q);
  org := trim(both '''' from pg_temp.tok(as_org));
  SELECT coalesce(array_agg(pg_temp.tok(u.p) ORDER BY u.i), ARRAY[]::text[]) INTO pp FROM unnest(prep) WITH ORDINALITY u(p, i);
  BEGIN
    BEGIN
      IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
      IF org IS NOT NULL THEN PERFORM set_config('app.org_id', org, true); END IF;
      FOREACH s IN ARRAY pp LOOP EXECUTE s; END LOOP;
      IF want_val THEN EXECUTE qq INTO v; ELSE EXECUTE qq; v := 'ok'; END IF;
      RAISE EXCEPTION 'undo' USING ERRCODE = 'P0099';
    EXCEPTION WHEN SQLSTATE 'P0099' THEN NULL;
    END;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, col = COLUMN_NAME;
    RETURN btrim('ERR ' || st || ' ' || CASE WHEN st = '23502' THEN coalesce(col, '') ELSE coalesce(con, '') END);
  END;
  RETURN coalesce(v, 'NULL');
END $$;

CREATE FUNCTION pg_temp.ok(as_role text, as_org text, q text, prep text[] DEFAULT NULL) RETURNS text
LANGUAGE sql AS $$ SELECT pg_temp.t(as_role, as_org, prep, q, false) $$;
CREATE FUNCTION pg_temp.val(as_role text, as_org text, q text, prep text[] DEFAULT NULL) RETURNS text
LANGUAGE sql AS $$ SELECT pg_temp.t(as_role, as_org, prep, q, true) $$;
-- Rows an UPDATE or DELETE touched, as text.
CREATE FUNCTION pg_temp.touched(as_role text, as_org text, stmt text, prep text[] DEFAULT NULL) RETURNS text
LANGUAGE sql AS $$ SELECT pg_temp.t(as_role, as_org, prep, 'WITH u AS (' || stmt || ' RETURNING 1) SELECT count(*)::text FROM u', true) $$;

-- notifications INSERT as person #04a1 (org A). Values are raw literals; NULL arguments become SQL NULL.
CREATE FUNCTION pg_temp.nt(kind text, st text DEFAULT 'none', tries text DEFAULT '0', pushed text DEFAULT NULL,
  payload text DEFAULT NULL, shift text DEFAULT NULL, roster text DEFAULT NULL) RETURNS text LANGUAGE sql AS $$
  SELECT 'INSERT INTO notifications (person_id, kind, shift_id, roster_id, push_state, push_tries, pushed_at, payload) VALUES (''#04a1'', '
    || quote_nullable(kind) || ', ' || quote_nullable(shift) || ', ' || quote_nullable(roster) || ', ' || quote_nullable(st) || ', '
    || quote_nullable(tries) || ', ' || quote_nullable(pushed) || ', ' || quote_nullable(payload) || ')'
$$;

-- digest_subscriptions INSERT. send_at and opted are raw SQL fragments ('NULL' = explicit null); omitted send_at = column default.
CREATE FUNCTION pg_temp.ds(person text DEFAULT '#34a1', send_at text DEFAULT NULL, org text DEFAULT NULL,
  opted text DEFAULT 'timestamptz ''2030-01-01 00:00+00''') RETURNS text LANGUAGE sql AS $$
  SELECT 'INSERT INTO digest_subscriptions (' || CASE WHEN org IS NULL THEN '' ELSE 'org_id, ' END
    || CASE WHEN send_at IS NULL THEN '' ELSE 'send_at, ' END || 'person_id, opted_in_at) VALUES ('
    || CASE WHEN org IS NULL THEN '' ELSE quote_literal(org) || ', ' END
    || CASE WHEN send_at IS NULL THEN '' ELSE send_at || ', ' END
    || quote_nullable(person) || ', ' || opted || ')'
$$;

CREATE TEMP TABLE checks (n serial, name text, expected text, actual text);
CREATE TEMP TABLE fx_org (k text, cutoff int, tz text);
CREATE TEMP TABLE fx_notice (k text, n int, st text, off interval);
CREATE TEMP TABLE fx_listing (k text, state text, kind text, off interval, req text, reminded boolean);
CREATE TEMP TABLE fx_sub (k text, send_at time, last_sent date);

-- === fixtures ===
INSERT INTO fx_org VALUES
 ('a1', 24, 'Asia/Bangkok'), ('b1', 24, 'Asia/Bangkok'),
 ('c1', 24, 'Asia/Bangkok'), ('c2', 24, 'Asia/Bangkok'), ('c3', 24, 'Asia/Bangkok'), ('c4', 24, 'Asia/Bangkok'),
 ('c5', 24, 'Asia/Bangkok'), ('c6', 24, 'Asia/Bangkok'),
 ('d1', 24, 'Asia/Bangkok'), ('d2', 24, 'Asia/Bangkok'), ('d3', 24, 'Asia/Bangkok'), ('d4', 24, 'Asia/Bangkok'),
 ('d5', 24, 'Asia/Bangkok'), ('d6', 24, 'Asia/Bangkok'), ('d7', 24, 'Asia/Bangkok'), ('d8', 24, 'Asia/Bangkok'),
 ('d9', 24, 'Asia/Bangkok'), ('da', 48, 'Asia/Bangkok'), ('db', 48, 'Asia/Bangkok'), ('dc', 24, 'Asia/Bangkok'),
 ('dd', 24, 'Asia/Bangkok'),
 ('e1', 24, 'Asia/Bangkok'), ('e2', 24, 'Asia/Bangkok'), ('e3', 24, 'Asia/Bangkok'), ('e4', 24, 'Asia/Bangkok'),
 ('e5', 24, 'Asia/Bangkok'), ('e6', 24, 'UTC'), ('e7', 24, 'UTC'), ('e8', 24, 'Pacific/Kiritimati'),
 ('f1', 24, 'Asia/Bangkok');

INSERT INTO fx_notice VALUES
 ('c1', 1, 'pending', NULL), ('c2', 1, 'pending', interval '0'), ('c3', 1, 'pending', interval '1 second'),
 ('c4', 1, 'sending', interval '-1 second'), ('c5', 1, 'sending', interval '1 second'),
 ('c6', 1, 'sent', NULL), ('c6', 2, 'unlinked', NULL), ('c6', 3, 'no_channel', NULL), ('c6', 4, 'failed', NULL), ('c6', 5, 'none', NULL),
 ('f1', 1, 'pending', NULL);

INSERT INTO fx_listing VALUES
 ('d1', 'open', 'release', interval '36 hours', 'active', false),
 ('d2', 'open', 'release', interval '36 hours' + interval '1 second', 'active', false),
 ('d3', 'open', 'release', interval '24 hours', 'active', false),
 ('d4', 'open', 'release', interval '24 hours' + interval '1 second', 'active', false),
 ('d5', 'pending', 'release', interval '30 hours', 'picked', false),
 ('d6', 'open', 'release', interval '30 hours', NULL, false),
 ('d7', 'open', 'release', interval '30 hours', 'withdrawn', false),
 ('d8', 'open', 'release', interval '30 hours', 'active', true),
 ('d9', 'cancelled', 'release', interval '30 hours', NULL, false),
 ('da', 'open', 'release', interval '54 hours', 'active', false),
 ('db', 'open', 'release', interval '30 hours', 'active', false),
 ('dc', 'open', 'vacancy', interval '30 hours', NULL, false),
 ('dd', 'open', 'vacancy', interval '30 hours', 'active', false),
 ('f1', 'open', 'release', interval '30 hours', 'active', false);

INSERT INTO fx_sub VALUES
 ('e1', '18:00', NULL), ('e2', '19:00', NULL), ('e3', '19:01', NULL), ('e4', '18:00', '2030-01-10'),
 ('e5', '18:00', '2030-01-09'), ('e6', '18:00', NULL), ('e7', '12:00', NULL), ('e8', '01:00', '2030-01-10'),
 ('f1', '18:00', NULL);

INSERT INTO orgs (id, name, trade_cutoff_hours, time_zone) SELECT pg_temp.id('00', k), 'test-org-' || k, cutoff, tz FROM fx_org;
INSERT INTO units (id, org_id, parent_id, name, is_trading_boundary)
SELECT pg_temp.id('01', k), pg_temp.id('00', k), NULL, 'test-unit-' || k, true FROM fx_org;
INSERT INTO tracks (id, org_id, name) SELECT pg_temp.id('02', k), pg_temp.id('00', k), 'test-track-' || k FROM fx_org;
INSERT INTO ranks (id, org_id, track_id, name, level)
SELECT pg_temp.id('03', k), pg_temp.id('00', k), pg_temp.id('02', k), 'test-rank-' || k, 1 FROM fx_org;
-- Person 04 in every org (the second INSERT); A also has 14, 24 (subscribed, deleted by a case) and 34 (never
-- subscribed); B has 34.
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id)
SELECT pg_temp.id(p.ent, o.k), pg_temp.id('00', o.k), 'TS' || p.ent || o.k, 'test-person-' || p.ent || '-' || o.k,
       pg_temp.id('02', o.k), pg_temp.id('03', o.k)
  FROM fx_org o JOIN (VALUES ('14', 'a1'), ('24', 'a1'), ('34', 'a1'), ('34', 'b1')) p(ent, k) ON p.k = o.k;
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id)
SELECT pg_temp.id('04', k), pg_temp.id('00', k), 'TS04' || k, 'test-person-04-' || k, pg_temp.id('02', k), pg_temp.id('03', k)
  FROM fx_org;
INSERT INTO rosters (id, org_id, unit_id, month)
SELECT pg_temp.id('05', k), pg_temp.id('00', k), pg_temp.id('01', k), '2030-01-01' FROM fx_org;
INSERT INTO shift_types (id, org_id, code, label, start_minute, length_minutes, colour, track_id)
SELECT pg_temp.id('06', k), pg_temp.id('00', k), 'TST', 'test-shift-' || k, 480, 480, '#112233', pg_temp.id('02', k) FROM fx_org;
INSERT INTO shifts (id, org_id, roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id, starts_at, ends_at)
SELECT pg_temp.id(v.ent, v.k), pg_temp.id('00', v.k), pg_temp.id('05', v.k), pg_temp.id('01', v.k), '2030-01-01', v.d,
       pg_temp.id('06', v.k), pg_temp.id('02', v.k), pg_temp.id('03', v.k), v.s, v.s + interval '8 hours'
  FROM (VALUES ('71', 'a1', date '2030-01-10', timestamptz '2030-01-10 08:00+00'),
               ('72', 'a1', date '2030-01-11', timestamptz '2030-01-11 08:00+00'),
               ('73', 'a1', date '2030-01-12', timestamptz '2030-01-12 08:00+00'),
               ('71', 'b1', date '2030-01-10', timestamptz '2030-01-10 08:00+00')) v(ent, k, d, s);
INSERT INTO shifts (id, org_id, roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id, starts_at, ends_at)
SELECT pg_temp.id('71', k), pg_temp.id('00', k), pg_temp.id('05', k), pg_temp.id('01', k), '2030-01-01', '2030-01-10',
       pg_temp.id('06', k), pg_temp.id('02', k), pg_temp.id('03', k),
       timestamptz '2030-01-10 12:00+00' + off, timestamptz '2030-01-10 12:00+00' + off + interval '8 hours'
  FROM fx_listing;
INSERT INTO listings (id, org_id, shift_id, kind, listed_by, state, closed_at, reminded_at)
SELECT pg_temp.id('81', k), pg_temp.id('00', k), pg_temp.id('71', k), kind, pg_temp.id('04', k),
       CASE WHEN state = 'cancelled' THEN 'cancelled' ELSE 'open' END,
       CASE WHEN state = 'cancelled' THEN now() END,
       CASE WHEN reminded THEN timestamptz '2030-01-09 00:00+00' END
  FROM fx_listing;
INSERT INTO listings (id, org_id, shift_id, kind, listed_by, state)
VALUES (pg_temp.id('81', 'a1'), pg_temp.id('00', 'a1'), pg_temp.id('71', 'a1'), 'release', pg_temp.id('04', 'a1'), 'open');
INSERT INTO trade_requests (id, org_id, listing_id, requester_id, state, closed_at)
SELECT pg_temp.id('91', k), pg_temp.id('00', k), pg_temp.id('81', k), pg_temp.id('04', k), req,
       CASE WHEN req = 'withdrawn' THEN now() END
  FROM fx_listing WHERE req IS NOT NULL;
UPDATE listings l
   SET state = 'pending', picked_request_id = pg_temp.id('91', f.k)
  FROM fx_listing f
 WHERE f.state = 'pending' AND l.org_id = pg_temp.id('00', f.k) AND l.id = pg_temp.id('81', f.k);

INSERT INTO notifications (id, org_id, person_id, kind, roster_id, shift_id) VALUES
 (pg_temp.id('e1', 'a1'), pg_temp.id('00', 'a1'), pg_temp.id('04', 'a1'), 'roster.published', pg_temp.id('05', 'a1'), NULL),
 (pg_temp.id('e2', 'a1'), pg_temp.id('00', 'a1'), pg_temp.id('04', 'a1'), 'trade.withdrawn',  NULL, pg_temp.id('71', 'a1')),
 (pg_temp.id('e3', 'a1'), pg_temp.id('00', 'a1'), pg_temp.id('04', 'a1'), 'shift.flagged',    NULL, pg_temp.id('71', 'a1')),
 (pg_temp.id('e4', 'a1'), pg_temp.id('00', 'a1'), pg_temp.id('04', 'a1'), 'trade.requested',  NULL, pg_temp.id('71', 'a1')),
 (pg_temp.id('e1', 'b1'), pg_temp.id('00', 'b1'), pg_temp.id('04', 'b1'), 'trade.requested',  NULL, pg_temp.id('71', 'b1'));
INSERT INTO notifications (id, org_id, person_id, kind, push_state, push_after, pushed_at)
SELECT pg_temp.id('e' || n, k), pg_temp.id('00', k), pg_temp.id('04', k), 'trade.requested', st,
       CASE WHEN off IS NULL THEN NULL ELSE timestamptz '2030-01-10 12:00+00' + off END,
       CASE WHEN st = 'sent' THEN timestamptz '2030-01-10 12:00+00' END
  FROM fx_notice;

INSERT INTO digest_subscriptions (org_id, person_id, opted_in_at, last_sent_on)
SELECT pg_temp.id('00', k), pg_temp.id(ent, k), timestamptz '2030-01-01 00:00+00', date '2030-01-10'
  FROM (VALUES ('04', 'a1'), ('14', 'a1'), ('24', 'a1'), ('04', 'b1')) v(ent, k);
INSERT INTO digest_subscriptions (org_id, person_id, send_at, opted_in_at, last_sent_on)
SELECT pg_temp.id('00', k), pg_temp.id('04', k), send_at, timestamptz '2030-01-01 00:00+00', last_sent FROM fx_sub;

-- === verification ===
-- ---- A. push columns, defaults, backfill, pushed/tries checks, reminded_at (AC-47) ----
INSERT INTO checks (name, expected, actual)
SELECT 'AC-47 column ' || c.tbl || '.' || c.col || ' is ' || c.want, c.want,
       coalesce((SELECT data_type || '|' || is_nullable || '|' || coalesce(column_default, 'NULL')
                   FROM information_schema.columns
                  WHERE table_schema = 'public' AND table_name = c.tbl AND column_name = c.col), 'missing')
  FROM (VALUES ('notifications', 'push_state', 'text|NO|''none''::text'),
               ('notifications', 'push_tries', 'integer|NO|0'),
               ('notifications', 'push_after', 'timestamp with time zone|YES|NULL'),
               ('notifications', 'pushed_at',  'timestamp with time zone|YES|NULL'),
               ('notifications', 'payload',    'jsonb|YES|NULL'),
               ('listings',      'reminded_at', 'timestamp with time zone|YES|NULL')) c(tbl, col, want);
INSERT INTO checks (name, expected, actual)
SELECT 'AC-47 backfill: the 5 notices written without push columns all read none/0/NULL/NULL/NULL', '5', count(*)::text
  FROM notifications
 WHERE (org_id, id) IN ((pg_temp.id('00', 'a1'), pg_temp.id('e1', 'a1')), (pg_temp.id('00', 'a1'), pg_temp.id('e2', 'a1')),
                        (pg_temp.id('00', 'a1'), pg_temp.id('e3', 'a1')), (pg_temp.id('00', 'a1'), pg_temp.id('e4', 'a1')),
                        (pg_temp.id('00', 'b1'), pg_temp.id('e1', 'b1')))
   AND push_state = 'none' AND push_tries = 0 AND push_after IS NULL AND pushed_at IS NULL AND payload IS NULL;
INSERT INTO checks (name, expected, actual)
SELECT 'AC-47 push_state ' || s || ' accepted', 'ok',
       pg_temp.ok('vein_app', '#00a1', pg_temp.nt('trade.requested', s, pushed => CASE WHEN s = 'sent' THEN '2030-01-10 12:00+00' END))
  FROM unnest(ARRAY['none', 'pending', 'sending', 'sent', 'unlinked', 'no_channel', 'failed']) s;
INSERT INTO checks (name, expected, actual)
SELECT 'AC-47 push_state ' || quote_literal(s) || ' refused', 'ERR 23514 notifications_push_state_check',
       pg_temp.ok('vein_app', '#00a1', pg_temp.nt('trade.requested', s))
  FROM unnest(ARRAY['queued', '', 'PENDING']) s;
INSERT INTO checks (name, expected, actual)
SELECT 'AC-47 push_state NULL refused', 'ERR 23502 push_state', pg_temp.ok('vein_app', '#00a1', pg_temp.nt('trade.requested', NULL));
INSERT INTO checks (name, expected, actual)
SELECT 'AC-47 push_tries ' || coalesce(t, 'NULL') || ' ' || CASE WHEN t IN ('0', '10') THEN 'accepted' ELSE 'refused' END,
       CASE WHEN t IN ('0', '10') THEN 'ok' WHEN t IS NULL THEN 'ERR 23502 push_tries' ELSE 'ERR 23514 notifications_push_tries_check' END,
       pg_temp.ok('vein_app', '#00a1', pg_temp.nt('trade.requested', 'pending', t))
  FROM unnest(ARRAY['0', '10', '-1', '11', NULL]) t;
INSERT INTO checks (name, expected, actual)
SELECT 'AC-47 sent without pushed_at refused', 'ERR 23514 notifications_pushed_check',
       pg_temp.ok('vein_app', '#00a1', pg_temp.nt('trade.requested', 'sent'));
INSERT INTO checks (name, expected, actual)
SELECT 'AC-47 ' || s || ' with pushed_at refused', 'ERR 23514 notifications_pushed_check',
       pg_temp.ok('vein_app', '#00a1', pg_temp.nt('trade.requested', s, pushed => '2030-01-10 12:00+00'))
  FROM unnest(ARRAY['pending', 'none', 'failed']) s;
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-47 claim: pending -> sending, push_tries + 1, push_after set (1 row)', '1',
  pg_temp.touched('vein_app', '#00a1',
    $q$UPDATE notifications SET push_state = 'sending', push_tries = push_tries + 1, push_after = timestamptz '2030-01-10 12:05+00' WHERE org_id = #00a1 AND id = #e4a1$q$,
    ARRAY[$p$UPDATE notifications SET push_state = 'pending' WHERE org_id = #00a1 AND id = #e4a1$p$])),
 ('AC-47 pending -> sent without pushed_at refused', 'ERR 23514 notifications_pushed_check',
  pg_temp.touched('vein_app', '#00a1',
    $q$UPDATE notifications SET push_state = 'sent' WHERE org_id = #00a1 AND id = #e4a1$q$,
    ARRAY[$p$UPDATE notifications SET push_state = 'pending' WHERE org_id = #00a1 AND id = #e4a1$p$])),
 ('AC-47 pending -> sent with pushed_at (1 row)', '1',
  pg_temp.touched('vein_app', '#00a1',
    $q$UPDATE notifications SET push_state = 'sent', pushed_at = timestamptz '2030-01-10 12:06+00' WHERE org_id = #00a1 AND id = #e4a1$q$,
    ARRAY[$p$UPDATE notifications SET push_state = 'pending' WHERE org_id = #00a1 AND id = #e4a1$p$])),
 ('AC-47 sent -> pending keeping pushed_at refused', 'ERR 23514 notifications_pushed_check',
  pg_temp.touched('vein_app', '#00a1',
    $q$UPDATE notifications SET push_state = 'pending' WHERE org_id = #00a1 AND id = #e4a1$q$,
    ARRAY[$p$UPDATE notifications SET push_state = 'sent', pushed_at = timestamptz '2030-01-10 12:06+00' WHERE org_id = #00a1 AND id = #e4a1$p$])),
 ('AC-47 push_tries 11 on an existing notice refused', 'ERR 23514 notifications_push_tries_check',
  pg_temp.touched('vein_app', '#00a1',
    $q$UPDATE notifications SET push_tries = 11 WHERE org_id = #00a1 AND id = #e4a1$q$));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-47 the 7 named notifications constraints 0021 adds or replaces exist', '7',
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text FROM pg_constraint WHERE conrelid = 'public.notifications'::regclass AND conname IN (
     'notifications_push_state_check', 'notifications_push_tries_check', 'notifications_in_app_only', 'notifications_pushed_check',
     'notifications_payload_check', 'notifications_digest_check', 'notifications_kind_check')$q$)),
 ('AC-47 notifications_to_push is a partial index on (org_id, created_at, id)', 'true',
  pg_temp.val(NULL, NULL, $q$SELECT (pg_get_indexdef('public.notifications_to_push'::regclass) LIKE '%(org_id, created_at, id) WHERE %')::text$q$));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-47 a new listing has reminded_at NULL', 'NULL',
  pg_temp.val('vein_app', '#00a1', $q$WITH i AS (INSERT INTO listings (shift_id, kind, listed_by) VALUES (#73a1, 'release', #04a1) RETURNING *)
     SELECT coalesce(reminded_at::text, 'NULL') FROM i$q$)),
 ('AC-47 fixture listing 81a1 has reminded_at NULL', 'NULL',
  pg_temp.val('vein_app', '#00a1', $q$SELECT coalesce(reminded_at::text, 'NULL') FROM listings WHERE org_id = #00a1 AND id = #81a1$q$)),
 ('AC-47 vein_app records the reminder and reads it back', 'true',
  pg_temp.val('vein_app', '#00a1', $q$SELECT (reminded_at = timestamptz '2030-01-10 00:00+00')::text FROM listings WHERE org_id = #00a1 AND id = #81a1$q$,
    ARRAY[$p$UPDATE listings SET reminded_at = timestamptz '2030-01-10 00:00+00' WHERE org_id = #00a1 AND id = #81a1$p$])),
 ('AC-47 reminded_at can be cleared again', 'NULL',
  pg_temp.val('vein_app', '#00a1', $q$SELECT coalesce(reminded_at::text, 'NULL') FROM listings WHERE org_id = #00a1 AND id = #81a1$q$,
    ARRAY[$p$UPDATE listings SET reminded_at = timestamptz '2030-01-10 00:00+00' WHERE org_id = #00a1 AND id = #81a1$p$,
          $p$UPDATE listings SET reminded_at = NULL WHERE org_id = #00a1 AND id = #81a1$p$])),
 ('AC-58 org B cannot set org A listing 81a1 reminded_at (0 rows)', '0',
  pg_temp.touched('vein_app', '#00b1', $q$UPDATE listings SET reminded_at = timestamptz '2030-01-10 00:00+00' WHERE org_id = #00a1 AND id = #81a1$q$));

-- ---- B. notifications_in_app_only (AC-48) ----
INSERT INTO checks (name, expected, actual)
SELECT 'AC-48 ' || k || ' queued as ' || s || ' refused', 'ERR 23514 notifications_in_app_only',
       pg_temp.ok('vein_app', '#00a1', pg_temp.nt(k, s))
  FROM unnest(ARRAY['trade.withdrawn', 'shift.flagged']) k CROSS JOIN unnest(ARRAY['pending', 'sending', 'unlinked', 'no_channel', 'failed']) s;
INSERT INTO checks (name, expected, actual)
SELECT 'AC-48 ' || k || ' as sent (with pushed_at) refused', 'ERR 23514 notifications_in_app_only',
       pg_temp.ok('vein_app', '#00a1', pg_temp.nt(k, 'sent', pushed => '2030-01-10 12:00+00'))
  FROM unnest(ARRAY['trade.withdrawn', 'shift.flagged']) k;
INSERT INTO checks (name, expected, actual)
SELECT 'AC-48 ' || k || ' as none accepted', 'ok', pg_temp.ok('vein_app', '#00a1', pg_temp.nt(k, 'none'))
  FROM unnest(ARRAY['trade.withdrawn', 'shift.flagged']) k;
INSERT INTO checks (name, expected, actual)
SELECT 'AC-48 ' || k || ' pending (LINE carries it) accepted', 'ok',
       pg_temp.ok('vein_app', '#00a1', CASE WHEN k = 'roster.published' THEN pg_temp.nt(k, 'pending', roster => '#05a1') ELSE pg_temp.nt(k, 'pending') END)
  FROM unnest(ARRAY['roster.published', 'trade.requested', 'trade.picked', 'trade.approved', 'trade.rejected', 'trade.declined',
                    'trade.cancelled', 'trade.expired', 'trade.fyi', 'shift.reassigned', 'trade.reminder']) k;
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-48 existing withdrawal e2a1 cannot be moved to pending', 'ERR 23514 notifications_in_app_only',
  pg_temp.touched('vein_app', '#00a1', $q$UPDATE notifications SET push_state = 'pending' WHERE org_id = #00a1 AND id = #e2a1$q$)),
 ('AC-48 existing flag e3a1 cannot be moved to pending', 'ERR 23514 notifications_in_app_only',
  pg_temp.touched('vein_app', '#00a1', $q$UPDATE notifications SET push_state = 'pending' WHERE org_id = #00a1 AND id = #e3a1$q$)),
 ('AC-48 a pending notice cannot be turned into a withdrawal', 'ERR 23514 notifications_in_app_only',
  pg_temp.touched('vein_app', '#00a1', $q$UPDATE notifications SET kind = 'trade.withdrawn' WHERE org_id = #00a1 AND id = #e4a1$q$,
    ARRAY[$p$UPDATE notifications SET push_state = 'pending' WHERE org_id = #00a1 AND id = #e4a1$p$]));

-- ---- C. new kinds and the digest payload (AC-49) ----
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-49 trade.reminder as none accepted', 'ok', pg_temp.ok('vein_app', '#00a1', pg_temp.nt('trade.reminder', 'none'))),
 ('AC-49 digest.daily pending with a payload object accepted', 'ok',
  pg_temp.ok('vein_app', '#00a1', pg_temp.nt('digest.daily', 'pending', payload => '{"shift_ids":["test-shift-1"],"count":1}'))),
 ('AC-49 digest.daily none with a payload accepted', 'ok',
  pg_temp.ok('vein_app', '#00a1', pg_temp.nt('digest.daily', 'none', payload => '{"shift_ids":[],"count":0}'))),
 ('AC-49 digest.daily with an empty object payload accepted (contents are not checked by the database)', 'ok',
  pg_temp.ok('vein_app', '#00a1', pg_temp.nt('digest.daily', 'pending', payload => '{}'))),
 ('AC-49 digest.daily without a payload refused', 'ERR 23514 notifications_payload_check',
  pg_temp.ok('vein_app', '#00a1', pg_temp.nt('digest.daily', 'pending'))),
 ('AC-49 payload on a non-digest notice refused', 'ERR 23514 notifications_payload_check',
  pg_temp.ok('vein_app', '#00a1', pg_temp.nt('trade.requested', 'pending', payload => '{"count":1}'))),
 ('AC-49 digest payload [] (array) refused', 'ERR 23514 notifications_payload_check',
  pg_temp.ok('vein_app', '#00a1', pg_temp.nt('digest.daily', 'pending', payload => '[]'))),
 ('AC-49 digest payload JSON null refused', 'ERR 23514 notifications_payload_check',
  pg_temp.ok('vein_app', '#00a1', pg_temp.nt('digest.daily', 'pending', payload => 'null'))),
 ('AC-49 digest payload "x" (string) refused', 'ERR 23514 notifications_payload_check',
  pg_temp.ok('vein_app', '#00a1', pg_temp.nt('digest.daily', 'pending', payload => '"x"'))),
 ('AC-49 digest.daily naming a shift_id refused', 'ERR 23514 notifications_digest_check',
  pg_temp.ok('vein_app', '#00a1', pg_temp.nt('digest.daily', 'pending', payload => '{"count":1}', shift => '#71a1')));
INSERT INTO checks (name, expected, actual)
SELECT 'AC-49 kind ' || coalesce(quote_literal(k), 'NULL') || ' refused',
       CASE WHEN k IS NULL THEN 'ERR 23502 kind' ELSE 'ERR 23514 notifications_kind_check' END,
       pg_temp.ok('vein_app', '#00a1', pg_temp.nt(k, 'none'))
  FROM unnest(ARRAY['trade.unknown', 'Digest.Daily', '', NULL]) k;
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-49 notifications_kind_check names trade.reminder and digest.daily', 'true',
  pg_temp.val(NULL, NULL, $q$SELECT (pg_get_constraintdef(oid) LIKE '%trade.reminder%' AND pg_get_constraintdef(oid) LIKE '%digest.daily%')::text
     FROM pg_constraint WHERE conrelid = 'public.notifications'::regclass AND conname = 'notifications_kind_check'$q$));

-- ---- E. digest_subscriptions (AC-49 shape, AC-58 tenancy) ----
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-49 subscription defaults: org from session, send_at 18:00:00, nothing sent or covered', 'true|18:00:00|NULL|NULL',
  pg_temp.val('vein_app', '#00a1', $q$WITH i AS (INSERT INTO digest_subscriptions (person_id, opted_in_at) VALUES (#34a1, timestamptz '2030-01-01 00:00+00') RETURNING *)
     SELECT (org_id = #00a1)::text || '|' || send_at::text || '|' || coalesce(last_sent_on::text, 'NULL') || '|' || coalesce(covered_until::text, 'NULL') FROM i$q$));
INSERT INTO checks (name, expected, actual)
SELECT 'AC-49 send_at ' || t || ' ' || CASE WHEN t IN ('00:00', '06:30', '23:59') THEN 'accepted' ELSE 'refused' END,
       CASE WHEN t IN ('00:00', '06:30', '23:59') THEN 'ok' ELSE 'ERR 23514 digest_subscriptions_send_at_check' END,
       pg_temp.ok('vein_app', '#00a1', pg_temp.ds(send_at => quote_literal(t)))
  FROM unnest(ARRAY['00:00', '06:30', '23:59', '18:00:30', '18:00:00.5', '23:59:59']) t;
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-49 send_at NULL refused', 'ERR 23502 send_at', pg_temp.ok('vein_app', '#00a1', pg_temp.ds(send_at => 'NULL'))),
 ('AC-49 second subscription for the same person refused', 'ERR 23505 digest_subscriptions_pkey',
  pg_temp.ok('vein_app', '#00a1', pg_temp.ds('#04a1'))),
 ('AC-49 opting out (delete) then in again accepted', 'ok',
  pg_temp.ok('vein_app', '#00a1', pg_temp.ds('#04a1'),
    ARRAY[$p$DELETE FROM digest_subscriptions WHERE org_id = #00a1 AND person_id = #04a1$p$])),
 ('AC-49 person_id NULL refused', 'ERR 23502 person_id',
  pg_temp.ok('vein_app', '#00a1', $q$INSERT INTO digest_subscriptions (person_id, opted_in_at) VALUES (NULL, now())$q$)),
 ('AC-49 opted_in_at NULL refused', 'ERR 23502 opted_in_at', pg_temp.ok('vein_app', '#00a1', pg_temp.ds(opted => 'NULL'))),
 ('AC-58 org_id NULL (owner, written explicitly) refused', 'ERR 23502 org_id',
  pg_temp.ok(NULL, NULL, $q$INSERT INTO digest_subscriptions (org_id, person_id, opted_in_at) VALUES (NULL, #34a1, now())$q$)),
 ('AC-58 vein_app in org A subscribing org B person 04b1 refused by the composite FK', 'ERR 23503 digest_subscriptions_person_fk',
  pg_temp.ok('vein_app', '#00a1', pg_temp.ds('#04b1'))),
 ('AC-58 owner: org A with org B person refused by the composite FK', 'ERR 23503 digest_subscriptions_person_fk',
  pg_temp.ok(NULL, NULL, pg_temp.ds('#04b1', org => '#00a1'))),
 ('AC-58 owner: org B with org A person refused by the composite FK', 'ERR 23503 digest_subscriptions_person_fk',
  pg_temp.ok(NULL, NULL, pg_temp.ds('#04a1', org => '#00b1'))),
 ('AC-49 person that does not exist refused', 'ERR 23503 digest_subscriptions_person_fk',
  pg_temp.ok('vein_app', '#00a1', pg_temp.ds('#f4a1'))),
 ('AC-58 vein_app with no org set cannot insert (any error)', 'ERR',
  left(pg_temp.ok('vein_app', '', pg_temp.ds('#34a1')), 3)),
 ('AC-49 control: person 24a1 has 1 subscription before the person is deleted', '1',
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text FROM digest_subscriptions WHERE org_id = #00a1 AND person_id = #24a1$q$)),
 ('AC-49 deleting person 24a1 deletes their subscription (ON DELETE CASCADE)', '0',
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text FROM digest_subscriptions WHERE org_id = #00a1 AND person_id = #24a1$q$,
    ARRAY[$p$DELETE FROM persons WHERE org_id = #00a1 AND id = #24a1$p$])),
 ('AC-49 the cascade leaves org A''s other 2 subscriptions', '2',
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text FROM digest_subscriptions WHERE org_id = #00a1$q$,
    ARRAY[$p$DELETE FROM persons WHERE org_id = #00a1 AND id = #24a1$p$])),
 ('AC-49 the cascade leaves org B''s subscription', '1',
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text FROM digest_subscriptions WHERE org_id = #00b1$q$,
    ARRAY[$p$DELETE FROM persons WHERE org_id = #00a1 AND id = #24a1$p$]));
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-58 vein_app in org A sees its 3 fixture subscriptions', '3',
  pg_temp.val('vein_app', '#00a1', $q$SELECT count(*)::text FROM digest_subscriptions WHERE person_id::text LIKE 'c0210000-%'$q$)),
 ('AC-58 vein_app in org B sees its 1 fixture subscription', '1',
  pg_temp.val('vein_app', '#00b1', $q$SELECT count(*)::text FROM digest_subscriptions WHERE person_id::text LIKE 'c0210000-%'$q$)),
 ('AC-58 vein_app with a blank org sees 0 fixture subscriptions', '0',
  pg_temp.val('vein_app', '', $q$SELECT count(*)::text FROM digest_subscriptions WHERE person_id::text LIKE 'c0210000-%'$q$)),
 ('AC-58 vein_app in org A sees 0 of org B''s rows', '0',
  pg_temp.val('vein_app', '#00a1', $q$SELECT count(*)::text FROM digest_subscriptions WHERE org_id = #00b1$q$)),
 ('AC-58 vein_app in org A reads no row of another org (must be 0)', '0',
  pg_temp.val('vein_app', '#00a1', $q$SELECT count(*) FILTER (WHERE org_id <> #00a1)::text FROM digest_subscriptions$q$)),
 ('AC-58 owner sees all 4 core fixture subscriptions (control)', '4',
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text FROM digest_subscriptions WHERE org_id IN (#00a1, #00b1)$q$)),
 ('AC-58 org A updating org B''s subscription touches 0 rows', '0',
  pg_temp.touched('vein_app', '#00a1', $q$UPDATE digest_subscriptions SET send_at = '07:00' WHERE org_id = #00b1 AND person_id = #04b1$q$)),
 ('AC-58 org A deleting org B''s subscription touches 0 rows', '0',
  pg_temp.touched('vein_app', '#00a1', $q$DELETE FROM digest_subscriptions WHERE org_id = #00b1 AND person_id = #04b1$q$)),
 ('AC-58 org A updating its own subscription touches 1 row', '1',
  pg_temp.touched('vein_app', '#00a1', $q$UPDATE digest_subscriptions SET send_at = '07:00' WHERE org_id = #00a1 AND person_id = #04a1$q$)),
 ('AC-58 org A deleting its own subscription (opt out) touches 1 row', '1',
  pg_temp.touched('vein_app', '#00a1', $q$DELETE FROM digest_subscriptions WHERE org_id = #00a1 AND person_id = #04a1$q$)),
 ('AC-58 org A moving its row to org B refused by WITH CHECK', 'ERR 42501',
  pg_temp.touched('vein_app', '#00a1', $q$UPDATE digest_subscriptions SET org_id = #00b1 WHERE org_id = #00a1 AND person_id = #14a1$q$)),
 ('AC-58 org A inserting a row for org B refused by WITH CHECK', 'ERR 42501',
  pg_temp.ok('vein_app', '#00a1', pg_temp.ds('#34b1', org => '#00b1'))),
 ('AC-58 digest_subscriptions has row-level security enabled', 'true',
  pg_temp.val(NULL, NULL, $q$SELECT relrowsecurity::text FROM pg_class WHERE oid = 'public.digest_subscriptions'::regclass$q$)),
 ('AC-58 exactly one policy: tenant_isolation, ALL, USING and WITH CHECK on org_id = current_org_id()', '1|tenant_isolation|ALL|true|true',
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text || '|' || string_agg(policyname || '|' || cmd || '|' || (qual LIKE '%org_id = current_org_id()%')::text
     || '|' || (with_check LIKE '%org_id = current_org_id()%')::text, ',') FROM pg_policies
     WHERE schemaname = 'public' AND tablename = 'digest_subscriptions'$q$)),
 ('AC-58 digest_subscriptions has exactly 4 pkey/fkey/check constraints', '4',
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text FROM pg_constraint WHERE conrelid = 'public.digest_subscriptions'::regclass AND contype IN ('p', 'f', 'c')$q$)),
 ('AC-58 vein_app is neither superuser nor BYPASSRLS (RLS applies to it)', 'true',
  pg_temp.val(NULL, NULL, $q$SELECT (NOT rolsuper AND NOT rolbypassrls)::text FROM pg_roles WHERE rolname = 'vein_app'$q$));

-- ---- F. orgs_with_notice_work (AC-47, AC-49, AC-58) ----
CREATE TEMP TABLE due AS SELECT pg_temp.val('vein_app', '', $q$SELECT ARRAY(SELECT x FROM unnest(public.orgs_with_notice_work(timestamptz '2030-01-10 12:00+00')) x
  WHERE x::text LIKE 'c0210000-%' ORDER BY x)::text$q$) AS arr;
CREATE TEMP TABLE due_1970 AS SELECT pg_temp.val('vein_app', '', $q$SELECT ARRAY(SELECT x FROM unnest(public.orgs_with_notice_work(timestamptz '1970-01-01 00:00+00')) x
  WHERE x::text LIKE 'c0210000-%' ORDER BY x)::text$q$) AS arr;
INSERT INTO checks (name, expected, actual)
SELECT v.ac || ' at T: org ' || v.k || ' ' || v.why, v.want, (due.arr LIKE '%' || pg_temp.id('00', v.k)::text || '%')::text
  FROM due, (VALUES
   ('AC-47', 'c1', 'pending, push_after NULL: due', 'true'),
   ('AC-47', 'c2', 'pending, push_after = T: due', 'true'),
   ('AC-47', 'c3', 'pending, push_after T+1s: not due', 'false'),
   ('AC-47', 'c4', 'sending, push_after T-1s (claim expired): due', 'true'),
   ('AC-47', 'c5', 'sending, push_after T+1s (claim live): not due', 'false'),
   ('AC-47', 'c6', 'sent, unlinked, no_channel, failed, none: not due', 'false'),
   ('AC-47', 'd1', 'open with active request, start-cutoff-12h = T exactly: due', 'true'),
   ('AC-47', 'd2', 'one second before the window: not due', 'false'),
   ('AC-47', 'd3', 'start-cutoff = T exactly (window is exclusive): not due', 'false'),
   ('AC-47', 'd4', 'start-cutoff = T+1s: due', 'true'),
   ('AC-47', 'd5', 'pending listing without needing a live request: due', 'true'),
   ('AC-47', 'd6', 'open, no request: not due', 'false'),
   ('AC-47', 'd7', 'open, only a withdrawn request: not due', 'false'),
   ('AC-47', 'd8', 'already reminded (reminded_at set): not due', 'false'),
   ('AC-47', 'd9', 'cancelled listing: not due', 'false'),
   ('AC-47', 'da', 'cutoff 48h, start T+54h: due', 'true'),
   ('AC-47', 'db', 'cutoff 48h, start T+30h (past the cutoff): not due', 'false'),
   ('AC-47', 'dc', 'vacancy, no request: not due', 'false'),
   ('AC-47', 'dd', 'vacancy with an active request: due', 'true'),
   ('AC-49', 'e1', 'send 18:00 local 19:00, never sent: due', 'true'),
   ('AC-49', 'e2', 'send_at = local time exactly: due', 'true'),
   ('AC-49', 'e3', 'send_at one minute later: not due', 'false'),
   ('AC-49', 'e4', 'already sent on the local date: not due', 'false'),
   ('AC-49', 'e5', 'last sent yesterday: due', 'true'),
   ('AC-49', 'e6', 'org time zone UTC (12:00), send 18:00: not due', 'false'),
   ('AC-49', 'e7', 'org time zone UTC (12:00), send 12:00: due', 'true'),
   ('AC-49', 'e8', 'org time zone Kiritimati, local date already 2030-01-11: due', 'true'),
   ('AC-47', 'f1', 'notice, reminder and digest all due: due', 'true')) v(ac, k, why, want);
INSERT INTO checks (name, expected, actual)
SELECT 'AC-58 at T: exactly the due fixture orgs, sorted, each once (f1 has three sources)',
       (SELECT array_agg(pg_temp.id('00', k) ORDER BY pg_temp.id('00', k))::text
          FROM (VALUES ('c1'), ('c2'), ('c4'), ('d1'), ('d4'), ('d5'), ('da'), ('dd'), ('e1'), ('e2'), ('e5'), ('e7'), ('e8'), ('f1')) v(k)),
       arr FROM due;
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-47 p_now in 1970: no fixture org is due except those with push_after NULL (c1, f1)',
  (SELECT array_agg(pg_temp.id('00', k) ORDER BY pg_temp.id('00', k))::text FROM (VALUES ('c1'), ('f1')) v(k)),
  (SELECT arr FROM due_1970)),
 ('AC-58 p_now in 1970 with fixture notices removed: empty array, not NULL (unfiltered; needs a fresh schema)', '{}',
  pg_temp.val(NULL, NULL, $q$SELECT coalesce(public.orgs_with_notice_work(timestamptz '1970-01-01 00:00+00')::text, 'NULL')$q$,
    ARRAY[$p$DELETE FROM notifications WHERE org_id::text LIKE 'c0210000-%'$p$])),
 ('AC-58 NULL p_now returns NULL (STRICT), as vein_app', 'NULL',
  pg_temp.val('vein_app', '', $q$SELECT coalesce(public.orgs_with_notice_work(NULL::timestamptz)::text, 'NULL')$q$)),
 ('AC-58 vein_app with a blank org sees 0 fixture notifications directly (RLS hides the work the function found)', '0',
  pg_temp.val('vein_app', '', $q$SELECT count(*)::text FROM public.notifications WHERE org_id::text LIKE 'c0210000-%'$q$)),
 ('AC-58 vein_app with a blank org sees 0 fixture listings directly', '0',
  pg_temp.val('vein_app', '', $q$SELECT count(*)::text FROM public.listings WHERE org_id::text LIKE 'c0210000-%'$q$)),
 ('AC-58 owner sees all fixture notifications (control)', ((SELECT count(*) FROM fx_notice) + 5)::text,
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text FROM public.notifications WHERE org_id::text LIKE 'c0210000-%'$q$));
INSERT INTO checks (name, expected, actual)
SELECT 'AC-58 ' || t.name, t.want, t.got FROM (
  SELECT p.oid, p.prosecdef, p.proisstrict, p.provolatile, p.proretset, p.prorettype, p.proowner, p.proconfig, p.proacl, p.prolang
    FROM pg_proc p WHERE p.oid = 'public.orgs_with_notice_work(timestamptz)'::regprocedure) f,
  LATERAL (VALUES
   ('is SECURITY DEFINER', 'true', f.prosecdef::text),
   ('is STRICT', 'true', f.proisstrict::text),
   ('is STABLE', 's', f.provolatile::text),
   ('is LANGUAGE sql', 'sql', (SELECT lanname::text FROM pg_language WHERE oid = f.prolang)),
   ('search_path pinned to exactly pg_catalog, pg_temp, no other setting', 'search_path=pg_catalog, pg_temp',
      coalesce(array_to_string(f.proconfig, ' | '), 'NULL')),
   ('owned by the owner of public.orgs', 'true',
      (f.proowner = (SELECT relowner FROM pg_class WHERE oid = 'public.orgs'::regclass))::text),
   ('returns uuid[] only (IDs, not a table or set)', 'uuid[] false', format_type(f.prorettype, NULL) || ' ' || f.proretset::text),
   ('PUBLIC holds no EXECUTE', '0',
      (SELECT count(*)::text FROM aclexplode(coalesce(f.proacl, acldefault('f', f.proowner))) a
        WHERE a.privilege_type = 'EXECUTE' AND a.grantee = 0)),
   ('EXECUTE granted to vein_app alone besides the owner', 'vein_app',
      (SELECT coalesce(string_agg(pg_get_userbyid(a.grantee)::text, ',' ORDER BY 1), 'none')
         FROM aclexplode(coalesce(f.proacl, acldefault('f', f.proowner))) a
        WHERE a.privilege_type = 'EXECUTE' AND a.grantee <> f.proowner)),
   ('vein_app can execute it', 'true', has_function_privilege('vein_app', f.oid, 'EXECUTE')::text)
  ) t(name, want, got);
INSERT INTO checks (name, expected, actual) VALUES
 ('AC-58 every element returned for p_now in 2031 is an id in orgs (must be 0 strays)', '0',
  pg_temp.val(NULL, NULL, $q$SELECT count(*)::text FROM unnest(public.orgs_with_notice_work(timestamptz '2031-01-01 00:00+00')) x
     WHERE NOT EXISTS (SELECT 1 FROM public.orgs o WHERE o.id = x)$q$));

SELECT n, name, expected, actual, CASE WHEN actual IS NOT DISTINCT FROM expected THEN 'PASS' ELSE 'FAIL' END AS result
  FROM checks
UNION ALL
SELECT 9999, 'TOTAL failures (must be 0)', '0', count(*)::text, CASE WHEN count(*) = 0 THEN 'PASS' ELSE 'FAIL' END
  FROM checks WHERE actual IS DISTINCT FROM expected
ORDER BY 1;

-- === teardown ===
-- Everything above (fixtures, temp tables, pg_temp functions) lives in this transaction and is undone here.
ROLLBACK;
