-- Rule settings (AC-41 to AC-44): the rules an Org Admin sets per track and
-- unit, and the defaults each track starts from. The rule names, their
-- defaults and every bound are in Go (internal/rules), as the permission
-- catalogue is (0009); this schema stores only what an organisation
-- changed.
--
-- rule_defaults names the defaults of AC-44 a track starts from: Nursing's
-- or Medicine's (rules.Profile). Every existing track starts from Nursing's.
ALTER TABLE tracks
    ADD COLUMN rule_defaults text NOT NULL DEFAULT 'nursing'
        CONSTRAINT tracks_rule_defaults_check CHECK (rule_defaults IN ('nursing', 'medicine'));

-- A row sets one rule of one track at one unit, for the unit and its
-- subtree (AC-43): the nearest unit at or above a shift's unit that has a
-- row wins, unless a unit above it has a locked row, which keeps every row
-- below it from counting. A unit without a row inherits; clearing a rule
-- deletes its row. Who changed it, and the values before and after, are in
-- the audit log (rule.set, rule.cleared).
--
-- A check has a severity and either a limit (minutes for rest, duty and
-- week; days for days; trades for trade_quota) or, for type_quota, its
-- entries as a JSON array of {"codes": [...], "max": n}. A toggle (reason,
-- on_top) has only enabled. rules.Validate bounds each value first; the
-- checks here keep the shape. This table follows the server README's
-- tenancy rules.
CREATE TABLE rule_settings (
    org_id      uuid NOT NULL DEFAULT current_org_id() CONSTRAINT rule_settings_org_id_fkey REFERENCES orgs (id),
    track_id    uuid NOT NULL,
    unit_id     uuid NOT NULL,
    rule        text NOT NULL CONSTRAINT rule_settings_rule_check
                    CHECK (rule IN ('rest', 'duty', 'week', 'days', 'type_quota', 'trade_quota', 'reason', 'on_top')),
    severity    text CONSTRAINT rule_settings_severity_check CHECK (severity IN ('block', 'override', 'warn', 'off')),
    limit_value integer CONSTRAINT rule_settings_limit_check CHECK (limit_value BETWEEN 0 AND 10080),
    quotas      jsonb,
    enabled     boolean,
    locked      boolean NOT NULL DEFAULT false,
    CONSTRAINT rule_settings_pkey PRIMARY KEY (org_id, track_id, unit_id, rule),
    CONSTRAINT rule_settings_track_fk FOREIGN KEY (org_id, track_id) REFERENCES tracks (org_id, id),
    CONSTRAINT rule_settings_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id),
    CONSTRAINT rule_settings_shape CHECK (CASE
        WHEN rule IN ('reason', 'on_top') THEN
            enabled IS NOT NULL AND severity IS NULL AND limit_value IS NULL AND quotas IS NULL
        WHEN rule = 'type_quota' THEN
            severity IS NOT NULL AND quotas IS NOT NULL AND jsonb_typeof(quotas) = 'array'
                AND limit_value IS NULL AND enabled IS NULL
        ELSE
            severity IS NOT NULL AND limit_value IS NOT NULL AND quotas IS NULL AND enabled IS NULL
    END)
);

-- What rule_settings_unit_fk looks up; the primary key serves the track's.
CREATE INDEX rule_settings_unit ON rule_settings (org_id, unit_id);

ALTER TABLE rule_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON rule_settings
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
