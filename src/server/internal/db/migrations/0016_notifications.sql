-- In-app notices (AC-14): what Vein tells one person in the app, newest
-- first, until they read it. A published roster tells each member of its
-- unit; Plan 9 adds the other kinds and sends them over LINE too. This
-- table follows the server README's tenancy rules.
--
-- roster_id is the roster a roster notice is about, and is set exactly for
-- those. read_at is when the person read the notice; NULL is unread.
CREATE TABLE notifications (
    id         uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT notifications_org_id_fkey REFERENCES orgs (id),
    person_id  uuid NOT NULL,
    kind       text NOT NULL CONSTRAINT notifications_kind_check CHECK (kind IN ('roster.published')),
    roster_id  uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    read_at    timestamptz,
    CONSTRAINT notifications_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT notifications_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id),
    CONSTRAINT notifications_roster_fk FOREIGN KEY (org_id, roster_id) REFERENCES rosters (org_id, id),
    CONSTRAINT notifications_roster_check CHECK ((kind = 'roster.published') = (roster_id IS NOT NULL))
);

-- A person's notices, newest first, which the app reads; and what
-- notifications_roster_fk looks up.
CREATE INDEX notifications_person ON notifications (org_id, person_id, created_at DESC, id);
CREATE INDEX notifications_roster ON notifications (org_id, roster_id);

ALTER TABLE notifications ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON notifications
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
