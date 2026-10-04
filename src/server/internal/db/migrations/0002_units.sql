-- Each organisation is a tree of units (AC-01). The root is the one unit
-- without a parent; it takes the organisation's name and is always a trading
-- boundary (AC-02).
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

-- And at least one, once created: the root is the organisation, so it can
-- be neither deleted nor given a parent. A BEFORE trigger runs ahead of the
-- units_parent_fk check, so the refusal is the same whichever parent is
-- named. The function is SECURITY INVOKER and reads no table: row-level
-- security has already limited the rows it sees to the caller's
-- organisation. The schema owner owns it, so the application role can
-- neither replace, drop nor disable it.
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

ALTER TABLE units ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON units
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
