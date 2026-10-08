-- The application role is provisioned outside migrations
-- (locally by dev/initdb/01-roles.sql). It gets data access to every table
-- this owner creates, and cannot change the schema.
--
-- Before PostgreSQL 15 every role could create in schema public; take that
-- away first, so the app role can only use the schema.
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO vein_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vein_app;

-- The migrator creates schema_migrations before this file runs, so the
-- default privileges above do not reach it. Revoke anything granted another
-- way: the app role has no business with the migration history.
REVOKE ALL ON schema_migrations FROM vein_app;

-- current_org_id is the organisation set by db.InOrg for the current
-- transaction, or NULL outside one, which makes every tenant policy match
-- no rows.
CREATE FUNCTION current_org_id() RETURNS uuid
    LANGUAGE sql STABLE
    AS $$ SELECT NULLIF(current_setting('app.org_id', true), '')::uuid $$;

-- A name needs a visible character: one of only spaces, tabs or newlines
-- shows as blank. [:space:] matches ASCII whitespace in every locale, but
-- which other characters it matches depends on the locale, so translate
-- first removes the other Unicode spaces and the zero-width ones: U+0085,
-- U+00A0, U+1680, U+180E, U+2000 to U+200B, U+2028, U+2029, U+202F, U+205F,
-- U+2060, U+3000 and U+FEFF (chr takes a code point in a UTF8 database).
-- Nothing here has a backslash, so the check means the same whatever
-- standard_conforming_strings is.
CREATE TABLE orgs (
    id         uuid PRIMARY KEY,
    name       text NOT NULL CHECK (translate(name,
                   chr(133) || chr(160) || chr(5760) || chr(6158)
                   || chr(8192) || chr(8193) || chr(8194) || chr(8195) || chr(8196) || chr(8197)
                   || chr(8198) || chr(8199) || chr(8200) || chr(8201) || chr(8202) || chr(8203)
                   || chr(8232) || chr(8233) || chr(8239) || chr(8287) || chr(8288)
                   || chr(12288) || chr(65279), '') ~ '[^[:space:]]'),
    time_zone  text NOT NULL DEFAULT 'Asia/Bangkok',
    created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE orgs ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON orgs
    USING (id = current_org_id())
    WITH CHECK (id = current_org_id());
