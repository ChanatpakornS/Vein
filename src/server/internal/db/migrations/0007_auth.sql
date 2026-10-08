-- Signing in (AC-09). These tables follow the server README's tenancy rules:
-- org_id defaults to current_org_id() and references orgs, every key leads
-- with org_id, every foreign key between tenant tables is composite with it,
-- and each table has row-level security with the tenant_isolation policy.
-- Signing in needs no read across organisations: the organisation comes from
-- the subdomain (org_by_slug, 0006), and everything here is read in a
-- transaction scoped to it.
--
-- credentials holds what a person signs in with. A one-time code invites
-- them; signing in with it clears the code and the password, and the person
-- then sets a password. Both are stored only as argon2id hashes in the PHC
-- string format (auth.Hasher). failed_attempts counts the wrong secrets
-- since the last success; at auth.MaxFailedAttempts the row is locked until
-- locked_until.
CREATE TABLE credentials (
    org_id          uuid NOT NULL DEFAULT current_org_id() CONSTRAINT credentials_org_id_fkey REFERENCES orgs (id),
    person_id       uuid NOT NULL,
    password_hash   text,
    code_hash       text,
    code_expires_at timestamptz,
    failed_attempts integer NOT NULL DEFAULT 0 CONSTRAINT credentials_failed_attempts_check CHECK (failed_attempts >= 0),
    locked_until    timestamptz,
    CONSTRAINT credentials_pkey PRIMARY KEY (org_id, person_id),
    CONSTRAINT credentials_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE,
    CONSTRAINT credentials_code_expiry CHECK ((code_hash IS NULL) = (code_expires_at IS NULL))
);

ALTER TABLE credentials ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON credentials
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

-- sessions keeps people signed in. The cookie holds a random token; the
-- table holds only its SHA-256 (auth.NewToken), so a copy of the table signs
-- no one in. A session ends at expires_at, when its person signs out, and
-- when their password changes or they sign in with a new code.
CREATE TABLE sessions (
    id         uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT sessions_org_id_fkey REFERENCES orgs (id),
    person_id  uuid NOT NULL,
    token_hash bytea NOT NULL CONSTRAINT sessions_token_hash_length CHECK (octet_length(token_hash) = 32),
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    CONSTRAINT sessions_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT sessions_token_unique UNIQUE (org_id, token_hash),
    CONSTRAINT sessions_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE
);

-- A person's sessions: what signing out everywhere and sessions_person_fk
-- look up.
CREATE INDEX sessions_person ON sessions (org_id, person_id);

ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sessions
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
