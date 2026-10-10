#!/bin/sh
# Installs the release this script is in on the server, migrates the
# database and restarts vein-api. Run as root from the unpacked release:
#
#   tar -xzf vein-<version>-linux-<arch>.tar.gz
#   sudo vein-<version>-linux-<arch>/deploy/install.sh
#
# The first run creates the users vein, which serves, and vein-owner, which
# migrates and backs up, and copies the configuration templates to
# /etc/vein; fill them in (README, "Install") and run it again. A release
# already installed is replaced. (Plan 6, Task 5.)
set -eu

release=$(cd "$(dirname "$0")/.." && pwd)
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
install -d -m 0755 /opt/vein/releases
# Readable by all, so each user reaches its own password file, which
# only it reads; the env files are root's.
install -d -m 0755 -o root -g root /etc/vein
install -d -m 0700 -o vein-owner -g vein-owner /var/backups/vein

target=/opt/vein/releases/$version
rm -rf "$target.new"
cp -R "$release" "$target.new"
chown -R root:root "$target.new"
rm -rf "$target"
mv "$target.new" "$target"

for unit in "$release"/deploy/systemd/*; do
	install -m 0644 "$unit" /etc/systemd/system/
done
systemctl daemon-reload

missing=
for f in vein.env owner.env; do
	if [ ! -e "/etc/vein/$f" ]; then
		install -m 0600 -o root -g root "$release/deploy/$f.example" "/etc/vein/$f"
		missing="$missing /etc/vein/$f"
	fi
done
if [ -n "$missing" ]; then
	echo "install: fill in$missing and the password files they name, then run install.sh again" >&2
	exit 1
fi

previous=$(readlink /opt/vein/current || true)
ln -sfn "$target" /opt/vein/current.new
mv -T /opt/vein/current.new /opt/vein/current
if ! systemctl start vein-migrate.service; then
	echo "install: migrate failed; /opt/vein/current is $target, and the previous release was ${previous:-none}" >&2
	exit 1
fi
systemctl enable --now vein-backup.timer
systemctl enable vein-api.service
systemctl restart vein-api.service
echo "install: vein-api $version is running; the previous release was ${previous:-none}"
