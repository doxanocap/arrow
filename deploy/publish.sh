#!/bin/sh
# Creates the local release branch with the filled install.sh and the tag.
# Nothing leaves this machine: deploy/push.sh does that, after a question.
# Usage: deploy/publish.sh X.Y.Z   (needs dist/ from deploy/dist.sh)
set -eu

version=${1:-}
[ -n "$version" ] || { echo "publish: version required" >&2; exit 2; }
root=$(cd "$(dirname "$0")/.." && pwd -P)
cd "$root"

[ -f dist/install.sh ] && [ "$(cat dist/latest)" = "$version" ] || { echo "publish: dist/ does not hold version $version" >&2; exit 1; }

# The install address is install.sh of the latest GitHub release of origin.
remote=$(git remote get-url origin)
case "$remote" in
    git@github.com:*) slug=${remote#git@github.com:} ;;
    https://github.com/*) slug=${remote#https://github.com/} ;;
    *) echo "publish: origin is not a github.com repository: cannot build the install address" >&2; exit 1 ;;
esac
slug=${slug%.git}
url="https://github.com/$slug/releases/latest/download/install.sh"

git checkout -b "release/v$version"
cp dist/install.sh deploy/install.sh
# The placeholder "URL/deploy/install.sh" in the first release, the same address afterwards.
for doc in INSTALL.md README.md; do
    sed -E "s#(URL/deploy/install\.sh|https://github\.com/[A-Za-z0-9._/-]+/releases/latest/download/install\.sh)#$url#g" "$doc" > "$doc.tmp"
    mv "$doc.tmp" "$doc"
done
git add deploy/install.sh INSTALL.md README.md
git commit -m "Release v$version"
git tag -a "v$version" -m "Arrow v$version"

echo "publish: branch release/v$version and tag v$version created locally"
