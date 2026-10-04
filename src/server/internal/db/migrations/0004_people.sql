-- Each organisation's staff (AC-03, AC-05). A person has one track and one
-- rank, which belongs to that track (AC-03), exactly one home unit, and any
-- number of secondary units (AC-05).
--
-- These tables follow the rules 0002 set for units and 0003 for tracks. Every
-- key includes org_id, so a duplicate-key error never tells one organisation
-- that another has a person with a given ID or staff ID, or a membership, and
-- every foreign key between tenant tables is composite with org_id, so it
-- reaches only rows of its own organisation: a person's track, rank and
-- units, and a membership's person, are all of the person's organisation. A
-- person keeps their ID for life (persons_id_immutable), so a stored
-- reference to a person always names the person it named.
--
-- name has the same check as orgs.name in 0001 and every name since: it needs
-- a visible character once ASCII whitespace and the other Unicode spaces and
-- zero-width characters are set aside. It holds at most 200 characters
-- (names.MaxLength in Go).
--
-- staff_id is the identifier an organisation's own staff records give a
-- person, such as N001, by which an import (Plan 3) matches a row to a
-- person. It is unique within an organisation, and case-sensitive. It has
-- name's visible-character check, holds at most 64 characters
-- (people.MaxStaffIDLength in Go), and is one word: persons_staff_id_one_word
-- refuses, anywhere in it, a control character (U+0001 to U+001F, U+007F to
-- U+009F), every character name's check treats as blank, and the invisible
-- format characters that can hide in a word or reorder it: the soft hyphen
-- (U+00AD), the joiners and direction marks (U+200C to U+200F), the
-- direction embeddings and overrides (U+202A to U+202E), the invisible
-- operators (U+2061 to U+2064) and the direction isolates and deprecated
-- format characters (U+2066 to U+206F). people.Create applies a stricter rule
-- in Go: once trimmed as a name is, every character must be a letter, mark,
-- number, punctuation or symbol, so it also refuses the other format
-- characters, such as U+061C or the tag characters, and unassigned code
-- points, which a check here could not tell apart without depending on the
-- locale.
--
-- The organisation keys are named here, not left to PostgreSQL, because the
-- people store reads a refusal by either, which comes when the organisation is
-- deleted between its read and its write, as the organisation not being
-- found.
CREATE TABLE persons (
    id         uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT persons_org_id_fkey REFERENCES orgs (id),
    staff_id   text NOT NULL CONSTRAINT persons_staff_id_check CHECK (translate(staff_id,
                   chr(133) || chr(160) || chr(5760) || chr(6158)
                   || chr(8192) || chr(8193) || chr(8194) || chr(8195) || chr(8196) || chr(8197)
                   || chr(8198) || chr(8199) || chr(8200) || chr(8201) || chr(8202) || chr(8203)
                   || chr(8232) || chr(8233) || chr(8239) || chr(8287) || chr(8288)
                   || chr(12288) || chr(65279), '') ~ '[^[:space:]]'),
    name       text NOT NULL CONSTRAINT persons_name_check CHECK (translate(name,
                   chr(133) || chr(160) || chr(5760) || chr(6158)
                   || chr(8192) || chr(8193) || chr(8194) || chr(8195) || chr(8196) || chr(8197)
                   || chr(8198) || chr(8199) || chr(8200) || chr(8201) || chr(8202) || chr(8203)
                   || chr(8232) || chr(8233) || chr(8239) || chr(8287) || chr(8288)
                   || chr(12288) || chr(65279), '') ~ '[^[:space:]]'),
    track_id   uuid NOT NULL,
    rank_id    uuid NOT NULL,
    active     boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT persons_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT persons_staff_id_unique UNIQUE (org_id, staff_id),
    CONSTRAINT persons_track_fk FOREIGN KEY (org_id, track_id) REFERENCES tracks (org_id, id),
    -- A person's rank is one of their track's ranks (AC-03). The target is
    -- ranks_org_id_track_id_id_unique, from 0003.
    CONSTRAINT persons_rank_in_track FOREIGN KEY (org_id, track_id, rank_id) REFERENCES ranks (org_id, track_id, id),
    CONSTRAINT persons_name_length CHECK (char_length(name) <= 200),
    CONSTRAINT persons_staff_id_length CHECK (char_length(staff_id) <= 64),
    -- The ranges in the bracket are by code point, whatever the locale. The
    -- pattern is built with chr, as the checks above are, so that it has no
    -- backslash and means the same whatever standard_conforming_strings is.
    CONSTRAINT persons_staff_id_one_word CHECK (staff_id !~ ('['
        || chr(1) || '-' || chr(32) || chr(127) || '-' || chr(160) || chr(173)
        || chr(5760) || chr(6158) || chr(8192) || '-' || chr(8207)
        || chr(8232) || '-' || chr(8239) || chr(8287) || '-' || chr(8292)
        || chr(8294) || '-' || chr(8303) || chr(12288) || chr(65279) || ']'))
);

-- The people of a rank: what persons_rank_in_track and persons_track_fk look
-- up when a rank or track is deleted.
CREATE INDEX persons_rank ON persons (org_id, track_id, rank_id);

-- A membership puts a person in a unit, as their home unit or a secondary one.
-- A person is a member of a unit at most once (memberships_pkey), so a unit is
-- never both their home and a secondary unit.
CREATE TABLE memberships (
    org_id    uuid NOT NULL DEFAULT current_org_id() CONSTRAINT memberships_org_id_fkey REFERENCES orgs (id),
    person_id uuid NOT NULL,
    unit_id   uuid NOT NULL,
    is_home   boolean NOT NULL,
    CONSTRAINT memberships_pkey PRIMARY KEY (org_id, person_id, unit_id),
    CONSTRAINT memberships_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE,
    CONSTRAINT memberships_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id)
);

-- Exactly one home unit per person (AC-05): at most one by this index, and at
-- least one by persons_home_required below.
CREATE UNIQUE INDEX memberships_one_home ON memberships (org_id, person_id) WHERE is_home;

-- The members of a unit: what memberships_unit_fk looks up when a unit is
-- deleted.
CREATE INDEX memberships_unit ON memberships (org_id, unit_id);

-- persons_id_immutable: no person takes another ID, so every reference to a
-- person keeps naming them. Like the ID triggers of 0002 and 0003, it is a
-- BEFORE row trigger, which runs ahead of the key checks, so its refusal is
-- the same whichever ID is named, in this organisation, in another or
-- nowhere. It fires on every UPDATE and compares the values, so writing the
-- same ID back is not a change. The function is SECURITY INVOKER and reads no
-- table.
CREATE FUNCTION persons_id_immutable() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
BEGIN
    IF NEW.id <> OLD.id THEN
        RAISE EXCEPTION 'the ID of a person cannot change'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'persons_id_immutable',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER persons_id_immutable
    BEFORE UPDATE ON persons
    FOR EACH ROW EXECUTE FUNCTION persons_id_immutable();

-- persons_home_required: by the end of every transaction, each person it
-- added, or whose memberships it changed or deleted, has a home unit. A
-- person needs a row before a membership can name them, so the check is
-- deferred to commit: the two constraint triggers below queue it when a
-- person is added, and when a membership is changed or deleted, which may
-- take away its person's home; a person deleted since needs none. A refusal
-- fails the commit, with SQLSTATE 23514 and the constraint
-- persons_home_required. people.Create adds a person and their home unit in
-- one statement, so it passes even under SET CONSTRAINTS ALL IMMEDIATE.
--
-- The function is SECURITY INVOKER, so row-level security shows it only the
-- rows of the organisation the transaction is scoped to when it runs. It
-- refuses to judge a person of another organisation, as when the transaction
-- was scoped to another one since, rather than read the person as having no
-- membership, or as not existing. It names the tables with their schema, so
-- that no temporary table of the session can stand in for them. The schema
-- owner owns it and the triggers, so the application role can neither
-- replace, drop nor disable them.
CREATE FUNCTION persons_home_required() RETURNS trigger
    LANGUAGE plpgsql SECURITY INVOKER
    AS $$
DECLARE
    person_org uuid;
    person     uuid;
BEGIN
    IF TG_TABLE_NAME = 'persons' THEN
        person_org := NEW.org_id;
        person := NEW.id;
    ELSE
        person_org := OLD.org_id;
        person := OLD.person_id;
    END IF;
    IF person_org IS DISTINCT FROM public.current_org_id() THEN
        RAISE EXCEPTION 'a person''s home unit can be checked only in a transaction scoped to their organisation'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'persons_home_required',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = 'persons';
    END IF;
    IF EXISTS (SELECT 1 FROM public.persons WHERE org_id = person_org AND id = person)
       AND NOT EXISTS (SELECT 1 FROM public.memberships
                       WHERE org_id = person_org AND person_id = person AND is_home) THEN
        RAISE EXCEPTION 'a person needs a home unit'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'persons_home_required',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = 'persons';
    END IF;
    RETURN NULL;
END
$$;

CREATE CONSTRAINT TRIGGER persons_home_required
    AFTER INSERT ON persons
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION persons_home_required();

CREATE CONSTRAINT TRIGGER memberships_home_required
    AFTER UPDATE OR DELETE ON memberships
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION persons_home_required();

ALTER TABLE persons ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON persons
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE memberships ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON memberships
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
