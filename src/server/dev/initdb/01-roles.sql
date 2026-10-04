-- Docker Compose runs this once, when the container's data volume is first
-- created. Without Docker, run it once as vein against a server that has
-- the superuser vein and the database vein.
-- vein (superuser, from POSTGRES_USER) owns the schema and runs migrations.
-- vein_app is the role the server connects as; row-level security applies to it.
-- Both passwords are public: src/server/README.md, under Credentials, says
-- where that is safe and how to change them.
CREATE ROLE vein_app LOGIN PASSWORD 'vein_app';
-- UTF8 from template0, whatever the server's default encoding: the
-- migrations' name checks call chr() on code points up to U+FEFF, which only
-- a UTF8 database accepts. The libc C locale exists on every platform and
-- suits any encoding.
CREATE DATABASE vein_test OWNER vein ENCODING 'UTF8' LOCALE_PROVIDER libc LOCALE 'C' TEMPLATE template0;
