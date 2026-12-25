#!/bin/sh
set -eu

SECRET_VALUE="${SECRET:-}"
if [ -z "${SECRET_VALUE}" ] && [ -f /root/.config/mihomo/glash/settings.yaml ]; then
    SECRET_VALUE=$(awk -F': *' '/^secret:/ { gsub(/^["'\'']|["'\'']$/, "", $2); print $2; exit }' /root/.config/mihomo/glash/settings.yaml || true)
fi

if [ -n "${SECRET_VALUE}" ]; then
    exec curl -fsS --noproxy '*' -X POST \
        -H "Authorization: Bearer ${SECRET_VALUE}" \
        http://127.0.0.1:9090/api/glash/profiles/refresh-active
else
    exec curl -fsS --noproxy '*' -X POST \
        http://127.0.0.1:9090/api/glash/profiles/refresh-active
fi
