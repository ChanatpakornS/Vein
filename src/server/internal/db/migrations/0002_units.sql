-- Each organisation is a tree of units (AC-01). The root is the one unit
-- without a parent; it takes the organisation's name and is always a trading
-- boundary (AC-02).
--
-- A unit keeps its ID for life (units_id_immutable below), so a stored
-- reference to a unit, such as the root's ID the application keeps for its
-- organisation, always names the unit it named.
--
-- Every key includes org_id. A key on id alone would let one organisation
-- learn from a duplicate-key error that another has a unit with a given ID;
-- with (org_id, id), the same ID in another organisation is another key. A
-- table that references units must do so with a composite foreign key on
-- (org_id, unit_id), as units_parent_fk does, so it can only reach a unit of
-- its own organisation.
--
-- name has the same check as orgs.name in 0001: it needs a visible character
-- once ASCII whitespace and the other Unicode spaces and zero-width
-- characters are set aside. It holds at most 200 characters, as orgs.name
-- does from this migration on (org.MaxNameLength in Go): the root takes the
-- organisation's name, and units_sibling_name_unique indexes it, so it must
-- stay well within the size of a btree index entry.
CREATE TABLE units (
    id                  uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id              uuid NOT NULL DEFAULT current_org_id() REFERENCES orgs (id),
    parent_id           uuid,
    name                text NOT NULL CONSTRAINT units_name_check CHECK (translate(name,
                            chr(133) || chr(160) || chr(5760) || chr(6158)
                            || chr(8192) || chr(8193) || chr(8194) || chr(8195) || chr(8196) || chr(8197)
                            || chr(8198) || chr(8199) || chr(8200) || chr(8201) || chr(8202) || chr(8203)
                            || chr(8232) || chr(8233) || chr(8239) || chr(8287) || chr(8288)
                            || chr(12288) || chr(65279), '') ~ '[^[:space:]]'),
    is_trading_boundary boolean NOT NULL DEFAULT false,
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT units_pkey PRIMARY KEY (org_id, id),
    -- Composite key: a parent must belong to the same organisation.
    CONSTRAINT units_parent_fk FOREIGN KEY (org_id, parent_id) REFERENCES units (org_id, id),
    CONSTRAINT units_sibling_name_unique UNIQUE (org_id, parent_id, name),
    CONSTRAINT units_root_is_boundary CHECK (parent_id IS NOT NULL OR is_trading_boundary),
    CONSTRAINT units_not_own_parent CHECK (parent_id <> id),
    CONSTRAINT units_name_length CHECK (char_length(name) <= 200)
);

-- 0001 is final, so the cap on orgs.name, which the root unit's name copies,
-- is added here.
ALTER TABLE orgs ADD CONSTRAINT orgs_name_length CHECK (char_length(name) <= 200);

-- At most one root per organisation.
CREATE UNIQUE INDEX units_one_root ON units (org_id) WHERE parent_id IS NULL;

-- Two BEFORE row triggers follow, units_keep_root and units_id_immutable.
-- Each runs ahead of the units_parent_fk and units_pkey checks, so its
-- refusal is the same whichever unit is named, in this organisation, in
-- another or nowhere. Each function is SECURITY INVOKER and reads no table:
-- row-level security has already limited the rows it sees to the caller's
-- organisation. The schema owner owns them, so the application role can
-- neither replace, drop nor disable them.

-- units_keep_root keeps at least one root, once created: the root is the
-- organisation, so it can be neither deleted nor given a parent.
CREATE FUNCTION units_keep_root() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF OLD.parent_id IS NULL AND (TG_OP = 'DELETE' OR NEW.parent_id IS NOT NULL) THEN
        RAISE EXCEPTION 'the root unit of an organisation cannot be deleted or given a parent'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'units_keep_root',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER units_keep_root
    BEFORE DELETE OR UPDATE OF parent_id ON units
    FOR EACH ROW EXECUTE FUNCTION units_keep_root();

-- units_id_immutable: no unit, root or not, takes another ID. Otherwise the
-- root could be given a new ID, alone or with its children re-pointed in the
-- same statement, and the root's ID the application keeps would name no
-- unit; the same holds for any other reference to a unit. The trigger fires
-- on every UPDATE, not only UPDATE OF id, so it compares the values whichever
-- way the row changed; writing the same ID back is not a change.
CREATE FUNCTION units_id_immutable() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW.id <> OLD.id THEN
        RAISE EXCEPTION 'the ID of a unit cannot change'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'units_id_immutable',
                  SCHEMA = TG_TABLE_SCHEMA, TABLE = TG_TABLE_NAME;
    END IF;
    RETURN NEW;
END
$$;

CREATE TRIGGER units_id_immutable
    BEFORE UPDATE ON units
    FOR EACH ROW EXECUTE FUNCTION units_id_immutable();

ALTER TABLE units ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON units
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
