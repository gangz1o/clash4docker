#!/bin/sh
# Non-destructive Asuswrt-Merlin / Koolcenter dnsmasq upstream forwarding manager for glash.
# Primary path (Asuswrt-Merlin / Koolcenter Merlin mod):
#   Hooks /jffs/scripts/dnsmasq.postconf gated by RAM-backed /var/run/glash-dnsmasq.active,
#   stripping global servers-file/resolv-file/server/dnssec directives, pinning ASUS router admin
#   domains locally, validating with `dnsmasq --test`, and forwarding cleanly to 127.0.0.1#<DNS_PORT>.
#   Power loss automatically clears /var/run so router boots with normal ISP DNS.
# Fallback path (Koolcenter ASUSWRT stock mod without dnsmasq.postconf):
#   Only activates when /etc/dnsmasq.conf actually includes /jffs/configs/dnsmasq.d, validates via
#   `dnsmasq --test`, and auto-rolls back if dnsmasq fails to stay healthy.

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
		local hook_line='[ -x /koolshare/scripts/glash_dnsmasq.sh ] && /koolshare/scripts/glash_dnsmasq.sh postconf "$1" # glash-dns-hook'
		# Insert before a trailing `exit 0` if present (common in third-party Merlin scripts).
		if awk 'NF { last=$0 } END { exit !(last ~ /^[[:space:]]*exit[[:space:]]+0[[:space:]]*$/) }' "$POSTCONF_FILE" 2>/dev/null; then
			awk -v hl="$hook_line" '
				{ lines[NR] = $0; if (NF) last_nonempty = NR }
				END {
					for (i = 1; i <= NR; i++) {
						if (i == last_nonempty) print hl
						print lines[i]
					}
				}
			' "$POSTCONF_FILE" > "${POSTCONF_FILE}.tmp.$$" 2>/dev/null && \
				mv -f "${POSTCONF_FILE}.tmp.$$" "$POSTCONF_FILE" && \
				chmod 0755 "$POSTCONF_FILE"
		else
			printf '\n%s\n' "$hook_line" >> "$POSTCONF_FILE"
			chmod 0755 "$POSTCONF_FILE"
		fi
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

port_is_listening() {
	local port="$1"
	local hex_port
	hex_port="$(printf '%04X' "$port" 2>/dev/null || echo '')"
	[ -n "$hex_port" ] || return 1
	awk -v p=":${hex_port}" 'NR>1 {
		n = length($2);
		if (n >= 5 && toupper(substr($2, n - 4)) == p) { found = 1; exit 0 }
	} END { exit !found }' /proc/net/udp /proc/net/udp6 2>/dev/null
}

wait_for_mihomo_dns() {
	[ "${GLASH_SKIP_DNS_PROBE:-0}" = "1" ] && return 0
	local port="$1"
	local i=0
	while [ "$i" -lt 4 ]; do
		if port_is_listening "$port"; then
			return 0
		fi
		sleep 1
		i=$((i + 1))
	done
	return 1
}

runtime_uses_fakeip() {
	local cfg_file="${CONFIG_DIR}/config.yaml"
	[ -f "$cfg_file" ] || return 1
	grep -Eq "^[[:space:]]*enhanced-mode:[[:space:]]*['\"]?fake-ip['\"]?([[:space:]]|#|$)" "$cfg_file" 2>/dev/null
}

append_router_domain_pins() {
	local target_file="$1"
	local lan_ip="$2"
	[ -n "$lan_ip" ] || return 0
	grep -Eq '^address=/router\.asus\.com/' "$target_file" 2>/dev/null || \
		printf 'address=/router.asus.com/%s\n' "$lan_ip" >> "$target_file"
	grep -Eq '^address=/www\.asusrouter\.com/' "$target_file" 2>/dev/null || \
		printf 'address=/www.asusrouter.com/%s\n' "$lan_ip" >> "$target_file"
	grep -Eq '^address=/asusrouter\.com/' "$target_file" 2>/dev/null || \
		printf 'address=/asusrouter.com/%s\n' "$lan_ip" >> "$target_file"
}

handle_postconf() {
	local cfg="$1"
	[ -n "$cfg" ] && [ -f "$cfg" ] || return 0
	[ -f "$GLASH_DNSMASQ_ACTIVE" ] || return 0

	local dns_port="" lan_ip="" mihomo_pid=""
	# shellcheck disable=SC1090
	. "$GLASH_DNSMASQ_ACTIVE" 2>/dev/null || true
	case "$dns_port" in ''|*[!0-9]*) return 0 ;; esac

	# If Mihomo was running when DNS takeover activated and has since died,
	# refuse to point dnsmasq at a dead local port so the router keeps ISP DNS.
	if [ -n "$mihomo_pid" ] && ! kill -0 "$mihomo_pid" 2>/dev/null; then
		rm -f "$GLASH_DNSMASQ_ACTIVE" "$GLASH_DNSMASQ_STATE"
		return 0
	fi
	[ -n "$lan_ip" ] || lan_ip="$(glash_lan_ip)"

	local tmp_cfg="${cfg}.glash.$$"
	# Strip only global upstream directives and DNSSEC options (which fail against Mihomo/Fake-IP);
	# preserve domain-scoped server=/domain/ip and address=/domain/ip local rules.
	grep -Ev '^(servers-file=|resolv-file=|server=[^/]|no-resolv$|no-poll$|dnssec$|dnssec-check-unsigned$|trust-anchor=|proxy-dnssec$|# glash-dnsmasq-active)' "$cfg" > "$tmp_cfg" 2>/dev/null || true
	if [ ! -s "$tmp_cfg" ]; then
		rm -f "$tmp_cfg"
		return 0
	fi

	cat >> "$tmp_cfg" <<EOF
${ACTIVE_MARKER}
no-resolv
no-poll
server=127.0.0.1#${dns_port}
EOF
	append_router_domain_pins "$tmp_cfg" "$lan_ip"

	# Validate generated config before replacing /etc/dnsmasq.conf so dnsmasq/DHCP can never crash.
	if command -v dnsmasq >/dev/null 2>&1; then
		if ! dnsmasq --test -C "$tmp_cfg" >/dev/null 2>&1; then
			rm -f "$tmp_cfg"
			glash_log err "dnsmasq.postconf 生成的配置校验失败，已保留原厂配置以防断网"
			return 0
		fi
	fi

	mv -f "$tmp_cfg" "$cfg"
}

restart_merlin_dnsmasq() {
	local mode="${1:-}"
	local old_pid="" new_pid="" i=0
	old_pid="$(pidof dnsmasq 2>/dev/null || true)"

	if command -v service >/dev/null 2>&1; then
		service restart_dnsmasq >/dev/null 2>&1 || true
		# Asuswrt-Merlin `service restart_dnsmasq` notifies rc asynchronously; wait up to 4s for restart.
		while [ "$i" -lt 4 ]; do
			sleep 1
			i=$((i + 1))
			new_pid="$(pidof dnsmasq 2>/dev/null || true)"
			if [ "$mode" = "expect_postconf" ]; then
				if [ -n "$new_pid" ] && grep -Fq "$ACTIVE_MARKER" /etc/dnsmasq.conf 2>/dev/null; then
					break
				fi
			elif [ -n "$new_pid" ] && [ "$new_pid" != "$old_pid" ]; then
				break
			elif [ "$i" -ge 2 ] && [ -n "$new_pid" ]; then
				break
			fi
		done
	fi

	# Brief settle check only when activating takeover (skip extra sleep on cleanup).
	if [ "$mode" != "cleanup" ]; then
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
		restart_merlin_dnsmasq cleanup || true
		glash_log info "已恢复梅林 dnsmasq 默认上游 DNS"
	fi
}

apply_dnsmasq() {
	glash_load_config
	if [ "$ENABLED" != "1" ] || [ "$DNS_MODE" != "dnsmasq" ]; then
		cleanup_dnsmasq
		return 0
	fi

	# Defense-in-depth: never forward LAN DNS to a fake-ip resolver when transparent proxy is off.
	if [ "$PROXY_MODE" = "off" ] && runtime_uses_fakeip; then
		glash_log err "检测到透明代理已关闭但 Mihomo 处于 fake-ip 模式，为防止全网解析成黑洞 IP 已拒绝接管 dnsmasq（请重启服务让 glashd 自动切至 redir-host 或先开启透明代理）"
		cleanup_dnsmasq
		return 1
	fi

	# Pre-flight: verify Mihomo DNS UDP port is actually listening before pointing dnsmasq to it.
	if ! wait_for_mihomo_dns "$DNS_PORT"; then
		glash_log err "未检测到 Mihomo DNS 监听端口 127.0.0.1:${DNS_PORT}，已拒绝接管 dnsmasq 以防断网"
		cleanup_dnsmasq
		return 1
	fi

	local lan_ip mihomo_pid
	lan_ip="$(glash_lan_ip)"
	mihomo_pid="$(glash_mihomo_pid 2>/dev/null || true)"

	# Always clear any leftover drop-in before testing postconf path.
	rm -f "$DROPIN_FILE"

	# Skip futile postconf restart when jffs2_scripts is explicitly disabled (avoids double dnsmasq restart & timeout risk).
	local jffs_scripts
	jffs_scripts="$(nvram get jffs2_scripts 2>/dev/null || echo 1)"
	if [ "$jffs_scripts" != "0" ]; then
		cat > "$GLASH_DNSMASQ_ACTIVE" <<EOF
dns_port=${DNS_PORT}
lan_ip=${lan_ip}
mihomo_pid=${mihomo_pid}
EOF
		install_postconf_hook

		if ! restart_merlin_dnsmasq expect_postconf; then
			glash_log err "重启 dnsmasq 失败，已自动回滚上游接管配置以防断网"
			cleanup_dnsmasq
			return 1
		fi

		if grep -Fq "$ACTIVE_MARKER" /etc/dnsmasq.conf 2>/dev/null; then
			printf 'MODE=postconf\nDNS_PORT=%s\n' "$DNS_PORT" > "$GLASH_DNSMASQ_STATE"
			glash_log info "已通过 dnsmasq.postconf 将上游 DNS 转发至 127.0.0.1#${DNS_PORT}（断电自动恢复）"
			return 0
		fi
	fi

	# postconf did not take effect (e.g. jffs2_scripts=0 or stock-mod); clear active marker before drop-in fallback
	# so postconf and drop-in can never collide later.
	rm -f "$GLASH_DNSMASQ_ACTIVE"

	# Only use drop-in fallback when /etc/dnsmasq.conf actually loads conf-dir=/jffs/configs/dnsmasq.d.
	if grep -Fq "$DROPIN_DIR" /etc/dnsmasq.conf 2>/dev/null; then
		mkdir -p "$DROPIN_DIR"
		cat > "$DROPIN_FILE" <<EOF
# Managed by glash Merlin plugin - removed automatically on stop/boot.
no-resolv
no-poll
server=127.0.0.1#${DNS_PORT}
EOF
		append_router_domain_pins "$DROPIN_FILE" "$lan_ip"

		if command -v dnsmasq >/dev/null 2>&1; then
			if ! dnsmasq --test -C /etc/dnsmasq.conf >/dev/null 2>&1; then
				glash_log err "dnsmasq.d 配置校验失败，已自动回滚以防断网"
				cleanup_dnsmasq
				return 1
			fi
		fi
		if ! restart_merlin_dnsmasq; then
			glash_log err "dnsmasq.d 模式重启 dnsmasq 失败，已自动回滚"
			cleanup_dnsmasq
			return 1
		fi
		printf 'MODE=dropin\nDNS_PORT=%s\n' "$DNS_PORT" > "$GLASH_DNSMASQ_STATE"
		glash_log info "已通过 ${DROPIN_FILE} 将 dnsmasq 上游转发至 127.0.0.1#${DNS_PORT}"
		return 0
	fi

	glash_log warn "未检测到 dnsmasq.postconf 生效且 /etc/dnsmasq.conf 未加载 ${DROPIN_DIR}（请在「系统管理 → 系统设置」开启 Enable JFFS custom scripts and configs）"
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
