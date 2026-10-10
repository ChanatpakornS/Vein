#!/bin/sh
# Copies one dump to the pilot's dump bucket, in ap-southeast-7 only
# (AC-62): set VEIN_BACKUP_UPLOAD to this script, and VEIN_BACKUP_BUCKET to
# the stack's DumpBucket output, in /etc/vein/owner.env. The server's role
# may put objects there and nothing else; the bucket expires them. (Plan 6,
# Task 7.)
#
# Usage: upload-backup.sh DUMP
set -eu
if [ $# -ne 1 ]; then
	echo "usage: upload-backup.sh DUMP" >&2
	exit 2
fi
: "${VEIN_BACKUP_BUCKET:?VEIN_BACKUP_BUCKET is required}"
aws s3 cp --region ap-southeast-7 --only-show-errors "$1" "s3://$VEIN_BACKUP_BUCKET/$(basename "$1")"
