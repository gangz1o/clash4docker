#!/bin/sh
# Emits structured JSON status for LuCI rpcd (luci.glash) and CLI diagnostics.

. /usr/share/glash/common.sh
. /usr/share/libubox/jshn.sh

glash_load_config

read_rss_kb() {
	local pid="$1"
	[ -n "$pid" ] && [ -r "/proc/${pid}/status" ] || { printf '0'; return; }
	awk '/^VmRSS:/{print $2; exit}' "/proc/${pid}/status" 2>/dev/null || printf '0'
}

glashd_pid="$(pidof glashd 2>/dev/null | awk '{print $1}')"
glashd_running=0
[ -n "$glashd_pid" ] && kill -0 "$glashd_pid" 2>/dev/null && glashd_running=1
glashd_rss="$(read_rss_kb "$glashd_pid")"
glashd_ver=""
if [ -x /usr/bin/glashd ]; then
	glashd_ver="$(/usr/bin/glashd --version 2>/dev/null | head -n 1)"
fi

mihomo_bin="$(glash_resolve_mihomo_bin "$CONFIG_DIR")"
mihomo_installed=0
mihomo_ver=""
if [ -x "$mihomo_bin" ]; then
	mihomo_installed=1
	mihomo_ver="$("$mihomo_bin" -v 2>/dev/null | head -n 1)"
fi

mihomo_pid=""
mihomo_running=0
if [ -f "$GLASH_PID_FILE" ]; then
	mihomo_pid="$(cat "$GLASH_PID_FILE" 2>/dev/null | tr -cd '0-9')"
	if [ -n "$mihomo_pid" ] && kill -0 "$mihomo_pid" 2>/dev/null; then
		mihomo_running=1
	else
		mihomo_pid=""
	fi
fi
mihomo_rss="$(read_rss_kb "$mihomo_pid")"

health_ok=0
app_mode=""
if [ "$glashd_running" = "1" ] && command -v curl >/dev/null 2>&1; then
	health_json="$(curl -fsS --connect-timeout 1 --max-time 2 "http://127.0.0.1:${LISTEN_PORT}/healthz" 2>/dev/null || true)"
	if [ -n "$health_json" ]; then
		health_ok=1
		if command -v jsonfilter >/dev/null 2>&1; then
			app_mode="$(printf '%s' "$health_json" | jsonfilter -e '@.mode' 2>/dev/null || true)"
		fi
	fi
fi

fw_active=0
if [ -f "$GLASH_FW_STATE" ]; then
	fw_active=1
fi
dnsmasq_active=0
if [ -f "$GLASH_DNSMASQ_STATE" ]; then
	dnsmasq_active=1
fi

tun_present=0
[ -c /dev/net/tun ] && tun_present=1

nft_present=0
command -v nft >/dev/null 2>&1 && nft_present=1

tproxy_mod=0
if [ -d /sys/module/nft_tproxy ] || [ -d /sys/module/nf_tproxy_ipv4 ] || \
   [ -f /etc/modules.d/nft-tproxy ] || grep -q 'nft_tproxy' /proc/modules 2>/dev/null; then
	tproxy_mod=1
fi

flow_offloading=0
if [ "$(uci -q get firewall.@defaults[0].flow_offloading 2>/dev/null)" = "1" ] || \
   [ "$(uci -q get firewall.@defaults[0].flow_offloading_hw 2>/dev/null)" = "1" ]; then
	flow_offloading=1
fi

core_downloading=0
if [ -d "$GLASH_CORE_LOCK" ]; then
	dl_pid="$(cat "${GLASH_CORE_LOCK}/pid" 2>/dev/null | tr -cd '0-9')"
	if [ -n "$dl_pid" ] && kill -0 "$dl_pid" 2>/dev/null; then
		core_downloading=1
	fi
fi

geodata_ready=0
if [ -s "${CONFIG_DIR}/geoip.metadb" ] || [ -s "${GLASH_GEODATA_DIR}/geoip.metadb" ]; then
	if [ "${GEODATA_LITE:-1}" = "1" ] || [ -s "${CONFIG_DIR}/geosite.dat" ] || [ -s "${GLASH_GEODATA_DIR}/geosite.dat" ]; then
		geodata_ready=1
	fi
fi

json_init
json_add_boolean "enabled" "$ENABLED"
json_add_boolean "glashd_running" "$glashd_running"
json_add_string "glashd_pid" "${glashd_pid:-}"
json_add_string "glashd_version" "${glashd_ver:-}"
json_add_int "glashd_rss_kb" "${glashd_rss:-0}"
json_add_boolean "mihomo_installed" "$mihomo_installed"
json_add_boolean "mihomo_running" "$mihomo_running"
json_add_string "mihomo_pid" "${mihomo_pid:-}"
json_add_string "mihomo_version" "${mihomo_ver:-}"
json_add_string "mihomo_bin" "$mihomo_bin"
json_add_int "mihomo_rss_kb" "${mihomo_rss:-0}"
json_add_boolean "health_ok" "$health_ok"
json_add_string "app_mode" "${app_mode:-}"
json_add_int "listen_port" "$LISTEN_PORT"
json_add_boolean "allow_luci_iframe" "$ALLOW_LUCI_IFRAME"
json_add_string "proxy_mode" "$PROXY_MODE"
json_add_string "dns_mode" "$DNS_MODE"
json_add_string "core_variant" "$CORE_VARIANT"
json_add_boolean "fw_active" "$fw_active"
json_add_boolean "dnsmasq_active" "$dnsmasq_active"
json_add_boolean "tun_present" "$tun_present"
json_add_boolean "nft_present" "$nft_present"
json_add_boolean "tproxy_mod" "$tproxy_mod"
json_add_boolean "flow_offloading" "$flow_offloading"
json_add_boolean "core_downloading" "$core_downloading"
json_add_boolean "geodata_ready" "$geodata_ready"
json_dump
