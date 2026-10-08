-- VEIN-013: tighten the rules the earlier migrations follow by convention.
--
-- 1. Every trigger function runs with search_path pinned to pg_catalog and
--    then pg_temp, so no object a session puts earlier on its search_path,
--    such as a temporary table or function, stands in for one the function
--    names. The functions already name public objects with their schema.
--    TestAC58EveryTableHasTheTenantPolicy fails on a trigger function
--    without this setting.
ALTER FUNCTION units_keep_root() SET search_path = pg_catalog, pg_temp;
ALTER FUNCTION tracks_id_immutable() SET search_path = pg_catalog, pg_temp;
ALTER FUNCTION ranks_id_immutable() SET search_path = pg_catalog, pg_temp;
ALTER FUNCTION ranks_track_immutable() SET search_path = pg_catalog, pg_temp;
ALTER FUNCTION persons_id_immutable() SET search_path = pg_catalog, pg_temp;
ALTER FUNCTION persons_home_required() SET search_path = pg_catalog, pg_temp;

-- 2. units_id_immutable compares with IS DISTINCT FROM, so the check does not
--    rest on id being NOT NULL.
CREATE OR REPLACE FUNCTION units_id_immutable() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path = pg_catalog, pg_temp
    AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id THEN
        RAISE EXCEPTION 'the ID of a unit cannot change'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'units_id_immutable',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    RETURN NEW;
END
$$;

-- 3. A name needs a visible character. name_has_visible_char is the one
--    definition every name check now uses, in place of the expression
--    0001 to 0004 each repeated. Besides what those checks set aside (ASCII
--    whitespace, the other Unicode spaces and U+200B, U+2060 and U+FEFF), it
--    sets aside the characters that show nothing on their own: the soft
--    hyphen U+00AD, the combining grapheme joiner U+034F, the Hangul fillers
--    U+115F, U+1160, U+3164 and U+FFA0, the joiners and direction marks
--    U+200C to U+200F, the direction embeddings and overrides U+202A to
--    U+202E, U+2061 to U+206F (the invisible operators, the unassigned
--    U+2065, the direction isolates and the deprecated format characters),
--    and the blank braille pattern U+2800. names.Clean refuses every name
--    this refuses, and the sweep test in internal/names checks the two agree
--    over U+2000 to U+206F.
--
--    Never replace this function: a CHECK constraint is not re-validated
--    when a function it calls changes. A stricter rule is a new function and
--    new checks, in a new migration.
--
--    Nothing here has a backslash, so the function means the same whatever
--    standard_conforming_strings is. chr takes a code point in a UTF8
--    database.
CREATE FUNCTION name_has_visible_char(name text) RETURNS boolean
    LANGUAGE sql IMMUTABLE STRICT
    SET search_path = pg_catalog, pg_temp
    AS $$
SELECT translate(name,
           chr(133) || chr(160) || chr(173) || chr(847) || chr(4447) || chr(4448)
           || chr(5760) || chr(6158)
           || chr(8192) || chr(8193) || chr(8194) || chr(8195) || chr(8196) || chr(8197)
           || chr(8198) || chr(8199) || chr(8200) || chr(8201) || chr(8202) || chr(8203)
           || chr(8204) || chr(8205) || chr(8206) || chr(8207)
           || chr(8232) || chr(8233) || chr(8234) || chr(8235) || chr(8236) || chr(8237)
           || chr(8238) || chr(8239) || chr(8287) || chr(8288)
           || chr(8289) || chr(8290) || chr(8291) || chr(8292) || chr(8293) || chr(8294)
           || chr(8295) || chr(8296) || chr(8297) || chr(8298) || chr(8299) || chr(8300)
           || chr(8301) || chr(8302) || chr(8303)
           || chr(10240) || chr(12288) || chr(12644) || chr(65279) || chr(65440), '') ~ '[^[:space:]]'
$$;

-- The checks keep their names, which the stores map to their errors.
ALTER TABLE orgs DROP CONSTRAINT orgs_name_check,
    ADD CONSTRAINT orgs_name_check CHECK (public.name_has_visible_char(name));
ALTER TABLE units DROP CONSTRAINT units_name_check,
    ADD CONSTRAINT units_name_check CHECK (public.name_has_visible_char(name));
ALTER TABLE tracks DROP CONSTRAINT tracks_name_check,
    ADD CONSTRAINT tracks_name_check CHECK (public.name_has_visible_char(name));
ALTER TABLE ranks DROP CONSTRAINT ranks_name_check,
    ADD CONSTRAINT ranks_name_check CHECK (public.name_has_visible_char(name));
ALTER TABLE persons DROP CONSTRAINT persons_name_check,
    ADD CONSTRAINT persons_name_check CHECK (public.name_has_visible_char(name));
-- A staff ID needs a visible character by the same rule. people.CleanStaffID
-- refuses more: every character of a staff ID must be visible.
ALTER TABLE persons DROP CONSTRAINT persons_staff_id_check,
    ADD CONSTRAINT persons_staff_id_check CHECK (public.name_has_visible_char(staff_id));
