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
-- characters are set aside.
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
    CONSTRAINT units_not_own_parent CHECK (parent_id <> id)
);

-- One root per organisation.
CREATE UNIQUE INDEX units_one_root ON units (org_id) WHERE parent_id IS NULL;

ALTER TABLE units ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON units
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
