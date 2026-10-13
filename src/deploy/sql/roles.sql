-- Creates Vein's production roles and database on a server where no one
-- needs to be a superuser, such as a managed PostgreSQL (Plan 6, Task 2):
--   - the owner (default vein_owner): owns the database and its schema and
--     runs vein-api migrate; not a superuser, and no CREATEDB or CREATEROLE;
--   - vein_app: the role vein-api serves as, which row-level security
--     restricts (AC-58); the migrations grant it its privileges by name.
--
-- Run it once, with psql 16 or newer against a PostgreSQL 16 or newer
-- server, as a role with CREATEROLE and CREATEDB, such as a managed
-- server's admin user, connected to any existing database (postgres):
--
--   VEIN_OWNER_PASSWORD=... VEIN_APP_PASSWORD=... \
--     psql "$ADMIN_URL" -v ON_ERROR_STOP=1 [-v owner=vein_owner] [-v database=vein] -f roles.sql
--
-- The passwords come from the environment, never the command line, which
-- other accounts on the machine can read; an empty one is refused. CREATE
-- ROLE carries them in its text, so a server that logs DDL
-- (log_statement = ddl or all) writes them to its log: turn that off for
-- the run, or change both passwords after it with \password, which
-- sends only a hash.
--
-- A role or database that already exists is left as it is, password
-- included: change a password with ALTER ROLE … PASSWORD, or \password in
-- psql. But before it changes anything, the script stops with an error if
-- the owner or vein_app already exists with SUPERUSER, CREATEDB,
-- CREATEROLE, REPLICATION or BYPASSRLS, or without LOGIN, or if the
-- database already exists and the owner does not own it.
\set ON_ERROR_STOP on
\if :{?owner}
\else
  \set owner vein_owner
\endif
\if :{?database}
\else
  \set database vein
\endif
\getenv owner_password VEIN_OWNER_PASSWORD
\getenv app_password VEIN_APP_PASSWORD
\if :{?owner_password}
\else
  DO $$ BEGIN RAISE EXCEPTION 'VEIN_OWNER_PASSWORD is not set'; END $$;
\endif
\if :{?app_password}
\else
  DO $$ BEGIN RAISE EXCEPTION 'VEIN_APP_PASSWORD is not set'; END $$;
\endif
-- An empty password would clear the role's password.
SELECT :'owner_password' = '' AS owner_password_empty, :'app_password' = '' AS app_password_empty \gset
\if :owner_password_empty
  DO $$ BEGIN RAISE EXCEPTION 'VEIN_OWNER_PASSWORD is empty'; END $$;
\endif
\if :app_password_empty
  DO $$ BEGIN RAISE EXCEPTION 'VEIN_APP_PASSWORD is empty'; END $$;
\endif

-- Trust no role or database that already exists until it is checked:
-- either role with an attribute that escapes row-level security or
-- changes the cluster, or a database another role owns, which PUBLIC may
-- still connect to, stops the script here, before it changes anything.
-- psql substitutes no variable inside a DO body, so the checks build the
-- DO that raises the error and run it with \gexec.
SELECT format('DO $vein$ BEGIN RAISE EXCEPTION ''%%'', %L; END $vein$',
              string_agg(format('role %s already exists with %s', rolname,
                                concat_ws(', ', CASE WHEN rolsuper THEN 'SUPERUSER' END,
                                                CASE WHEN rolcreatedb THEN 'CREATEDB' END,
                                                CASE WHEN rolcreaterole THEN 'CREATEROLE' END,
                                                CASE WHEN rolreplication THEN 'REPLICATION' END,
                                                CASE WHEN rolbypassrls THEN 'BYPASSRLS' END,
                                                CASE WHEN NOT rolcanlogin THEN 'NOLOGIN' END)),
                         '; ' ORDER BY rolname)
              || '; correct it with ALTER ROLE, then run roles.sql again')
FROM pg_roles
WHERE rolname IN (:'owner', 'vein_app')
  AND (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls OR NOT rolcanlogin)
HAVING count(*) > 0 \gexec

SELECT format('DO $vein$ BEGIN RAISE EXCEPTION ''%%'', %L; END $vein$',
              format('database %s already exists, owned by %s, not %s; give it to %s with ALTER DATABASE … OWNER TO, or choose another name with -v database=',
                     datname, pg_get_userbyid(datdba), :'owner', :'owner'))
FROM pg_database
WHERE datname = :'database' AND pg_get_userbyid(datdba) <> :'owner' \gexec

SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD %L',
              :'owner', :'owner_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'owner') \gexec

SELECT format('CREATE ROLE vein_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD %L',
              :'app_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'vein_app') \gexec

-- To create a database owned by another role, the admin must be able to
-- SET ROLE to it (PostgreSQL 16). It needs no more: no INHERIT, so the
-- admin's own sessions do not hold the owner's privileges.
SELECT format('GRANT %I TO CURRENT_USER WITH INHERIT FALSE, SET TRUE', :'owner')
WHERE NOT (SELECT rolsuper FROM pg_roles WHERE rolname = current_user) \gexec

-- UTF8 with the C locale, as dev/initdb makes vein_test: the migrations'
-- name checks need UTF8.
SELECT format('CREATE DATABASE %I OWNER %I ENCODING ''UTF8'' LOCALE_PROVIDER libc LOCALE ''C'' TEMPLATE template0',
              :'database', :'owner')
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = :'database') \gexec

-- Only Vein's two roles may connect, and neither may create schemas in
-- it. As the owner, who holds the database's privileges.
SELECT format('SET ROLE %I', :'owner') \gexec
SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', :'database') \gexec
SELECT format('GRANT CONNECT, TEMPORARY ON DATABASE %I TO vein_app', :'database') \gexec
RESET ROLE;
