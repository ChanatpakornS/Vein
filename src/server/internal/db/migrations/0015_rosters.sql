-- Rosters and shifts (AC-13 to AC-16, AC-57): a unit's roster for one
-- calendar month, a Draft until a Roster Manager publishes it, and its
-- shifts. These tables follow the server README's tenancy rules.
--
-- month is the first day of the roster's month. revision counts the
-- roster's changes, from 1, so that a change made from an old view of it
-- (an import previewed before another one applied) can be refused.
-- published_at is set exactly when the roster is published; a published
-- roster stays published.
CREATE TABLE rosters (
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id       uuid NOT NULL DEFAULT current_org_id() CONSTRAINT rosters_org_id_fkey REFERENCES orgs (id),
    unit_id      uuid NOT NULL,
    month        date NOT NULL,
    status       text NOT NULL DEFAULT 'draft' CONSTRAINT rosters_status_check CHECK (status IN ('draft', 'published')),
    revision     integer NOT NULL DEFAULT 1 CONSTRAINT rosters_revision_check CHECK (revision >= 1),
    published_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT rosters_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT rosters_unit_month_unique UNIQUE (org_id, unit_id, month),
    -- The target of shifts_roster_fk, which keeps a shift in its roster's
    -- unit and month.
    CONSTRAINT rosters_id_unit_month_unique UNIQUE (org_id, id, unit_id, month),
    CONSTRAINT rosters_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id),
    CONSTRAINT rosters_month_check CHECK (extract(day FROM month) = 1
                                          AND month >= DATE '2000-01-01' AND month < DATE '2100-01-01'),
    CONSTRAINT rosters_published_check CHECK ((status = 'published') = (published_at IS NOT NULL))
);

-- The target of shifts_type_fk below, which gives a shift its type's
-- track.
ALTER TABLE shift_types ADD CONSTRAINT shift_types_id_track_unique UNIQUE (org_id, id, track_id);

-- A shift is one person's work on one day of a roster (AC-15). Its unit and
-- month are its roster's (shifts_roster_fk), and its date is in that month.
-- Its track is its shift type's (shifts_type_fk), and its minimum rank a
-- rank of that track (shifts_min_rank_fk); the minimum rank never changes
-- when the shift is traded.
--
-- starts_at and ends_at are the instants the shift starts and ends, worked
-- out from its date and its type's local start time and length in the
-- organisation's time zone when the shift is written (AC-57): a shift keeps
-- its times when its type is changed later. A shift lasts at most 24 hours
-- of elapsed time, as a type does: interval '24 hours', not '1 day', which
-- is a calendar day in the session's time zone and lasts 23 hours on the day
-- a clock goes forward.
--
-- holder_id is who is responsible for the shift now; NULL is a vacancy
-- (AC-32, Plan 8). rostered_holder_id is who the roster gave it to, which a
-- trade does not change, so that a new import recognises the shift.
-- traded_at is set when a trade or reassignment (Plan 8) changed the
-- holder: a re-import never changes or removes such a shift (AC-16).
CREATE TABLE shifts (
    id                 uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id             uuid NOT NULL DEFAULT current_org_id() CONSTRAINT shifts_org_id_fkey REFERENCES orgs (id),
    roster_id          uuid NOT NULL,
    unit_id            uuid NOT NULL,
    month              date NOT NULL,
    shift_date         date NOT NULL,
    shift_type_id      uuid NOT NULL,
    track_id           uuid NOT NULL,
    min_rank_id        uuid NOT NULL,
    holder_id          uuid,
    rostered_holder_id uuid,
    starts_at          timestamptz NOT NULL,
    ends_at            timestamptz NOT NULL,
    traded_at          timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT shifts_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT shifts_roster_fk FOREIGN KEY (org_id, roster_id, unit_id, month)
        REFERENCES rosters (org_id, id, unit_id, month),
    CONSTRAINT shifts_type_fk FOREIGN KEY (org_id, shift_type_id, track_id)
        REFERENCES shift_types (org_id, id, track_id),
    CONSTRAINT shifts_min_rank_fk FOREIGN KEY (org_id, track_id, min_rank_id)
        REFERENCES ranks (org_id, track_id, id),
    CONSTRAINT shifts_holder_fk FOREIGN KEY (org_id, holder_id) REFERENCES persons (org_id, id),
    CONSTRAINT shifts_rostered_holder_fk FOREIGN KEY (org_id, rostered_holder_id) REFERENCES persons (org_id, id),
    CONSTRAINT shifts_date_in_month CHECK (shift_date >= month AND shift_date < month + interval '1 month'),
    CONSTRAINT shifts_times_check CHECK (ends_at > starts_at AND ends_at <= starts_at + interval '24 hours')
);

-- A roster's shifts; a person's shifts in time order, which the overlap
-- check reads; and what shifts_type_fk and shifts_rostered_holder_fk look
-- up.
CREATE INDEX shifts_roster ON shifts (org_id, roster_id, shift_date);
CREATE INDEX shifts_holder_time ON shifts (org_id, holder_id, starts_at);
CREATE INDEX shifts_type ON shifts (org_id, shift_type_id, track_id);
CREATE INDEX shifts_rostered_holder ON shifts (org_id, rostered_holder_id);

ALTER TABLE rosters ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON rosters
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE shifts ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON shifts
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
