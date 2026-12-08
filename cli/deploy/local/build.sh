#!/bin/bash
set -euo pipefail
source "$(dirname "$0")/stand.sh"
load_config
# Build tools do not receive application credentials.
source_info=$(source_version)
ident=$(release_id)
stamp=$(date -u +%Y-%m-%dT%H:%M:%SZ)
revision=$(printf '%s' "$source_info" | jq -r .git_revision)
release=$NEXT_RELEASE
if [[ -d "$release" ]]; then rm -rf "$release"; fi
mkdir -p "$release/bin"
runtime_config "$release" "$CODEX_BINARY" "$ident"
# Credentials stay in the private build input; compiler arguments contain paths only.
jq -r '"package app\n\nvar installedConnection = " + ({HOST,PORT} | tojson | @json) + "\n"' "$release/runtime.json" | atomic "$release/connection.go"
jq -n --arg src "$ROOT/cli/internal/app/connection.go" --arg dst "$release/connection.go" '{Replace:{($src):$dst}}' | atomic "$release/overlay.json"
for key in "${CONFIG_KEYS[@]}"; do unset "$key"; done
for key in $(compgen -v ARROW_); do unset "$key"; done
trap 'rc=$?; if (( rc != 0 )); then printf "Build failed; details: %s/build.log\n" "$release" >&2; fi; exit "$rc"' EXIT
printf 'Building: %s\n' "$ident" >&2
{
    make -C "$ROOT/server" build OUTPUT="$release/bin/engine" VERSION="$ident" COMMIT="$revision" BUILD_DATE="$stamp"
    make -C "$ROOT/cli" build OUTPUT="$release/bin/arrow" VERSION="$ident" OVERLAY="$release/overlay.json"
} > "$release/build.log" 2>&1
artifacts=$(jq -n --arg engine "$release/bin/engine" --arg engine_sha "$(sha "$release/bin/engine")" --arg cli "$release/bin/arrow" --arg cli_sha "$(sha "$release/bin/arrow")" \
    '[{path:$engine,sha256:$engine_sha},{path:$cli,sha256:$cli_sha}]')
tools=$(jq -n --arg go "$(go version)" '{go:$go}')
after=$(source_version)
[[ $(printf '%s' "$source_info" | jq -r .input_sha256) == "$(printf '%s' "$after" | jq -r .input_sha256)" ]] || { fail "Build inputs changed; previous version retained. See $release/build.log"; exit 1; }
jq -n --argjson source "$source_info" --arg environment "$PROFILE" --arg date "$stamp" --argjson artifacts "$artifacts" --argjson tools "$tools" \
    '{source:$source,environment:$environment,kind:"native",api_probe:"agents",built_at:$date,artifacts:$artifacts,tools:$tools}' | atomic "$release/manifest.json"
printf '%s\n' "$release"
