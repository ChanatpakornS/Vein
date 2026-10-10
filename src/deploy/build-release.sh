#!/bin/sh
# Builds a release of Vein for a Linux server: the app's static export, the
# vein-api binary for GOARCH, and this directory's scripts, units and
# Bangkok hosting (aws/), in dist/vein-<version>-linux-<arch>.tar.gz with its
# SHA-256 beside it. The version is git describe's. (Plan 6, Tasks 5, 7 and 8.)
#
# Usage: src/deploy/build-release.sh amd64|arm64
# Needs: Go, Node 22 with pnpm (corepack enable), git, and sha256sum or,
# as on stock macOS, shasum.
set -eu
# The archive's files must be readable by vein on the server whatever the
# maintainer's umask is.
umask 022

case ${1:-} in
amd64 | arm64) arch=$1 ;;
*)
	echo "usage: build-release.sh amd64|arm64" >&2
	exit 2
	;;
esac
root=$(cd "$(dirname "$0")/../.." && pwd)
version=$(git -C "$root" describe --tags --always --dirty)
name=vein-$version-linux-$arch
stage=$root/dist/$name
# Both write sha256sum's line, "<sum>  <file>", which sha256sum -c reads.
if command -v sha256sum > /dev/null 2>&1; then
	sha256='sha256sum'
elif command -v shasum > /dev/null 2>&1; then
	sha256='shasum -a 256'
else
	echo "build-release: neither sha256sum nor shasum is installed" >&2
	exit 1
fi
rm -rf "$stage" "$stage.tar.gz" "$stage.tar.gz.sha256"
# The stage never outlives the script, nor does a part-built archive. The
# signal traps exit, so the EXIT trap runs for them too.
built=
trap 'rm -rf "$stage"; [ -n "$built" ] || rm -f "$stage.tar.gz" "$stage.tar.gz.sha256"' EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
mkdir -p "$stage/bin" "$stage/deploy"

(cd "$root/src/web" && pnpm install --frozen-lockfile && pnpm build)
cp -R "$root/src/web/out" "$stage/web"

(cd "$root/src/server" && CGO_ENABLED=0 GOOS=linux GOARCH=$arch \
	go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$stage/bin/vein-api" ./cmd/vein-api)

cp "$root/src/deploy/backup.sh" "$root/src/deploy/restore.sh" "$root/src/deploy/install.sh" \
	"$root/src/deploy/vein.env.example" "$root/src/deploy/owner.env.example" "$root/src/deploy/README.md" "$stage/deploy/"
cp -R "$root/src/deploy/sql" "$root/src/deploy/systemd" "$stage/deploy/"
# Of aws/, the server needs the Bangkok stack's files only. The monitor
# (monitor.json, deploy-monitor.sh, availability.sh) runs from an
# operator's machine with the repository, never on the server.
mkdir -p "$stage/deploy/aws"
cp "$root/src/deploy/aws/pilot.json" "$root/src/deploy/aws/deploy-stack.sh" "$root/src/deploy/aws/upload-backup.sh" \
	"$stage/deploy/aws/"
# Readable by all, and the programs executable, whatever git checked out.
chmod -R u+rwX,go+rX,go-w "$stage"
chmod 0755 "$stage/bin/vein-api" "$stage/deploy/backup.sh" "$stage/deploy/restore.sh" "$stage/deploy/install.sh" \
	"$stage/deploy/aws/deploy-stack.sh" "$stage/deploy/aws/upload-backup.sh"
echo "$version" > "$stage/VERSION"

# COPYFILE_DISABLE keeps macOS's tar from adding ._ resource-fork files.
COPYFILE_DISABLE=1 tar -C "$root/dist" -czf "$stage.tar.gz" "$name"
(cd "$root/dist" && $sha256 "$name.tar.gz" > "$name.tar.gz.sha256")
built=yes
echo "$stage.tar.gz"
