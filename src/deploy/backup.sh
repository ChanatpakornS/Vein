#!/bin/sh
# Dumps Vein's database into VEIN_BACKUP_DIR as one pg_dump custom-format
# file, keeps the newest VEIN_BACKUP_KEEP of them, and hands the new one to
# VEIN_BACKUP_UPLOAD, if set. It prints the new file's path. (Plan 6, Task 3;
# AC-60.) The vein-backup timer runs it every night (systemd/).
#
# Environment:
#   VEIN_MIGRATE_URL    the owner's URL: the owner reads every row, since
#                       row-level security does not restrict it. Keep its
#                       password in the PGPASSFILE file, not in the URL.
#   VEIN_BACKUP_DIR     where the dumps go; default /var/backups/vein
#   VEIN_BACKUP_KEEP    how many dumps to keep there; default 7
#   VEIN_BACKUP_UPLOAD  a program run with the new dump's path, such as one
#                       that copies it to storage in the same region (AC-62)
#   VEIN_PG_BIN         the directory of pg_dump; default: from PATH
set -eu
umask 077

: "${VEIN_MIGRATE_URL:?VEIN_MIGRATE_URL is required}"
dir=${VEIN_BACKUP_DIR:-/var/backups/vein}
keep=${VEIN_BACKUP_KEEP:-7}
case $keep in
'' | *[!0-9]* | 0)
	echo "backup: VEIN_BACKUP_KEEP must be a whole number of at least 1" >&2
	exit 2
	;;
esac
pg_dump=${VEIN_PG_BIN:+$VEIN_PG_BIN/}pg_dump

mkdir -p "$dir"
file=$dir/vein-$(date -u +%Y%m%dT%H%M%SZ).dump
# A dump that fails part way leaves no file that looks whole.
trap 'rm -f "$file.partial"' EXIT
"$pg_dump" --format=custom --no-password --file="$file.partial" --dbname="$VEIN_MIGRATE_URL"
mv "$file.partial" "$file"

# The names sort by time, so all but the newest $keep go.
find "$dir" -maxdepth 1 -name 'vein-????????T??????Z.dump' | sort -r | tail -n "+$((keep + 1))" |
	while read -r old; do rm -f "$old"; done

if [ -n "${VEIN_BACKUP_UPLOAD:-}" ]; then
	"$VEIN_BACKUP_UPLOAD" "$file"
fi
echo "$file"
