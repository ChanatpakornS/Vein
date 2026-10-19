-- dialect: postgres   (source: src/server/internal/db/migrations/0025_erase_audit_reasons.sql, which lets
--   audit_events_append_only pass one narrow change, after.reason to "(erased)" in an erased person's event, and adds
--   the SECURITY DEFINER erase_audit_reasons(uuid); style from migration0024_before.sql)
--
-- Part one of the case list for migration 0025, run by TestAC65Migration0025Cases as the schema owner (role vein,
-- allowed to SET ROLE vein_app) in a scratch database migrated to 0024 only. It commits fixtures and audit events, and
-- records cases 1 and 2 and a snapshot of every audit event in temporary tables, which outlive the transaction for this
-- session. The test then applies 0025 by the migrator and runs migration0025_cases.sql on the same session, which
-- reports every case and ends in ROLLBACK.
-- Fixture UUIDs: c0250000-0000-4000-8000- || <2 hex entity> || 00000000 || <2 hex key>; key is the org (a1, b1).
-- Entities: 00 org, 01 unit, 02 track, 03 rank; persons 11 P1 (erased), 12 P2 (erased), 13 P3 (active),
--   14 P4 (deactivated, not erased); B's 11 is PB (erased).
-- Audit events in A: e1..e4 P1's released, approved, rejected, reassigned with a reason (e1 also a nested
--   detail.reason and a before with a reason); e5 P1's released with after NULL, e6 reason JSON null, e7 no reason
--   key; e8 P1's listing.created with a reason; e9 P1's released already "(erased)"; f1 P2's released; f2 P3's
--   reassignment of P1's shift, target P1; f3 P4's released; f4 a system event with a reason. In B: e1 PB's released.

BEGIN;

-- === setup ===
CREATE FUNCTION pg_temp.id(ent text, k text) RETURNS uuid LANGUAGE sql IMMUTABLE AS $$
  SELECT ('c0250000-0000-4000-8000-' || ent || repeat('0', 10 - length(ent)) || k)::uuid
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

-- As run, but the change is always undone: ok:<rows> reports what q did before the undo.
CREATE FUNCTION pg_temp.try(as_role text, org uuid, q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE n bigint; st text; con text; tbl text; msg text;
BEGIN
  BEGIN
    IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
    PERFORM set_config('app.org_id', coalesce(org::text, ''), true);
    EXECUTE q;
    GET DIAGNOSTICS n = ROW_COUNT;
    RAISE EXCEPTION 'undo:%', n USING ERRCODE = 'P0099';
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE, con = CONSTRAINT_NAME, tbl = TABLE_NAME, msg = MESSAGE_TEXT;
    IF st = 'P0099' THEN RETURN 'ok:' || substr(msg, 6); END IF;
    RETURN 'err:' || st || ' ' || coalesce(con, '') || ' on ' || coalesce(tbl, '');
  END;
END $$;

-- Runs the scalar query q as as_role in organisation org and returns its text value (<null> for NULL), or
-- err:<sqlstate>; the role and org are reset, and what q changed is kept.
CREATE FUNCTION pg_temp.val(as_role text, org uuid, q text) RETURNS text LANGUAGE plpgsql AS $$
DECLARE v text; st text;
BEGIN
  BEGIN
    IF as_role IS NOT NULL THEN EXECUTE format('SET LOCAL ROLE %I', as_role); END IF;
    PERFORM set_config('app.org_id', coalesce(org::text, ''), true);
    EXECUTE q INTO v;
    EXECUTE 'RESET ROLE';
    PERFORM set_config('app.org_id', '', true);
    RETURN coalesce(v, '<null>');
  EXCEPTION WHEN OTHERS THEN
    GET STACKED DIAGNOSTICS st = RETURNED_SQLSTATE;
    RETURN 'err:' || st;
  END;
END $$;

-- The audit log as a digest, and every event as it is, for comparison.
CREATE FUNCTION pg_temp.audit_digest() RETURNS text LANGUAGE sql STABLE AS $$
  SELECT count(*) || ':' || md5(coalesce(string_agg(to_jsonb(a)::text, '|' ORDER BY a.org_id, a.id), ''))
    FROM public.audit_events a
$$;

CREATE TEMP TABLE checks (n int PRIMARY KEY, name text NOT NULL, expected text, actual text);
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
SELECT pg_temp.a(e), pg_temp.a('00'), 'TS' || e || 'a1', 'test-person-' || e || '-a1', pg_temp.a('02'), pg_temp.a('03')
  FROM unnest(ARRAY['11', '12', '13', '14']) e;
INSERT INTO memberships (org_id, person_id, unit_id, is_home)
SELECT pg_temp.a('00'), pg_temp.a(e), pg_temp.a('01'), true FROM unnest(ARRAY['11', '12', '13', '14']) e;
SET CONSTRAINTS ALL IMMEDIATE;
SET CONSTRAINTS ALL DEFERRED;
SELECT set_config('app.org_id', pg_temp.b('00')::text, true);
INSERT INTO persons (id, org_id, staff_id, name, track_id, rank_id)
VALUES (pg_temp.b('11'), pg_temp.b('00'), 'TS11b1', 'test-person-11-b1', pg_temp.b('02'), pg_temp.b('03'));
INSERT INTO memberships (org_id, person_id, unit_id, is_home) VALUES (pg_temp.b('00'), pg_temp.b('11'), pg_temp.b('01'), true);
SET CONSTRAINTS ALL IMMEDIATE;
SET CONSTRAINTS ALL DEFERRED;
SELECT set_config('app.org_id', '', true);
-- P1, P2 and PB erased; P4 deactivated only; P3 active.
UPDATE persons SET active = false
 WHERE id IN (pg_temp.a('11'), pg_temp.a('12'), pg_temp.a('14'), pg_temp.b('11'));
UPDATE persons SET erased_at = now() WHERE id IN (pg_temp.a('11'), pg_temp.a('12'), pg_temp.b('11'));

-- The audit events (as the owner; actor_name is the name the event copied in).
INSERT INTO audit_events (id, org_id, actor_kind, actor_person_id, actor_name, action, target_type, target_id, target_label,
                          before, after)
SELECT pg_temp.id(e, k), pg_temp.id('00', k), CASE WHEN actor IS NULL THEN 'system' ELSE 'person' END,
       CASE WHEN actor IS NULL THEN NULL ELSE pg_temp.id(actor, k) END, name, action, tt,
       CASE WHEN target IS NULL THEN NULL ELSE pg_temp.id(target, k) END, 'label-' || e, before::jsonb, after::jsonb
  FROM (VALUES
   ('a1', 'e1', '11', 'P1', 'listing.released', 'shift', NULL, '{"state": "none", "reason": "before-r1"}',
          '{"listingId": "L1", "state": "open", "reason": "r1", "detail": {"reason": "nested-r1"}}'),
   ('a1', 'e2', '11', 'P1', 'listing.approved', 'shift', NULL, NULL, '{"state": "approved", "override": "true", "reason": "r2"}'),
   ('a1', 'e3', '11', 'P1', 'listing.rejected', 'shift', NULL, NULL, '{"state": "open", "reason": "r3"}'),
   ('a1', 'e4', '11', 'P1', 'shift.reassigned', 'shift', NULL, NULL, '{"holderId": "H", "override": "false", "reason": "r4"}'),
   ('a1', 'e5', '11', 'P1', 'listing.released', 'shift', NULL, NULL, NULL),
   ('a1', 'e6', '11', 'P1', 'listing.released', 'shift', NULL, NULL, '{"state": "open", "reason": null}'),
   ('a1', 'e7', '11', 'P1', 'listing.released', 'shift', NULL, NULL, '{"state": "open"}'),
   ('a1', 'e8', '11', 'P1', 'listing.created', 'shift', NULL, NULL, '{"state": "open", "reason": "r8"}'),
   ('a1', 'e9', '11', 'P1', 'listing.released', 'shift', NULL, NULL, '{"state": "open", "reason": "(erased)"}'),
   ('a1', 'f1', '12', 'P2', 'listing.released', 'shift', NULL, NULL, '{"state": "open", "reason": "p2"}'),
   ('a1', 'f2', '13', 'P3', 'shift.reassigned', 'person', '11', NULL, '{"holderId": "H", "reason": "p3 about P1"}'),
   ('a1', 'f3', '14', 'P4', 'listing.released', 'shift', NULL, NULL, '{"state": "open", "reason": "p4"}'),
   ('a1', 'f4', NULL, 'Vein', 'listing.released', 'shift', NULL, NULL, '{"state": "open", "reason": "system"}'),
   ('b1', 'e1', '11', 'PB', 'listing.released', 'shift', NULL, NULL, '{"state": "open", "reason": "pb"}')
  ) v(k, e, actor, name, action, tt, target, before, after);

CREATE TEMP TABLE audit_before AS SELECT org_id, id, to_jsonb(a) AS r FROM public.audit_events a;
CREATE TEMP TABLE digest_before AS SELECT pg_temp.audit_digest() AS d;

-- === cases before 0025 ===
INSERT INTO checks VALUES
 (1, 'AC-65 M01 at 0024 the owner''s change of an erased person''s listing.released reason to (erased) is refused',
    'err:23514 audit_events_append_only on audit_events',
    pg_temp.run(NULL, NULL, format($q$UPDATE audit_events SET after = jsonb_set(after, '{reason}', '"(erased)"')
                                      WHERE org_id = %L AND id = %L$q$, pg_temp.a('00'), pg_temp.a('e1'))));
INSERT INTO checks VALUES
 (2, 'AC-65 M02 at 0024 erase_audit_reasons is absent, 0024 recorded and 0025 not', 'true,true,false',
    (to_regprocedure('public.erase_audit_reasons(uuid)') IS NULL) || ','
    || EXISTS (SELECT 1 FROM schema_migrations WHERE version = '0024_roster_change_notices') || ','
    || EXISTS (SELECT 1 FROM schema_migrations WHERE version LIKE '0025%'));

COMMIT;
