#!/bin/sh
# Installs the Arrow binary and runs "arrow update". Nothing else.
#   sh install.sh                                   (files from the GitHub release)
#   ARROW_SOURCE=<folder or URL> sh install.sh      (another source, for tests)
# VERSION and the checksums are written by deploy/dist.sh and deploy/publish.sh.
set -eu

VERSION="0.1.2"
DEFAULT_SOURCE="https://github.com/doxanocap/arrow/releases/latest/download"
SHA_ARM64="495fa999dccc61b3d2f3011cd89ddf6bf11b8bd34197275042f0c93def34444f"
SHA_AMD64="a914c11162e4e1c19f9502fd4529f51d6d26dc34288986bfb75d917f2b50273e"

fail() { echo "arrow install: $*" >&2; exit 1; }

[ "$(uname -s)" = Darwin ] || fail "only macOS is supported"
case "$(uname -m)" in
    arm64) arch=arm64; want=$SHA_ARM64 ;;
    x86_64) arch=amd64; want=$SHA_AMD64 ;;
    *) fail "unsupported processor: $(uname -m)" ;;
esac
[ "$VERSION" != dev ] && [ -n "$want" ] || fail "this install.sh is a template; use the one from dist/ or a release"
ARROW_SOURCE=${ARROW_SOURCE:-$DEFAULT_SOURCE}
[ -n "$ARROW_SOURCE" ] || fail "set ARROW_SOURCE to the folder or URL with the release files"
[ -n "${HOME:-}" ] || fail "HOME is not set"

name="arrow_${VERSION}_darwin_${arch}.tar.gz"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

case "$ARROW_SOURCE" in
    http://*|https://*) curl -fsSL "${ARROW_SOURCE%/}/$name" -o "$work/$name" || fail "download failed: $name" ;;
    *) cp "$ARROW_SOURCE/$name" "$work/$name" || fail "file not found: $ARROW_SOURCE/$name" ;;
esac

got=$(shasum -a 256 "$work/$name" | awk '{ print $1 }')
[ "$got" = "$want" ] || fail "sha256 mismatch for $name; nothing was installed"

tar -xzf "$work/$name" -C "$work" arrow
dir="$HOME/.local/bin"
mkdir -p "$dir"
cp "$work/arrow" "$dir/.arrow-install.$$"
chmod 755 "$dir/.arrow-install.$$"
mv -f "$dir/.arrow-install.$$" "$dir/arrow"

case ":$PATH:" in
    *":$dir:"*) ;;
    *) echo "arrow install: add $dir to PATH to run arrow from any folder" >&2 ;;
esac

exec "$dir/arrow" update
