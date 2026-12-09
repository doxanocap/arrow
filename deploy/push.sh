#!/bin/sh
# Last step of make release: shows what will leave this machine, asks, pushes
# exactly the release branch and its tag. Other branches are not touched.
# Usage: deploy/push.sh X.Y.Z   (YES=1 skips the question)
set -eu

version=${1:-}
[ -n "$version" ] || { echo "push: version required" >&2; exit 2; }
root=$(cd "$(dirname "$0")/.." && pwd -P)
cd "$root"
branch="release/v$version"
tag="v$version"

git rev-parse -q --verify "refs/heads/$branch" >/dev/null || { echo "push: branch $branch does not exist" >&2; exit 1; }
git rev-parse -q --verify "refs/tags/$tag" >/dev/null || { echo "push: tag $tag does not exist" >&2; exit 1; }

echo "push: will run: git push origin $branch $tag"
echo "push: remote: $(git remote get-url origin | sed 's#//[^@/]*@#//#')"
git log --oneline -n 3 "$branch"

if [ "${YES:-}" != 1 ]; then
    printf 'Push now? Type yes to continue: '
    read -r answer < /dev/tty
    [ "$answer" = yes ] || { echo "push: stopped; the branch and the tag stay local"; exit 1; }
fi

git push origin "$branch" "$tag"
