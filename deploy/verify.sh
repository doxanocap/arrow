#!/bin/sh
# Pre-release check of the install path. Everything happens in a temporary
# HOME on another port: the binary, ~/.arrow, the skills and the launchd job
# all live under it, so the working stand on 8090 and the real ~/.local/bin
# are never touched. Needs dist/ from deploy/dist.sh.
# Usage: deploy/verify.sh X.Y.Z   (VERIFY_PORT overrides the port, default 8191)
set -eu

version=${1:-}
[ -n "$version" ] || { echo "verify: version required" >&2; exit 2; }
root=$(cd "$(dirname "$0")/.." && pwd -P)
dist="$root/dist"
port=${VERIFY_PORT:-8191}
[ "$port" != 8090 ] || { echo "verify: refusing port 8090, it belongs to the working stand" >&2; exit 2; }
[ -f "$dist/install.sh" ] && [ "$(cat "$dist/latest")" = "$version" ] || { echo "verify: dist/ does not hold version $version; run deploy/dist.sh" >&2; exit 1; }
if curl -fsS --max-time 2 "http://127.0.0.1:$port/api/v1/status" >/dev/null 2>&1; then
    echo "verify: port $port is already in use" >&2; exit 1
fi

tmp=$(mktemp -d)
home="$tmp/home"
mkdir -p "$home/.claude" "$home/.codex"
bin="$home/.local/bin/arrow"
run() { env HOME="$home" ARROW_HOME="$home/.arrow" ARROW_PORT="$port" ARROW_SOURCE="$dist" "$@"; }

cleanup() {
    status=$?
    if [ -x "$bin" ]; then run "$bin" reset --all --yes >/dev/null 2>&1 || true; fi
    rm -rf "$tmp"
    [ "$status" -eq 0 ] || echo "verify: FAILED" >&2
    exit "$status"
}
trap cleanup EXIT

step() { echo "verify: $*"; }

step "install.sh"
run sh "$dist/install.sh"

step "arrow version (server must be ready)"
run "$bin" version
run "$bin" version --json | grep -q "\"$version\""

step "skill installed in both clients"
[ -f "$home/.claude/skills/arrow/SKILL.md" ] && [ -f "$home/.codex/skills/arrow/SKILL.md" ]
cmp -s "$root/docs/SKILL.md" "$home/.claude/skills/arrow/SKILL.md"

step "second arrow update changes nothing"
before=$(shasum -a 256 "$home/.arrow/config.env" | awk '{ print $1 }')
run "$bin" update --yes
after=$(shasum -a 256 "$home/.arrow/config.env" | awk '{ print $1 }')
[ "$before" = "$after" ]
run "$bin" version

step "arrow reset --all"
run "$bin" reset --all --yes
[ ! -e "$home/.arrow" ] && [ ! -e "$bin" ] && [ ! -e "$home/.claude/skills/arrow" ]

echo "verify: ok for v$version"
