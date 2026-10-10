#!/bin/sh
# Installs the release this script is in on the server, migrates the
# database and restarts vein-api. Run as root from the unpacked release:
#
#   tar -xzf vein-<version>-linux-<arch>.tar.gz
#   sudo vein-<version>-linux-<arch>/deploy/install.sh
#
# The first run creates the users vein, which serves, and vein-owner, which
# migrates and backs up, and copies the configuration templates to
# /etc/vein; fill them in (README, "Install") and run it again. It refuses
# to go on while an env file still holds a <...> placeholder, or while a
# password file they name is missing, not its user's or readable by
# others. A release of the same version already installed is replaced
# only once the new one is in place; run from an installed release, such
# as /opt/vein/releases/<previous>/deploy/install.sh to roll back, it
# installs that release where it is. A failed migrate points
# /opt/vein/current back at the release it pointed at before. (Plan 6,
# Task 5.)
set -eu
# The release, its units and /opt/vein must be readable by vein whatever
# root's umask is; the env files are made root's, mode 0600, below.
umask 022

release=$(cd "$(dirname "$0")/.." && pwd -P)
version=$(cat "$release/VERSION")
case $version in
'' | */* | .*)
	echo "install: bad VERSION in $release" >&2
	exit 1
	;;
esac

for user in vein vein-owner; do
	if ! id "$user" > /dev/null 2>&1; then
		useradd --system --user-group --home-dir /nonexistent --shell /usr/sbin/nologin "$user"
	fi
done
install -d -m 0755 -o root -g root /opt/vein /opt/vein/releases
# Readable by all, so each user reaches its own password file, which
# only it reads; the env files are root's.
install -d -m 0755 -o root -g root /etc/vein
install -d -m 0700 -o vein-owner -g vein-owner /var/backups/vein

missing=
for f in vein.env owner.env; do
	if [ ! -e "/etc/vein/$f" ]; then
		install -m 0600 -o root -g root "$release/deploy/$f.example" "/etc/vein/$f"
		missing="$missing /etc/vein/$f"
	fi
	# A file written by hand keeps the owner and mode it was given.
	chown root:root "/etc/vein/$f"
	chmod 0600 "/etc/vein/$f"
done
if [ -n "$missing" ]; then
	echo "install: fill in$missing and the password files they name, then run install.sh again" >&2
	exit 1
fi

# Nothing below moves /opt/vein/current until the settings are complete.
unfilled=
for f in vein.env owner.env; do
	if grep -v '^[[:space:]]*#' "/etc/vein/$f" | grep -q '<[^>]*>'; then
		unfilled="$unfilled /etc/vein/$f"
	fi
done
if [ -n "$unfilled" ]; then
	echo "install: replace every <...> in$unfilled, then run install.sh again" >&2
	exit 1
fi

# check_pgpass env user: the password file env names must be user's and
# readable by no one else. libpq skips, without a word, a file others may
# read, and user cannot read one it does not own.
check_pgpass() {
	pgpass=$(sed -n 's/^PGPASSFILE=//p' "$1" | tail -n 1)
	if [ -z "$pgpass" ]; then
		echo "install: $1 sets no PGPASSFILE" >&2
		return 1
	fi
	if [ ! -f "$pgpass" ]; then
		echo "install: $pgpass, which $1 names, is missing" >&2
		return 1
	fi
	got=$(stat -L -c '%U %a' "$pgpass")
	case $got in
	"$2 600" | "$2 400") ;;
	*)
		echo "install: $pgpass is owned by ${got% *}, mode 0${got#* }; want $2, mode 0600" >&2
		return 1
		;;
	esac
}
ready=yes
check_pgpass /etc/vein/vein.env vein || ready=
check_pgpass /etc/vein/owner.env vein-owner || ready=
if [ -z "$ready" ]; then
	echo "install: fix the password files above, then run install.sh again" >&2
	exit 1
fi

# The live release is moved aside, not deleted, until migrate succeeds;
# a release run from where it is installed is not copied at all.
target=$(cd /opt/vein/releases && pwd -P)/$version
aside=
if [ "$release" != "$target" ]; then
	rm -rf "$target.new" "$target.old"
	cp -R "$release" "$target.new"
	chown -R root:root "$target.new"
	chmod -R u+rwX,go+rX,go-w "$target.new"
	if [ -e "$target" ]; then
		mv "$target" "$target.old"
		aside=$target.old
	fi
	mv "$target.new" "$target"
fi

for unit in "$target"/deploy/systemd/*; do
	install -m 0644 "$unit" /etc/systemd/system/
done
systemctl daemon-reload

# point release: /opt/vein/current points at release, in one step.
point() {
	ln -sfn "$1" /opt/vein/current.new
	mv -T /opt/vein/current.new /opt/vein/current
}
previous=$(readlink /opt/vein/current || true)
point "$target"
if ! systemctl start vein-migrate.service; then
	# Else the next restart or boot would run this release on a schema
	# it did not migrate.
	if [ -n "$aside" ]; then
		rm -rf "$target"
		mv "$aside" "$target"
	fi
	if [ -n "$previous" ]; then
		point "$previous"
	else
		rm -f /opt/vein/current
	fi
	echo "install: migrate failed (journalctl -u vein-migrate); /opt/vein/current is back on ${previous:-nothing}" >&2
	exit 1
fi
if [ -n "$aside" ]; then
	rm -rf "$aside"
fi
systemctl enable --now vein-backup.timer
systemctl enable vein-api.service
systemctl restart vein-api.service
# A vein-api that fails at start is back to "activating" within seconds.
sleep 3
if ! systemctl is-active --quiet vein-api.service; then
	echo "install: vein-api $version is not running; see journalctl -u vein-api. The previous release was ${previous:-none}" >&2
	exit 1
fi
echo "install: vein-api $version is running; the previous release was ${previous:-none}"
