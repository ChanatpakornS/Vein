-- Shift types (AC-04): what a code in the roster means, such as ช for a
-- morning shift. A type has a code, a label, a start time and a length, a
-- colour, the track whose staff work it, and optionally a unit. Without a
-- unit it applies across the organisation; with one, in that unit and its
-- subtree, where it stands in for an organisation-wide type with the same
-- code (shifttype.Match). The roster import (Plan 4) maps each cell's code to
-- a type this way. This table follows the server README's tenancy rules.
--
-- start_minute is the local time the shift starts, in minutes after
-- midnight in the organisation's time zone (AC-57); length_minutes runs from
-- there, so a type may cross midnight (a night shift starting at 20:00 for
-- 720 minutes ends at 08:00 the next day). code is one word of at most 16
-- characters; shifttype.CleanCode refuses more in Go.
--
-- A code is unique per track and unit, an organisation-wide type counting as
-- one unit (NULLS NOT DISTINCT, PostgreSQL 15 or newer), so a code, a track
-- and a unit name at most one type.
CREATE TABLE shift_types (
    id             uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id         uuid NOT NULL DEFAULT current_org_id() CONSTRAINT shift_types_org_id_fkey REFERENCES orgs (id),
    code           text NOT NULL CONSTRAINT shift_types_code_check CHECK (public.name_has_visible_char(code)),
    label          text NOT NULL CONSTRAINT shift_types_label_check CHECK (public.name_has_visible_char(label)),
    start_minute   integer NOT NULL CONSTRAINT shift_types_start_check CHECK (start_minute BETWEEN 0 AND 1439),
    length_minutes integer NOT NULL CONSTRAINT shift_types_length_check CHECK (length_minutes BETWEEN 1 AND 1440),
    colour         text NOT NULL CONSTRAINT shift_types_colour_format CHECK (colour ~ '^#[0-9a-f]{6}$'),
    track_id       uuid NOT NULL,
    unit_id        uuid,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT shift_types_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT shift_types_track_fk FOREIGN KEY (org_id, track_id) REFERENCES tracks (org_id, id),
    CONSTRAINT shift_types_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id),
    CONSTRAINT shift_types_code_unique UNIQUE NULLS NOT DISTINCT (org_id, track_id, unit_id, code),
    CONSTRAINT shift_types_code_length CHECK (char_length(code) <= 16),
    CONSTRAINT shift_types_label_length CHECK (char_length(label) <= 200)
);

-- What shift_types_unit_fk looks up when a unit is deleted.
CREATE INDEX shift_types_unit ON shift_types (org_id, unit_id);

ALTER TABLE shift_types ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON shift_types
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
