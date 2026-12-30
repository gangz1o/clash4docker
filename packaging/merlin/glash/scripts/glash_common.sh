#!/bin/sh
# Shared helpers for glash Koolcenter (Asuswrt-Merlin / ASUSWRT) plugin.
# Compatible with BusyBox ash on Broadcom HND (e.g. RT-BE88U), MTK, QCA, IPQ64.

export KSROOT=/koolshare
if [ -f /koolshare/scripts/base.sh ]; then
	# Preserve caller's positional args when sourced from scripts that inspect $1/$2.
	_GLASH_ORIG_1="${1:-}"
	_GLASH_ORIG_2="${2:-}"
	# shellcheck disable=SC1091
	. /koolshare/scripts/base.sh
fi

GLASH_BIN="/koolshare/bin/glashd"
GLASH_TMP_RUNTIME="/tmp/glash-runtime"
GLASH_PID_FILE="/var/run/glashd.pid"
GLASH_MIHOMO_PID_FILE="/var/run/glash-mihomo.pid"
GLASH_LOG_FILE="/tmp/glash-merlin.log"
GLASH_DAEMON_LOG="/tmp/glashd.log"
GLASH_SUBMIT_LOG="/tmp/upload/glash_submit_log.txt"
GLASH_RUN_LOG_EXPORT="/tmp/upload/glash_run_log.txt"
GLASH_STATUS_JSON="/tmp/upload/glash_status.json"
GLASH_FW_STATE="/var/run/glash-fw.state"
GLASH_DNSMASQ_ACTIVE="/var/run/glash-dnsmasq.active"
GLASH_DNSMASQ_STATE="/var/run/glash-dnsmasq.state"
GLASH_CORE_LOCK="/var/run/glash-core-dl.lock"
GLASH_CTL_LOCK="/var/run/glash-ctl.lock"

glash_log() {
	local level="$1"
	shift
	local msg="$*"
	local ts
	ts="$(TZ=UTC-8 date '+%Y-%m-%d %H:%M:%S' 2>/dev/null || date '+%Y-%m-%d %H:%M:%S' 2>/dev/null || echo '')"
	logger -t glash "$msg" 2>/dev/null || true
	printf '%s [%s] %s\n' "$ts" "$level" "$msg" >> "$GLASH_LOG_FILE" 2>/dev/null || true
	if [ -f "$GLASH_LOG_FILE" ]; then
		local lines
		lines="$(wc -l < "$GLASH_LOG_FILE" 2>/dev/null || echo 0)"
		if [ "${lines:-0}" -gt 300 ]; then
			tail -n 200 "$GLASH_LOG_FILE" > "${GLASH_LOG_FILE}.tmp" 2>/dev/null && \
				mv -f "${GLASH_LOG_FILE}.tmp" "$GLASH_LOG_FILE" 2>/dev/null || true
		fi
	fi
}

glash_db_get() {
	local key="$1"
	local def="$2"
	local val
	val="$(dbus get "$key" 2>/dev/null || true)"
	if [ -n "$val" ]; then
		printf '%s' "$val"
	else
		printf '%s' "$def"
	fi
}

glash_mem_total_mb() {
	awk '/^MemTotal:/ { printf "%d", int($2 / 1024); exit }' /proc/meminfo 2>/dev/null || echo 512
}

glash_detect_ca_bundle() {
	local p
	for p in \
		/etc/ssl/certs/ca-certificates.crt \
		/rom/etc/ssl/certs/ca-certificates.crt \
		/etc/ssl/cert.pem \
		/jffs/ssl/certs/ca-certificates.crt \
		/koolshare/ssl/ca-certificates.crt \
		/opt/etc/ssl/certs/ca-certificates.crt
	do
		if [ -s "$p" ]; then
			printf '%s' "$p"
			return 0
		fi
	done
	return 1
}

glash_sanitize_path() {
	local raw="$1"
	local def="$2"
	raw="$(printf '%s' "$raw" | tr -cd 'a-zA-Z0-9_./-')"
	case "$raw" in
		/*)
			# Disallow path traversal segments.
			case "$raw" in
				*..* ) printf '%s' "$def" ;;
				/ ) printf '%s' "$def" ;;
				*) printf '%s' "${raw%/}" ;;
			esac
			;;
		*)
			printf '%s' "$def"
			;;
	esac
}

glash_load_config() {
	local mem_mb
	mem_mb="$(glash_mem_total_mb)"
	local def_low_mem="0"
	# Leave memory limits empty by default so glashd memguard auto-scales cleanly from /proc/meminfo
	# (explicit user dbus overrides remain honored).
	local def_glash_mem=""
	local def_mihomo_mem=""
	local def_mihomo_gogc=""
	if [ "${mem_mb:-512}" -lt 900 ]; then
		def_low_mem="1"
	fi

	ENABLED="$(glash_db_get glash_enable 1)"
	LISTEN_PORT="$(glash_db_get glash_listen_port 9090)"
	DATA_DIR="$(glash_sanitize_path "$(glash_db_get glash_data_dir /koolshare/glash)" /koolshare/glash)"
	CORE_STORAGE="$(glash_db_get glash_core_storage tmp)"
	CORE_VARIANT="$(glash_db_get glash_core_variant official)"
	AUTO_DOWNLOAD_CORE="$(glash_db_get glash_auto_download_core 1)"
	GEODATA_LITE="$(glash_db_get glash_geodata_lite 1)"
	GITHUB_MIRROR="$(glash_db_get glash_github_mirror '')"
	START_TIMEOUT="$(glash_db_get glash_start_timeout 30s)"
	ALLOW_IFRAME="$(glash_db_get glash_allow_iframe 1)"
	WATCHDOG_CRON="$(glash_db_get glash_watchdog_cron 1)"

	LOW_MEMORY="$(glash_db_get glash_low_memory "$def_low_mem")"
	GLASH_MEM_LIMIT="$(glash_db_get glash_mem_limit "$def_glash_mem")"
	MIHOMO_MEM_LIMIT="$(glash_db_get glash_mihomo_mem_limit "$def_mihomo_mem")"
	MIHOMO_GOGC="$(glash_db_get glash_mihomo_gogc "$def_mihomo_gogc")"

	PROXY_MODE="$(glash_db_get glash_proxy_mode off)"
	TUN_DEVICE="$(glash_db_get glash_tun_device glash0)"
	REDIR_PORT="$(glash_db_get glash_redir_port 7893)"
	TPROXY_PORT="$(glash_db_get glash_tproxy_port 7894)"
	ROUTING_MARK="$(glash_db_get glash_routing_mark 255)"
	FW_MARK="$(glash_db_get glash_fw_mark 256)"
	ROUTE_TABLE="$(glash_db_get glash_route_table 100)"
	IPV6_PROXY="$(glash_db_get glash_ipv6_proxy 0)"
	PROXY_ROUTER="$(glash_db_get glash_proxy_router 1)"
	BYPASS_QUIC="$(glash_db_get glash_bypass_quic 0)"
	BYPASS_LAN_IPS="$(glash_db_get glash_bypass_lan_ips '')"
	BYPASS_DST_IPS="$(glash_db_get glash_bypass_dst_ips '')"

	DNS_MODE="$(glash_db_get glash_dns_mode none)"
	DNS_PORT="$(glash_db_get glash_dns_port 1053)"
	DNS_HIJACK="$(glash_db_get glash_dns_hijack 1)"

	case "$CORE_STORAGE" in tmp|data) ;; *) CORE_STORAGE=tmp ;; esac

	CONFIG_DIR="${DATA_DIR}/config"
	if [ "$CORE_STORAGE" = "tmp" ]; then
		GEODATA_DIR="${GLASH_TMP_RUNTIME}/geodata"
	else
		GEODATA_DIR="${DATA_DIR}/geodata"
	fi

	# Sanitize numeric / enum fields to prevent shell or iptables syntax issues.
	case "$ENABLED" in 0|1) ;; *) ENABLED=1 ;; esac
	case "$LISTEN_PORT" in ''|*[!0-9]*) LISTEN_PORT=9090 ;; esac
	case "$REDIR_PORT" in ''|*[!0-9]*) REDIR_PORT=7893 ;; esac
	case "$TPROXY_PORT" in ''|*[!0-9]*) TPROXY_PORT=7894 ;; esac
	case "$DNS_PORT" in ''|*[!0-9]*) DNS_PORT=1053 ;; esac
	case "$ROUTING_MARK" in ''|*[!0-9]*) ROUTING_MARK=255 ;; esac
	case "$FW_MARK" in ''|*[!0-9]*) FW_MARK=256 ;; esac
	case "$ROUTE_TABLE" in ''|*[!0-9]*) ROUTE_TABLE=100 ;; esac
	if [ "$ROUTING_MARK" = "$FW_MARK" ]; then
		ROUTING_MARK=255
		FW_MARK=256
	fi

	case "$CORE_VARIANT" in official|smart) ;; *) CORE_VARIANT=official ;; esac
	case "$PROXY_MODE" in off|tun|redir-tproxy|tproxy|redir) ;; *) PROXY_MODE=off ;; esac
	case "$DNS_MODE" in none|dnsmasq) ;; *) DNS_MODE=none ;; esac

	TUN_DEVICE="$(printf '%s\n' "$TUN_DEVICE" | awk 'NR==1 { gsub(/[^a-zA-Z0-9_-]/, ""); print substr($0, 1, 15) }')"
	[ -n "$TUN_DEVICE" ] || TUN_DEVICE="glash0"

	GLASH_MEM_LIMIT="$(printf '%s' "$GLASH_MEM_LIMIT" | tr -cd '0-9A-Za-z')"
	MIHOMO_MEM_LIMIT="$(printf '%s' "$MIHOMO_MEM_LIMIT" | tr -cd '0-9A-Za-z')"
	case "$MIHOMO_GOGC" in ''|*[!0-9]*) MIHOMO_GOGC="$def_mihomo_gogc" ;; esac
	START_TIMEOUT="$(printf '%s' "$START_TIMEOUT" | tr -cd '0-9smh')"
	[ -n "$START_TIMEOUT" ] || START_TIMEOUT="30s"
}

glash_resolve_mihomo_bin() {
	local cfg_dir="${1:-$CONFIG_DIR}"
	local data_dir="${2:-$DATA_DIR}"
	if [ "${CORE_STORAGE:-tmp}" = "tmp" ]; then
		printf '%s' "${GLASH_TMP_RUNTIME}/bin/mihomo"
		return 0
	fi
	if [ -x "${cfg_dir}/glash/bin/mihomo" ]; then
		printf '%s' "${cfg_dir}/glash/bin/mihomo"
	elif [ -x "${data_dir}/bin/mihomo" ]; then
		printf '%s' "${data_dir}/bin/mihomo"
	elif [ -x "/koolshare/bin/mihomo" ]; then
		printf '%s' "/koolshare/bin/mihomo"
	else
		printf '%s' "${cfg_dir}/glash/bin/mihomo"
	fi
}

glash_core_storage_avail_mb() {
	if [ "${CORE_STORAGE:-tmp}" = "tmp" ]; then
		glash_df_avail_mb /tmp
	else
		glash_df_avail_mb "$DATA_DIR"
	fi
}

glash_glashd_pid() {
	local pid=""
	if [ -f "$GLASH_PID_FILE" ]; then
		pid="$(tr -cd '0-9' < "$GLASH_PID_FILE" 2>/dev/null)"
		if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
			if grep -q "glashd" "/proc/${pid}/cmdline" 2>/dev/null; then
				printf '%s' "$pid"
				return 0
			fi
		fi
	fi
	pid="$(pidof glashd 2>/dev/null | awk '{print $1}')"
	if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
		printf '%s' "$pid"
		return 0
	fi
	return 1
}

glash_mihomo_pid() {
	local pid=""
	if [ -f "$GLASH_MIHOMO_PID_FILE" ]; then
		pid="$(tr -cd '0-9' < "$GLASH_MIHOMO_PID_FILE" 2>/dev/null)"
		if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
			printf '%s' "$pid"
			return 0
		fi
	fi
	return 1
}

glash_mihomo_running() {
	glash_mihomo_pid >/dev/null 2>&1
}

glash_detect_mihomo_arch() {
	local raw
	raw="$(uname -m 2>/dev/null || echo '')"
	case "$raw" in
		aarch64|arm64) printf '%s' "arm64" ;;
		armv7l|armv7*) printf '%s' "armv7" ;;
		x86_64|amd64) printf '%s' "amd64-compatible" ;;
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

glash_list_usb_mounts() {
	local mp
	for mp in /tmp/mnt/*; do
		[ -d "$mp" ] || continue
		if mountpoint -q "$mp" 2>/dev/null || awk -v p="$mp" '$2==p{found=1} END{exit !found}' /proc/mounts 2>/dev/null; then
			printf '%s\n' "$mp"
		fi
	done
}

glash_df_avail_mb() {
	local target="$1"
	while [ -n "$target" ] && [ "$target" != "/" ] && [ ! -e "$target" ]; do
		target="$(dirname "$target")"
	done
	[ -e "$target" ] || target="/jffs"
	df -k "$target" 2>/dev/null | awk 'NR==2 { printf "%d", int($4 / 1024) }'
}

glash_lan_ip() {
	local ip
	ip="$(nvram get lan_ipaddr 2>/dev/null || true)"
	[ -n "$ip" ] || ip="192.168.50.1"
	printf '%s' "$ip"
}

glash_lan_cidrs() {
	local lan_if lan_ip
	lan_if="$(nvram get lan_ifname 2>/dev/null || true)"
	lan_ip="$(glash_lan_ip)"
	{
		if command -v ip >/dev/null 2>&1; then
			ip -4 route show 2>/dev/null | awk -v lan_if="$lan_if" '
				$2 == "dev" && ($3 ~ /^br/ || (lan_if != "" && $3 == lan_if)) && $1 ~ /^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+\/[0-9]+$/ && $1 !~ /^0\./ {
					print $1
				}
			'
		fi
		[ -n "$lan_ip" ] && printf '%s/32\n' "$lan_ip"
	} | awk 'NF && !seen[$0]++'
}
