-- dialect: postgres   (source: src/server/internal/db/migrations/0019_trading.sql, which uses gen_random_uuid(), RLS and ON DELETE SET NULL (col list), so PG 15+; conventions from testdata/migration0016_cases.sql and migration0018_cases.sql)
--
-- Case list for migration 0019 (VEIN-082): listings, trade_requests, trade_decisions and
-- notifications.shift_id with the new notice kinds.
-- Run by TestAC27AC52AC58Migration0019Cases as the schema owner (role vein, allowed to SET ROLE
-- vein_app), with migrations 0001..0019 applied. Fixtures use fixed IDs no other test uses, and every
-- count of rows is limited to them, so the test database's other rows do not matter. By hand:
--   psql -v ON_ERROR_STOP=1 -f migration0019_cases.sql "$VEIN_TEST_ADMIN_URL"
-- Postgres DDL is transactional: the whole script is one transaction that ends in ROLLBACK, and every
-- case runs in a sub-transaction that is undone. Nothing is kept.
--
-- Fixture UUIDs are c0190000-0000-4000-8000-00000000 || <4 hex>. In case text, #xxxx expands to that
-- literal: first char = entity (0 org, 1 unit, 2 track, 3 rank, 4 person, 5 roster, 6 shift type,
-- 7 shift, 8 listing, 9 request, d decision, e notice), second = org (a or b), f = "no such row".
-- Helpers (all return 'PASS ...' or 'FAIL ...'):
--   ok(label, role, org, q [, prep])             q must succeed
--   bad(label, role, org, q, states [, con, prep]) q must fail with one of the '|'-listed SQLSTATEs / constraints
--   eq(label, role, org, q, want [, prep])        q returns one text value that must equal want
-- role NULL = stay the owner; org NULL = app.org_id not set. prep statements run first, same role.

BEGIN;

-- === setup ===
CREATE FUNCTION pg_temp.tok(s text) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT regexp_replace(s, '''?#([0-9a-f]{4})''?', '''c0190000-0000-4000-8000-00000000\1''', 'g')
$$;

CREATE FUNCTION pg_temp.t(label text, as_role text, as_org text, prep text[], q text,
                          want_val text, want_states text, want_con text) RETURNS text
LANGUAGE plpgsql AS $$
DECLARE v text; st text; con text; msg text; s text; qq text; org text; pp text[];
BEGIN
  qq := pg_temp.tok(q);
  org := trim(both '''' from pg_temp.tok(as_org));
  SELECT coalesce(array_agg(pg_temp.tok(u.p) ORDER BY u.i), ARRAY[]::text[]) INTO pp FROM unnest(prep) WITH ORDINALITY u(p, i);
  BEGIN
    BEGIN
      IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
      IF org IS NOT NULL THEN PERFORM set_config('app.org_id', org, true); END IF;
      FOREACH s IN ARRAY pp LOOP EXECUTE s; END LOOP;
      IF want_val IS NULL THEN EXECUTE qq; ELSE EXECUTE qq INTO v; END IF;
      RAISE EXCEPTION 'undo' USING ERRCODE = 'P0099';
    EXCEPTION WHEN SQLSTATE 'P0099' THEN NULL;
    END;
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, msg = MESSAGE_TEXT;
    IF want_states IS NOT NULL AND st = ANY (string_to_array(want_states, '|'))
       AND (want_con IS NULL OR con = ANY (string_to_array(want_con, '|'))) THEN
      RETURN 'PASS ' || label || ' [error ' || st || ' ' || coalesce(con, '') || ']';
    END IF;
    RETURN 'FAIL ' || label || ': got error ' || st || ' ' || coalesce(con, '') || ' ' || msg
           || '; want ' || coalesce('error ' || want_states || ' ' || coalesce(want_con, ''), 'value ' || coalesce(want_val, 'success'));
  END;
  IF want_states IS NOT NULL THEN
    RETURN 'FAIL ' || label || ': succeeded; want error ' || want_states || ' ' || coalesce(want_con, '');
  END IF;
  IF want_val IS NULL THEN RETURN 'PASS ' || label || ' [ok]'; END IF;
  IF v IS NOT DISTINCT FROM want_val THEN
    RETURN 'PASS ' || label || ' [expected=' || want_val || ' actual=' || coalesce(v, 'NULL') || ']';
  END IF;
  RETURN 'FAIL ' || label || ': expected=' || want_val || ' actual=' || coalesce(v, 'NULL');
END $$;

CREATE FUNCTION pg_temp.ok(label text, as_role text, as_org text, q text, prep text[] DEFAULT NULL) RETURNS text
LANGUAGE sql AS $$ SELECT pg_temp.t(label, as_role, as_org, prep, q, NULL, NULL, NULL) $$;
CREATE FUNCTION pg_temp.bad(label text, as_role text, as_org text, q text, states text, con text DEFAULT NULL,
                            prep text[] DEFAULT NULL) RETURNS text
LANGUAGE sql AS $$ SELECT pg_temp.t(label, as_role, as_org, prep, q, NULL, states, con) $$;
CREATE FUNCTION pg_temp.eq(label text, as_role text, as_org text, q text, want text, prep text[] DEFAULT NULL) RETURNS text
LANGUAGE sql AS $$ SELECT pg_temp.t(label, as_role, as_org, prep, q, want, NULL, NULL) $$;

-- INSERT generators. Defaults make a valid row; org_id and id are left to the column defaults unless given.
CREATE FUNCTION pg_temp.li(shift text DEFAULT '#7a03', kind text DEFAULT 'release', lby text DEFAULT '#4a01',
  on_top int DEFAULT NULL, reason text DEFAULT NULL, state text DEFAULT 'open', picked text DEFAULT NULL,
  closed boolean DEFAULT false, id text DEFAULT NULL, org text DEFAULT NULL) RETURNS text LANGUAGE sql AS $$
  SELECT 'INSERT INTO listings (' || CASE WHEN org IS NULL THEN '' ELSE 'org_id, ' END
    || CASE WHEN id IS NULL THEN '' ELSE 'id, ' END
    || 'shift_id, kind, listed_by, on_top, reason, state, picked_request_id, closed_at) VALUES ('
    || CASE WHEN org IS NULL THEN '' ELSE quote_literal(org) || ', ' END
    || CASE WHEN id IS NULL THEN '' ELSE quote_literal(id) || ', ' END
    || quote_nullable(shift) || ', ' || quote_nullable(kind) || ', ' || quote_nullable(lby) || ', '
    || quote_nullable(on_top::text) || ', ' || quote_nullable(reason) || ', ' || quote_nullable(state) || ', '
    || quote_nullable(picked) || ', ' || CASE WHEN closed THEN 'now()' ELSE 'NULL' END || ')'
$$;
CREATE FUNCTION pg_temp.rq(listing text DEFAULT '#8a02', requester text DEFAULT '#4a02', state text DEFAULT 'active',
  reason text DEFAULT NULL, closed boolean DEFAULT false, id text DEFAULT NULL, org text DEFAULT NULL) RETURNS text LANGUAGE sql AS $$
  SELECT 'INSERT INTO trade_requests (' || CASE WHEN org IS NULL THEN '' ELSE 'org_id, ' END
    || CASE WHEN id IS NULL THEN '' ELSE 'id, ' END
    || 'listing_id, requester_id, state, reason, closed_at) VALUES ('
    || CASE WHEN org IS NULL THEN '' ELSE quote_literal(org) || ', ' END
    || CASE WHEN id IS NULL THEN '' ELSE quote_literal(id) || ', ' END
    || quote_nullable(listing) || ', ' || quote_nullable(requester) || ', ' || quote_nullable(state) || ', '
    || quote_nullable(reason) || ', ' || CASE WHEN closed THEN 'now()' ELSE 'NULL' END || ')'
$$;
CREATE FUNCTION pg_temp.dc(shift text DEFAULT '#7a01', listing text DEFAULT '#8a01', request text DEFAULT '#9a01',
  outcome text DEFAULT 'approved', decided_by text DEFAULT '#4a03', holder text DEFAULT '#4a01', taker text DEFAULT '#4a02',
  reason text DEFAULT NULL, override boolean DEFAULT false, results text DEFAULT '[]',
  id text DEFAULT NULL, org text DEFAULT NULL) RETURNS text LANGUAGE sql AS $$
  SELECT 'INSERT INTO trade_decisions (' || CASE WHEN org IS NULL THEN '' ELSE 'org_id, ' END
    || CASE WHEN id IS NULL THEN '' ELSE 'id, ' END
    || 'shift_id, listing_id, request_id, outcome, decided_by, holder_id, taker_id, reason, override, results) VALUES ('
    || CASE WHEN org IS NULL THEN '' ELSE quote_literal(org) || ', ' END
    || CASE WHEN id IS NULL THEN '' ELSE quote_literal(id) || ', ' END
    || quote_nullable(shift) || ', ' || quote_nullable(listing) || ', ' || quote_nullable(request) || ', '
    || quote_nullable(outcome) || ', ' || quote_nullable(decided_by) || ', ' || quote_nullable(holder) || ', '
    || quote_nullable(taker) || ', ' || quote_nullable(reason) || ', ' || override::text || ', ' || quote_literal(results) || ')'
$$;

CREATE TEMP TABLE results (n serial, r text);

-- === fixtures ===
-- Org A (…0a01): Ann 4a01 (holder), Ben 4a02 (requester), Cat 4a03 (approver). Org B (…0b01): Bea 4b01, Bob 4b02.
-- Shifts A: 7a01 (listings 8a01 open release + 8a03 cancelled), 7a02 (vacancy listing 8a02 open, no holder),
--   7a03 (free, no listing), 7a05 (pending listing 8a05 with picked request 9a05).
-- Shifts B: 7b01 (listing 8b01 open), 7b02 (free).
INSERT INTO orgs (id, name) VALUES
 ('c0190000-0000-4000-8000-000000000a01', 'test-org-a'),
 ('c0190000-0000-4000-8000-000000000b01', 'test-org-b');
INSERT INTO units (id, org_id, parent_id, name, is_trading_boundary) VALUES
 ('c0190000-0000-4000-8000-000000001a01', 'c0190000-0000-4000-8000-000000000a01', NULL, 'test-unit-a', true),
 ('c0190000-0000-4000-8000-000000001b01', 'c0190000-0000-4000-8000-000000000b01', NULL, 'test-unit-b', true);
INSERT INTO tracks (id, org_id, name) VALUES
 ('c0190000-0000-4000-8000-000000002a01', 'c0190000-0000-4000-8000-000000000a01', 'test-track-a'),
 ('c0190000-0000-4000-8000-000000002b01', 'c0190000-0000-4000-8000-000000000b01', 'test-track-b');
INSERT INTO ranks (id, org_id, track_id, name, level) VALUES
 ('c0190000-0000-4000-8000-000000003a01', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000002a01', 'test-rank-a', 1),
 ('c0190000-0000-4000-8000-000000003b01', 'c0190000-0000-4000-8000-000000000b01', 'c0190000-0000-4000-8000-000000002b01', 'test-rank-b', 1);
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id) VALUES
 ('c0190000-0000-4000-8000-000000004a01', 'c0190000-0000-4000-8000-000000000a01', 'TA01', 'test-ann', 'c0190000-0000-4000-8000-000000002a01', 'c0190000-0000-4000-8000-000000003a01'),
 ('c0190000-0000-4000-8000-000000004a02', 'c0190000-0000-4000-8000-000000000a01', 'TA02', 'test-ben', 'c0190000-0000-4000-8000-000000002a01', 'c0190000-0000-4000-8000-000000003a01'),
 ('c0190000-0000-4000-8000-000000004a03', 'c0190000-0000-4000-8000-000000000a01', 'TA03', 'test-cat', 'c0190000-0000-4000-8000-000000002a01', 'c0190000-0000-4000-8000-000000003a01'),
 ('c0190000-0000-4000-8000-000000004b01', 'c0190000-0000-4000-8000-000000000b01', 'TB01', 'test-bea', 'c0190000-0000-4000-8000-000000002b01', 'c0190000-0000-4000-8000-000000003b01'),
 ('c0190000-0000-4000-8000-000000004b02', 'c0190000-0000-4000-8000-000000000b01', 'TB02', 'test-bob', 'c0190000-0000-4000-8000-000000002b01', 'c0190000-0000-4000-8000-000000003b01');
INSERT INTO rosters (id, org_id, unit_id, month) VALUES
 ('c0190000-0000-4000-8000-000000005a01', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000001a01', '2030-01-01'),
 ('c0190000-0000-4000-8000-000000005b01', 'c0190000-0000-4000-8000-000000000b01', 'c0190000-0000-4000-8000-000000001b01', '2030-01-01');
INSERT INTO shift_types (id, org_id, code, label, start_minute, length_minutes, colour, track_id) VALUES
 ('c0190000-0000-4000-8000-000000006a01', 'c0190000-0000-4000-8000-000000000a01', 'TST', 'test-shift-a', 480, 480, '#112233', 'c0190000-0000-4000-8000-000000002a01'),
 ('c0190000-0000-4000-8000-000000006b01', 'c0190000-0000-4000-8000-000000000b01', 'TST', 'test-shift-b', 480, 480, '#112233', 'c0190000-0000-4000-8000-000000002b01');
INSERT INTO shifts (id, org_id, roster_id, unit_id, month, shift_date, shift_type_id, track_id, min_rank_id, holder_id, rostered_holder_id, starts_at, ends_at) VALUES
 ('c0190000-0000-4000-8000-000000007a01', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000005a01', 'c0190000-0000-4000-8000-000000001a01', '2030-01-01', '2030-01-10', 'c0190000-0000-4000-8000-000000006a01', 'c0190000-0000-4000-8000-000000002a01', 'c0190000-0000-4000-8000-000000003a01', 'c0190000-0000-4000-8000-000000004a01', 'c0190000-0000-4000-8000-000000004a01', '2030-01-10 08:00+00', '2030-01-10 16:00+00'),
 ('c0190000-0000-4000-8000-000000007a02', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000005a01', 'c0190000-0000-4000-8000-000000001a01', '2030-01-01', '2030-01-11', 'c0190000-0000-4000-8000-000000006a01', 'c0190000-0000-4000-8000-000000002a01', 'c0190000-0000-4000-8000-000000003a01', NULL, NULL, '2030-01-11 08:00+00', '2030-01-11 16:00+00'),
 ('c0190000-0000-4000-8000-000000007a03', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000005a01', 'c0190000-0000-4000-8000-000000001a01', '2030-01-01', '2030-01-12', 'c0190000-0000-4000-8000-000000006a01', 'c0190000-0000-4000-8000-000000002a01', 'c0190000-0000-4000-8000-000000003a01', 'c0190000-0000-4000-8000-000000004a01', 'c0190000-0000-4000-8000-000000004a01', '2030-01-12 08:00+00', '2030-01-12 16:00+00'),
 ('c0190000-0000-4000-8000-000000007a05', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000005a01', 'c0190000-0000-4000-8000-000000001a01', '2030-01-01', '2030-01-14', 'c0190000-0000-4000-8000-000000006a01', 'c0190000-0000-4000-8000-000000002a01', 'c0190000-0000-4000-8000-000000003a01', 'c0190000-0000-4000-8000-000000004a01', 'c0190000-0000-4000-8000-000000004a01', '2030-01-14 08:00+00', '2030-01-14 16:00+00'),
 ('c0190000-0000-4000-8000-000000007b01', 'c0190000-0000-4000-8000-000000000b01', 'c0190000-0000-4000-8000-000000005b01', 'c0190000-0000-4000-8000-000000001b01', '2030-01-01', '2030-01-10', 'c0190000-0000-4000-8000-000000006b01', 'c0190000-0000-4000-8000-000000002b01', 'c0190000-0000-4000-8000-000000003b01', 'c0190000-0000-4000-8000-000000004b01', 'c0190000-0000-4000-8000-000000004b01', '2030-01-10 08:00+00', '2030-01-10 16:00+00'),
 ('c0190000-0000-4000-8000-000000007b02', 'c0190000-0000-4000-8000-000000000b01', 'c0190000-0000-4000-8000-000000005b01', 'c0190000-0000-4000-8000-000000001b01', '2030-01-01', '2030-01-11', 'c0190000-0000-4000-8000-000000006b01', 'c0190000-0000-4000-8000-000000002b01', 'c0190000-0000-4000-8000-000000003b01', 'c0190000-0000-4000-8000-000000004b01', 'c0190000-0000-4000-8000-000000004b01', '2030-01-11 08:00+00', '2030-01-11 16:00+00');
INSERT INTO listings (id, org_id, shift_id, kind, listed_by, on_top, reason, state, closed_at) VALUES
 ('c0190000-0000-4000-8000-000000008a01', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000007a01', 'release', 'c0190000-0000-4000-8000-000000004a01', 100, 'test-reason-1', 'open', NULL),
 ('c0190000-0000-4000-8000-000000008a02', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000007a02', 'vacancy', 'c0190000-0000-4000-8000-000000004a03', NULL, NULL, 'open', NULL),
 ('c0190000-0000-4000-8000-000000008a03', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000007a01', 'release', 'c0190000-0000-4000-8000-000000004a01', NULL, NULL, 'cancelled', now()),
 ('c0190000-0000-4000-8000-000000008a05', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000007a05', 'release', 'c0190000-0000-4000-8000-000000004a01', NULL, NULL, 'open', NULL),
 ('c0190000-0000-4000-8000-000000008b01', 'c0190000-0000-4000-8000-000000000b01', 'c0190000-0000-4000-8000-000000007b01', 'release', 'c0190000-0000-4000-8000-000000004b01', NULL, NULL, 'open', NULL);
INSERT INTO trade_requests (id, org_id, listing_id, requester_id, state, reason, closed_at) VALUES
 ('c0190000-0000-4000-8000-000000009a01', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000008a01', 'c0190000-0000-4000-8000-000000004a02', 'active', NULL, NULL),
 ('c0190000-0000-4000-8000-000000009a02', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000008a03', 'c0190000-0000-4000-8000-000000004a02', 'declined', 'test-declined', now()),
 ('c0190000-0000-4000-8000-000000009a05', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000008a05', 'c0190000-0000-4000-8000-000000004a02', 'picked', NULL, NULL),
 ('c0190000-0000-4000-8000-000000009b01', 'c0190000-0000-4000-8000-000000000b01', 'c0190000-0000-4000-8000-000000008b01', 'c0190000-0000-4000-8000-000000004b02', 'active', NULL, NULL);
UPDATE listings SET state = 'pending', picked_request_id = 'c0190000-0000-4000-8000-000000009a05'
 WHERE org_id = 'c0190000-0000-4000-8000-000000000a01' AND id = 'c0190000-0000-4000-8000-000000008a05';
INSERT INTO trade_decisions (id, org_id, shift_id, listing_id, request_id, outcome, decided_by, holder_id, taker_id, reason, override, results) VALUES
 ('c0190000-0000-4000-8000-00000000da01', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000007a01', 'c0190000-0000-4000-8000-000000008a03', 'c0190000-0000-4000-8000-000000009a02', 'rejected', 'c0190000-0000-4000-8000-000000004a03', 'c0190000-0000-4000-8000-000000004a01', 'c0190000-0000-4000-8000-000000004a02', 'test-rejected', false, '[]'),
 ('c0190000-0000-4000-8000-00000000da05', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000007a05', NULL, NULL, 'reassigned', 'c0190000-0000-4000-8000-000000004a03', 'c0190000-0000-4000-8000-000000004a01', 'c0190000-0000-4000-8000-000000004a02', 'test-reassigned', false, '[]'),
 ('c0190000-0000-4000-8000-00000000db01', 'c0190000-0000-4000-8000-000000000b01', 'c0190000-0000-4000-8000-000000007b01', 'c0190000-0000-4000-8000-000000008b01', 'c0190000-0000-4000-8000-000000009b01', 'rejected', 'c0190000-0000-4000-8000-000000004b01', 'c0190000-0000-4000-8000-000000004b01', 'c0190000-0000-4000-8000-000000004b02', NULL, false, '[]');
INSERT INTO notifications (id, org_id, person_id, kind, shift_id) VALUES
 ('c0190000-0000-4000-8000-00000000ea01', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000004a01', 'trade.requested', 'c0190000-0000-4000-8000-000000007a01'),
 ('c0190000-0000-4000-8000-00000000ea05', 'c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000004a01', 'trade.cancelled', 'c0190000-0000-4000-8000-000000007a05'),
 ('c0190000-0000-4000-8000-00000000eb01', 'c0190000-0000-4000-8000-000000000b01', 'c0190000-0000-4000-8000-000000004b01', 'trade.requested', 'c0190000-0000-4000-8000-000000007b01');

-- === verification ===
-- A. Defaults and accepted rows, as vein_app in org A.
INSERT INTO results (r)
SELECT pg_temp.eq('A1 listing with shift_id, kind, listed_by only: org A, open, nothing picked or closed', 'vein_app', '#0a01',
  $q$WITH i AS (INSERT INTO listings (shift_id, kind, listed_by) VALUES (#7a03, 'release', #4a01) RETURNING *)
     SELECT (org_id = #0a01 AND state = 'open' AND id IS NOT NULL AND picked_request_id IS NULL AND closed_at IS NULL
             AND created_at IS NOT NULL AND on_top IS NULL AND reason IS NULL)::text FROM i$q$, 'true')
UNION ALL SELECT pg_temp.ok('A2 on_top lower bound 1', 'vein_app', '#0a01', pg_temp.li(on_top => 1))
UNION ALL SELECT pg_temp.ok('A2 on_top upper bound 100000', 'vein_app', '#0a01', pg_temp.li(on_top => 100000))
UNION ALL SELECT pg_temp.ok('A2 reason of 1 character', 'vein_app', '#0a01', pg_temp.li(reason => 'x'))
UNION ALL SELECT pg_temp.ok('A2 reason of 500 characters', 'vein_app', '#0a01', pg_temp.li(reason => repeat('x', 500)))
UNION ALL SELECT pg_temp.eq('A3 release open -> pending with its request', 'vein_app', '#0a01',
  $q$SELECT state || ' ' || (closed_at IS NULL)::text FROM listings WHERE org_id = #0a01 AND id = #8a07$q$, 'pending true',
  ARRAY[pg_temp.li(id => '#8a07'), pg_temp.rq(id => '#9a07', listing => '#8a07'),
        $q$UPDATE listings SET state = 'pending', picked_request_id = #9a07 WHERE org_id = #0a01 AND id = #8a07$q$])
UNION ALL SELECT pg_temp.eq('A4 release pending -> approved, closed', 'vein_app', '#0a01',
  $q$SELECT state || ' ' || (closed_at IS NOT NULL)::text || ' ' || (picked_request_id = #9a07)::text FROM listings WHERE org_id = #0a01 AND id = #8a07$q$, 'approved true true',
  ARRAY[pg_temp.li(id => '#8a07'), pg_temp.rq(id => '#9a07', listing => '#8a07'),
        $q$UPDATE listings SET state = 'pending', picked_request_id = #9a07 WHERE org_id = #0a01 AND id = #8a07$q$,
        $q$UPDATE listings SET state = 'approved', closed_at = now() WHERE org_id = #0a01 AND id = #8a07$q$])
UNION ALL SELECT pg_temp.eq('A5 release open -> ' || s || ', closed', 'vein_app', '#0a01',
  $q$SELECT state || ' ' || (closed_at IS NOT NULL)::text FROM listings WHERE org_id = #0a01 AND id = #8a07$q$, s || ' true',
  ARRAY[pg_temp.li(id => '#8a07'),
        format($q$UPDATE listings SET state = %L, closed_at = now() WHERE org_id = #0a01 AND id = #8a07$q$, s)])
  FROM unnest(ARRAY['cancelled', 'expired']) s
UNION ALL SELECT pg_temp.eq('A6 vacancy open -> approved with the approver''s pick', 'vein_app', '#0a01',
  $q$SELECT state || ' ' || (closed_at IS NOT NULL)::text FROM listings WHERE org_id = #0a01 AND id = #8a07$q$, 'approved true',
  ARRAY[pg_temp.li(id => '#8a07', kind => 'vacancy', lby => '#4a03'), pg_temp.rq(id => '#9a07', listing => '#8a07'),
        $q$UPDATE listings SET state = 'approved', picked_request_id = #9a07, closed_at = now() WHERE org_id = #0a01 AND id = #8a07$q$])
UNION ALL SELECT pg_temp.ok('A7 vacancy ' || s || ' accepted', 'vein_app', '#0a01', pg_temp.li(kind => 'vacancy', lby => '#4a03', state => s, closed => true))
  FROM unnest(ARRAY['cancelled', 'expired']) s
UNION ALL SELECT pg_temp.ok('A8 a closed listing beside the shift''s active one (7a01 has 8a01 open)', 'vein_app', '#0a01',
  pg_temp.li(shift => '#7a01', state => 'cancelled', closed => true))
UNION ALL SELECT pg_temp.eq('A9 request with listing_id and requester_id only: org A, active, not closed', 'vein_app', '#0a01',
  $q$WITH i AS (INSERT INTO trade_requests (listing_id, requester_id) VALUES (#8a02, #4a02) RETURNING *)
     SELECT (org_id = #0a01 AND state = 'active' AND id IS NOT NULL AND closed_at IS NULL AND reason IS NULL AND created_at IS NOT NULL)::text FROM i$q$, 'true')
UNION ALL SELECT pg_temp.ok('A10 request closed as ' || s, 'vein_app', '#0a01', pg_temp.rq(state => s, closed => true))
  FROM unnest(ARRAY['approved', 'withdrawn', 'rejected', 'declined']) s
UNION ALL SELECT pg_temp.ok('A10 rejected request with a reason', 'vein_app', '#0a01', pg_temp.rq(state => 'rejected', reason => 'test-no', closed => true))
UNION ALL SELECT pg_temp.ok('A11 request again after withdrawing (old row closed)', 'vein_app', '#0a01',
  pg_temp.rq(listing => '#8a01', requester => '#4a02', id => '#9a08'),
  ARRAY[$q$UPDATE trade_requests SET state = 'withdrawn', closed_at = now() WHERE org_id = #0a01 AND id = #9a01$q$])
UNION ALL SELECT pg_temp.ok('A11 another person requests listing 8a01', 'vein_app', '#0a01', pg_temp.rq(listing => '#8a01', requester => '#4a03'))
UNION ALL SELECT pg_temp.ok('A11 same person requests another listing', 'vein_app', '#0a01', pg_temp.rq(listing => '#8a02', requester => '#4a02'))
UNION ALL SELECT pg_temp.eq('A12 decision defaults: org A, override false, decided_at set', 'vein_app', '#0a01',
  $q$WITH i AS (INSERT INTO trade_decisions (shift_id, listing_id, request_id, outcome, decided_by, taker_id, results)
        VALUES (#7a01, #8a01, #9a01, 'approved', #4a03, #4a02, '[]') RETURNING *)
     SELECT (org_id = #0a01 AND override = false AND decided_at IS NOT NULL AND id IS NOT NULL AND reason IS NULL AND holder_id IS NULL)::text FROM i$q$, 'true')
UNION ALL SELECT pg_temp.ok('A13 approved decision, no reason', 'vein_app', '#0a01', pg_temp.dc())
UNION ALL SELECT pg_temp.ok('A13 approved override with a reason', 'vein_app', '#0a01', pg_temp.dc(override => true, reason => 'test-override'))
UNION ALL SELECT pg_temp.ok('A13 rejected, no reason, no override', 'vein_app', '#0a01', pg_temp.dc(outcome => 'rejected'))
UNION ALL SELECT pg_temp.ok('A13 rejected override with a reason', 'vein_app', '#0a01', pg_temp.dc(outcome => 'rejected', override => true, reason => 'test-override-2'))
UNION ALL SELECT pg_temp.ok('A13 reassigned: no listing, no request, with reason', 'vein_app', '#0a01',
  pg_temp.dc(shift => '#7a03', listing => NULL, request => NULL, outcome => 'reassigned', reason => 'test-reassign'))
UNION ALL SELECT pg_temp.ok('A13 vacancy approval: holder absent', 'vein_app', '#0a01',
  pg_temp.dc(shift => '#7a02', listing => '#8a02', request => '#9a07', holder => NULL),
  ARRAY[pg_temp.rq(id => '#9a07', listing => '#8a02')])
UNION ALL SELECT pg_temp.ok('A13 reason of 500 characters', 'vein_app', '#0a01', pg_temp.dc(reason => repeat('x', 500)))
UNION ALL SELECT pg_temp.ok('A13 results with rule entries', 'vein_app', '#0a01', pg_temp.dc(results => '[{"rule":"rest","severity":"warn"}]'));

-- B. listings check constraints (one violation per case).
INSERT INTO results (r)
SELECT pg_temp.bad('B1 kind ' || quote_literal(k), 'vein_app', '#0a01', pg_temp.li(kind => k), '23514', 'listings_kind_check')
  FROM unnest(ARRAY['sale', 'Release', '']) k
UNION ALL SELECT pg_temp.bad('B2 on_top ' || n, 'vein_app', '#0a01', pg_temp.li(on_top => n), '23514', 'listings_on_top_check')
  FROM unnest(ARRAY[0, -1, 100001]) n
UNION ALL SELECT pg_temp.bad('B3 reason of ' || char_length(r) || ' characters', 'vein_app', '#0a01', pg_temp.li(reason => r), '23514', 'listings_reason_check')
  FROM unnest(ARRAY['', repeat('x', 501)]) r
UNION ALL SELECT pg_temp.bad('B4 state ' || quote_literal(s), 'vein_app', '#0a01', pg_temp.li(state => s, closed => true), '23514', 'listings_state_check')
  FROM unnest(ARRAY['done', 'Open', '']) s
UNION ALL SELECT pg_temp.bad('B5 open with a picked request', 'vein_app', '#0a01', pg_temp.li(picked => '#9a01'), '23514', 'listings_picked_check')
UNION ALL SELECT pg_temp.bad('B5 pending without a picked request', 'vein_app', '#0a01', pg_temp.li(state => 'pending'), '23514', 'listings_picked_check')
UNION ALL SELECT pg_temp.bad('B5 approved without a picked request', 'vein_app', '#0a01', pg_temp.li(state => 'approved', closed => true), '23514', 'listings_picked_check')
UNION ALL SELECT pg_temp.bad('B5 ' || s || ' with a picked request', 'vein_app', '#0a01', pg_temp.li(state => s, picked => '#9a01', closed => true), '23514', 'listings_picked_check')
  FROM unnest(ARRAY['cancelled', 'expired']) s
UNION ALL SELECT pg_temp.bad('B6 open with closed_at', 'vein_app', '#0a01', pg_temp.li(closed => true), '23514', 'listings_closed_check')
UNION ALL SELECT pg_temp.bad('B6 pending with closed_at', 'vein_app', '#0a01', pg_temp.li(state => 'pending', picked => '#9a01', closed => true), '23514', 'listings_closed_check')
UNION ALL SELECT pg_temp.bad('B6 ' || s || ' without closed_at', 'vein_app', '#0a01', pg_temp.li(state => s), '23514', 'listings_closed_check')
  FROM unnest(ARRAY['cancelled', 'expired']) s
UNION ALL SELECT pg_temp.bad('B6 approved without closed_at', 'vein_app', '#0a01', pg_temp.li(state => 'approved', picked => '#9a01'), '23514', 'listings_closed_check')
UNION ALL SELECT pg_temp.bad('B7 vacancy with on_top', 'vein_app', '#0a01', pg_temp.li(kind => 'vacancy', on_top => 5), '23514', 'listings_vacancy_check')
UNION ALL SELECT pg_temp.bad('B7 vacancy with a reason', 'vein_app', '#0a01', pg_temp.li(kind => 'vacancy', reason => 'test-x'), '23514', 'listings_vacancy_check')
UNION ALL SELECT pg_temp.bad('B7 vacancy pending', 'vein_app', '#0a01', pg_temp.li(kind => 'vacancy', state => 'pending', picked => '#9a01'), '23514', 'listings_vacancy_check')
UNION ALL SELECT pg_temp.bad('B7 vacancy cancelled with a reason', 'vein_app', '#0a01', pg_temp.li(kind => 'vacancy', reason => 'test-x', state => 'cancelled', closed => true), '23514', 'listings_vacancy_check')
UNION ALL SELECT pg_temp.bad('B8 NULL ' || c, NULL, NULL,
    format('INSERT INTO listings (org_id, shift_id, kind, listed_by, state, created_at) VALUES (#0a01, %s, %s, %s, %s, %s)',
      CASE WHEN c = 'shift_id' THEN 'NULL' ELSE '#7a03' END, CASE WHEN c = 'kind' THEN 'NULL' ELSE '''release''' END,
      CASE WHEN c = 'listed_by' THEN 'NULL' ELSE '#4a01' END, CASE WHEN c = 'state' THEN 'NULL' ELSE '''open''' END,
      CASE WHEN c = 'created_at' THEN 'NULL' ELSE 'now()' END), '23502')
  FROM unnest(ARRAY['shift_id', 'kind', 'listed_by', 'state', 'created_at']) c
UNION ALL SELECT pg_temp.bad('B8 NULL org_id (owner, written explicitly)', NULL, NULL,
  $q$INSERT INTO listings (org_id, shift_id, kind, listed_by) VALUES (NULL, #7a03, 'release', #4a01)$q$, '23502')
-- B9: the moves a later action will make, against the fixture listings.
UNION ALL SELECT pg_temp.bad('B9 open 8a01 -> pending without a pick', 'vein_app', '#0a01',
  $q$UPDATE listings SET state = 'pending' WHERE org_id = #0a01 AND id = #8a01$q$, '23514', 'listings_picked_check')
UNION ALL SELECT pg_temp.bad('B9 open 8a01 -> cancelled without closed_at', 'vein_app', '#0a01',
  $q$UPDATE listings SET state = 'cancelled' WHERE org_id = #0a01 AND id = #8a01$q$, '23514', 'listings_closed_check')
UNION ALL SELECT pg_temp.bad('B9 pending 8a05 loses its pick', 'vein_app', '#0a01',
  $q$UPDATE listings SET picked_request_id = NULL WHERE org_id = #0a01 AND id = #8a05$q$, '23514', 'listings_picked_check')
UNION ALL SELECT pg_temp.bad('B9 pending 8a05 -> open keeping the pick', 'vein_app', '#0a01',
  $q$UPDATE listings SET state = 'open' WHERE org_id = #0a01 AND id = #8a05$q$, '23514', 'listings_picked_check')
UNION ALL SELECT pg_temp.bad('B9 pending 8a05 gets closed_at', 'vein_app', '#0a01',
  $q$UPDATE listings SET closed_at = now() WHERE org_id = #0a01 AND id = #8a05$q$, '23514', 'listings_closed_check')
UNION ALL SELECT pg_temp.bad('B9 pending 8a05 -> approved without closed_at', 'vein_app', '#0a01',
  $q$UPDATE listings SET state = 'approved' WHERE org_id = #0a01 AND id = #8a05$q$, '23514', 'listings_closed_check')
UNION ALL SELECT pg_temp.bad('B9 pending 8a05 -> cancelled keeping the pick', 'vein_app', '#0a01',
  $q$UPDATE listings SET state = 'cancelled', closed_at = now() WHERE org_id = #0a01 AND id = #8a05$q$, '23514', 'listings_picked_check')
UNION ALL SELECT pg_temp.bad('B9 vacancy 8a02 gets on_top', 'vein_app', '#0a01',
  $q$UPDATE listings SET on_top = 5 WHERE org_id = #0a01 AND id = #8a02$q$, '23514', 'listings_vacancy_check')
UNION ALL SELECT pg_temp.bad('B9 vacancy 8a02 gets a reason', 'vein_app', '#0a01',
  $q$UPDATE listings SET reason = 'test-x' WHERE org_id = #0a01 AND id = #8a02$q$, '23514', 'listings_vacancy_check')
UNION ALL SELECT pg_temp.bad('B9 vacancy 8a02 -> pending', 'vein_app', '#0a01',
  $q$UPDATE listings SET state = 'pending', picked_request_id = #9a07 WHERE org_id = #0a01 AND id = #8a02$q$, '23514', 'listings_vacancy_check',
  ARRAY[pg_temp.rq(id => '#9a07', listing => '#8a02')])
UNION ALL SELECT pg_temp.bad('B9 release 8a01 (on_top, reason set) -> kind vacancy', 'vein_app', '#0a01',
  $q$UPDATE listings SET kind = 'vacancy' WHERE org_id = #0a01 AND id = #8a01$q$, '23514', 'listings_vacancy_check');

-- C. Keys and unique indexes.
INSERT INTO results (r)
SELECT pg_temp.bad('C1 listing with 8a01''s id in org A', 'vein_app', '#0a01', pg_temp.li(id => '#8a01'), '23505', 'listings_pkey')
UNION ALL SELECT pg_temp.ok('C2 8a01''s id in org B is another key', 'vein_app', '#0b01',
  pg_temp.li(id => '#8a01', shift => '#7b02', lby => '#4b01', org => '#0b01'))
UNION ALL SELECT pg_temp.bad('C3 second open listing on 7a01', 'vein_app', '#0a01', pg_temp.li(shift => '#7a01'), '23505', 'listings_one_active')
UNION ALL SELECT pg_temp.bad('C3 pending listing on 7a01', 'vein_app', '#0a01', pg_temp.li(shift => '#7a01', state => 'pending', picked => '#9a01'), '23505', 'listings_one_active')
UNION ALL SELECT pg_temp.bad('C3 release on vacancy shift 7a02', 'vein_app', '#0a01', pg_temp.li(shift => '#7a02'), '23505', 'listings_one_active')
UNION ALL SELECT pg_temp.bad('C4 reopening cancelled 8a03 beside open 8a01', 'vein_app', '#0a01',
  $q$UPDATE listings SET state = 'open', closed_at = NULL WHERE org_id = #0a01 AND id = #8a03$q$, '23505', 'listings_one_active')
UNION ALL SELECT pg_temp.ok('C5 shift is free again once its listing is ' || s, 'vein_app', '#0a01', pg_temp.li(shift => '#7a01'),
  ARRAY[format($q$UPDATE listings SET state = %L, closed_at = now() WHERE org_id = #0a01 AND id = #8a01$q$, s)])
  FROM unnest(ARRAY['cancelled', 'expired']) s
UNION ALL SELECT pg_temp.eq('C6 active listings among the A fixtures (8a01 open, 8a02 open, 8a05 pending)', 'vein_app', '#0a01',
  $q$SELECT count(*)::text FROM listings WHERE state IN ('open', 'pending') AND id IN (#8a01, #8a02, #8a03, #8a05)$q$, '3')
UNION ALL SELECT pg_temp.eq('C6 ActiveFor(7a01) finds 8a01 only', 'vein_app', '#0a01',
  $q$SELECT id::text FROM listings WHERE shift_id = #7a01 AND state IN ('open', 'pending')$q$, 'c0190000-0000-4000-8000-000000008a01')
UNION ALL SELECT pg_temp.eq('C6 ActiveFor(7a05) finds pending 8a05', 'vein_app', '#0a01',
  $q$SELECT id::text FROM listings WHERE shift_id = #7a05 AND state IN ('open', 'pending')$q$, 'c0190000-0000-4000-8000-000000008a05')
UNION ALL SELECT pg_temp.eq('C6 ActiveFor(7a03) finds none', 'vein_app', '#0a01',
  $q$SELECT count(*)::text FROM listings WHERE shift_id = #7a03 AND state IN ('open', 'pending')$q$, '0')
UNION ALL SELECT pg_temp.eq('C6 shift 7a01 keeps 2 listings, 1 active', 'vein_app', '#0a01',
  $q$SELECT count(*)::text || '/' || count(*) FILTER (WHERE state IN ('open', 'pending'))::text FROM listings WHERE shift_id = #7a01$q$, '2/1')
UNION ALL SELECT pg_temp.bad('C7 request with 9a01''s id', 'vein_app', '#0a01', pg_temp.rq(id => '#9a01'), '23505', 'trade_requests_pkey')
UNION ALL SELECT pg_temp.ok('C7 9a01''s id in org B is another key', 'vein_app', '#0b01',
  pg_temp.rq(id => '#9a01', listing => '#8b01', requester => '#4b01', org => '#0b01'))
UNION ALL SELECT pg_temp.bad('C8 second active request, same person and listing', 'vein_app', '#0a01',
  pg_temp.rq(listing => '#8a01', requester => '#4a02'), '23505', 'trade_requests_one_live')
UNION ALL SELECT pg_temp.bad('C8 picked request beside the active one', 'vein_app', '#0a01',
  pg_temp.rq(listing => '#8a01', requester => '#4a02', state => 'picked'), '23505', 'trade_requests_one_live')
UNION ALL SELECT pg_temp.bad('C8 active request beside the picked 9a05', 'vein_app', '#0a01',
  pg_temp.rq(listing => '#8a05', requester => '#4a02'), '23505', 'trade_requests_one_live')
UNION ALL SELECT pg_temp.ok('C9 closed duplicate beside a live request is fine (' || s || ')', 'vein_app', '#0a01',
  pg_temp.rq(listing => '#8a01', requester => '#4a02', state => s, closed => true))
  FROM unnest(ARRAY['withdrawn', 'rejected', 'declined', 'approved']) s
UNION ALL SELECT pg_temp.bad('C10 reviving a closed duplicate while 9a01 is live', 'vein_app', '#0a01',
  $q$UPDATE trade_requests SET state = 'active', closed_at = NULL WHERE org_id = #0a01 AND id = #9a07$q$, '23505', 'trade_requests_one_live',
  ARRAY[pg_temp.rq(listing => '#8a01', requester => '#4a02', state => 'withdrawn', closed => true, id => '#9a07')])
UNION ALL SELECT pg_temp.eq('C11 listings_one_active is a unique partial btree (org_id, shift_id)', NULL, NULL,
  $q$SELECT (pg_get_indexdef('listings_one_active'::regclass) LIKE 'CREATE UNIQUE INDEX listings_one_active ON %(org_id, shift_id) WHERE %')::text$q$, 'true')
UNION ALL SELECT pg_temp.eq('C11 trade_requests_one_live is a unique partial btree (org_id, listing_id, requester_id)', NULL, NULL,
  $q$SELECT (pg_get_indexdef('trade_requests_one_live'::regclass) LIKE 'CREATE UNIQUE INDEX trade_requests_one_live ON %(org_id, listing_id, requester_id) WHERE %')::text$q$, 'true')
UNION ALL SELECT pg_temp.eq('C11 the 14 indexes 0019 names exist (listings 4, requests 3, decisions 6, notifications 1)', NULL, NULL,
  $q$SELECT count(*)::text FROM pg_indexes WHERE schemaname = 'public' AND indexname IN (
     'listings_one_active', 'listings_shift', 'listings_listed_by', 'listings_active',
     'trade_requests_one_live', 'trade_requests_listing', 'trade_requests_requester',
     'trade_decisions_shift', 'trade_decisions_listing', 'trade_decisions_request', 'trade_decisions_decided_by', 'trade_decisions_holder', 'trade_decisions_taker',
     'notifications_shift')$q$, '14')
UNION ALL SELECT pg_temp.eq('C12 trade_requests_id_listing_unique is UNIQUE (org_id, id, listing_id)', NULL, NULL,
  $q$SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'trade_requests'::regclass AND conname = 'trade_requests_id_listing_unique'$q$, 'UNIQUE (org_id, id, listing_id)')
UNION ALL SELECT pg_temp.eq('C13 listings has exactly its 12 named constraints and no other', NULL, NULL,
  $q$SELECT count(*) FILTER (WHERE conname IN (
     'listings_pkey', 'listings_org_id_fkey', 'listings_shift_fk', 'listings_listed_by_fk', 'listings_picked_fk', 'listings_kind_check',
     'listings_on_top_check', 'listings_reason_check', 'listings_state_check', 'listings_picked_check', 'listings_closed_check', 'listings_vacancy_check'))::text
     || '/' || count(*)::text FROM pg_constraint WHERE conrelid = 'listings'::regclass$q$, '12/12')
UNION ALL SELECT pg_temp.eq('C13 trade_requests has exactly its 8 named constraints and no other', NULL, NULL,
  $q$SELECT count(*) FILTER (WHERE conname IN (
     'trade_requests_pkey', 'trade_requests_id_listing_unique', 'trade_requests_org_id_fkey', 'trade_requests_listing_fk',
     'trade_requests_requester_fk', 'trade_requests_state_check', 'trade_requests_reason_check', 'trade_requests_closed_check'))::text
     || '/' || count(*)::text FROM pg_constraint WHERE conrelid = 'trade_requests'::regclass$q$, '8/8')
UNION ALL SELECT pg_temp.eq('C13 trade_decisions has exactly its 13 named constraints and no other', NULL, NULL,
  $q$SELECT count(*) FILTER (WHERE conname IN (
     'trade_decisions_pkey', 'trade_decisions_org_id_fkey', 'trade_decisions_shift_fk', 'trade_decisions_listing_fk', 'trade_decisions_request_fk',
     'trade_decisions_decided_by_fk', 'trade_decisions_holder_fk', 'trade_decisions_taker_fk', 'trade_decisions_outcome_check',
     'trade_decisions_reason_check', 'trade_decisions_results_check', 'trade_decisions_listing_check', 'trade_decisions_reason_required'))::text
     || '/' || count(*)::text FROM pg_constraint WHERE conrelid = 'trade_decisions'::regclass$q$, '13/13');

-- D. trade_requests checks and foreign keys.
INSERT INTO results (r)
SELECT pg_temp.bad('D1 request state ' || quote_literal(s), 'vein_app', '#0a01', pg_temp.rq(state => s, closed => true), '23514', 'trade_requests_state_check')
  FROM unnest(ARRAY['done', 'Active', '']) s
UNION ALL SELECT pg_temp.bad('D2 request reason of ' || char_length(r) || ' characters', 'vein_app', '#0a01',
    pg_temp.rq(state => 'rejected', reason => r, closed => true), '23514', 'trade_requests_reason_check')
  FROM unnest(ARRAY['', repeat('x', 501)]) r
UNION ALL SELECT pg_temp.bad('D3 ' || s || ' with closed_at', 'vein_app', '#0a01', pg_temp.rq(state => s, closed => true), '23514', 'trade_requests_closed_check')
  FROM unnest(ARRAY['active', 'picked']) s
UNION ALL SELECT pg_temp.bad('D3 ' || s || ' without closed_at', 'vein_app', '#0a01', pg_temp.rq(state => s), '23514', 'trade_requests_closed_check')
  FROM unnest(ARRAY['approved', 'withdrawn', 'rejected', 'declined']) s
UNION ALL SELECT pg_temp.bad('D4 NULL ' || c, NULL, NULL,
    format('INSERT INTO trade_requests (org_id, listing_id, requester_id, state) VALUES (#0a01, %s, %s, %s)',
      CASE WHEN c = 'listing_id' THEN 'NULL' ELSE '#8a02' END, CASE WHEN c = 'requester_id' THEN 'NULL' ELSE '#4a02' END,
      CASE WHEN c = 'state' THEN 'NULL' ELSE '''active''' END), '23502')
  FROM unnest(ARRAY['listing_id', 'requester_id', 'state']) c
UNION ALL SELECT pg_temp.bad('D5 listing that does not exist', 'vein_app', '#0a01', pg_temp.rq(listing => '#8f01'), '23503', 'trade_requests_listing_fk')
UNION ALL SELECT pg_temp.bad('D5 org B''s listing 8b01 from org A', 'vein_app', '#0a01', pg_temp.rq(listing => '#8b01'), '23503', 'trade_requests_listing_fk')
UNION ALL SELECT pg_temp.bad('D5 requester that does not exist', 'vein_app', '#0a01', pg_temp.rq(requester => '#4f01'), '23503', 'trade_requests_requester_fk')
UNION ALL SELECT pg_temp.bad('D5 org B''s person as requester', 'vein_app', '#0a01', pg_temp.rq(requester => '#4b01'), '23503', 'trade_requests_requester_fk')
UNION ALL SELECT pg_temp.bad('D5 org that does not exist (owner; records which key fires)', NULL, NULL, pg_temp.rq(org => '#0f01'), '23503',
  'trade_requests_org_id_fkey|trade_requests_listing_fk|trade_requests_requester_fk')
UNION ALL SELECT pg_temp.bad('D6 a listing id no row has (8a09; the cascade itself is F3)', 'vein_app', '#0a01',
  pg_temp.rq(listing => '#8a09'), '23503', 'trade_requests_listing_fk')
-- picked_fk: a listing's pick must be a request of that same listing.
UNION ALL SELECT pg_temp.bad('D7 vacancy 8a02 approved with 8a01''s request', 'vein_app', '#0a01',
  $q$UPDATE listings SET state = 'approved', picked_request_id = #9a01, closed_at = now() WHERE org_id = #0a01 AND id = #8a02$q$, '23503', 'listings_picked_fk')
UNION ALL SELECT pg_temp.bad('D7 pending 8a05 repointed to 8a01''s request', 'vein_app', '#0a01',
  $q$UPDATE listings SET picked_request_id = #9a01 WHERE org_id = #0a01 AND id = #8a05$q$, '23503', 'listings_picked_fk')
UNION ALL SELECT pg_temp.bad('D7 approved with a request that does not exist', 'vein_app', '#0a01',
  $q$UPDATE listings SET state = 'approved', picked_request_id = #9f01, closed_at = now() WHERE org_id = #0a01 AND id = #8a02$q$, '23503', 'listings_picked_fk')
UNION ALL SELECT pg_temp.bad('D7 approved with org B''s request', 'vein_app', '#0a01',
  $q$UPDATE listings SET state = 'approved', picked_request_id = #9b01, closed_at = now() WHERE org_id = #0a01 AND id = #8a02$q$, '23503', 'listings_picked_fk')
UNION ALL SELECT pg_temp.bad('D7 deleting the picked request 9a05 while 8a05 names it', 'vein_app', '#0a01',
  $q$DELETE FROM trade_requests WHERE org_id = #0a01 AND id = #9a05$q$, '23503', 'listings_picked_fk')
UNION ALL SELECT pg_temp.ok('D7 deleting a request nobody picked (9a01)', 'vein_app', '#0a01',
  $q$DELETE FROM trade_requests WHERE org_id = #0a01 AND id = #9a01$q$)
-- request moves
UNION ALL SELECT pg_temp.ok('D8 request 9a01 active -> picked', 'vein_app', '#0a01',
  $q$UPDATE trade_requests SET state = 'picked' WHERE org_id = #0a01 AND id = #9a01$q$)
UNION ALL SELECT pg_temp.eq('D8 request 9a01 active -> withdrawn, closed', 'vein_app', '#0a01',
  $q$SELECT state || ' ' || (closed_at IS NOT NULL)::text FROM trade_requests WHERE org_id = #0a01 AND id = #9a01$q$, 'withdrawn true',
  ARRAY[$q$UPDATE trade_requests SET state = 'withdrawn', closed_at = now() WHERE org_id = #0a01 AND id = #9a01$q$])
UNION ALL SELECT pg_temp.bad('D8 9a01 -> withdrawn without closed_at', 'vein_app', '#0a01',
  $q$UPDATE trade_requests SET state = 'withdrawn' WHERE org_id = #0a01 AND id = #9a01$q$, '23514', 'trade_requests_closed_check')
UNION ALL SELECT pg_temp.bad('D8 picked 9a05 gets closed_at', 'vein_app', '#0a01',
  $q$UPDATE trade_requests SET closed_at = now() WHERE org_id = #0a01 AND id = #9a05$q$, '23514', 'trade_requests_closed_check');

-- E. trade_decisions checks and foreign keys.
INSERT INTO results (r)
SELECT pg_temp.bad('E1 outcome ' || quote_literal(o), 'vein_app', '#0a01', pg_temp.dc(outcome => o), '23514', 'trade_decisions_outcome_check')
  FROM unnest(ARRAY['paid', 'Approved', '']) o
UNION ALL SELECT pg_temp.bad('E2 decision reason of ' || char_length(r) || ' characters', 'vein_app', '#0a01', pg_temp.dc(reason => r), '23514', 'trade_decisions_reason_check')
  FROM unnest(ARRAY['', repeat('x', 501)]) r
UNION ALL SELECT pg_temp.bad('E3 results ' || r, 'vein_app', '#0a01', pg_temp.dc(results => r), '23514', 'trade_decisions_results_check')
  FROM unnest(ARRAY['{}', '"x"', '1', 'null']) r
UNION ALL SELECT pg_temp.bad('E3 results NULL', NULL, NULL,
  $q$INSERT INTO trade_decisions (org_id, shift_id, listing_id, request_id, outcome, decided_by, taker_id, results)
     VALUES (#0a01, #7a01, #8a01, #9a01, 'approved', #4a03, #4a02, NULL)$q$, '23502')
UNION ALL SELECT pg_temp.bad('E4 approved with no listing and no request', 'vein_app', '#0a01', pg_temp.dc(listing => NULL, request => NULL), '23514', 'trade_decisions_listing_check')
UNION ALL SELECT pg_temp.bad('E4 reassigned with a listing and a request', 'vein_app', '#0a01', pg_temp.dc(outcome => 'reassigned', reason => 'test-x'), '23514', 'trade_decisions_listing_check')
UNION ALL SELECT pg_temp.bad('E4 approved with a listing and no request', 'vein_app', '#0a01', pg_temp.dc(request => NULL), '23514', 'trade_decisions_listing_check')
UNION ALL SELECT pg_temp.bad('E4 approved with a request and no listing', 'vein_app', '#0a01', pg_temp.dc(listing => NULL), '23514', 'trade_decisions_listing_check')
UNION ALL SELECT pg_temp.bad('E4 reassigned with a request and no listing', 'vein_app', '#0a01',
  pg_temp.dc(listing => NULL, outcome => 'reassigned', reason => 'test-x'), '23514', 'trade_decisions_listing_check')
UNION ALL SELECT pg_temp.bad('E5 reassigned without a reason', 'vein_app', '#0a01',
  pg_temp.dc(shift => '#7a03', listing => NULL, request => NULL, outcome => 'reassigned'), '23514', 'trade_decisions_reason_required')
UNION ALL SELECT pg_temp.bad('E5 approved override without a reason', 'vein_app', '#0a01', pg_temp.dc(override => true), '23514', 'trade_decisions_reason_required')
UNION ALL SELECT pg_temp.bad('E5 rejected override without a reason', 'vein_app', '#0a01', pg_temp.dc(outcome => 'rejected', override => true), '23514', 'trade_decisions_reason_required')
UNION ALL SELECT pg_temp.bad('E6 NULL ' || c, NULL, NULL,
    format('INSERT INTO trade_decisions (org_id, shift_id, listing_id, request_id, outcome, decided_by, taker_id, override, results) VALUES (#0a01, %s, #8a01, #9a01, %s, %s, %s, %s, %s)',
      CASE WHEN c = 'shift_id' THEN 'NULL' ELSE '#7a01' END, CASE WHEN c = 'outcome' THEN 'NULL' ELSE '''approved''' END,
      CASE WHEN c = 'decided_by' THEN 'NULL' ELSE '#4a03' END, CASE WHEN c = 'taker_id' THEN 'NULL' ELSE '#4a02' END,
      CASE WHEN c = 'override' THEN 'NULL' ELSE 'false' END, CASE WHEN c = 'results' THEN 'NULL' ELSE '''[]''' END), '23502')
  FROM unnest(ARRAY['shift_id', 'outcome', 'decided_by', 'taker_id', 'override', 'results']) c
UNION ALL SELECT pg_temp.bad('E7 shift that does not exist', 'vein_app', '#0a01', pg_temp.dc(shift => '#7f01'), '23503', 'trade_decisions_shift_fk')
UNION ALL SELECT pg_temp.bad('E7 org B''s shift', 'vein_app', '#0a01', pg_temp.dc(shift => '#7b01'), '23503', 'trade_decisions_shift_fk')
UNION ALL SELECT pg_temp.bad('E7 listing that does not exist', 'vein_app', '#0a01', pg_temp.dc(listing => '#8f01'), '23503',
  'trade_decisions_listing_fk|trade_decisions_request_fk')
UNION ALL SELECT pg_temp.bad('E7 request of another listing (8a02 with 9a01)', 'vein_app', '#0a01', pg_temp.dc(listing => '#8a02'), '23503', 'trade_decisions_request_fk')
UNION ALL SELECT pg_temp.bad('E7 request that does not exist', 'vein_app', '#0a01', pg_temp.dc(request => '#9f01'), '23503', 'trade_decisions_request_fk')
UNION ALL SELECT pg_temp.bad('E7 decided_by from org B', 'vein_app', '#0a01', pg_temp.dc(decided_by => '#4b01'), '23503', 'trade_decisions_decided_by_fk')
UNION ALL SELECT pg_temp.bad('E7 holder from org B', 'vein_app', '#0a01', pg_temp.dc(holder => '#4b01'), '23503', 'trade_decisions_holder_fk')
UNION ALL SELECT pg_temp.bad('E7 taker from org B', 'vein_app', '#0a01', pg_temp.dc(taker => '#4b01'), '23503', 'trade_decisions_taker_fk')
UNION ALL SELECT pg_temp.bad('E7 taker that does not exist', 'vein_app', '#0a01', pg_temp.dc(taker => '#4f01'), '23503', 'trade_decisions_taker_fk')
UNION ALL SELECT pg_temp.bad('E8 decision with da01''s id', 'vein_app', '#0a01', pg_temp.dc(id => '#da01'), '23505', 'trade_decisions_pkey')
UNION ALL SELECT pg_temp.ok('E8 da01''s id in org B is another key', 'vein_app', '#0b01',
  pg_temp.dc(id => '#da01', org => '#0b01', shift => '#7b01', listing => '#8b01', request => '#9b01', decided_by => '#4b01', holder => '#4b01', taker => '#4b02'));

-- F. Deletes: cascades and SET NULL.
INSERT INTO results (r)
SELECT pg_temp.eq('F1 control: shift 7a05 has 1 listing, 1 request, 1 decision, a notice naming it', 'vein_app', '#0a01',
  $q$SELECT (SELECT count(*) FROM listings WHERE shift_id = #7a05)::text || ',' || (SELECT count(*) FROM trade_requests WHERE listing_id = #8a05)::text
     || ',' || (SELECT count(*) FROM trade_decisions WHERE shift_id = #7a05)::text || ',' || (SELECT count(*) FROM notifications WHERE id = #ea05 AND shift_id = #7a05)::text$q$, '1,1,1,1')
UNION ALL SELECT pg_temp.eq('F1 deleting shift 7a05 (pending listing, picked request), its reassignment da05 deleted first since 0023 keeps a traded shift, removes them all', 'vein_app', '#0a01',
  $q$SELECT (SELECT count(*) FROM listings WHERE shift_id = #7a05)::text || ',' || (SELECT count(*) FROM trade_requests WHERE listing_id = #8a05)::text
     || ',' || (SELECT count(*) FROM trade_decisions WHERE shift_id = #7a05)::text || ',' || (SELECT count(*) FROM notifications WHERE id = #ea05 AND shift_id = #7a05)::text$q$, '0,0,0,0',
  ARRAY[$q$DELETE FROM trade_decisions WHERE org_id = #0a01 AND id = #da05$q$, $q$DELETE FROM shifts WHERE org_id = #0a01 AND id = #7a05$q$])
UNION ALL SELECT pg_temp.eq('F1 the notice 7a05 had stays: same org, person and kind, shift_id NULL', 'vein_app', '#0a01',
  $q$SELECT count(*)::text FROM notifications WHERE org_id = #0a01 AND id = #ea05 AND person_id = #4a01 AND kind = 'trade.cancelled' AND shift_id IS NULL$q$, '1',
  ARRAY[$q$DELETE FROM trade_decisions WHERE org_id = #0a01 AND id = #da05$q$, $q$DELETE FROM shifts WHERE org_id = #0a01 AND id = #7a05$q$])
UNION ALL SELECT pg_temp.eq('F2 deleting shift 7a01 removes listings 8a01 and 8a03, request 9a02, decision da01 and nulls notice ea01', 'vein_app', '#0a01',
  $q$SELECT (SELECT count(*) FROM listings WHERE shift_id = #7a01)::text || ',' || (SELECT count(*) FROM trade_requests WHERE id IN (#9a01, #9a02))::text
     || ',' || (SELECT count(*) FROM trade_decisions WHERE id = #da01)::text || ',' || (SELECT count(*) FROM notifications WHERE id = #ea01 AND shift_id IS NULL)::text$q$, '0,0,0,1',
  ARRAY[$q$DELETE FROM shifts WHERE org_id = #0a01 AND id = #7a01$q$])
UNION ALL SELECT pg_temp.eq('F3 deleting listing 8a03 removes its request 9a02 and decision da01, not 8a01', 'vein_app', '#0a01',
  $q$SELECT (SELECT count(*) FROM listings WHERE id = #8a03)::text || ',' || (SELECT count(*) FROM trade_requests WHERE id = #9a02)::text
     || ',' || (SELECT count(*) FROM trade_decisions WHERE id = #da01)::text || ',' || (SELECT count(*) FROM listings WHERE id = #8a01)::text$q$, '0,0,0,1',
  ARRAY[$q$DELETE FROM listings WHERE org_id = #0a01 AND id = #8a03$q$])
UNION ALL SELECT pg_temp.eq('F4 deleting request 9a02 removes decision da01, keeps listing 8a03', 'vein_app', '#0a01',
  $q$SELECT (SELECT count(*) FROM trade_decisions WHERE id = #da01)::text || ',' || (SELECT count(*) FROM listings WHERE id = #8a03)::text$q$, '0,1',
  ARRAY[$q$DELETE FROM trade_requests WHERE org_id = #0a01 AND id = #9a02$q$])
UNION ALL SELECT pg_temp.bad('F5 deleting Cat (approver, vacancy lister)', 'vein_app', '#0a01',
  $q$DELETE FROM persons WHERE org_id = #0a01 AND id = #4a03$q$, '23503', 'listings_listed_by_fk|trade_decisions_decided_by_fk')
UNION ALL SELECT pg_temp.bad('F5 deleting Ben (requester, taker)', 'vein_app', '#0a01',
  $q$DELETE FROM persons WHERE org_id = #0a01 AND id = #4a02$q$, '23503', 'trade_requests_requester_fk|trade_decisions_taker_fk');

-- G. notifications.shift_id and the new kinds.
INSERT INTO results (r)
SELECT pg_temp.ok('G1 kind ' || k || ' naming a shift', 'vein_app', '#0a01',
    format('INSERT INTO notifications (person_id, kind, shift_id) VALUES (%L, %L, %L)', '#4a01', k, '#7a01'))
  FROM unnest(ARRAY['trade.requested', 'trade.withdrawn', 'trade.picked', 'trade.approved', 'trade.rejected', 'trade.declined',
                    'trade.cancelled', 'trade.expired', 'trade.fyi', 'shift.reassigned', 'shift.flagged']) k
UNION ALL SELECT pg_temp.eq('G1 shift_id and org_id kept', 'vein_app', '#0a01',
  $q$WITH i AS (INSERT INTO notifications (person_id, kind, shift_id) VALUES (#4a01, 'trade.fyi', #7a01) RETURNING *)
     SELECT (org_id = #0a01 AND shift_id = #7a01 AND roster_id IS NULL AND read_at IS NULL)::text FROM i$q$, 'true')
UNION ALL SELECT pg_temp.ok('G2 a trade kind with no shift', 'vein_app', '#0a01',
  $q$INSERT INTO notifications (person_id, kind) VALUES (#4a01, 'trade.fyi')$q$)
UNION ALL SELECT pg_temp.ok('G2 roster.published with a roster and no shift', 'vein_app', '#0a01',
  $q$INSERT INTO notifications (person_id, kind, roster_id) VALUES (#4a01, 'roster.published', #5a01)$q$)
UNION ALL SELECT pg_temp.bad('G3 roster.published naming a shift', 'vein_app', '#0a01',
  $q$INSERT INTO notifications (person_id, kind, roster_id, shift_id) VALUES (#4a01, 'roster.published', #5a01, #7a01)$q$, '23514', 'notifications_shift_check')
UNION ALL SELECT pg_temp.bad('G4 trade.approved with a roster', 'vein_app', '#0a01',
  $q$INSERT INTO notifications (person_id, kind, roster_id, shift_id) VALUES (#4a01, 'trade.approved', #5a01, #7a01)$q$, '23514', 'notifications_roster_check')
UNION ALL SELECT pg_temp.bad('G5 kind ' || quote_literal(k), 'vein_app', '#0a01',
    format('INSERT INTO notifications (person_id, kind, shift_id) VALUES (%L, %L, %L)', '#4a01', k, '#7a01'), '23514', 'notifications_kind_check')
  FROM unnest(ARRAY['trade.unknown', 'Trade.Approved', 'shift.changed', 'roster.cancelled', '']) k
UNION ALL SELECT pg_temp.bad('G6 shift that does not exist', 'vein_app', '#0a01',
  $q$INSERT INTO notifications (person_id, kind, shift_id) VALUES (#4a01, 'trade.fyi', #7f01)$q$, '23503', 'notifications_shift_fk')
UNION ALL SELECT pg_temp.bad('G6 org B''s shift from org A', 'vein_app', '#0a01',
  $q$INSERT INTO notifications (person_id, kind, shift_id) VALUES (#4a01, 'trade.fyi', #7b01)$q$, '23503', 'notifications_shift_fk')
UNION ALL SELECT pg_temp.bad('G6 repointing notice ea01 at org B''s shift', 'vein_app', '#0a01',
  $q$UPDATE notifications SET shift_id = #7b01 WHERE org_id = #0a01 AND id = #ea01$q$, '23503', 'notifications_shift_fk')
UNION ALL SELECT pg_temp.bad('G6 kind of ea01 changed to an unknown one', 'vein_app', '#0a01',
  $q$UPDATE notifications SET kind = 'trade.unknown' WHERE org_id = #0a01 AND id = #ea01$q$, '23514', 'notifications_kind_check')
UNION ALL SELECT pg_temp.eq('G7 notifications has 4 foreign keys (person, roster, org, shift)', NULL, NULL,
  $q$SELECT count(*)::text FROM pg_constraint WHERE conrelid = 'notifications'::regclass AND contype = 'f'$q$, '4')
UNION ALL SELECT pg_temp.eq('G7 notifications_shift_fk is (org_id, shift_id) -> shifts ON DELETE SET NULL (shift_id)', NULL, NULL,
  $q$SELECT (pg_get_constraintdef(oid) LIKE 'FOREIGN KEY (org_id, shift_id) REFERENCES shifts(org_id, id) ON DELETE SET NULL (shift_id)')::text
     FROM pg_constraint WHERE conrelid = 'notifications'::regclass AND conname = 'notifications_shift_fk'$q$, 'true')
UNION ALL SELECT pg_temp.eq('G7 shift_id is nullable uuid', NULL, NULL,
  $q$SELECT data_type || ' ' || is_nullable FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'notifications' AND column_name = 'shift_id'$q$, 'uuid YES')
UNION ALL SELECT pg_temp.eq('G7 notifications_shift is btree (org_id, shift_id)', NULL, NULL,
  $q$SELECT (pg_get_indexdef('notifications_shift'::regclass) LIKE '% USING btree (org_id, shift_id)')::text$q$, 'true')
UNION ALL SELECT pg_temp.eq('G7 the 3 new notifications constraints exist', NULL, NULL,
  $q$SELECT count(*)::text FROM pg_constraint WHERE conrelid = 'notifications'::regclass AND conname IN ('notifications_kind_check', 'notifications_shift_check', 'notifications_shift_fk')$q$, '3');

-- H. Tenant isolation as vein_app across org A and org B.
INSERT INTO results (r)
SELECT pg_temp.eq('H1 ' || v.tbl || ' seen from ' || s.who, 'vein_app', s.org,
    format('SELECT count(*)::text FROM %s WHERE id IN (%s)', v.tbl, v.ids),
    CASE s.who WHEN 'org A' THEN v.na WHEN 'org B' THEN v.nb ELSE '0' END)
  FROM (VALUES ('listings', '#8a01,#8a02,#8a03,#8a05,#8b01', '4', '1'),
               ('trade_requests', '#9a01,#9a02,#9a05,#9b01', '3', '1'),
               ('trade_decisions', '#da01,#da05,#db01', '2', '1'),
               ('notifications', '#ea01,#ea05,#eb01', '2', '1')) v(tbl, ids, na, nb)
  CROSS JOIN (VALUES ('org A', '#0a01'), ('org B', '#0b01'), ('no scope', NULL), ('empty scope', ''), ('unknown org', '#0f01')) s(who, org)
UNION ALL SELECT pg_temp.eq('H2 A reads B''s listing by id (trade.Get)', 'vein_app', '#0a01', $q$SELECT count(*)::text FROM listings WHERE id = #8b01$q$, '0')
UNION ALL SELECT pg_temp.eq('H2 A reads B''s request by id (trade.GetRequest)', 'vein_app', '#0a01', $q$SELECT count(*)::text FROM trade_requests WHERE id = #9b01$q$, '0')
UNION ALL SELECT pg_temp.eq('H2 A asks for B shift 7b01''s active listing (trade.ActiveFor)', 'vein_app', '#0a01',
  $q$SELECT count(*)::text FROM listings WHERE shift_id = #7b01 AND state IN ('open', 'pending')$q$, '0')
UNION ALL SELECT pg_temp.eq('H2 A lists B listing 8b01''s requests (trade.Requests)', 'vein_app', '#0a01', $q$SELECT count(*)::text FROM trade_requests WHERE listing_id = #8b01$q$, '0')
UNION ALL SELECT pg_temp.eq('H2 B reads its own listing 8b01 and request 9b01', 'vein_app', '#0b01',
  $q$SELECT (SELECT count(*) FROM listings WHERE id = #8b01)::text || (SELECT count(*) FROM trade_requests WHERE id = #9b01)::text$q$, '11')
UNION ALL SELECT pg_temp.eq('H2 B reads A''s listing 8a01', 'vein_app', '#0b01', $q$SELECT count(*)::text FROM listings WHERE id = #8a01$q$, '0')
UNION ALL SELECT pg_temp.bad('H3 A inserts a listing with org_id B', 'vein_app', '#0a01',
  pg_temp.li(org => '#0b01', shift => '#7b02', lby => '#4b01'), '42501')
UNION ALL SELECT pg_temp.bad('H3 A inserts a request with org_id B', 'vein_app', '#0a01',
  pg_temp.rq(org => '#0b01', listing => '#8b01', requester => '#4b01'), '42501')
UNION ALL SELECT pg_temp.bad('H3 A inserts a decision with org_id B', 'vein_app', '#0a01',
  pg_temp.dc(org => '#0b01', shift => '#7b01', listing => '#8b01', request => '#9b01', decided_by => '#4b01', holder => '#4b01', taker => '#4b02'), '42501')
UNION ALL SELECT pg_temp.bad('H4 A lists org B''s shift 7b02 under org A', 'vein_app', '#0a01', pg_temp.li(shift => '#7b02'), '23503', 'listings_shift_fk')
UNION ALL SELECT pg_temp.bad('H4 A names org B''s person as listed_by', 'vein_app', '#0a01', pg_temp.li(lby => '#4b01'), '23503', 'listings_listed_by_fk')
UNION ALL SELECT pg_temp.eq('H5 A updates B''s listing 8b01: ' || '0 rows', 'vein_app', '#0a01',
  $q$WITH u AS (UPDATE listings SET reason = 'test-x' WHERE id = #8b01 RETURNING 1) SELECT count(*)::text FROM u$q$, '0')
UNION ALL SELECT pg_temp.eq('H5 A updates B''s request 9b01: 0 rows', 'vein_app', '#0a01',
  $q$WITH u AS (UPDATE trade_requests SET reason = 'test-x' WHERE id = #9b01 RETURNING 1) SELECT count(*)::text FROM u$q$, '0')
UNION ALL SELECT pg_temp.eq('H5 A updates B''s decision db01: 0 rows', 'vein_app', '#0a01',
  $q$WITH u AS (UPDATE trade_decisions SET reason = 'test-x' WHERE id = #db01 RETURNING 1) SELECT count(*)::text FROM u$q$, '0')
UNION ALL SELECT pg_temp.eq('H5 A deletes B''s listing 8b01: 0 rows', 'vein_app', '#0a01',
  $q$WITH d AS (DELETE FROM listings WHERE id = #8b01 RETURNING 1) SELECT count(*)::text FROM d$q$, '0')
UNION ALL SELECT pg_temp.eq('H5 A deletes B''s request 9b01: 0 rows', 'vein_app', '#0a01',
  $q$WITH d AS (DELETE FROM trade_requests WHERE id = #9b01 RETURNING 1) SELECT count(*)::text FROM d$q$, '0')
UNION ALL SELECT pg_temp.eq('H5 A deletes B''s decision db01: 0 rows', 'vein_app', '#0a01',
  $q$WITH d AS (DELETE FROM trade_decisions WHERE id = #db01 RETURNING 1) SELECT count(*)::text FROM d$q$, '0')
UNION ALL SELECT pg_temp.eq('H5 A deletes B''s shift 7b01: 0 rows (and so cascades nothing)', 'vein_app', '#0a01',
  $q$WITH d AS (DELETE FROM shifts WHERE id = #7b01 RETURNING 1) SELECT count(*)::text FROM d$q$, '0')
UNION ALL SELECT pg_temp.eq('H5 B deletes A''s listing 8a01: 0 rows', 'vein_app', '#0b01',
  $q$WITH d AS (DELETE FROM listings WHERE id = #8a01 RETURNING 1) SELECT count(*)::text FROM d$q$, '0')
UNION ALL SELECT pg_temp.eq('H6 A updates its own listing 8a01: 1 row', 'vein_app', '#0a01',
  $q$WITH u AS (UPDATE listings SET reason = 'test-x' WHERE id = #8a01 RETURNING 1) SELECT count(*)::text FROM u$q$, '1')
UNION ALL SELECT pg_temp.eq('H6 A updates its own request 9a01 and decision da01: 1 row each', 'vein_app', '#0a01',
  $q$WITH u AS (UPDATE trade_requests SET reason = 'test-x' WHERE id = #9a01 RETURNING 1),
          v AS (UPDATE trade_decisions SET reason = 'test-x' WHERE id = #da01 RETURNING 1)
     SELECT (SELECT count(*) FROM u)::text || (SELECT count(*) FROM v)::text$q$, '11')
UNION ALL SELECT pg_temp.bad('H7 A moves listing 8a01 to org B', 'vein_app', '#0a01',
  $q$UPDATE listings SET org_id = #0b01 WHERE id = #8a01$q$, '42501')
UNION ALL SELECT pg_temp.bad('H7 A moves request 9a01 to org B', 'vein_app', '#0a01',
  $q$UPDATE trade_requests SET org_id = #0b01 WHERE id = #9a01$q$, '42501')
UNION ALL SELECT pg_temp.bad('H7 A moves decision da01 to org B', 'vein_app', '#0a01',
  $q$UPDATE trade_decisions SET org_id = #0b01 WHERE id = #da01$q$, '42501')
UNION ALL SELECT pg_temp.bad('H8 listing insert with ' || s.who, 'vein_app', s.org, pg_temp.li(), '23502|42501')
  FROM (VALUES ('no scope', NULL), ('empty scope', '')) s(who, org)
UNION ALL SELECT pg_temp.bad('H8 request insert with ' || s.who, 'vein_app', s.org, pg_temp.rq(), '23502|42501')
  FROM (VALUES ('no scope', NULL), ('empty scope', '')) s(who, org)
UNION ALL SELECT pg_temp.bad('H8 decision insert with ' || s.who, 'vein_app', s.org, pg_temp.dc(), '23502|42501')
  FROM (VALUES ('no scope', NULL), ('empty scope', '')) s(who, org);

-- I. Grants, ownership, row-level security (read from the catalogs as the owner).
INSERT INTO results (r)
SELECT pg_temp.eq('I1 vein_app ' || p.priv || ' on ' || t.tbl || ' = ' || p.want, NULL, NULL,
    format('SELECT has_table_privilege(%L, %L, %L)::text', 'vein_app', t.tbl, p.priv), p.want)
  FROM (VALUES ('listings'), ('trade_requests'), ('trade_decisions')) t(tbl)
  CROSS JOIN (VALUES ('SELECT', 'true'), ('INSERT', 'true'), ('UPDATE', 'true'), ('DELETE', 'true'),
                     ('TRUNCATE', 'false'), ('REFERENCES', 'false'), ('TRIGGER', 'false')) p(priv, want)
UNION ALL SELECT pg_temp.eq('I2 PUBLIC has no grant on ' || t.tbl, NULL, NULL,
    format('SELECT count(*)::text FROM pg_class c, aclexplode(c.relacl) a WHERE c.oid = %L::regclass AND a.grantee = 0', t.tbl), '0')
  FROM (VALUES ('listings'), ('trade_requests'), ('trade_decisions')) t(tbl)
UNION ALL SELECT pg_temp.eq('I3 ' || t.tbl || ' is owned by the running owner, not vein_app', NULL, NULL,
    format('SELECT (pg_get_userbyid(relowner) = current_user AND pg_get_userbyid(relowner) <> %L)::text FROM pg_class WHERE oid = %L::regclass', 'vein_app', t.tbl), 'true')
  FROM (VALUES ('listings'), ('trade_requests'), ('trade_decisions')) t(tbl)
UNION ALL SELECT pg_temp.eq('I4 vein_app is neither superuser nor BYPASSRLS (else section H means nothing)', NULL, NULL,
  $q$SELECT (NOT rolsuper AND NOT rolbypassrls)::text FROM pg_roles WHERE rolname = 'vein_app'$q$, 'true')
UNION ALL SELECT pg_temp.eq('I5 RLS enabled, not forced on ' || t.tbl, NULL, NULL,
    format('SELECT (relrowsecurity AND NOT relforcerowsecurity)::text FROM pg_class WHERE oid = %L::regclass', t.tbl), 'true')
  FROM (VALUES ('listings'), ('trade_requests'), ('trade_decisions')) t(tbl)
UNION ALL SELECT pg_temp.eq('I5 ' || t.tbl || ' has exactly one policy, tenant_isolation FOR ALL on org_id = current_org_id()', NULL, NULL,
    format($f$SELECT (count(*) = 1 AND bool_and(policyname = 'tenant_isolation' AND cmd = 'ALL' AND qual LIKE '%%org_id = current_org_id()%%'
                      AND with_check LIKE '%%org_id = current_org_id()%%'))::text FROM pg_policies WHERE schemaname = 'public' AND tablename = %L$f$, t.tbl), 'true')
  FROM (VALUES ('listings'), ('trade_requests'), ('trade_decisions')) t(tbl);

-- Result: every case, then one line that is PASS or FAIL for the whole file.
SELECT r AS result FROM results ORDER BY n;
SELECT CASE WHEN count(*) > 0 AND count(*) FILTER (WHERE r NOT LIKE 'PASS%') = 0
            THEN 'PASS all ' || count(*) || ' cases'
            ELSE 'FAIL ' || count(*) FILTER (WHERE r NOT LIKE 'PASS%') || ' of ' || count(*) || ' cases' END AS summary
  FROM results;

-- === teardown ===
-- Cases undo themselves. Remove the fixtures, keyed by their ids, children first. The root units and
-- the orgs are left to the ROLLBACK (trigger units_keep_root; the units still reference the orgs).
DELETE FROM notifications WHERE org_id IN ('c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000000b01')
  AND id IN ('c0190000-0000-4000-8000-00000000ea01', 'c0190000-0000-4000-8000-00000000ea05', 'c0190000-0000-4000-8000-00000000eb01');
DELETE FROM trade_decisions WHERE org_id IN ('c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000000b01')
  AND id IN ('c0190000-0000-4000-8000-00000000da01', 'c0190000-0000-4000-8000-00000000da05', 'c0190000-0000-4000-8000-00000000db01');
DELETE FROM listings WHERE org_id IN ('c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000000b01')
  AND id IN ('c0190000-0000-4000-8000-000000008a01', 'c0190000-0000-4000-8000-000000008a02', 'c0190000-0000-4000-8000-000000008a03',
             'c0190000-0000-4000-8000-000000008a05', 'c0190000-0000-4000-8000-000000008b01');  -- cascades to the fixture requests
DELETE FROM shifts WHERE org_id IN ('c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000000b01')
  AND id IN ('c0190000-0000-4000-8000-000000007a01', 'c0190000-0000-4000-8000-000000007a02', 'c0190000-0000-4000-8000-000000007a03',
             'c0190000-0000-4000-8000-000000007a05', 'c0190000-0000-4000-8000-000000007b01', 'c0190000-0000-4000-8000-000000007b02');
DELETE FROM shift_types WHERE org_id IN ('c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000000b01')
  AND id IN ('c0190000-0000-4000-8000-000000006a01', 'c0190000-0000-4000-8000-000000006b01');
DELETE FROM rosters WHERE org_id IN ('c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000000b01')
  AND id IN ('c0190000-0000-4000-8000-000000005a01', 'c0190000-0000-4000-8000-000000005b01');
DELETE FROM persons WHERE org_id IN ('c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000000b01')
  AND id IN ('c0190000-0000-4000-8000-000000004a01', 'c0190000-0000-4000-8000-000000004a02', 'c0190000-0000-4000-8000-000000004a03',
             'c0190000-0000-4000-8000-000000004b01', 'c0190000-0000-4000-8000-000000004b02');
DELETE FROM ranks WHERE org_id IN ('c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000000b01')
  AND id IN ('c0190000-0000-4000-8000-000000003a01', 'c0190000-0000-4000-8000-000000003b01');
DELETE FROM tracks WHERE org_id IN ('c0190000-0000-4000-8000-000000000a01', 'c0190000-0000-4000-8000-000000000b01')
  AND id IN ('c0190000-0000-4000-8000-000000002a01', 'c0190000-0000-4000-8000-000000002b01');
ROLLBACK;
