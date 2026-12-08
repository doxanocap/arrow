#!/bin/bash
# Shared shell operations. Config is parsed as data, never sourced or evaluated.
set -euo pipefail
umask 077
export LC_ALL=C
SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)
ROOT=$(cd "$SCRIPT_DIR/../../.." && pwd -P)
DEPLOY="$ROOT/cli/deploy"
PROFILE=${DEPLOY_ENV:-dev}
[[ "$PROFILE" == dev ]] || { echo 'Arrow deploy manages only local dev; remote/prod deployment is not supported' >&2; exit 1; }
state_root="$DEPLOY/.local"
# Keep old launchd jobs addressable until their immutable release is replaced.
STATE=${DEPLOY_STATE:-${ARROW_DEPLOY_STATE:-"$state_root"}}
case "$STATE" in "$DEPLOY/.local"|"$DEPLOY/.local/"*|"$ROOT/deploy/.local"|"$ROOT/deploy/.local/"*) ;; *) echo 'State must be inside cli/deploy/.local' >&2; exit 1;; esac
mkdir -p "$STATE"
STATE=$(cd "$STATE" && pwd -P)
case "$STATE" in "$DEPLOY/.local"|"$DEPLOY/.local/"*) ;; *) exit 1;; esac
chmod 700 "$STATE"
LABEL="local.arrow.$(printf '%s' "$STATE" | shasum -a 256 | cut -c1-16)"
# Existing jobs retain their label across the directory move. Ownership is
# checked against the canonical plist path in job(), before stopping anything.
if [[ -f "$STATE/launchd/engine.plist" ]]; then
    existing_label=$(plutil -extract Label raw -o - "$STATE/launchd/engine.plist")
    [[ "$existing_label" =~ ^local\.arrow\.[a-f0-9]{16}\.engine$ ]] || { echo 'Unexpected launchd label' >&2; exit 1; }
    LABEL=${existing_label%.engine}
fi
DOMAIN="gui/$(id -u)"
export DEPLOY_STATE="$STATE" DEPLOY_ENV="$PROFILE"
CURRENT_RELEASE="$STATE/releases/current"
NEXT_RELEASE="$STATE/releases/next"
PREVIOUS_RELEASE="$STATE/releases/previous"
DB_PATH="$STATE/data/arrow.db"
TELEGRAM_CONFIG_KEYS=(TELEGRAM_HOST TELEGRAM_TOKEN TELEGRAM_REQUEST_TIMEOUT TELEGRAM_POLL_TIMEOUT TELEGRAM_OWNER_ID TELEGRAM_MASTER)
CONFIG_KEYS=(ENVIRONMENT HOST PORT SQLITE_PATH TOKEN CODEX_BINARY CODEX_REQUEST_TIMEOUT CLAUDE_BINARY CLAUDE_SESSIONS_DIR TIMEOUT_CHECK_INTERVAL TEMPLATES_PATH "${TELEGRAM_CONFIG_KEYS[@]}" URL ADMIN_TOKEN HTTP_TIMEOUT ENV_FILE TEST_CODEX_CALLS TEST_CODEX_UNKNOWN REAL_CODEX CODEX_SOCKET)

fail() { printf 'Arrow stand: %s\n' "$*" >&2; return 1; }
require_tools() {
    local tool
    for tool in jq curl launchctl plutil shasum rsync nc openssl; do
        command -v "$tool" >/dev/null || { fail "Installed tool not found: $tool"; return 1; }
    done
}
atomic() {
    local target=$1 tmp="$1.tmp.$$"
    mkdir -p "$(dirname "$target")"
    cat > "$tmp"
    chmod 600 "$tmp"
    mv -f "$tmp" "$target"
}
load_config() {
    local key value codex_override=${CODEX_BINARY-} codex_override_set=${CODEX_BINARY+x}
    if [[ ! -f "$STATE/config.env" ]]; then
        local token port
        token=$(openssl rand -hex 32)
        port=8090
        sed -e "s/^ENVIRONMENT=dev$/ENVIRONMENT=$PROFILE/" -e "s/^PORT=8090$/PORT=$port/" \
            -e "s/^TOKEN=$/TOKEN=$token/" \
            "$DEPLOY/.env.example" | atomic "$STATE/config.env"
    fi
    [[ $(stat -f '%Lp' "$STATE/config.env") == 600 ]] || { fail 'config.env must have mode 0600'; return 1; }
    if ! grep -q '^TEMPLATES_PATH=' "$STATE/config.env"; then
        { cat "$STATE/config.env"; printf '\nTEMPLATES_PATH=templates.yaml\n'; } | atomic "$STATE/config.env"
    fi
    while IFS='=' read -r key value || [[ -n "$key" ]]; do
        case "$key" in ''|'#'*) continue;;
            DB_FILENAME) continue;; # Legacy config; the previous database path is read from its release.
            TELEGRAM_CHAT_ID) continue;; # Legacy config; direct messages use TELEGRAM_OWNER_ID.
            ADMIN_TOKEN) export "TOKEN=$value";;
            ENVIRONMENT|HOST|PORT|TOKEN|CODEX_BINARY|CODEX_REQUEST_TIMEOUT|CLAUDE_BINARY|CLAUDE_SESSIONS_DIR|TIMEOUT_CHECK_INTERVAL|TEMPLATES_PATH) export "$key=$value";;
            TELEGRAM_HOST|TELEGRAM_TOKEN|TELEGRAM_REQUEST_TIMEOUT|TELEGRAM_POLL_TIMEOUT|TELEGRAM_OWNER_ID|TELEGRAM_MASTER) export "$key=$value";;
            *) fail 'Unknown key in config.env; use .env.example'; return 1;;
        esac
    done < "$STATE/config.env"
    if grep -q '^ADMIN_TOKEN=' "$STATE/config.env"; then sed 's/^ADMIN_TOKEN=/TOKEN=/' "$STATE/config.env" | atomic "$STATE/config.env"; fi
    if [[ -n "$codex_override_set" ]]; then export CODEX_BINARY="$codex_override"; fi
    # An empty TELEGRAM_TOKEN turns Telegram off; the window fills token, owner and master.
    for key in ENVIRONMENT HOST PORT TOKEN CODEX_BINARY CODEX_REQUEST_TIMEOUT TIMEOUT_CHECK_INTERVAL TEMPLATES_PATH TELEGRAM_HOST TELEGRAM_REQUEST_TIMEOUT TELEGRAM_POLL_TIMEOUT; do
        [[ -n "${!key:-}" ]] || { fail "Required key is missing or empty: $key"; return 1; }
    done
    case "$TEMPLATES_PATH" in /*) ;; *) export TEMPLATES_PATH="$STATE/$TEMPLATES_PATH";; esac
    if [[ "$TEMPLATES_PATH" == "$STATE/templates.yaml" && ! -e "$TEMPLATES_PATH" ]]; then
        atomic "$TEMPLATES_PATH" < "$ROOT/server/templates.yaml"
    fi
    [[ "${ENVIRONMENT:-}" == "$PROFILE" ]] || { fail 'ENVIRONMENT must match the selected ENV profile'; return 1; }
    [[ ${#TOKEN} -ge 32 && "$TOKEN" != *$'\n'* && "$TOKEN" != *$'\r'* ]] || { fail 'Invalid installation token'; return 1; }
    [[ "${HOST:-}" == 127.0.0.1 ]] || { fail 'Native HOST must be 127.0.0.1'; return 1; }
    [[ "${PORT:-}" =~ ^[0-9]+$ ]] && (( PORT >= 1024 && PORT <= 65535 )) || { fail 'PORT must be in 1024..65535'; return 1; }
}
lock() {
    local owner start
    if ! mkdir "$STATE/control.lock.d" 2>/dev/null; then
        [[ -f "$STATE/control.lock.d/owner.json" ]] || { fail 'Another stand command is acquiring the lock'; return 1; }
        owner=$(jq -r .pid "$STATE/control.lock.d/owner.json")
        start=$(ps -p "$owner" -o lstart= 2>/dev/null || true)
        if [[ -n "$start" && "$start" == "$(jq -r .start "$STATE/control.lock.d/owner.json")" ]]; then
            fail 'Another stand command is running'; return 1
        fi
        rm -f "$STATE/control.lock.d/owner.json"
        rmdir "$STATE/control.lock.d"
        mkdir "$STATE/control.lock.d" || return 1
    fi
    start=$(ps -p $$ -o lstart=)
    jq -n --argjson pid $$ --arg start "$start" '{pid:$pid,start:$start}' | atomic "$STATE/control.lock.d/owner.json"
}
unlock() {
    if [[ -f "$STATE/control.lock.d/owner.json" ]] && [[ $(jq -r .pid "$STATE/control.lock.d/owner.json") == $$ ]]; then
        rm -f "$STATE/control.lock.d/owner.json"
        rmdir "$STATE/control.lock.d"
    fi
}
# Bound launchctl clients using only this shell's active child jobs, never a name search.
bounded() {
    local seconds=$1 child deadline rc
    shift
    "$@" & child=$!
    deadline=$((SECONDS + seconds))
    while jobs -pr | grep -qx "$child"; do
        if (( SECONDS >= deadline )); then
            kill -TERM "$child" 2>/dev/null || true
            sleep .2
            if jobs -pr | grep -qx "$child"; then kill -KILL "$child" 2>/dev/null || true; fi
            wait "$child" 2>/dev/null || true
            fail "Timed out: $1"; return 1
        fi
        sleep .1
    done
    if wait "$child"; then return 0; else rc=$?; return "$rc"; fi
}
job() {
    local component=$1 text path pid
    if ! text=$(bounded 5 launchctl print "$DOMAIN/$LABEL.$component" 2>/dev/null); then
        printf '{"loaded":false,"pid":null}\n'; return
    fi
    path=$(printf '%s\n' "$text" | sed -n 's/^[[:space:]]*path = //p' | head -1)
    [[ -n "$path" ]] || { fail "Missing ownership path: $LABEL.$component"; return 1; }
    path="$(cd "$(dirname "$path")" && pwd -P)/$(basename "$path")"
    [[ "$path" == "$STATE/launchd/$component.plist" ]] || { fail "Ownership mismatch: $LABEL.$component"; return 1; }
    pid=$(printf '%s\n' "$text" | sed -n 's/^[[:space:]]*pid = \([0-9]*\)$/\1/p' | head -1)
    jq -n --arg pid "$pid" '{loaded:true,pid:(if $pid=="" then null else ($pid|tonumber) end)}'
}
stop_job() {
    local component=$1 info pid deadline=$((SECONDS + 20))
    info=$(job "$component") || return 1
    [[ $(printf '%s' "$info" | jq -r .loaded) == true ]] || return 0
    pid=$(printf '%s' "$info" | jq -r .pid)
    bounded 20 launchctl bootout "$DOMAIN/$LABEL.$component" || return 1
    while [[ "$pid" != null ]] && kill -0 "$pid" 2>/dev/null; do
        (( SECONDS < deadline )) || { fail "Own $component process has not exited"; return 1; }
        sleep .1
    done
}
start_job() {
    local component=$1 release=$2 path="$STATE/launchd/$1.plist"
    mkdir -p "$STATE/launchd"
    jq -n --arg label "$LABEL.$component" --arg script "$DEPLOY/local/stand.sh" --arg component "$component" --arg release "$release" --arg state "$STATE" --arg path "$PATH" --arg home "$HOME" \
       --arg profile "$PROFILE" \
       '{Label:$label,ProgramArguments:["/bin/bash",$script,("exec-"+$component),$release],WorkingDirectory:$release,RunAtLoad:true,KeepAlive:false,ExitTimeOut:15,Umask:63,ProcessType:"Background",StandardOutPath:($release+"/"+$component+".log"),StandardErrorPath:($release+"/"+$component+".log"),EnvironmentVariables:{PATH:$path,HOME:$home,DEPLOY_STATE:$state,DEPLOY_ENV:$profile}}' \
       | plutil -convert xml1 -o - - | atomic "$path"
    bounded 10 launchctl bootstrap "$DOMAIN" "$path"
}
port_free() {
    if nc -z -w 1 127.0.0.1 "${1##*:}" >/dev/null 2>&1; then
        fail "Port $1 is occupied; its owner will not be stopped"; return 1
    fi
}
runtime() {
    # Read legacy snapshots without changing their credentials or launch contract.
    jq 'if has("ARROW_LISTEN") then {
        ENVIRONMENT:"dev", HOST:(.ARROW_LISTEN|split(":")[0]), PORT:(.ARROW_LISTEN|split(":")[1]),
        SQLITE_PATH:.ARROW_DB, TOKEN:.ARROW_ADMIN_TOKEN, CODEX_BINARY:.ARROW_CODEX_BIN,
        CODEX_REQUEST_TIMEOUT:.ARROW_CODEX_TIMEOUT, TIMEOUT_CHECK_INTERVAL:.ARROW_TIMEOUT_INTERVAL
    } else .TOKEN = (.TOKEN // .ADMIN_TOKEN) | del(.ADMIN_TOKEN) end' "$1/runtime.json"
}
ready() {
    local release=$1 token address escaped
    address=$(runtime "$release" | jq -r '"\(.HOST):\(.PORT)"')
    if jq -e '.api_probe == "agents"' "$release/manifest.json" >/dev/null; then
        curl --silent --fail --noproxy '*' --max-time 2 "http://$address/api/v1/agents" | jq -e 'type == "array"' >/dev/null
        return
    fi
    token=$(runtime "$release" | jq -r .TOKEN)
    escaped=${token//\\/\\\\}; escaped=${escaped//\"/\\\"}
    printf 'header = "Authorization: Bearer %s"\n' "$escaped" | \
      curl --config - --silent --fail --noproxy '*' --max-time 2 "http://$address/api/v1/timeouts?limit=1" \
      | jq -e '(.messages|type)=="array" and (.next_after|type)=="number"' >/dev/null
}
wait_ready() {
    local release=$1 deadline=$((SECONDS + 25)) info
    while (( SECONDS < deadline )); do
        info=$(job engine) || return 1
        if [[ $(printf '%s' "$info" | jq -r .pid) != null ]] && ready "$release"; then return 0; fi
        sleep .2
    done
    fail "Engine not ready; inspect $release/engine.log"
}
sha() { shasum -a 256 "$1" | cut -d' ' -f1; }
source_version() {
    local digest revision dirty=false
    local inputs=("$ROOT/server" "$ROOT/cli")
    digest=$(
      find "${inputs[@]}" \
        \( -name node_modules -o -name .local -o -name out -o -name dist -o -name release -o -name bin -o -name .checks -o -name .cache -o -name .vite -o -name screenshots -o -name __pycache__ \) -prune -o \
        -type f ! -name '.env*' ! -name '*.env' ! -name '*.db*' ! -name '*.jsonl' -print0 \
        | xargs -0 shasum -a 256 | LC_ALL=C sort | shasum -a 256 | cut -d' ' -f1
    )
    revision=$(git -C "$ROOT" rev-parse HEAD)
    if [[ -n $(git -C "$ROOT" status --porcelain --untracked-files=all -- .) ]]; then dirty=true; fi
    jq -n --arg path "$ROOT" --arg revision "$revision" --arg digest "$digest" --argjson dirty "$dirty" '{path:$path,git_revision:$revision,dirty:$dirty,input_sha256:$digest}'
}
# The arrow skill follows the installed release into each agent client present on this Mac.
install_skill() {
    local source="$ROOT/docs/SKILL.md" client target
    [[ -f "$source" ]] || return 0
    for client in "$HOME/.codex" "$HOME/.claude"; do
        [[ -d "$client" ]] || continue
        target="$client/skills/arrow/SKILL.md"
        if cmp -s "$source" "$target"; then continue; fi
        mkdir -p "$(dirname "$target")"
        atomic "$target" < "$source"
    done
}
release_id() { printf '%s-%s\n' "$(date -u +%Y%m%dT%H%M%SZ)" "$(openssl rand -hex 4)"; }
runtime_config() {
    local release=$1 codex=$2 version=$3
    export SQLITE_PATH="$DB_PATH" CODEX_BINARY="$codex" VERSION="$version"
    jq -n 'env | {
        ENVIRONMENT, HOST, PORT, TOKEN, SQLITE_PATH, CODEX_BINARY, CODEX_REQUEST_TIMEOUT, CLAUDE_BINARY, CLAUDE_SESSIONS_DIR,
        TIMEOUT_CHECK_INTERVAL, TEMPLATES_PATH, VERSION, TELEGRAM_HOST, TELEGRAM_TOKEN, TELEGRAM_REQUEST_TIMEOUT,
        TELEGRAM_POLL_TIMEOUT, TELEGRAM_OWNER_ID, TELEGRAM_MASTER
    } | with_entries(select(.value != null))' | atomic "$release/runtime.json"
}

move_database() {
    local source=$1 target=$2 checkpoint
    [[ -f "$source" && ! -e "$target" && ! -s "$target-wal" ]] || {
        fail 'Cannot move SQLite: source missing or destination already exists'; return 1;
    }
    checkpoint=$(sqlite3 -batch "$source" 'PRAGMA wal_checkpoint(TRUNCATE);') || return 1
    [[ ${checkpoint%%|*} == 0 && ! -s "$source-wal" ]] || {
        fail 'Cannot move SQLite: checkpoint did not finish'; return 1;
    }
    mv "$source" "$target"
}

# build.sh sources the shared shell functions without starting anything.
[[ "${BASH_SOURCE[0]}" == "$0" ]] || return 0

ACTION=${1:-status}
shift || true
# Container commands are an optional local API mode, using the same CLI entry.
if [[ "$ACTION" == docker-* ]]; then
    if [[ -n "${DOCKER_CONTEXT:-}" ]]; then
        docker_host=$(docker context inspect "$DOCKER_CONTEXT" --format '{{.Endpoints.docker.Host}}')
    else
        docker_host=${DOCKER_HOST:-$(docker context inspect --format '{{.Endpoints.docker.Host}}')}
    fi
    [[ "$docker_host" == unix://* ]] || { fail 'Docker management requires a local unix socket; remote hosts are not supported'; exit 1; }
    if [[ -f "$DEPLOY/.local/docker.env" ]] && ! grep -q '^TEMPLATES_PATH=' "$DEPLOY/.local/docker.env"; then
        { cat "$DEPLOY/.local/docker.env"; printf '\nTEMPLATES_PATH=/config/templates.yaml\n'; } | atomic "$DEPLOY/.local/docker.env"
    fi
    compose=(docker compose --project-name arrow-dev --env-file "$DEPLOY/.local/docker.env" -f "$DEPLOY/compose.yaml")
    export ENVIRONMENT=dev
    case "$ACTION" in
        docker-build|docker-up)
            mkdir -p "$DEPLOY/.local/docker"
            CGO_ENABLED=0 GOOS=linux GOARCH="${DOCKER_ARCH:-arm64}" make -C "$ROOT/server" build OUTPUT="$DEPLOY/.local/docker/arrow-engine"
            make -C "$ROOT/cli" build
            cp "$ROOT/server/templates.yaml" "$DEPLOY/.local/docker/templates.yaml"
            docker build -t arrow-api -f "$DEPLOY/Dockerfile" "$DEPLOY/.local/docker"
            if [[ "$ACTION" == docker-up ]]; then
                if [[ ! -f "$DEPLOY/.local/docker.env" ]]; then
                    { openssl rand -hex 32 | sed 's/^/TOKEN=/'; printf 'TEMPLATES_PATH=/config/templates.yaml\n'; } | atomic "$DEPLOY/.local/docker.env"
                fi
                chmod 600 "$DEPLOY/.local/docker.env"
                "${compose[@]}" up -d --force-recreate
            fi
            ;;
        docker-down) "${compose[@]}" down;;
        docker-status) "${compose[@]}" ps --format json;;
        docker-logs) exec "${compose[@]}" logs --follow --tail 50 api;;
        *) fail 'Unknown local Docker command'; exit 1;;
    esac
    exit
fi
require_tools
if [[ -f "$STATE/config.env" ]] && ! grep -qx 'ENVIRONMENT=dev' "$STATE/config.env"; then
    fail 'This state is not configured for dev; its processes and data will not be changed'
    exit 1
fi
ACTIVATING=0
STARTED_ENGINE=0
OLD_RELEASE=''
OLD_CURRENT=''
OLD_ENGINE=false
OLD_DB=''
PUBLISHED=0
staged_cli=''
cleanup() {
    local rc=$?
    trap - EXIT INT TERM
    set +e
    [[ -z "$staged_cli" ]] || rm -f "$staged_cli"
    if [[ "$ACTIVATING" == 1 ]]; then
        echo 'Activation failed; removing only candidate jobs and restoring previous components' >&2
        if [[ -n "$OLD_CURRENT" ]]; then printf '%s\n' "$OLD_CURRENT" | atomic "$STATE/current.json"
        else rm -f "$STATE/current.json"; fi
        [[ "$STARTED_ENGINE" == 0 ]] || stop_job engine
        if [[ "$PUBLISHED" == 1 && -d "$CURRENT_RELEASE" ]]; then
            mv "$CURRENT_RELEASE" "$NEXT_RELEASE"
        fi
        if [[ -d "$PREVIOUS_RELEASE" ]]; then
            mv "$PREVIOUS_RELEASE" "$CURRENT_RELEASE"
        fi
        if [[ -n "$OLD_DB" && ! -e "$OLD_DB" && -f "$DB_PATH" ]]; then
            move_database "$DB_PATH" "$OLD_DB"
        fi
        if [[ -n "$OLD_RELEASE" ]]; then
            [[ "$OLD_ENGINE" == false ]] || { start_job engine "$OLD_RELEASE" && wait_ready "$OLD_RELEASE"; }
        fi
    fi
    unlock
    exit "$rc"
}
status() {
    local engine release='' api=false version=null endpoint='' controller=null
    engine=$(job engine)
    if [[ -f "$STATE/current.json" ]]; then
        release=$(jq -r .release "$STATE/current.json")
        version=$(cat "$release/manifest.json")
        endpoint="http://$(runtime "$release" | jq -r '"\(.HOST):\(.PORT)"')"
        if [[ $(printf '%s' "$engine" | jq -r .pid) != null ]] && ready "$release"; then api=true; fi
    fi
    if [[ -n "${ARROW_CLI_EXECUTABLE:-}" && -f "$ARROW_CLI_EXECUTABLE" ]]; then
        controller=$(jq -n --arg path "$ARROW_CLI_EXECUTABLE" --arg sha "$(sha "$ARROW_CLI_EXECUTABLE")" '{path:$path,sha256:$sha}')
    fi
    jq -n --arg label "$LABEL" --arg profile "$PROFILE" --arg release "$release" --arg endpoint "$endpoint" --argjson version "$version" --argjson cli "$controller" --argjson engine "$engine" --argjson ready "$api" \
        '{manager:"launchd",environment:$profile,label:$label,release:$release,endpoint:$endpoint,processes:{engine:$engine},api_ready:$ready,version:$version,cli:$cli}'
}
case "$ACTION" in
    exec-engine)
        release=${1:?release directory}
        release=$(cd "$release" && pwd -P)
        case "$release" in "$STATE/releases/"*) ;; *) fail 'Release is outside this stand'; exit 1;; esac
        # launchd's plist contains only paths; runtime secrets are read here, after startup.
        for key in "${CONFIG_KEYS[@]}"; do unset "$key"; done
        for key in $(compgen -v ARROW_); do unset "$key"; done
        if jq -e 'has("ARROW_LISTEN")' "$release/runtime.json" >/dev/null; then
            for key in ARROW_LISTEN ARROW_DB ARROW_ADMIN_TOKEN ARROW_CODEX_BIN ARROW_CODEX_TIMEOUT ARROW_TIMEOUT_INTERVAL; do
                export "$key=$(jq -r --arg key "$key" '.[$key]' "$release/runtime.json")"
            done
            exec "$release/bin/engine"
        fi
        for key in ENVIRONMENT HOST PORT SQLITE_PATH TOKEN CODEX_BINARY CODEX_REQUEST_TIMEOUT CLAUDE_BINARY CLAUDE_SESSIONS_DIR TIMEOUT_CHECK_INTERVAL TEMPLATES_PATH "${TELEGRAM_CONFIG_KEYS[@]}"; do
            value=$(runtime "$release" | jq -r --arg key "$key" '.[$key] // empty')
            [[ -z "$value" ]] || export "$key=$value"
        done
        if jq -e 'has("ADMIN_TOKEN") and (has("TOKEN") | not)' "$release/runtime.json" >/dev/null; then export ADMIN_TOKEN="$TOKEN"; fi
        exec "$release/bin/engine" -env="$ENVIRONMENT"
        ;;
    logs)
        release=$(jq -r .release "$STATE/current.json")
        exec tail -n 50 -F "$release/engine.log"
        ;;
esac
lock
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
case "$ACTION" in
    status) status; exit;;
    down)
        # A desktop job may remain from releases built before its removal.
        stop_job desktop; stop_job engine
        echo 'Own launchd jobs stopped; data/configuration retained'; exit;;
    build)
        release=$(/bin/bash "$DEPLOY/local/build.sh")
        echo "Built without starting processes: $release"
        exit;;
    restart)
        # Applies config.env to the active release without rebuilding it.
        [[ -f "$STATE/current.json" ]] || { fail 'Run arrow update first'; exit 1; }
        load_config
        release=$(jq -r .release "$STATE/current.json")
        codex=$(command -v "$CODEX_BINARY") || codex=$CODEX_BINARY
        runtime_config "$release" "$codex" "$(jq -r .VERSION "$release/runtime.json")"
        stop_job engine
        start_job engine "$release"
        wait_ready "$release"
        status; exit;;
    up|install) ;;
    *) fail "Unknown native command: $ACTION"; exit 1;;
esac
load_config
# A missing Codex does not stop the server; it reports the agent as unavailable.
codex=$(command -v "$CODEX_BINARY") || { echo "Arrow stand: Codex executable not found: $CODEX_BINARY" >&2; codex=$CODEX_BINARY; }
engine=$(job engine)
if [[ -f "$STATE/current.json" ]]; then
    OLD_CURRENT=$(cat "$STATE/current.json")
    OLD_RELEASE=$(jq -r .release "$STATE/current.json")
fi
if [[ $(printf '%s' "$engine" | jq -r .pid) == null ]]; then
    port_free "$HOST:$PORT"
elif [[ -n "$OLD_RELEASE" && $(runtime "$OLD_RELEASE" | jq -r '"\(.HOST):\(.PORT)"') != "$HOST:$PORT" ]]; then
    port_free "$HOST:$PORT"
fi
[[ ! -e "$PREVIOUS_RELEASE" ]] || { fail 'Previous activation was interrupted; inspect releases/previous'; exit 1; }
release=$(/bin/bash "$DEPLOY/local/build.sh")
runtime_config "$release" "$codex" "$(jq -r .VERSION "$release/runtime.json")"
digest=$(jq -r .source.input_sha256 "$release/manifest.json")
jq --arg from "$release" --arg to "$CURRENT_RELEASE" \
    '(.artifacts[].path) |= ($to + ltrimstr($from))' "$release/manifest.json" | atomic "$release/manifest.json"
if [[ "$STATE" == "$state_root" ]]; then
    mkdir -p "$HOME/.local/bin"
    staged_cli=$(mktemp "$HOME/.local/bin/.arrow-install.XXXXXX")
    cp "$release/bin/arrow" "$staged_cli"
    chmod 700 "$staged_cli"
fi
[[ $(printf '%s' "$engine" | jq -r .pid) == null ]] || OLD_ENGINE=true
ACTIVATING=1
# A desktop job may remain from releases built before its removal.
stop_job desktop; stop_job engine
port_free "$HOST:$PORT"
mkdir -p "$(dirname "$DB_PATH")"
if [[ -n "$OLD_RELEASE" ]]; then
    old_database=$(runtime "$OLD_RELEASE" | jq -r '.SQLITE_PATH // empty')
    if [[ "$old_database" != "$DB_PATH" ]]; then
        case "$old_database" in
            "$STATE/native/data/"*) OLD_DB=$old_database;;
            *) fail 'Previous SQLite path is outside the managed data directory'; exit 1;;
        esac
        move_database "$OLD_DB" "$DB_PATH"
    fi
fi
if [[ -d "$CURRENT_RELEASE" ]]; then mv "$CURRENT_RELEASE" "$PREVIOUS_RELEASE"; fi
mv "$release" "$CURRENT_RELEASE"
PUBLISHED=1
release=$CURRENT_RELEASE
STARTED_ENGINE=1
start_job engine "$release"
wait_ready "$release"
jq -n --arg release "$release" --arg source "$digest" '{release:$release,source_sha256:$source}' | atomic "$STATE/current.json"
if [[ -n "$staged_cli" ]]; then
    mv -f "$staged_cli" "$HOME/.local/bin/arrow"
    staged_cli=''
fi
if [[ "$ACTION" == install && "$STATE" == "$state_root" ]]; then install_skill; fi
ACTIVATING=0
if [[ -d "$PREVIOUS_RELEASE" ]]; then rm -rf "$PREVIOUS_RELEASE"; fi
status
