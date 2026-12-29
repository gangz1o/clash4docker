#!/bin/sh
# Non-destructive Asuswrt-Merlin / Koolcenter dnsmasq upstream forwarding manager for glash.
# Primary path (Asuswrt-Merlin / Koolcenter Merlin mod):
#   Hooks /jffs/scripts/dnsmasq.postconf gated by RAM-backed /var/run/glash-dnsmasq.active,
#   stripping servers-file=/resolv-file= and forwarding cleanly to 127.0.0.1#<DNS_PORT>.
#   Power loss automatically clears /var/run so router boots with normal ISP DNS.
# Fallback path (Koolcenter ASUSWRT stock mod without dnsmasq.postconf):
#   Writes /jffs/configs/dnsmasq.d/99-glash.conf and cleans it up on boot/stop/crash.

. /koolshare/scripts/glash_common.sh

POSTCONF_FILE="/jffs/scripts/dnsmasq.postconf"
DROPIN_DIR="/jffs/configs/dnsmasq.d"
DROPIN_FILE="${DROPIN_DIR}/99-glash.conf"
HOOK_MARKER="glash_dnsmasq.sh postconf"
ACTIVE_MARKER="# glash-dnsmasq-active"

install_postconf_hook() {
	mkdir -p /jffs/scripts
	if [ ! -f "$POSTCONF_FILE" ]; then
		cat > "$POSTCONF_FILE" <<'EOF'
#!/bin/sh
EOF
		chmod 0755 "$POSTCONF_FILE"
	fi
	if ! grep -Fq "$HOOK_MARKER" "$POSTCONF_FILE" 2>/dev/null; then
		printf '\n[ -x /koolshare/scripts/glash_dnsmasq.sh ] && /koolshare/scripts/glash_dnsmasq.sh postconf "$1" # glash-dns-hook\n' >> "$POSTCONF_FILE"
		chmod 0755 "$POSTCONF_FILE"
	fi
}

remove_postconf_hook() {
	[ -f "$POSTCONF_FILE" ] || return 0
	if grep -Fq "$HOOK_MARKER" "$POSTCONF_FILE" 2>/dev/null; then
		grep -Fv "$HOOK_MARKER" "$POSTCONF_FILE" > "${POSTCONF_FILE}.tmp.$$" 2>/dev/null && \
			mv -f "${POSTCONF_FILE}.tmp.$$" "$POSTCONF_FILE" && \
			chmod 0755 "$POSTCONF_FILE"
	fi
}

handle_postconf() {
	local cfg="$1"
	[ -n "$cfg" ] && [ -f "$cfg" ] || return 0
	[ -f "$GLASH_DNSMASQ_ACTIVE" ] || return 0

	local dns_port=""
	# shellcheck disable=SC1090
	. "$GLASH_DNSMASQ_ACTIVE" 2>/dev/null || true
	case "$dns_port" in ''|*[!0-9]*) return 0 ;; esac

	# Remove firmware upstream server/resolv directives so dnsmasq forwards exclusively to Mihomo.
	grep -Ev '^(servers-file=|resolv-file=|server=|no-resolv|no-poll|# glash-dnsmasq-active)' "$cfg" > "${cfg}.glash.$$" 2>/dev/null || return 0
	cat >> "${cfg}.glash.$$" <<EOF
${ACTIVE_MARKER}
no-resolv
no-poll
server=127.0.0.1#${dns_port}
EOF
	mv -f "${cfg}.glash.$$" "$cfg"
}

restart_merlin_dnsmasq() {
	if command -v service >/dev/null 2>&1; then
		service restart_dnsmasq >/dev/null 2>&1 || true
		sleep 1
	fi
	pidof dnsmasq >/dev/null 2>&1
}

cleanup_dnsmasq() {
	local changed=0
	if [ -f "$GLASH_DNSMASQ_ACTIVE" ]; then
		rm -f "$GLASH_DNSMASQ_ACTIVE"
		changed=1
	fi
	if [ -f "$DROPIN_FILE" ]; then
		rm -f "$DROPIN_FILE"
		changed=1
	fi
	if [ -f "$GLASH_DNSMASQ_STATE" ]; then
		rm -f "$GLASH_DNSMASQ_STATE"
		changed=1
	fi

	if [ "$changed" = "1" ]; then
		restart_merlin_dnsmasq || true
		glash_log info "已恢复梅林 dnsmasq 默认上游 DNS"
	fi
}

apply_dnsmasq() {
	glash_load_config
	if [ "$ENABLED" != "1" ] || [ "$DNS_MODE" != "dnsmasq" ]; then
		cleanup_dnsmasq
		return 0
	fi

	# Always clear any leftover drop-in before testing postconf path.
	rm -f "$DROPIN_FILE"

	printf 'dns_port=%s\n' "$DNS_PORT" > "$GLASH_DNSMASQ_ACTIVE"
	install_postconf_hook

	if ! restart_merlin_dnsmasq; then
		glash_log err "重启 dnsmasq 失败，已自动回滚上游接管配置以防断网"
		cleanup_dnsmasq
		return 1
	fi

	if grep -Fq "$ACTIVE_MARKER" /etc/dnsmasq.conf 2>/dev/null; then
		printf 'MODE=postconf\nDNS_PORT=%s\n' "$DNS_PORT" > "$GLASH_DNSMASQ_STATE"
		glash_log info "已通过 dnsmasq.postconf 将上游 DNS 转发至 127.0.0.1#${DNS_PORT}（断电自动恢复）"
		return 0
	fi

	# Fallback for stock-mod firmwares where rc does not execute /jffs/scripts/dnsmasq.postconf.
	if [ -d "$DROPIN_DIR" ] || grep -Fq "$DROPIN_DIR" /etc/dnsmasq.conf 2>/dev/null; then
		mkdir -p "$DROPIN_DIR"
		cat > "$DROPIN_FILE" <<EOF
# Managed by glash Merlin plugin - removed automatically on stop/boot.
no-resolv
no-poll
server=127.0.0.1#${DNS_PORT}
EOF
		if ! restart_merlin_dnsmasq; then
			glash_log err "dnsmasq.d 模式重启 dnsmasq 失败，已自动回滚"
			cleanup_dnsmasq
			return 1
		fi
		printf 'MODE=dropin\nDNS_PORT=%s\n' "$DNS_PORT" > "$GLASH_DNSMASQ_STATE"
		glash_log info "已通过 ${DROPIN_FILE} 将 dnsmasq 上游转发至 127.0.0.1#${DNS_PORT}"
		return 0
	fi

	glash_log warn "未检测到 dnsmasq.postconf 生效且无 /jffs/configs/dnsmasq.d（请在「系统管理 → 系统设置」开启 Enable JFFS custom scripts and configs）"
	cleanup_dnsmasq
	return 1
}

case "${1:-}" in
	apply|start|reload)
		apply_dnsmasq
		;;
	cleanup|stop|down)
		cleanup_dnsmasq
		;;
	uninstall)
		cleanup_dnsmasq
		remove_postconf_hook
		;;
	postconf)
		handle_postconf "${2:-}"
		;;
	*)
		echo "Usage: $0 {apply|cleanup|uninstall|postconf <file>}" >&2
		exit 1
		;;
esac
