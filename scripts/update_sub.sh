#!/bin/sh
set -eu

# 1. Resolve config directory and settings.yaml path.
BASE_CONFIG_DIR="${CONFIG_DIR:-${MIHOMO_CONFIG_DIR:-/root/.config/mihomo}}"
SETTINGS_FILE="${BASE_CONFIG_DIR}/glash/settings.yaml"

# 2. Prefer secret persisted in settings.yaml over legacy SECRET env var,
#    preserving colons and unquoting YAML string literals accurately.
SECRET_VALUE=""
if [ -f "${SETTINGS_FILE}" ] && grep -q '^secret:' "${SETTINGS_FILE}"; then
    SECRET_VALUE=$(awk '
        /^secret:[[:space:]]*/ {
            val = $0
            sub(/^secret:[[:space:]]*/, "", val)
            sub(/[[:space:]]+$/, "", val)
            if (val ~ /^".*"$/) {
                val = substr(val, 2, length(val) - 2)
                gsub(/\\"/, "\"", val)
                gsub(/\\\\/, "\\", val)
            } else if (val ~ /^'\''.*'\''$/) {
                val = substr(val, 2, length(val) - 2)
                gsub(/'\'''\''/, "'\''", val)
            }
            print val
            exit
        }
    ' "${SETTINGS_FILE}" || true)
else
    SECRET_VALUE="${SECRET:-}"
fi

# 3. Resolve local glashd listen address from GLASH_LISTEN (default :9090).
LISTEN_ADDR="${GLASH_LISTEN:-:9090}"
PORT="${LISTEN_ADDR##*:}"
HOST="${LISTEN_ADDR%:*}"
if [ -z "${PORT}" ] || [ "${PORT}" = "${LISTEN_ADDR}" ]; then
    PORT="9090"
    HOST=""
fi
# Strip surrounding brackets from IPv6 literals such as [::] or [::1].
HOST="${HOST#\[}"
HOST="${HOST%\]}"

case "${HOST}" in
    ""|"0.0.0.0"|"::"|"*")
        TARGET_HOST="127.0.0.1"
        ;;
    *:*)
        TARGET_HOST="[${HOST}]"
        ;;
    *)
        TARGET_HOST="${HOST}"
        ;;
esac

API_URL="http://${TARGET_HOST}:${PORT}/api/glash/profiles/refresh-active"

# 4. Call local control plane with all proxy environment variables cleared.
if [ -n "${SECRET_VALUE}" ]; then
    exec env -u http_proxy -u https_proxy -u all_proxy -u HTTP_PROXY -u HTTPS_PROXY -u ALL_PROXY \
        curl -fsS --noproxy '*' -X POST \
        -H "Authorization: Bearer ${SECRET_VALUE}" \
        "${API_URL}"
else
    exec env -u http_proxy -u https_proxy -u all_proxy -u HTTP_PROXY -u HTTPS_PROXY -u ALL_PROXY \
        curl -fsS --noproxy '*' -X POST \
        "${API_URL}"
fi
