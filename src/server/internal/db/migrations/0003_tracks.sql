-- Each organisation defines its profession tracks, such as Nursing or
-- Medicine, each with a ladder of ranks (AC-03). A rank's level orders the
-- ladder: 1 is the lowest rank of every track (eligibility.LowestRankLevel in
-- Go), and a track has one rank per level. Ranks compare only within their
-- own track.
--
-- These tables follow the rules 0002 set for units. Every key includes
-- org_id, so a duplicate-key error never tells one organisation that another
-- has a track or rank with a given ID or name, and every foreign key between
-- tenant tables is composite with org_id, so it reaches only rows of its own
-- organisation. IDs never change (tracks_id_immutable, ranks_id_immutable),
-- and a rank never moves to another track (ranks_track_immutable), so a
-- stored reference keeps naming the track or rank it named, and a rank stays
-- comparable only with the ranks of the track it was made in.
--
-- name has the same check as orgs.name in 0001 and units.name in 0002: it
-- needs a visible character once ASCII whitespace and the other Unicode
-- spaces and zero-width characters are set aside. It holds at most 200
-- characters (names.MaxLength in Go), which keeps it well within the size of
-- a btree index entry, since tracks_name_unique and ranks_name_unique index
-- it.
--
-- The organisation key of tracks is named here, not left to PostgreSQL,
-- because track.Create reads a refusal by tracks_org_id_fkey, which comes
-- when the organisation is deleted between its read and its write, as the
-- organisation not being found.
CREATE TABLE tracks (
    id         uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT tracks_org_id_fkey REFERENCES orgs (id),
    name       text NOT NULL CONSTRAINT tracks_name_check CHECK (translate(name,
                   chr(133) || chr(160) || chr(5760) || chr(6158)
                   || chr(8192) || chr(8193) || chr(8194) || chr(8195) || chr(8196) || chr(8197)
                   || chr(8198) || chr(8199) || chr(8200) || chr(8201) || chr(8202) || chr(8203)
                   || chr(8232) || chr(8233) || chr(8239) || chr(8287) || chr(8288)
                   || chr(12288) || chr(65279), '') ~ '[^[:space:]]'),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT tracks_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT tracks_name_unique UNIQUE (org_id, name),
    CONSTRAINT tracks_name_length CHECK (char_length(name) <= 200)
);

CREATE TABLE ranks (
    id       uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id   uuid NOT NULL DEFAULT current_org_id() REFERENCES orgs (id),
    track_id uuid NOT NULL,
    name     text NOT NULL CONSTRAINT ranks_name_check CHECK (translate(name,
                 chr(133) || chr(160) || chr(5760) || chr(6158)
                 || chr(8192) || chr(8193) || chr(8194) || chr(8195) || chr(8196) || chr(8197)
                 || chr(8198) || chr(8199) || chr(8200) || chr(8201) || chr(8202) || chr(8203)
                 || chr(8232) || chr(8233) || chr(8239) || chr(8287) || chr(8288)
                 || chr(12288) || chr(65279), '') ~ '[^[:space:]]'),
    level    integer NOT NULL CONSTRAINT ranks_level_check CHECK (level >= 1),
    CONSTRAINT ranks_pkey PRIMARY KEY (org_id, id),
    -- Composite key: a rank's track belongs to the same organisation.
    CONSTRAINT ranks_track_fk FOREIGN KEY (org_id, track_id) REFERENCES tracks (org_id, id) ON DELETE CASCADE,
    -- The target of VEIN-009's foreign key from a person's (org_id, track_id,
    -- rank_id), which requires the person's rank to be one of their track's.
    CONSTRAINT ranks_org_id_track_id_id_unique UNIQUE (org_id, track_id, id),
    CONSTRAINT ranks_level_unique UNIQUE (org_id, track_id, level),
    CONSTRAINT ranks_name_unique UNIQUE (org_id, track_id, name),
    CONSTRAINT ranks_name_length CHECK (char_length(name) <= 200)
);

-- Three BEFORE UPDATE row triggers follow. Each runs ahead of the key and
-- foreign-key checks, so its refusal is the same whichever ID is named, in
-- this organisation, in another or nowhere. Each fires on every UPDATE, not
-- only UPDATE OF its column, and compares the values, so writing the same
-- value back is not a change. Each function is SECURITY INVOKER and reads no
-- table, and the schema owner owns it, so the application role can neither
-- replace, drop nor disable it.

CREATE FUNCTION tracks_id_immutable() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF NEW.id <> OLD.id THEN
        RAISE EXCEPTION 'the ID of a track cannot change'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'tracks_id_immutable',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER tracks_id_immutable
    BEFORE UPDATE ON tracks
    FOR EACH ROW EXECUTE FUNCTION tracks_id_immutable();

CREATE FUNCTION ranks_id_immutable() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF NEW.id <> OLD.id THEN
        RAISE EXCEPTION 'the ID of a rank cannot change'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'ranks_id_immutable',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER ranks_id_immutable
    BEFORE UPDATE ON ranks
    FOR EACH ROW EXECUTE FUNCTION ranks_id_immutable();

CREATE FUNCTION ranks_track_immutable() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF NEW.track_id <> OLD.track_id THEN
        RAISE EXCEPTION 'a rank cannot move to another track'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'ranks_track_immutable',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER ranks_track_immutable
    BEFORE UPDATE ON ranks
    FOR EACH ROW EXECUTE FUNCTION ranks_track_immutable();

ALTER TABLE tracks ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tracks
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE ranks ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ranks
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
