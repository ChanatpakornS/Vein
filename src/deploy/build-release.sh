#!/bin/sh
# Builds a release of Vein for a Linux server: the app's static export, the
# vein-api binary for GOARCH, and this directory's scripts and units, in
# dist/vein-<version>-linux-<arch>.tar.gz with its SHA-256 beside it. The
# version is git describe's. (Plan 6, Task 5.)
#
# Usage: src/deploy/build-release.sh amd64|arm64
# Needs: Go, Node 22 with pnpm (corepack enable), git.
set -eu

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
rm -rf "$stage" "$stage.tar.gz" "$stage.tar.gz.sha256"
mkdir -p "$stage/bin" "$stage/deploy"

(cd "$root/src/web" && pnpm install --frozen-lockfile && pnpm build)
cp -R "$root/src/web/out" "$stage/web"

(cd "$root/src/server" && CGO_ENABLED=0 GOOS=linux GOARCH=$arch \
	go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$stage/bin/vein-api" ./cmd/vein-api)

cp "$root/src/deploy/backup.sh" "$root/src/deploy/restore.sh" "$root/src/deploy/install.sh" \
	"$root/src/deploy/vein.env.example" "$root/src/deploy/owner.env.example" "$root/src/deploy/README.md" "$stage/deploy/"
cp -R "$root/src/deploy/sql" "$root/src/deploy/systemd" "$stage/deploy/"
echo "$version" > "$stage/VERSION"

tar -C "$root/dist" -czf "$stage.tar.gz" "$name"
(cd "$root/dist" && sha256sum "$name.tar.gz" > "$name.tar.gz.sha256")
rm -rf "$stage"
echo "$stage.tar.gz"
