#!/bin/sh
# Shared helpers for glash OpenWrt scripts (POSIX / BusyBox ash compatible).

GLASH_LOG_FILE="/tmp/glash-openwrt.log"
GLASH_GEODATA_DIR="/usr/share/glash/geodata"
GLASH_PID_FILE="/var/run/glash-mihomo.pid"
GLASH_FW_STATE="/var/run/glash-fw.state"
GLASH_DNSMASQ_STATE="/var/run/glash-dnsmasq.state"
GLASH_CORE_LOCK="/var/run/glash-core-dl.lock"

glash_log() {
	local level="$1"
	shift
	local msg="$*"
	local ts
	ts="$(date '+%Y-%m-%d %H:%M:%S' 2>/dev/null || echo '')"
	logger -t glash -p "daemon.${level}" "$msg" 2>/dev/null || true
	printf '%s [%s] %s\n' "$ts" "$level" "$msg" >> "$GLASH_LOG_FILE" 2>/dev/null || true
	# Keep log file compact on RAM-backed /tmp.
	if [ -f "$GLASH_LOG_FILE" ]; then
		local lines
		lines="$(wc -l < "$GLASH_LOG_FILE" 2>/dev/null || echo 0)"
		if [ "${lines:-0}" -gt 300 ]; then
			tail -n 200 "$GLASH_LOG_FILE" > "${GLASH_LOG_FILE}.tmp" 2>/dev/null && \
				mv -f "${GLASH_LOG_FILE}.tmp" "$GLASH_LOG_FILE" 2>/dev/null || true
		fi
	fi
}

glash_uci_get() {
	local key="$1"
	local def="$2"
	local val
	val="$(uci -q get "glash.${key}" 2>/dev/null)"
	if [ -n "$val" ]; then
		printf '%s' "$val"
	else
		printf '%s' "$def"
	fi
}

glash_load_config() {
	ENABLED="$(glash_uci_get main.enabled 1)"
	LISTEN_PORT="$(glash_uci_get main.listen_port 9090)"
	CONFIG_DIR="$(glash_uci_get main.config_dir /etc/glash)"
	CORE_VARIANT="$(glash_uci_get main.core_variant official)"
	AUTO_DOWNLOAD_CORE="$(glash_uci_get main.auto_download_core 1)"
	GEODATA_LITE="$(glash_uci_get main.geodata_lite 1)"
	GITHUB_MIRROR="$(glash_uci_get main.github_mirror '')"
	START_TIMEOUT="$(glash_uci_get main.start_timeout 30s)"
	ALLOW_LUCI_IFRAME="$(glash_uci_get main.allow_luci_iframe 1)"
	LOW_MEMORY="$(glash_uci_get main.low_memory 1)"
	GLASH_MEM_LIMIT="$(glash_uci_get main.glash_mem_limit '')"
	MIHOMO_MEM_LIMIT="$(glash_uci_get main.mihomo_mem_limit '')"
	MIHOMO_GOGC="$(glash_uci_get main.mihomo_gogc '')"

	PROXY_MODE="$(glash_uci_get proxy.mode off)"
	TUN_DEVICE="$(glash_uci_get proxy.tun_device glash0)"
	TPROXY_PORT="$(glash_uci_get proxy.tproxy_port 7894)"
	ROUTING_MARK="$(glash_uci_get proxy.routing_mark 255)"
	FW_MARK="$(glash_uci_get proxy.fw_mark 128)"
	ROUTE_TABLE="$(glash_uci_get proxy.route_table 100)"
	IPV6_PROXY="$(glash_uci_get proxy.ipv6_proxy 0)"
	PROXY_ROUTER="$(glash_uci_get proxy.proxy_router 1)"
	BYPASS_QUIC="$(glash_uci_get proxy.bypass_quic 0)"
	DNS_MODE="$(glash_uci_get proxy.dns_mode none)"
	DNS_PORT="$(glash_uci_get proxy.dns_port 1053)"
	DNS_HIJACK="$(glash_uci_get proxy.dns_hijack 1)"

	# Sanitize numeric / identifier parameters to prevent shell or nft syntax injection.
	case "$LISTEN_PORT" in ''|*[!0-9]*) LISTEN_PORT=9090 ;; esac
	case "$TPROXY_PORT" in ''|*[!0-9]*) TPROXY_PORT=7894 ;; esac
	case "$DNS_PORT" in ''|*[!0-9]*) DNS_PORT=1053 ;; esac
	case "$ROUTING_MARK" in ''|*[!0-9]*) ROUTING_MARK=255 ;; esac
	case "$FW_MARK" in ''|*[!0-9]*) FW_MARK=128 ;; esac
	case "$ROUTE_TABLE" in ''|*[!0-9]*) ROUTE_TABLE=100 ;; esac
	if [ "$ROUTING_MARK" = "$FW_MARK" ]; then
		ROUTING_MARK=255
		FW_MARK=128
	fi
	TUN_DEVICE="$(printf '%s\n' "$TUN_DEVICE" | awk 'NR==1 { gsub(/[^a-zA-Z0-9_-]/, ""); print substr($0, 1, 15) }')"
	[ -n "$TUN_DEVICE" ] || TUN_DEVICE="glash0"
}

glash_resolve_mihomo_bin() {
	local cfg_dir="${1:-/etc/glash}"
	if [ -x "${cfg_dir}/glash/bin/mihomo" ]; then
		printf '%s' "${cfg_dir}/glash/bin/mihomo"
	elif [ -x "/usr/libexec/glash/mihomo" ]; then
		printf '%s' "/usr/libexec/glash/mihomo"
	elif [ -x "/usr/bin/mihomo" ]; then
		printf '%s' "/usr/bin/mihomo"
	else
		printf '%s' "/usr/libexec/glash/mihomo"
	fi
}

glash_mihomo_running() {
	if [ -f "$GLASH_PID_FILE" ]; then
		local pid
		pid="$(cat "$GLASH_PID_FILE" 2>/dev/null | tr -cd '0-9')"
		if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
			return 0
		fi
	fi
	return 1
}

glash_detect_mihomo_arch() {
	local raw
	raw="$(uname -m 2>/dev/null || echo '')"
	case "$raw" in
		x86_64|amd64) printf '%s' "amd64-compatible" ;;
		aarch64|arm64) printf '%s' "arm64" ;;
		armv7l|armv7*) printf '%s' "armv7" ;;
		*) printf '%s' "" ;;
	esac
}

glash_apply_mirror() {
	local raw_url="$1"
	local mirror="$2"
	mirror="$(printf '%s' "$mirror" | sed 's/[[:space:]]//g; s:/*$::')"
	if [ -n "$mirror" ]; then
		printf '%s/%s' "$mirror" "$raw_url"
	else
		printf '%s' "$raw_url"
	fi
}
