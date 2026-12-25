#!/usr/bin/env bash

set -Eeuo pipefail

REPO_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
FIXTURE_FILE="${REPO_DIR}/tests/fixtures/smoke-config.yaml"
IMAGE_TAG="${1:-}"
CALLER_SAFE_PATH="${2:-/tmp/clash4docker-ci-safe-$$-${RANDOM}}"
HEALTH_TIMEOUT_SECONDS="${HEALTH_TIMEOUT_SECONDS:-90}"
CONTAINERS=()
TEST_DIR=""

die() {
    printf 'container smoke failed: %s\n' "$*" >&2
    exit 1
}

if [ -z "${IMAGE_TAG}" ]; then
    die "usage: $0 IMAGE_TAG [CALLER_SAFE_PATH]"
fi

command -v docker >/dev/null 2>&1 || die "docker is required"
[ -f "${FIXTURE_FILE}" ] || die "fixture not found: ${FIXTURE_FILE}"

case "${CALLER_SAFE_PATH}" in
    ""|*:*|*[[:space:]]*)
        die "CALLER_SAFE_PATH must be a non-empty path without colons or whitespace"
        ;;
esac

if ! docker image inspect "${IMAGE_TAG}" >/dev/null 2>&1; then
    die "image is not available locally: ${IMAGE_TAG}"
fi

TEST_DIR=$(mktemp -d "${REPO_DIR}/.clash4docker-ci.XXXXXX")

cleanup() {
    local status=$?
    trap - EXIT

    if [ "${status}" -ne 0 ]; then
        for cid in "${CONTAINERS[@]}"; do
            printf '\n--- docker logs (%s) ---\n' "${cid}" >&2
            docker logs "${cid}" >&2 || true
        done
    fi

    for cid in "${CONTAINERS[@]}"; do
        docker rm --force "${cid}" >/dev/null 2>&1 || true
    done

    if [ -n "${TEST_DIR}" ] && [ -d "${TEST_DIR}" ]; then
        if ! rm -rf "${TEST_DIR}" 2>/dev/null; then
            # Files written inside bind mounts by the root container process cannot be removed by
            # non-root CI runners directly; clear them via the already-pulled image first.
            docker run --rm --entrypoint sh \
                --mount "type=bind,source=${TEST_DIR},target=/cleanup" \
                "${IMAGE_TAG}" -c 'rm -rf /cleanup/* /cleanup/.[!.]* /cleanup/..?*' >/dev/null 2>&1 || true
            rm -rf "${TEST_DIR}" || true
        fi
    fi
    exit "${status}"
}
trap cleanup EXIT

wait_healthy() {
    local cid="$1"
    local deadline=$((SECONDS + HEALTH_TIMEOUT_SECONDS))
    local health_status=""
    while (( SECONDS < deadline )); do
        health_status=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}missing{{end}}' "${cid}" 2>/dev/null || true)
        case "${health_status}" in
            healthy) return 0 ;;
            unhealthy) die "container ${cid} reported unhealthy" ;;
            missing) die "image does not define a healthcheck" ;;
        esac
        local state
        state=$(docker inspect --format '{{.State.Status}}' "${cid}" 2>/dev/null || true)
        case "${state}" in
            exited|dead) die "container ${cid} exited before healthy (${state})" ;;
        esac
        sleep 2
    done
    die "healthcheck timed out after ${HEALTH_TIMEOUT_SECONDS}s (last: ${health_status:-unknown})"
}

# ==================== 场景 1: 零环境变量首次引导启动 ====================
EMPTY_DIR="${TEST_DIR}/empty-setup"
mkdir -p "${EMPTY_DIR}"
SETUP_CID=$(docker create \
    --network none \
    --mount "type=bind,source=${EMPTY_DIR},target=/root/.config/mihomo" \
    "${IMAGE_TAG}")
CONTAINERS+=("${SETUP_CID}")
docker start "${SETUP_CID}" >/dev/null
wait_healthy "${SETUP_CID}"

setup_status=$(docker exec "${SETUP_CID}" wget -q -O - http://127.0.0.1:9090/api/glash/auth/status)
printf '%s\n' "${setup_status}" | grep -q '"mode":"setup"' || die "expected setup mode on empty boot: ${setup_status}"
printf 'Scenario 1 passed: zero-env setup mode healthy (%s)\n' "${setup_status}"

# ==================== 场景 2: 现有配置 + SAFE_PATHS + UI + PID + 控制面 ====================
CONFIG_DIR="${TEST_DIR}/managed"
mkdir -p "${CONFIG_DIR}"
cp "${FIXTURE_FILE}" "${CONFIG_DIR}/config.yaml"

MANAGED_CID=$(docker create \
    --network none \
    --env "SAFE_PATHS=${CALLER_SAFE_PATH}" \
    --env HTTP_PROXY= \
    --env HTTPS_PROXY= \
    --env ALL_PROXY= \
    --env 'NO_PROXY=*' \
    --mount "type=bind,source=${CONFIG_DIR},target=/root/.config/mihomo" \
    "${IMAGE_TAG}")
CONTAINERS+=("${MANAGED_CID}")
docker start "${MANAGED_CID}" >/dev/null
wait_healthy "${MANAGED_CID}"

version_response=$(docker exec "${MANAGED_CID}" wget -q -O - http://127.0.0.1:9090/version)
printf '%s\n' "${version_response}" | grep -Eqi 'version|mihomo' || die "invalid /version: ${version_response}"
printf '/version response: %s\n' "${version_response}"

ui_root=$(docker exec "${MANAGED_CID}" wget -q -O - http://127.0.0.1:9090/)
printf '%s\n' "${ui_root}" | grep -qi 'glash' || die "/ did not return glash UI"

ui_compat=$(docker exec "${MANAGED_CID}" wget -q -O - http://127.0.0.1:9090/ui/)
printf '%s\n' "${ui_compat}" | grep -qi 'glash' || die "/ui/ did not return glash UI"

overview_json=$(docker exec "${MANAGED_CID}" wget -q -O - http://127.0.0.1:9090/api/glash/overview)
printf '%s\n' "${overview_json}" | grep -q '"running":true' || die "expected Mihomo running in overview: ${overview_json}"

process_env=$(docker exec "${MANAGED_CID}" sh -ec '
    pid=$(cat /var/run/mihomo.pid)
    case "${pid}" in
        ""|*[!0-9]*) echo "invalid pid: ${pid}" >&2; exit 1 ;;
    esac
    tr "\000" "\n" < "/proc/${pid}/environ"
')
safe_paths=$(printf '%s\n' "${process_env}" | sed -n 's/^SAFE_PATHS=//p')
[ -n "${safe_paths}" ] || die "mihomo process missing SAFE_PATHS"
found_safe=false
while IFS= read -r entry; do
    if [ "${entry}" = "${CALLER_SAFE_PATH}" ]; then
        found_safe=true
        break
    fi
done < <(printf '%s\n' "${safe_paths}" | tr ':' '\n')
[ "${found_safe}" = "true" ] || die "SAFE_PATHS missing caller entry: ${safe_paths}"
printf 'Scenario 2 passed: managed mode, UI (/ & /ui/), API & SAFE_PATHS verified\n'

# ==================== 场景 3: 只读单文件挂载 (:ro) + 离线内置 GeoData (GEOIP,CN) ====================
RO_FILE="${TEST_DIR}/ro-config.yaml"
cp "${FIXTURE_FILE}" "${RO_FILE}"
RO_CID=$(docker create \
    --network none \
    --mount "type=bind,source=${RO_FILE},target=/root/.config/mihomo/config.yaml,readonly" \
    "${IMAGE_TAG}")
CONTAINERS+=("${RO_CID}")
docker start "${RO_CID}" >/dev/null
wait_healthy "${RO_CID}"

ro_overview=$(docker exec "${RO_CID}" wget -q -O - http://127.0.0.1:9090/api/glash/overview)
printf '%s\n' "${ro_overview}" | grep -q '"readOnly":true' || die "expected readOnly=true: ${ro_overview}"
printf '%s\n' "${ro_overview}" | grep -q '"running":true' || die "expected Mihomo running in readOnly mode with GEOIP,CN rule: ${ro_overview}"
printf '%s\n' "${ro_overview}" | grep -q '"geoipMetadb":true' || die "expected bundled geoip.metadb available in readOnly single-file mount: ${ro_overview}"
docker exec "${RO_CID}" env HTTP_PROXY=http://127.0.0.1:1 HTTPS_PROXY=http://127.0.0.1:1 /app/glashd --healthcheck \
    || die "glashd --healthcheck failed when proxy env vars are set"
printf 'Scenario 3 passed: read-only single file mount + bundled GeoData (GEOIP,CN) + proxy-immune healthcheck verified\n'

# ==================== 场景 4 (仅 Smart 变体): Model.bin 自动安装与 type: smart 验证 ====================
image_env=$(docker image inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "${IMAGE_TAG}" 2>/dev/null || true)
if printf '%s\n' "${image_env}" | grep -qx 'GLASH_CORE_VARIANT=smart'; then
    SMART_DIR="${TEST_DIR}/smart"
    mkdir -p "${SMART_DIR}"
    cat <<'EOF' > "${SMART_DIR}/config.yaml"
mixed-port: 7892
allow-lan: true
mode: rule
proxies:
  - name: dummy-socks
    type: socks5
    server: 127.0.0.1
    port: 1080
proxy-groups:
  - name: SMART-AUTO
    type: smart
    uselightgbm: true
    proxies:
      - dummy-socks
rules:
  - MATCH,SMART-AUTO
EOF
    SMART_CID=$(docker create \
        --network none \
        --mount "type=bind,source=${SMART_DIR},target=/root/.config/mihomo" \
        "${IMAGE_TAG}")
    CONTAINERS+=("${SMART_CID}")
    docker start "${SMART_CID}" >/dev/null
    wait_healthy "${SMART_CID}"

    smart_overview=$(docker exec "${SMART_CID}" wget -q -O - http://127.0.0.1:9090/api/glash/overview)
    printf '%s\n' "${smart_overview}" | grep -q '"running":true' || die "expected Smart Mihomo running: ${smart_overview}"
    printf '%s\n' "${smart_overview}" | grep -q '"variant":"smart"' || die "expected variant=smart in overview: ${smart_overview}"
    printf '%s\n' "${smart_overview}" | grep -q '"smartModel":true' || die "expected Model.bin installed in Smart variant: ${smart_overview}"
    printf 'Scenario 4 passed: Smart core variant (type: smart + Model.bin) verified\n'
fi

printf 'All container smoke tests passed: %s\n' "${IMAGE_TAG}"
