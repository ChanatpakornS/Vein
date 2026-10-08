-- The audit log (AC-50): one row per change, kept for the life of the
-- contract (AC-61), never changed and never deleted (decision A5).
--
-- An event records who acted, what they did, to what, the values before and
-- after, and when. The actor's name and the target's label are copied in as
-- they were, so an event reads the same after a rename, and after a person's
-- data is deleted under PDPA: deletion anonymises the person's row and keeps
-- the names the audit log holds, as AC-61 allows. before and after hold IDs
-- and display names only, never contact details, secrets or hashes
-- (audit.Record's rule). scope_unit_id is the unit whose subtree the event
-- concerns, so that approvers can later see the events in their scope.
--
-- occurred_at defaults to clock_timestamp(), not now(), so the events one
-- transaction writes keep their order.
CREATE TABLE audit_events (
    id              uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id          uuid NOT NULL DEFAULT current_org_id() CONSTRAINT audit_events_org_id_fkey REFERENCES orgs (id),
    occurred_at     timestamptz NOT NULL DEFAULT clock_timestamp(),
    actor_kind      text NOT NULL CONSTRAINT audit_events_actor_kind_check CHECK (actor_kind IN ('person', 'operator', 'system')),
    actor_person_id uuid,
    actor_name      text NOT NULL,
    action          text NOT NULL CONSTRAINT audit_events_action_format CHECK (action ~ '^[a-z][a-z_]*([.][a-z][a-z_]*)+$'),
    target_type     text NOT NULL CONSTRAINT audit_events_target_type_format CHECK (target_type ~ '^[a-z][a-z_]*$'),
    target_id       uuid,
    target_label    text NOT NULL DEFAULT '',
    scope_unit_id   uuid,
    before          jsonb,
    after           jsonb,
    CONSTRAINT audit_events_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT audit_events_actor_fk FOREIGN KEY (org_id, actor_person_id) REFERENCES persons (org_id, id),
    CONSTRAINT audit_events_scope_unit_fk FOREIGN KEY (org_id, scope_unit_id) REFERENCES units (org_id, id),
    CONSTRAINT audit_events_actor_person CHECK ((actor_kind = 'person') = (actor_person_id IS NOT NULL))
);

-- The log in time order, the way the viewer (Plan 9) reads it.
CREATE INDEX audit_events_time ON audit_events (org_id, occurred_at);
-- What audit_events_actor_fk and audit_events_scope_unit_fk look up.
CREATE INDEX audit_events_actor ON audit_events (org_id, actor_person_id);
CREATE INDEX audit_events_scope_unit ON audit_events (org_id, scope_unit_id);

ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit_events
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

-- Append-only, twice over. The default privileges of 0001 grant vein_app
-- UPDATE and DELETE on every new table; take them back, so the server cannot
-- change the log at all (the tenant guard's appendOnlyTables checks this).
-- And a trigger refuses UPDATE, DELETE and TRUNCATE from every role, the
-- schema owner's migrations included; only disabling the trigger, a
-- deliberate act, gets past it.
REVOKE UPDATE, DELETE ON audit_events FROM vein_app;

CREATE FUNCTION audit_events_append_only() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    RAISE EXCEPTION 'audit events are append-only'
        USING ERRCODE = 'check_violation', CONSTRAINT = 'audit_events_append_only',
              SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
END
$$;

CREATE TRIGGER audit_events_append_only
    BEFORE UPDATE OR DELETE ON audit_events
    FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();

CREATE TRIGGER audit_events_no_truncate
    BEFORE TRUNCATE ON audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION audit_events_append_only();
