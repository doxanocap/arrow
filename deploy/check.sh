#!/bin/sh
# First gate of make release. Reads and tests only; changes nothing.
# Usage: deploy/check.sh X.Y.Z
set -eu

version=${1:-}
case "$version" in
    [0-9]*.[0-9]*.[0-9]*) ;;
    *) echo "check: version must look like 1.2.3, got '$version'" >&2; exit 2 ;;
esac

root=$(cd "$(dirname "$0")/.." && pwd -P)
cd "$root"
fail() { echo "check: $*" >&2; exit 1; }

[ "$(git rev-parse --abbrev-ref HEAD)" = main ] || fail "release runs from the main branch"
[ -z "$(git status --porcelain --untracked-files=all)" ] || fail "the working tree is not clean; commit or stash first"
git rev-parse -q --verify "refs/tags/v$version" >/dev/null && fail "tag v$version already exists"
git rev-parse -q --verify "refs/heads/release/v$version" >/dev/null && fail "branch release/v$version already exists"

# The version lives in the tag and in the filled copy of deploy/install.sh on the release branch.
# On main the template keeps VERSION="dev" and no file pins a release download address.
grep -q '^VERSION="dev"$' deploy/install.sh || fail 'deploy/install.sh on main must keep VERSION="dev"'
pinned=$(git ls-files -z | xargs -0 grep -InE 'releases/download/v[0-9]' 2>/dev/null | grep -v '^deploy/check.sh:' || true)
[ -z "$pinned" ] || { printf '%s\n' "$pinned" >&2; fail "a file pins a release version; use releases/latest/download"; }

cmp -s docs/SKILL.md server/internal/domain/cli/install/skill/SKILL.md || fail "server/internal/domain/cli/install/skill/SKILL.md differs from docs/SKILL.md; run make build"

# Tracked files only; this script and the placeholder path /Users/me/ (swagger examples) are excluded.
leaks=$(git ls-files -z | xargs -0 grep -InE \
    -e '/Users/[A-Za-z0-9._-]+' \
    -e '[0-9]{8,10}:[A-Za-z0-9_-]{35}' \
    -e '(TOKEN|SECRET|PASSWORD)=[0-9A-Za-z]{24,}' 2>/dev/null | grep -v '^deploy/check.sh:' | grep -v '/Users/me/' || true)
[ -z "$leaks" ] || { printf '%s\n' "$leaks" | sed 's/=.*/=.../' >&2; fail "personal paths or tokens in tracked files (values hidden above)"; }

(cd server && go vet ./...)
make test

echo "check: ok for v$version"
