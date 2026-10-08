-- Roles (AC-06). A role is a set of permissions; assigned to a person at a
-- unit, its permissions apply to that unit and its whole subtree. The five
-- built-in roles (Staff, Approver, Rule Override, Roster Manager, Org Admin)
-- and the permission catalogue are defined in Go (internal/rbac), so they
-- cannot be edited and a new permission needs no data migration; this
-- schema stores only custom roles and assignments. These tables follow the
-- server README's tenancy rules.
CREATE TABLE roles (
    id         uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT roles_org_id_fkey REFERENCES orgs (id),
    name       text NOT NULL CONSTRAINT roles_name_check CHECK (public.name_has_visible_char(name)),
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT roles_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT roles_name_unique UNIQUE (org_id, name),
    CONSTRAINT roles_name_length CHECK (char_length(name) <= 200)
);

-- A custom role's permissions. rbac.CreateRole accepts only the catalogue's;
-- the check here keeps the format.
CREATE TABLE role_permissions (
    org_id     uuid NOT NULL DEFAULT current_org_id() CONSTRAINT role_permissions_org_id_fkey REFERENCES orgs (id),
    role_id    uuid NOT NULL,
    permission text NOT NULL CONSTRAINT role_permissions_permission_format CHECK (permission ~ '^[a-z]+[.][a-z_]+$'),
    CONSTRAINT role_permissions_pkey PRIMARY KEY (org_id, role_id, permission),
    CONSTRAINT role_permissions_role_fk FOREIGN KEY (org_id, role_id) REFERENCES roles (org_id, id) ON DELETE CASCADE
);

-- An assignment gives a person one role, built-in or custom, at a unit.
CREATE TABLE role_assignments (
    id           uuid NOT NULL DEFAULT gen_random_uuid(),
    org_id       uuid NOT NULL DEFAULT current_org_id() CONSTRAINT role_assignments_org_id_fkey REFERENCES orgs (id),
    person_id    uuid NOT NULL,
    unit_id      uuid NOT NULL,
    builtin_role text CONSTRAINT role_assignments_builtin_role_check
                      CHECK (builtin_role IN ('staff', 'approver', 'rule_override', 'roster_manager', 'org_admin')),
    role_id      uuid,
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT role_assignments_pkey PRIMARY KEY (org_id, id),
    CONSTRAINT role_assignments_one_role CHECK (num_nonnulls(builtin_role, role_id) = 1),
    CONSTRAINT role_assignments_person_fk FOREIGN KEY (org_id, person_id) REFERENCES persons (org_id, id) ON DELETE CASCADE,
    CONSTRAINT role_assignments_unit_fk FOREIGN KEY (org_id, unit_id) REFERENCES units (org_id, id),
    CONSTRAINT role_assignments_role_fk FOREIGN KEY (org_id, role_id) REFERENCES roles (org_id, id)
);

-- A person holds a role at a unit at most once.
CREATE UNIQUE INDEX role_assignments_builtin_unique ON role_assignments (org_id, person_id, unit_id, builtin_role)
    WHERE builtin_role IS NOT NULL;
CREATE UNIQUE INDEX role_assignments_custom_unique ON role_assignments (org_id, person_id, unit_id, role_id)
    WHERE role_id IS NOT NULL;
-- What the foreign keys to units and roles look up, and who holds a role at
-- a unit (AC-33).
CREATE INDEX role_assignments_unit ON role_assignments (org_id, unit_id);
CREATE INDEX role_assignments_role ON role_assignments (org_id, role_id);

ALTER TABLE roles ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON roles
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE role_permissions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON role_permissions
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());

ALTER TABLE role_assignments ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON role_assignments
    USING (org_id = current_org_id())
    WITH CHECK (org_id = current_org_id());
