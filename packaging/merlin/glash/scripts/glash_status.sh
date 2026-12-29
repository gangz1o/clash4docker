#!/bin/sh
# Fast status collector for glash Koolcenter Merlin Web UI.
# Writes structured JSON to /tmp/upload/glash_status.json (served via /_temp/glash_status.json).

. /koolshare/scripts/glash_common.sh
mkdir -p /tmp/upload

glash_load_config

OUT_FILE="$GLASH_STATUS_JSON"
TMP_FILE="${OUT_FILE}.tmp.$$"

jesc() {
	printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g' | tr -d '\r\n'
}

glashd_pid="$(glash_glashd_pid 2>/dev/null || true)"
glashd_running="false"
glashd_mem_kb="0"
if [ -n "$glashd_pid" ]; then
	glashd_running="true"
	glashd_mem_kb="$(awk '/^VmRSS:/ {print $2; exit}' "/proc/${glashd_pid}/status" 2>/dev/null || echo 0)"
	[ -n "$glashd_mem_kb" ] || glashd_mem_kb="0"
fi

mihomo_pid="$(glash_mihomo_pid 2>/dev/null || true)"
mihomo_running="false"
mihomo_mem_kb="0"
if [ -n "$mihomo_pid" ]; then
	mihomo_running="true"
	mihomo_mem_kb="$(awk '/^VmRSS:/ {print $2; exit}' "/proc/${mihomo_pid}/status" 2>/dev/null || echo 0)"
	[ -n "$mihomo_mem_kb" ] || mihomo_mem_kb="0"
fi

glashd_ver=""
[ -x "$GLASH_BIN" ] && glashd_ver="$("$GLASH_BIN" --version 2>/dev/null | head -n 1)"
plugin_ver="$(dbus get softcenter_module_glash_version 2>/dev/null || true)"
[ -n "$plugin_ver" ] || plugin_ver="$(dbus get glash_version 2>/dev/null || true)"

mihomo_bin="$(glash_resolve_mihomo_bin "$CONFIG_DIR" "$DATA_DIR")"
mihomo_installed="false"
mihomo_ver=""
if [ -x "$mihomo_bin" ]; then
	mihomo_installed="true"
	mihomo_ver="$("$mihomo_bin" -v 2>/dev/null | head -n 1)"
fi

core_downloading="false"
if [ -d "$GLASH_CORE_LOCK" ] && [ -f "${GLASH_CORE_LOCK}/pid" ]; then
	dl_pid="$(tr -cd '0-9' < "${GLASH_CORE_LOCK}/pid" 2>/dev/null)"
	if [ -n "$dl_pid" ] && kill -0 "$dl_pid" 2>/dev/null; then
		core_downloading="true"
	fi
fi

fw_active="false"
fw_mode="off"
if [ -f "$GLASH_FW_STATE" ]; then
	fw_active="true"
	fw_mode="$(awk -F= '/^STATE_MODE=/{print $2; exit}' "$GLASH_FW_STATE" 2>/dev/null || echo '')"
fi

dns_active="false"
dns_backend=""
if [ -f "$GLASH_DNSMASQ_STATE" ]; then
	dns_active="true"
	dns_backend="$(awk -F= '/^MODE=/{print $2; exit}' "$GLASH_DNSMASQ_STATE" 2>/dev/null || echo '')"
fi

tun_supported="false"
if [ -c /dev/net/tun ]; then
	tun_supported="true"
fi

tproxy_supported="false"
if { lsmod 2>/dev/null | grep -qi "tproxy"; } || { [ -f /proc/net/ip_tables_targets ] && grep -q "TPROXY" /proc/net/ip_tables_targets 2>/dev/null; }; then
	tproxy_supported="true"
fi

jffs_scripts_enabled="$(nvram get jffs2_scripts 2>/dev/null || echo 0)"
router_model="$(nvram get odmpid 2>/dev/null || true)"
[ -n "$router_model" ] || router_model="$(nvram get productid 2>/dev/null || true)"
arch="$(uname -m 2>/dev/null || echo unknown)"
kernel="$(uname -r 2>/dev/null || echo unknown)"
mem_total_mb="$(glash_mem_total_mb)"
jffs_avail_mb="$(glash_df_avail_mb /jffs)"
data_avail_mb="$(glash_df_avail_mb "$DATA_DIR")"
tmp_avail_mb="$(glash_df_avail_mb /tmp)"
lan_ip="$(glash_lan_ip)"

# Build JSON array of mounted USB paths so the UI can offer one-click USB storage selection.
usb_json="["
usb_first="1"
for mp in $(glash_list_usb_mounts); do
	avail="$(glash_df_avail_mb "$mp")"
	if [ "$usb_first" = "1" ]; then
		usb_first="0"
	else
		usb_json="${usb_json},"
	fi
	usb_json="${usb_json}{\"path\":\"$(jesc "${mp}/glash")\",\"mount\":\"$(jesc "$mp")\",\"avail_mb\":${avail:-0}}"
done
usb_json="${usb_json}]"

printf '{"glashd_running":%s,"glashd_pid":"%s","glashd_mem_kb":%s,"glashd_version":"%s","plugin_version":"%s","mihomo_installed":%s,"mihomo_running":%s,"mihomo_pid":"%s","mihomo_mem_kb":%s,"mihomo_version":"%s","mihomo_bin":"%s","core_downloading":%s,"core_storage":"%s","fw_active":%s,"fw_mode":"%s","dns_active":%s,"dns_backend":"%s","tun_supported":%s,"tproxy_supported":%s,"jffs_scripts_enabled":"%s","router_model":"%s","arch":"%s","kernel":"%s","mem_total_mb":%s,"jffs_avail_mb":%s,"data_dir":"%s","data_avail_mb":%s,"tmp_avail_mb":%s,"listen_port":%s,"lan_ip":"%s","proxy_mode":"%s","dns_mode":"%s","usb_mounts":%s}\n' \
	"$glashd_running" \
	"$(jesc "$glashd_pid")" \
	"$glashd_mem_kb" \
	"$(jesc "$glashd_ver")" \
	"$(jesc "$plugin_ver")" \
	"$mihomo_installed" \
	"$mihomo_running" \
	"$(jesc "$mihomo_pid")" \
	"$mihomo_mem_kb" \
	"$(jesc "$mihomo_ver")" \
	"$(jesc "$mihomo_bin")" \
	"$core_downloading" \
	"$(jesc "$CORE_STORAGE")" \
	"$fw_active" \
	"$(jesc "$fw_mode")" \
	"$dns_active" \
	"$(jesc "$dns_backend")" \
	"$tun_supported" \
	"$tproxy_supported" \
	"$(jesc "$jffs_scripts_enabled")" \
	"$(jesc "$router_model")" \
	"$(jesc "$arch")" \
	"$(jesc "$kernel")" \
	"${mem_total_mb:-0}" \
	"${jffs_avail_mb:-0}" \
	"$(jesc "$DATA_DIR")" \
	"${data_avail_mb:-0}" \
	"${tmp_avail_mb:-0}" \
	"$LISTEN_PORT" \
	"$(jesc "$lan_ip")" \
	"$(jesc "$PROXY_MODE")" \
	"$(jesc "$DNS_MODE")" \
	"$usb_json" > "$TMP_FILE"

mv -f "$TMP_FILE" "$OUT_FILE"

if [ -n "${ID:-}" ] && [ "$1" != "cli" ]; then
	if [ "$glashd_running" = "true" ]; then
		http_response "glashd 运行正常 (PID: ${glashd_pid})"
	else
		http_response "glashd 未运行"
	fi
fi
