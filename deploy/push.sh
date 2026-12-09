#!/bin/sh
# Last step of make release: shows what will leave this machine, asks, pushes
# exactly the release branch and its tag, then creates the GitHub release with
# the files from dist/. Other branches are not touched.
# Usage: deploy/push.sh X.Y.Z   (YES=1 skips the question)
set -eu

version=${1:-}
[ -n "$version" ] || { echo "push: version required" >&2; exit 2; }
root=$(cd "$(dirname "$0")/.." && pwd -P)
cd "$root"
branch="release/v$version"
tag="v$version"
dist="$root/dist"

git rev-parse -q --verify "refs/heads/$branch" >/dev/null || { echo "push: branch $branch does not exist" >&2; exit 1; }
git rev-parse -q --verify "refs/tags/$tag" >/dev/null || { echo "push: tag $tag does not exist" >&2; exit 1; }
[ "$(cat "$dist/latest" 2>/dev/null)" = "$version" ] || { echo "push: dist/ does not hold version $version" >&2; exit 1; }
command -v gh >/dev/null || { echo "push: gh is required to create the release; nothing was pushed" >&2; exit 1; }
gh auth status >/dev/null 2>&1 || { echo "push: gh is not logged in; nothing was pushed" >&2; exit 1; }

files="$dist/arrow_${version}_darwin_arm64.tar.gz $dist/arrow_${version}_darwin_amd64.tar.gz $dist/checksums.txt $dist/latest $dist/install.sh"
for f in $files; do [ -f "$f" ] || { echo "push: missing $f" >&2; exit 1; }; done

echo "push: will run:"
echo "  git push origin $branch $tag"
echo "  gh release create $tag  (assets: archives, checksums.txt, latest, install.sh)"
echo "push: remote: $(git remote get-url origin | sed 's#//[^@/]*@#//#')"
git log --oneline -n 3 "$branch"

if [ "${YES:-}" != 1 ]; then
    printf 'Push and publish now? Type yes to continue: '
    read -r answer < /dev/tty
    [ "$answer" = yes ] || { echo "push: stopped; the branch and the tag stay local"; exit 1; }
fi

git push origin "$branch" "$tag"
# shellcheck disable=SC2086
gh release create "$tag" $files --verify-tag --title "Arrow $tag" --generate-notes \
    || { echo "push: the tag is pushed but the release failed; rerun: gh release create $tag <files from dist/>" >&2; exit 1; }
echo "push: released $tag"
