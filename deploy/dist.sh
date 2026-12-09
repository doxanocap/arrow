#!/bin/sh
# Builds the release files in dist/: one archive per macOS architecture,
# checksums.txt, latest and a ready install.sh. It needs Go and no git, and it
# changes nothing outside dist/ except the embedded copy of docs/SKILL.md.
# Usage: deploy/dist.sh X.Y.Z
set -eu

version=${1:-}
case "$version" in
    [0-9]*.[0-9]*.[0-9]*) ;;
    *) echo "dist: version must look like 1.2.3, got '$version'" >&2; exit 2 ;;
esac

root=$(cd "$(dirname "$0")/.." && pwd -P)
dist="$root/dist"
pkg=github.com/doxanocap/arrow/server/internal/domain/cli/home
built=$(date -u +%Y-%m-%dT%H:%M:%SZ)
commit=$(git -C "$root" rev-parse --short=12 HEAD 2>/dev/null || true)
# Release files are served from the latest GitHub release of origin; without a
# github.com origin the default stays empty and ARROW_SOURCE must be set.
source=""
remote=$(git -C "$root" remote get-url origin 2>/dev/null || true)
case "$remote" in
    git@github.com:*) slug=${remote#git@github.com:} ;;
    https://github.com/*) slug=${remote#https://github.com/} ;;
    *) slug="" ;;
esac
if [ -n "$slug" ]; then source="https://github.com/${slug%.git}/releases/latest/download"; fi

cp "$root/docs/SKILL.md" "$root/server/internal/domain/cli/install/skill/SKILL.md"
rm -rf "$dist"
mkdir -p "$dist"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for arch in arm64 amd64; do
    mkdir "$work/$arch"
    (
        cd "$root/server"
        CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath \
            -ldflags "-s -w -X '$pkg.ClientVersion=$version' -X '$pkg.ClientCommit=$commit' -X '$pkg.ClientBuilt=$built' -X '$pkg.ClientSource=$source'" \
            -o "$work/$arch/arrow" ./cmd/cli
    )
    chmod 755 "$work/$arch/arrow"
    tar -czf "$dist/arrow_${version}_darwin_${arch}.tar.gz" -C "$work/$arch" arrow
done

(cd "$dist" && shasum -a 256 arrow_"${version}"_darwin_*.tar.gz > checksums.txt)
printf '%s\n' "$version" > "$dist/latest"

sum() { awk -v f="arrow_${version}_darwin_$1.tar.gz" '$2 == f { print $1 }' "$dist/checksums.txt"; }
arm64=$(sum arm64)
amd64=$(sum amd64)
[ -n "$arm64" ] && [ -n "$amd64" ] || { echo "dist: checksums.txt is incomplete" >&2; exit 1; }
sed -e "s/^VERSION=.*/VERSION=\"$version\"/" \
    -e "s#^DEFAULT_SOURCE=.*#DEFAULT_SOURCE=\"$source\"#" \
    -e "s/^SHA_ARM64=.*/SHA_ARM64=\"$arm64\"/" \
    -e "s/^SHA_AMD64=.*/SHA_AMD64=\"$amd64\"/" \
    "$root/deploy/install.sh" > "$dist/install.sh"
chmod 755 "$dist/install.sh"

echo "dist: $version built in $dist"
ls -1 "$dist"
