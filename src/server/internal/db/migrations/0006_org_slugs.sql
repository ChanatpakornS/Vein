-- Each organisation is reached at its own subdomain, <slug>.<base domain>,
-- such as wattana.vein.example (decision A1). Before anyone signs in, the
-- server knows only the host, and row-level security hides every
-- organisation until a transaction is scoped to one, so finding the
-- organisation for a slug is the one read that crosses organisations
-- (decision A2). org_by_slug below does it and nothing else, so tenant
-- isolation (AC-58) still holds for every other read.
--
-- A slug is a DNS label: 3 to 40 lower-case letters, digits and hyphens,
-- starting with a letter, ending with a letter or digit, with no "--", which
-- DNS reserves for encoded names (xn--). org.ValidSlug checks the same in
-- Go, and also refuses the reserved slugs, such as www and api. An
-- organisation without a slug, such as one a test makes, has no address.
--
-- orgs_slug_unique does not lead with the tenant column (rule 2 of the
-- server README's tenancy rules), on purpose: a slug is a public address,
-- unique across organisations, and only an operator sets it, so the
-- duplicate-key error tells nothing that is not already public. It is in
-- the tenant guard's reviewedKeys.
ALTER TABLE orgs ADD COLUMN slug text
    CONSTRAINT orgs_slug_format CHECK (slug ~ '^[a-z][a-z0-9-]{1,38}[a-z0-9]$' AND strpos(slug, '--') = 0);
ALTER TABLE orgs ADD CONSTRAINT orgs_slug_unique UNIQUE (slug);

-- org_by_slug returns the ID of the organisation with the slug, or NULL. It
-- is SECURITY DEFINER, so it runs as the owner of orgs, whom row-level
-- security does not restrict, and it returns only the ID: everything else
-- about the organisation is read in a transaction scoped to it. It names its
-- table with its schema and pins search_path, so nothing a session puts on
-- its search_path stands in for public.orgs. Only vein_app may execute it.
-- The tenant guard pins its body, settings, owner and grants
-- (reviewedDefiners in internal/db/db_test.go).
CREATE FUNCTION org_by_slug(p_slug text) RETURNS uuid
    LANGUAGE sql STABLE STRICT SECURITY DEFINER
    SET search_path = pg_catalog, pg_temp
    AS $$ SELECT o.id FROM public.orgs o WHERE o.slug = p_slug $$;
REVOKE ALL ON FUNCTION org_by_slug(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION org_by_slug(text) TO vein_app;
