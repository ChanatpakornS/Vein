#!/bin/sh
# Restores a dump that backup.sh made into an empty database, such as one
# that sql/roles.sql made with -v database=vein_restore. (Plan 6, Task 3;
# AC-60.) Run vein-api migrate on it afterwards, in case the dump is older
# than the release.
#
# Usage: restore.sh DUMP
#
# Environment:
#   VEIN_RESTORE_URL  the URL of the empty database, as the role that owned
#                     the dumped one: the dump sets that role's default
#                     privileges and grants vein_app its own. Keep the
#                     password in the PGPASSFILE file, not in the URL.
#   VEIN_PG_BIN       the directory of psql and pg_restore; default: PATH
set -eu

if [ $# -ne 1 ]; then
	echo "usage: restore.sh DUMP" >&2
	exit 2
fi
: "${VEIN_RESTORE_URL:?VEIN_RESTORE_URL is required}"
psql=${VEIN_PG_BIN:+$VEIN_PG_BIN/}psql
pg_restore=${VEIN_PG_BIN:+$VEIN_PG_BIN/}pg_restore

# A restore never merges into a database that holds anything: no relation,
# function, type or extension outside the system schemas, and no schema but
# those and public. (An empty public is what CREATE DATABASE makes.)
objects=$("$psql" -X -At --no-password --dbname="$VEIN_RESTORE_URL" -c "
	WITH sys AS (SELECT oid FROM pg_namespace
		WHERE nspname IN ('pg_catalog', 'information_schema') OR nspname LIKE 'pg\_toast%' OR nspname LIKE 'pg\_temp\_%')
	SELECT (SELECT count(*) FROM pg_class WHERE relnamespace NOT IN (SELECT oid FROM sys))
	     + (SELECT count(*) FROM pg_proc WHERE pronamespace NOT IN (SELECT oid FROM sys))
	     + (SELECT count(*) FROM pg_type WHERE typnamespace NOT IN (SELECT oid FROM sys))
	     + (SELECT count(*) FROM pg_extension WHERE extname <> 'plpgsql')
	     + (SELECT count(*) FROM pg_namespace WHERE oid NOT IN (SELECT oid FROM sys) AND nspname <> 'public')")
if [ "$objects" != 0 ]; then
	echo "restore: the database is not empty; restore into a new one" >&2
	exit 1
fi
"$pg_restore" --exit-on-error --single-transaction --no-password --dbname="$VEIN_RESTORE_URL" -- "$1"
