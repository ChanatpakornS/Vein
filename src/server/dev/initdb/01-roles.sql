-- Docker Compose runs this once, when the container's data volume is first
-- created. Without Docker, run it once as vein against a server that has
-- the superuser vein and the database vein.
-- vein (superuser, from POSTGRES_USER) owns the schema and runs migrations.
-- vein_app is the role the server connects as; row-level security applies to it.
CREATE ROLE vein_app LOGIN PASSWORD 'vein_app';
CREATE DATABASE vein_test OWNER vein;
