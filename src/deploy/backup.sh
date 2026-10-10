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
#   VEIN_PG_BIN         the directory of pg_dump and pg_restore; default:
#                       from PATH
set -eu
umask 077

: "${VEIN_MIGRATE_URL:?VEIN_MIGRATE_URL is required}"
dir=${VEIN_BACKUP_DIR:-/var/backups/vein}
keep=${VEIN_BACKUP_KEEP:-7}
# A leading zero would let 00 through as 0 and make 08 an octal error.
case $keep in
'' | *[!0-9]* | 0*)
	echo "backup: VEIN_BACKUP_KEEP must be a whole number of at least 1, with no leading zero" >&2
	exit 2
	;;
esac
pg_dump=${VEIN_PG_BIN:+$VEIN_PG_BIN/}pg_dump
pg_restore=${VEIN_PG_BIN:+$VEIN_PG_BIN/}pg_restore

mkdir -p "$dir"
file=$dir/vein-$(date -u +%Y%m%dT%H%M%SZ).dump
# A dump that fails or is stopped part way leaves no file that looks whole.
# The signal traps exit, so the EXIT trap runs for them too.
trap 'rm -f "$file.partial"' EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
# A run killed outright (SIGKILL) leaves its .partial; sweep any that are left.
rm -f -- "$dir"/vein-*.dump.partial
"$pg_dump" --format=custom --no-password --file="$file.partial" --dbname="$VEIN_MIGRATE_URL"
# Only a dump pg_restore can read counts toward the $keep kept, and it is on
# disk before it gets its final name.
if ! "$pg_restore" --list -- "$file.partial" >/dev/null; then
	echo "backup: pg_restore cannot read the new dump; it is not kept" >&2
	exit 1
fi
sync
mv -- "$file.partial" "$file"

# The names sort by time, and a glob lists them sorted, so all but the
# newest $keep go. No pipeline, so a failure to remove one stops the run.
set -- "$dir"/vein-????????T??????Z.dump
excess=$(($# - keep))
for old; do
	[ "$excess" -gt 0 ] || break
	rm -f -- "$old"
	excess=$((excess - 1))
done

if [ -n "${VEIN_BACKUP_UPLOAD:-}" ]; then
	"$VEIN_BACKUP_UPLOAD" "$file" || {
		status=$?
		echo "backup: VEIN_BACKUP_UPLOAD failed (exit $status); the dump is kept at $file" >&2
		exit "$status"
	}
fi
echo "$file"
