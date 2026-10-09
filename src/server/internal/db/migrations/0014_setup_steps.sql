-- The setup checklist (AC-07): the steps of an organisation's setup an Org
-- Admin has marked done, one row per step. A step without a row is open;
-- reopening a step deletes its row. Who marked it, and when it was
-- reopened, is in the audit log (org.setup_step_done and
-- org.setup_step_reopened). The step names and their order are
-- org.SetupSteps. This table follows the server README's tenancy rules.
CREATE TABLE setup_steps (
    org_id  uuid NOT NULL DEFAULT current_org_id() CONSTRAINT setup_steps_org_id_fkey REFERENCES orgs (id),
    step    text NOT NULL CONSTRAINT setup_steps_step_check
                CHECK (step IN ('tree', 'tracks', 'shift_types', 'people', 'roles', 'rules', 'settings')),
    done_at timestamptz NOT NULL,
    CONSTRAINT setup_steps_pkey PRIMARY KEY (org_id, step)
);

ALTER TABLE setup_steps ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON setup_steps
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
