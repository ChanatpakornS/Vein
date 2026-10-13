-- Staff IDs match ignoring the case of ASCII letters (AC-05, AC-09): an
-- import row "n001" updates the person "N001", and "n001" signs that person
-- in. This is the recommended answer to an open product question
-- (Plan 3); this file and people.StaffIDKey are the whole of it, so a later
-- migration that drops persons_staff_id_key_unique, with StaffIDKey
-- returning its argument, reverses it.
--
-- staff_id keeps what the organisation typed. staff_id_key is the form two
-- staff IDs are compared in: staff_id with A to Z lowered and every other
-- character as it is. lower() under the C collation lowers only A to Z, in
-- every database whatever its locale, which people.StaffIDKey matches in
-- Go. Thai has no case.
--
-- A database where two people of one organisation already differ only in
-- case is refused, with a message that says so, rather than with the
-- duplicate-key error the constraint would raise. persons is locked against
-- writes first, so no case duplicate can be added between the check and the
-- constraint.
LOCK TABLE persons IN SHARE ROW EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM public.persons
               GROUP BY org_id, lower(staff_id COLLATE "C") HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'two people of one organisation have staff IDs that differ only in case; change one before migrating'
            USING ERRCODE = 'unique_violation', CONSTRAINT = 'persons_staff_id_key_unique';
    END IF;
END
$$;

ALTER TABLE persons ADD COLUMN staff_id_key text
    GENERATED ALWAYS AS (lower(staff_id COLLATE "C")) STORED;
ALTER TABLE persons ADD CONSTRAINT persons_staff_id_key_unique UNIQUE (org_id, staff_id_key);
