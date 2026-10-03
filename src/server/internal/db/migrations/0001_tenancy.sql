-- The application role is provisioned outside migrations
-- (locally by dev/initdb/01-roles.sql). It gets data access to every table
-- this owner creates, and cannot change the schema.
GRANT USAGE ON SCHEMA public TO vein_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vein_app;

-- current_org_id is the organisation set by db.InOrg for the current
-- transaction, or NULL outside one, which makes every tenant policy match
-- no rows.
CREATE FUNCTION current_org_id() RETURNS uuid
    LANGUAGE sql STABLE
    AS $$ SELECT NULLIF(current_setting('app.org_id', true), '')::uuid $$;

CREATE TABLE orgs (
    id         uuid PRIMARY KEY,
    name       text NOT NULL CHECK (btrim(name) <> ''),
    time_zone  text NOT NULL DEFAULT 'Asia/Bangkok',
    created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE orgs ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON orgs
    USING (id = current_org_id())
    WITH CHECK (id = current_org_id());
