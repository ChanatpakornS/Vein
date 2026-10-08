-- Organisation settings (AC-08): the trade cutoff in hours (default 24,
-- which the rule engine and trading read from Plan 7), the default
-- language of the app (Thai), and the organisation's own LINE channels.
--
-- The two settings are columns of orgs, one value per organisation; the
-- organisation's row already exists, so a new organisation has the
-- defaults with no row to create. 720 hours (30 days) bounds the cutoff.
ALTER TABLE orgs
    ADD COLUMN trade_cutoff_hours integer NOT NULL DEFAULT 24
        CONSTRAINT orgs_trade_cutoff_check CHECK (trade_cutoff_hours BETWEEN 1 AND 720),
    ADD COLUMN default_language text NOT NULL DEFAULT 'th'
        CONSTRAINT orgs_default_language_check CHECK (default_language IN ('th', 'en'));

-- line_channels holds the organisation's connection to its LINE Official
-- Account: the LINE Login channel people link LINE through (AC-09), and the
-- Messaging API channel access token notifications will be pushed with
-- (Plan 9). Both channels belong to the organisation's own LINE provider,
-- so the user ID a link records is the one its Official Account pushes to.
-- The secret and the token are credentials: the API never answers them,
-- the audit log never records them, and only the server reads them. One row
-- per organisation; disconnecting deletes it. PostgreSQL caps a regular
-- expression's repetition count at 255, so the token's length is a
-- separate check. This table follows the server
-- README's tenancy rules.
CREATE TABLE line_channels (
    org_id                 uuid NOT NULL DEFAULT current_org_id() CONSTRAINT line_channels_org_id_fkey REFERENCES orgs (id),
    login_channel_id       text NOT NULL CONSTRAINT line_channels_login_id_format CHECK (login_channel_id ~ '^[0-9]{6,20}$'),
    login_channel_secret   text NOT NULL CONSTRAINT line_channels_login_secret_format CHECK (login_channel_secret ~ '^[0-9a-f]{32}$'),
    messaging_access_token text NOT NULL CONSTRAINT line_channels_token_format CHECK (
                               messaging_access_token ~ '^[A-Za-z0-9+/=._-]+$'
                               AND char_length(messaging_access_token) BETWEEN 20 AND 1000),
    connected_at           timestamptz NOT NULL,
    CONSTRAINT line_channels_pkey PRIMARY KEY (org_id)
);

ALTER TABLE line_channels ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON line_channels
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
