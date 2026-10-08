-- Linking LINE (AC-09). After the first sign-in, a person is asked to link
-- their LINE account, so that notifications can reach them there (Plans 5
-- and 9); linking needs their explicit consent. These tables follow the
-- server README's tenancy rules.
--
-- line_link_requests holds one consented, unfinished link: the person said
-- yes in Vein and was sent to LINE's consent screen. The state sent with
-- them is random; only its SHA-256 is stored, and it is good for one return
-- from LINE, within ten minutes, to the session that asked. Ending the
-- session ends the request.
CREATE TABLE line_link_requests (
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id       uuid NOT NULL DEFAULT current_org_id() CONSTRAINT line_link_requests_org_id_fkey REFERENCES orgs (id),
    person_id    uuid NOT NULL,
    session_id   uuid NOT NULL,
    state_hash   bytea NOT NULL CONSTRAINT line_link_requests_state_hash_length CHECK (octet_length(state_hash) = 32),
    consented_at timestamptz NOT NULL,
    expires_at   timestamptz NOT NULL,
    CONSTRAINT line_link_requests_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT line_link_requests_state_unique UNIQUE (org_id, state_hash),
    CONSTRAINT line_link_requests_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE,
    CONSTRAINT line_link_requests_session_fk FOREIGN KEY (org_id, session_id) REFERENCES sessions (org_id, id) ON DELETE CASCADE
);

-- What the foreign keys look up when a person or a session is deleted.
CREATE INDEX line_link_requests_person ON line_link_requests (org_id, person_id);
CREATE INDEX line_link_requests_session ON line_link_requests (org_id, session_id);

ALTER TABLE line_link_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON line_link_requests
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

-- line_links holds each person's linked LINE account: the user ID LINE gave
-- for it, when the person consented, and when the link was made. A LINE
-- account links to at most one person of an organisation. The user ID is
-- personal data: it stays out of the audit log, and PDPA deletion (Plan 9)
-- deletes the row.
CREATE TABLE line_links (
    org_id       uuid NOT NULL DEFAULT current_org_id() CONSTRAINT line_links_org_id_fkey REFERENCES orgs (id),
    person_id    uuid NOT NULL,
    line_user_id text NOT NULL CONSTRAINT line_links_user_id_format CHECK (line_user_id ~ '^U[0-9a-f]{32}$'),
    consented_at timestamptz NOT NULL,
    linked_at    timestamptz NOT NULL,
    CONSTRAINT line_links_pkey PRIMARY KEY (org_id, person_id),
    CONSTRAINT line_links_user_unique UNIQUE (org_id, line_user_id),
    CONSTRAINT line_links_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE
);

ALTER TABLE line_links ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON line_links
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
