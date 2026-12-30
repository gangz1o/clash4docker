#!/bin/sh
# Asuswrt-Merlin / Koolcenter iptables + ipset + policy-routing manager for glash.
# Supports 5 modes: off | tun | redir-tproxy | tproxy | redir.
# Designed for Broadcom HND (e.g. RT-BE88U 3006.102), MTK, QCA, and IPQ64 kernels.

. /koolshare/scripts/glash_common.sh

IPSET_BYPASS_V4="glash_bypass_v4"
IPSET_BYPASS_SRC_V4="glash_bypass_src_v4"
IPSET_BYPASS_V6="glash_bypass_v6"
IPSET_BYPASS_SRC_V6="glash_bypass_src_v6"

DEFAULT_BYPASS_V4="0.0.0.0/8 10.0.0.0/8 100.64.0.0/10 127.0.0.0/8 169.254.0.0/16 172.16.0.0/12 192.168.0.0/16 224.0.0.0/4 240.0.0.0/4"
DEFAULT_BYPASS_V6="::1/128 fc00::/7 fe80::/10 ff00::/8"

ipt_del_comment() {
	local cmd="$1"
	local table="$2"
	local chain="$3"
	local tag="$4"
	command -v "$cmd" >/dev/null 2>&1 || return 0
	# Delete by line number in reverse order to avoid shell quote/word-splitting mismatches across iptables versions.
	local nums num
	nums="$($cmd -t "$table" -L "$chain" --line-numbers -n 2>/dev/null | awk -v t="$tag" 'NR>2 && $1 ~ /^[0-9]+$/ && index($0, t) > 0 { print $1 }' | sort -rn)"
	[ -n "$nums" ] || return 0
	for num in $nums; do
		$cmd -t "$table" -D "$chain" "$num" 2>/dev/null || true
	done
}

ipt_drop_chain() {
	local cmd="$1"
	local table="$2"
	local chain="$3"
	command -v "$cmd" >/dev/null 2>&1 || return 0
	$cmd -t "$table" -F "$chain" 2>/dev/null || true
	$cmd -t "$table" -X "$chain" 2>/dev/null || true
}

cleanup_policy_routes() {
	local mark="$1"
	local table="$2"
	[ -n "$mark" ] || mark="256"
	[ -n "$table" ] || table="100"

	while ip -4 rule del fwmark "$mark" table "$table" 2>/dev/null; do :; done
	ip -4 route flush table "$table" 2>/dev/null || true

	while ip -6 rule del fwmark "$mark" table "$table" 2>/dev/null; do :; done
	ip -6 route flush table "$table" 2>/dev/null || true
}

cleanup_tun_bypass_rules() {
	local list="$1"
	[ -n "$list" ] || return 0
	local cidr
	for cidr in $list; do
		while ip -4 rule del from "$cidr" lookup main pref 90 2>/dev/null; do :; done
	done
}

cleanup_tun_lan_protect_rules() {
	local list="$1"
	[ -n "$list" ] || return 0
	local cidr
	for cidr in $list; do
		while ip -4 rule del to "$cidr" lookup main pref 80 2>/dev/null; do :; done
	done
}

cleanup_firewall() {
	glash_load_config
	local prev_mark="$FW_MARK"
	local prev_table="$ROUTE_TABLE"
	local prev_tun_bypass=""
	local prev_tun_lan_protect=""

	if [ -f "$GLASH_FW_STATE" ]; then
		# shellcheck disable=SC1090
		. "$GLASH_FW_STATE" 2>/dev/null || true
		[ -n "${STATE_FW_MARK:-}" ] && prev_mark="$STATE_FW_MARK"
		[ -n "${STATE_ROUTE_TABLE:-}" ] && prev_table="$STATE_ROUTE_TABLE"
		prev_tun_bypass="${STATE_TUN_BYPASS:-}"
		prev_tun_lan_protect="${STATE_TUN_LAN_PROTECT:-}"
	fi

	for cmd in iptables ip6tables; do
		command -v "$cmd" >/dev/null 2>&1 || continue
		ipt_del_comment "$cmd" filter INPUT "glash-"
		ipt_del_comment "$cmd" filter FORWARD "glash-"
		ipt_del_comment "$cmd" nat PREROUTING "glash-"
		ipt_del_comment "$cmd" nat OUTPUT "glash-"
		ipt_del_comment "$cmd" mangle PREROUTING "glash-"
		ipt_del_comment "$cmd" mangle OUTPUT "glash-"

		ipt_drop_chain "$cmd" nat GLASH_DNS
		ipt_drop_chain "$cmd" nat GLASH_TCP
		ipt_drop_chain "$cmd" nat GLASH_TCP_OUT
		ipt_drop_chain "$cmd" mangle GLASH_UDP
		ipt_drop_chain "$cmd" mangle GLASH_TPROXY
		ipt_drop_chain "$cmd" mangle GLASH_TPROXY_OUT
	done

	cleanup_policy_routes "$prev_mark" "$prev_table"
	if [ "$prev_mark" != "$FW_MARK" ] || [ "$prev_table" != "$ROUTE_TABLE" ]; then
		cleanup_policy_routes "$FW_MARK" "$ROUTE_TABLE"
	fi
	cleanup_tun_bypass_rules "$prev_tun_bypass"
	cleanup_tun_lan_protect_rules "$prev_tun_lan_protect"

	if command -v ipset >/dev/null 2>&1; then
		ipset destroy "$IPSET_BYPASS_V4" 2>/dev/null || true
		ipset destroy "$IPSET_BYPASS_SRC_V4" 2>/dev/null || true
		ipset destroy "$IPSET_BYPASS_V6" 2>/dev/null || true
		ipset destroy "$IPSET_BYPASS_SRC_V6" 2>/dev/null || true
	fi

	rm -f "$GLASH_FW_STATE"
	glash_log info "已清理梅林 iptables 透明代理规则与策略路由"
}

sanitize_cidr_list() {
	printf '%s\n' "$1" | awk '
		{
			gsub(/[,;\t\r\n]+/, " ")
			n = split($0, parts, " ")
			for (i = 1; i <= n; i++) {
				v = parts[i]
				gsub(/^["'\'']+|["'\'']+$/, "", v)
				if ((v ~ /^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+(\/[0-9]+)?$/ || ((v ~ /::/ || v ~ /[0-9a-fA-F]:[0-9a-fA-F]/) && v ~ /^[0-9a-fA-F:.]+(\/[0-9]+)?$/)) && !seen[v]++) print v
			}
		}
	'
}

collect_wan_ipv4() {
	local ip
	for key in wan0_ipaddr wan0_realip_ip wan1_ipaddr wan1_realip_ip; do
		ip="$(nvram get "$key" 2>/dev/null || true)"
		case "$ip" in
			""|0.0.0.0) ;;
			*[!0-9.]*) ;;
			*) printf '%s/32\n' "$ip" ;;
		esac
	done | awk 'NF && !seen[$0]++'
}

collect_lan_ifaces() {
	# br+ covers br0 and Asuswrt 3006 SDN/Guest Network Pro bridges (br52, br53, ...).
	local lan_if
	lan_if="$(nvram get lan_ifname 2>/dev/null || true)"
	printf 'br+\n'
	if [ -n "$lan_if" ]; then
		case "$lan_if" in
			br*) ;;
			*) printf '%s\n' "$lan_if" ;;
		esac
	fi
}

setup_bypass_ipsets_v4() {
	modprobe ip_set >/dev/null 2>&1 || true
	modprobe ip_set_hash_net >/dev/null 2>&1 || true
	modprobe xt_set >/dev/null 2>&1 || true
	modprobe xt_comment >/dev/null 2>&1 || true

	local has_ipset=0
	if command -v ipset >/dev/null 2>&1; then
		if ipset create "$IPSET_BYPASS_V4" hash:net -exist 2>/dev/null; then
			ipset flush "$IPSET_BYPASS_V4" 2>/dev/null || true
			local cidr
			for cidr in $DEFAULT_BYPASS_V4 $(glash_lan_cidrs) $(collect_wan_ipv4) $(sanitize_cidr_list "$BYPASS_DST_IPS"); do
				ipset add "$IPSET_BYPASS_V4" "$cidr" -exist 2>/dev/null || true
			done

			# Verify xt_set actually works in iptables; otherwise fall back to explicit CIDR rules
			# so a missing xt_set module can never leave chains without LAN lockout protection.
			ipt_drop_chain iptables nat GLASH_SET_TEST
			if iptables -t nat -N GLASH_SET_TEST >/dev/null 2>&1 && \
			   iptables -t nat -A GLASH_SET_TEST -m set --match-set "$IPSET_BYPASS_V4" dst -j RETURN >/dev/null 2>&1; then
				has_ipset=1
			fi
			ipt_drop_chain iptables nat GLASH_SET_TEST

			if [ "$has_ipset" = "1" ]; then
				local src_list
				src_list="$(sanitize_cidr_list "$BYPASS_LAN_IPS")"
				if [ -n "$src_list" ]; then
					if ipset create "$IPSET_BYPASS_SRC_V4" hash:net -exist 2>/dev/null; then
						ipset flush "$IPSET_BYPASS_SRC_V4" 2>/dev/null || true
						for cidr in $src_list; do
							ipset add "$IPSET_BYPASS_SRC_V4" "$cidr" -exist 2>/dev/null || true
						done
					fi
				fi
			fi
		fi
	fi
	printf '%s' "$has_ipset"
}

add_bypass_v4_rules() {
	local table="$1"
	local chain="$2"
	local has_ipset="$3"
	local include_src="$4"
	local cidr

	# Unconditional, zero-dependency router & LAN anti-lockout rules first.
	iptables -t "$table" -A "$chain" -d 127.0.0.0/8 -j RETURN
	iptables -t "$table" -A "$chain" -m addrtype --dst-type LOCAL -j RETURN 2>/dev/null || true
	for cidr in $(glash_lan_cidrs); do
		iptables -t "$table" -A "$chain" -d "$cidr" -j RETURN
	done

	local dst_set_ok=0
	if [ "$has_ipset" = "1" ]; then
		if iptables -t "$table" -A "$chain" -m set --match-set "$IPSET_BYPASS_V4" dst -j RETURN 2>/dev/null; then
			dst_set_ok=1
		fi
	fi
	if [ "$dst_set_ok" != "1" ]; then
		for cidr in $DEFAULT_BYPASS_V4 $(collect_wan_ipv4) $(sanitize_cidr_list "$BYPASS_DST_IPS"); do
			iptables -t "$table" -A "$chain" -d "$cidr" -j RETURN
		done
	fi

	if [ "$include_src" = "1" ]; then
		local src_set_ok=0
		if [ "$has_ipset" = "1" ] && ipset list "$IPSET_BYPASS_SRC_V4" >/dev/null 2>&1; then
			if iptables -t "$table" -A "$chain" -m set --match-set "$IPSET_BYPASS_SRC_V4" src -j RETURN 2>/dev/null; then
				src_set_ok=1
			fi
		fi
		if [ "$src_set_ok" != "1" ]; then
			for cidr in $(sanitize_cidr_list "$BYPASS_LAN_IPS"); do
				iptables -t "$table" -A "$chain" -s "$cidr" -j RETURN
			done
		fi
	fi
}

apply_dns_hijack() {
	[ "$DNS_HIJACK" = "1" ] || return 0
	[ "$DNS_MODE" != "none" ] || return 0

	local target_port="$DNS_PORT"
	if [ "$DNS_MODE" = "dnsmasq" ]; then
		target_port="53"
	fi
	local lan_ip
	lan_ip="$(glash_lan_ip)"

	ipt_del_comment iptables nat PREROUTING "glash-dns"
	ipt_drop_chain iptables nat GLASH_DNS
	iptables -t nat -N GLASH_DNS

	# Skip packets already destined to the router itself when dnsmasq handles port 53.
	if [ "$DNS_MODE" = "dnsmasq" ] && [ -n "$lan_ip" ]; then
		iptables -t nat -A GLASH_DNS -d "${lan_ip}/32" -j RETURN
	fi
	local cidr
	for cidr in $(sanitize_cidr_list "$BYPASS_LAN_IPS"); do
		iptables -t nat -A GLASH_DNS -s "$cidr" -j RETURN
	done
	iptables -t nat -A GLASH_DNS -p udp --dport 53 -j REDIRECT --to-ports "$target_port"
	iptables -t nat -A GLASH_DNS -p tcp --dport 53 -j REDIRECT --to-ports "$target_port"

	local iface
	for iface in $(collect_lan_ifaces); do
		iptables -t nat -I PREROUTING -i "$iface" -p udp --dport 53 -j GLASH_DNS -m comment --comment "glash-dns"
		iptables -t nat -I PREROUTING -i "$iface" -p tcp --dport 53 -j GLASH_DNS -m comment --comment "glash-dns"
	done
}

probe_tproxy_support() {
	modprobe xt_TPROXY >/dev/null 2>&1 || true
	modprobe nf_tproxy_ipv4 >/dev/null 2>&1 || true
	if iptables -t mangle -N GLASH_TP_TEST >/dev/null 2>&1; then
		if iptables -t mangle -A GLASH_TP_TEST -p udp -j TPROXY --on-port "$TPROXY_PORT" --tproxy-mark "$FW_MARK" >/dev/null 2>&1; then
			ipt_drop_chain iptables mangle GLASH_TP_TEST
			return 0
		fi
		ipt_drop_chain iptables mangle GLASH_TP_TEST
	fi
	return 1
}

apply_tun_mode() {
	modprobe tun >/dev/null 2>&1 || true
	if [ ! -c /dev/net/tun ]; then
		glash_log err "未检测到 /dev/net/tun，当前内核不支持 TUN 模式（请切换至 redir-tproxy 或 redir 模式）"
		return 1
	fi

	sysctl -w net.ipv4.ip_forward=1 >/dev/null 2>&1 || true
	sysctl -w net.ipv4.conf.all.rp_filter=0 >/dev/null 2>&1 || true
	sysctl -w "net.ipv4.conf.${TUN_DEVICE}.rp_filter=0" >/dev/null 2>&1 || true
	if [ "$IPV6_PROXY" = "1" ]; then
		sysctl -w net.ipv6.conf.all.forwarding=1 >/dev/null 2>&1 || true
	fi

	iptables -I INPUT -i "${TUN_DEVICE}" -j ACCEPT -m comment --comment "glash-tun"
	iptables -I FORWARD -i "${TUN_DEVICE}" -j ACCEPT -m comment --comment "glash-tun"
	iptables -I FORWARD -o "${TUN_DEVICE}" -j ACCEPT -m comment --comment "glash-tun"

	if [ "$IPV6_PROXY" = "1" ] && command -v ip6tables >/dev/null 2>&1; then
		ip6tables -I INPUT -i "${TUN_DEVICE}" -j ACCEPT -m comment --comment "glash-tun" 2>/dev/null || true
		ip6tables -I FORWARD -i "${TUN_DEVICE}" -j ACCEPT -m comment --comment "glash-tun" 2>/dev/null || true
		ip6tables -I FORWARD -o "${TUN_DEVICE}" -j ACCEPT -m comment --comment "glash-tun" 2>/dev/null || true
	fi

	# Pin router LAN IP and local bridge subnets to main table at pref 80 (ahead of Mihomo auto-route)
	# so router WebUI (:80/:8443), Glash (:9090), and SSH (:22) can never be swallowed by TUN.
	local tun_lan_protect="" cidr
	for cidr in $(glash_lan_cidrs); do
		while ip -4 rule del to "$cidr" lookup main pref 80 2>/dev/null; do :; done
		if ip -4 rule add to "$cidr" lookup main pref 80 2>/dev/null; then
			tun_lan_protect="${tun_lan_protect} ${cidr}"
		fi
	done

	# Allow explicit LAN client bypass in TUN mode via high-priority main-table policy rule.
	local tun_bypass_applied=""
	for cidr in $(sanitize_cidr_list "$BYPASS_LAN_IPS"); do
		while ip -4 rule del from "$cidr" lookup main pref 90 2>/dev/null; do :; done
		if ip -4 rule add from "$cidr" lookup main pref 90 2>/dev/null; then
			tun_bypass_applied="${tun_bypass_applied} ${cidr}"
		fi
	done

	apply_dns_hijack

	cat > "$GLASH_FW_STATE" <<EOF
STATE_MODE=tun
STATE_TUN_DEVICE=${TUN_DEVICE}
STATE_FW_MARK=${FW_MARK}
STATE_ROUTE_TABLE=${ROUTE_TABLE}
STATE_TUN_BYPASS="${tun_bypass_applied}"
STATE_TUN_LAN_PROTECT="${tun_lan_protect}"
EOF
	glash_log info "已启用梅林 TUN 透明代理放行规则 (device=${TUN_DEVICE}, ipv6=${IPV6_PROXY})"
}

apply_redir_tcp_chains() {
	local has_ipset="$1"

	iptables -t nat -N GLASH_TCP
	iptables -t nat -A GLASH_TCP -m mark --mark "${ROUTING_MARK}" -j RETURN
	iptables -t nat -A GLASH_TCP -p tcp --dport 53 -j RETURN
	add_bypass_v4_rules nat GLASH_TCP "$has_ipset" 1
	iptables -t nat -A GLASH_TCP -p tcp -j REDIRECT --to-ports "${REDIR_PORT}"

	local iface
	for iface in $(collect_lan_ifaces); do
		iptables -t nat -A PREROUTING -i "$iface" -p tcp -j GLASH_TCP -m comment --comment "glash-tcp"
	done

	if [ "$PROXY_ROUTER" = "1" ]; then
		iptables -t nat -N GLASH_TCP_OUT
		iptables -t nat -A GLASH_TCP_OUT -m mark --mark "${ROUTING_MARK}" -j RETURN
		iptables -t nat -A GLASH_TCP_OUT -o lo -j RETURN
		iptables -t nat -A GLASH_TCP_OUT -p tcp --dport 53 -j RETURN
		add_bypass_v4_rules nat GLASH_TCP_OUT "$has_ipset" 0
		iptables -t nat -A GLASH_TCP_OUT -p tcp -j REDIRECT --to-ports "${REDIR_PORT}"
		iptables -t nat -A OUTPUT -p tcp -j GLASH_TCP_OUT -m comment --comment "glash-tcp-out"
	fi
}

apply_redir_tproxy_mode() {
	sysctl -w net.ipv4.ip_forward=1 >/dev/null 2>&1 || true
	local has_ipset
	has_ipset="$(setup_bypass_ipsets_v4)"

	apply_redir_tcp_chains "$has_ipset"

	local udp_tproxy="0"
	if probe_tproxy_support; then
		cleanup_policy_routes "$FW_MARK" "$ROUTE_TABLE"
		if ip -4 rule add fwmark "$FW_MARK" table "$ROUTE_TABLE" pref 100 2>/dev/null && \
		   ip -4 route replace local 0.0.0.0/0 dev lo table "$ROUTE_TABLE" 2>/dev/null; then
			iptables -t mangle -N GLASH_UDP
			iptables -t mangle -A GLASH_UDP -m mark --mark "${ROUTING_MARK}" -j RETURN
			iptables -t mangle -A GLASH_UDP -p udp --dport 53 -j RETURN
			iptables -t mangle -A GLASH_UDP -p udp --dport 67:68 -j RETURN
			iptables -t mangle -A GLASH_UDP -p udp --dport 123 -j RETURN
			if [ "$BYPASS_QUIC" = "1" ]; then
				iptables -t mangle -A GLASH_UDP -p udp --dport 443 -j RETURN
				iptables -t mangle -A GLASH_UDP -p udp --dport 80 -j RETURN
			fi
			add_bypass_v4_rules mangle GLASH_UDP "$has_ipset" 1
			iptables -t mangle -A GLASH_UDP -p udp -j TPROXY --on-port "${TPROXY_PORT}" --tproxy-mark "${FW_MARK}"

			local iface
			for iface in $(collect_lan_ifaces); do
				iptables -t mangle -A PREROUTING -i "$iface" -p udp -j GLASH_UDP -m comment --comment "glash-udp"
			done
			udp_tproxy="1"
		else
			glash_log warn "添加 UDP TProxy 策略路由失败，已回退为仅 TCP REDIRECT 模式"
			cleanup_policy_routes "$FW_MARK" "$ROUTE_TABLE"
		fi
	else
		glash_log warn "当前内核缺少 xt_TPROXY 模块，已自动降级为纯 TCP REDIRECT 模式"
	fi

	apply_dns_hijack

	cat > "$GLASH_FW_STATE" <<EOF
STATE_MODE=redir-tproxy
STATE_REDIR_PORT=${REDIR_PORT}
STATE_TPROXY_PORT=${TPROXY_PORT}
STATE_UDP_TPROXY=${udp_tproxy}
STATE_ROUTING_MARK=${ROUTING_MARK}
STATE_FW_MARK=${FW_MARK}
STATE_ROUTE_TABLE=${ROUTE_TABLE}
EOF
	glash_log info "已启用梅林 REDIRECT+TProxy 透明代理 (tcp=${REDIR_PORT}, udp_tproxy=${udp_tproxy}:${TPROXY_PORT}, mark=${ROUTING_MARK}/${FW_MARK})"
}

apply_redir_only_mode() {
	sysctl -w net.ipv4.ip_forward=1 >/dev/null 2>&1 || true
	local has_ipset
	has_ipset="$(setup_bypass_ipsets_v4)"

	apply_redir_tcp_chains "$has_ipset"
	apply_dns_hijack

	cat > "$GLASH_FW_STATE" <<EOF
STATE_MODE=redir
STATE_REDIR_PORT=${REDIR_PORT}
STATE_ROUTING_MARK=${ROUTING_MARK}
STATE_FW_MARK=${FW_MARK}
STATE_ROUTE_TABLE=${ROUTE_TABLE}
EOF
	glash_log info "已启用梅林纯 TCP REDIRECT 透明代理 (tcp=${REDIR_PORT}, routing-mark=${ROUTING_MARK})"
}

apply_tproxy_mode() {
	if ! probe_tproxy_support; then
		glash_log err "当前内核不支持 xt_TPROXY，无法启用全 TProxy 模式（请改用 TUN 或 redir 模式）"
		return 1
	fi

	sysctl -w net.ipv4.ip_forward=1 >/dev/null 2>&1 || true
	if [ "$IPV6_PROXY" = "1" ]; then
		sysctl -w net.ipv6.conf.all.forwarding=1 >/dev/null 2>&1 || true
	fi

	cleanup_policy_routes "$FW_MARK" "$ROUTE_TABLE"
	if ! ip -4 rule add fwmark "$FW_MARK" table "$ROUTE_TABLE" pref 100 2>/dev/null; then
		glash_log err "添加 IPv4 TProxy 策略路由失败"
		return 1
	fi
	ip -4 route replace local 0.0.0.0/0 dev lo table "$ROUTE_TABLE"

	local has_ipset
	has_ipset="$(setup_bypass_ipsets_v4)"

	iptables -t mangle -N GLASH_TPROXY
	iptables -t mangle -A GLASH_TPROXY -m mark --mark "${ROUTING_MARK}" -j RETURN
	iptables -t mangle -A GLASH_TPROXY -p tcp -m mark --mark "${FW_MARK}" -j TPROXY --on-port "${TPROXY_PORT}" --tproxy-mark "${FW_MARK}"
	iptables -t mangle -A GLASH_TPROXY -p udp -m mark --mark "${FW_MARK}" -j TPROXY --on-port "${TPROXY_PORT}" --tproxy-mark "${FW_MARK}"
	iptables -t mangle -A GLASH_TPROXY -i lo -j RETURN
	iptables -t mangle -A GLASH_TPROXY -p udp --dport 53 -j RETURN
	iptables -t mangle -A GLASH_TPROXY -p tcp --dport 53 -j RETURN
	iptables -t mangle -A GLASH_TPROXY -p udp --dport 67:68 -j RETURN
	iptables -t mangle -A GLASH_TPROXY -p udp --dport 123 -j RETURN
	if [ "$BYPASS_QUIC" = "1" ]; then
		iptables -t mangle -A GLASH_TPROXY -p udp --dport 443 -j RETURN
		iptables -t mangle -A GLASH_TPROXY -p udp --dport 80 -j RETURN
	fi
	add_bypass_v4_rules mangle GLASH_TPROXY "$has_ipset" 1
	iptables -t mangle -A GLASH_TPROXY -p tcp -j TPROXY --on-port "${TPROXY_PORT}" --tproxy-mark "${FW_MARK}"
	iptables -t mangle -A GLASH_TPROXY -p udp -j TPROXY --on-port "${TPROXY_PORT}" --tproxy-mark "${FW_MARK}"

	# Rerouted router-local packets arrive via lo with FW_MARK; LAN packets arrive via br+.
	iptables -t mangle -A PREROUTING -i lo -m mark --mark "${FW_MARK}" -j GLASH_TPROXY -m comment --comment "glash-tproxy"
	local iface
	for iface in $(collect_lan_ifaces); do
		iptables -t mangle -A PREROUTING -i "$iface" -j GLASH_TPROXY -m comment --comment "glash-tproxy"
	done

	if [ "$PROXY_ROUTER" = "1" ]; then
		iptables -t mangle -N GLASH_TPROXY_OUT
		iptables -t mangle -A GLASH_TPROXY_OUT -m mark --mark "${ROUTING_MARK}" -j RETURN
		iptables -t mangle -A GLASH_TPROXY_OUT -o lo -j RETURN
		# Never remark reply packets from router admin UI (default + custom nvram ports), Glash console, or SSH.
		local admin_http admin_https p
		admin_http="$(nvram get http_lanport 2>/dev/null || true)"
		admin_https="$(nvram get https_lanport 2>/dev/null || true)"
		for p in $(printf '%s\n' "${LISTEN_PORT}" 80 443 8443 22 "${admin_http}" "${admin_https}" | awk '/^[0-9]+$/ && $1>=1 && $1<=65535 && !seen[$1]++'); do
			iptables -t mangle -A GLASH_TPROXY_OUT -p tcp --sport "$p" -j RETURN
		done
		iptables -t mangle -A GLASH_TPROXY_OUT -p udp --dport 53 -j RETURN
		iptables -t mangle -A GLASH_TPROXY_OUT -p tcp --dport 53 -j RETURN
		iptables -t mangle -A GLASH_TPROXY_OUT -p udp --dport 67:68 -j RETURN
		iptables -t mangle -A GLASH_TPROXY_OUT -p udp --dport 123 -j RETURN
		if [ "$BYPASS_QUIC" = "1" ]; then
			iptables -t mangle -A GLASH_TPROXY_OUT -p udp --dport 443 -j RETURN
			iptables -t mangle -A GLASH_TPROXY_OUT -p udp --dport 80 -j RETURN
		fi
		add_bypass_v4_rules mangle GLASH_TPROXY_OUT "$has_ipset" 0
		iptables -t mangle -A GLASH_TPROXY_OUT -p tcp -j MARK --set-mark "${FW_MARK}"
		iptables -t mangle -A GLASH_TPROXY_OUT -p udp -j MARK --set-mark "${FW_MARK}"
		iptables -t mangle -A OUTPUT -j GLASH_TPROXY_OUT -m comment --comment "glash-tproxy-out"
	fi

	# Optional IPv6 TProxy when requested and kernel supports nf_tproxy_ipv6.
	if [ "$IPV6_PROXY" = "1" ] && command -v ip6tables >/dev/null 2>&1; then
		modprobe nf_tproxy_ipv6 >/dev/null 2>&1 || true
		if ip -6 rule add fwmark "$FW_MARK" table "$ROUTE_TABLE" pref 100 2>/dev/null && \
		   ip -6 route replace local ::/0 dev lo table "$ROUTE_TABLE" 2>/dev/null; then
			ip6tables -t mangle -N GLASH_TPROXY 2>/dev/null || true
			ip6tables -t mangle -A GLASH_TPROXY -m mark --mark "${ROUTING_MARK}" -j RETURN 2>/dev/null || true
			ip6tables -t mangle -A GLASH_TPROXY -p udp --dport 53 -j RETURN 2>/dev/null || true
			ip6tables -t mangle -A GLASH_TPROXY -p tcp --dport 53 -j RETURN 2>/dev/null || true
			ip6tables -t mangle -A GLASH_TPROXY -p udp --dport 546:547 -j RETURN 2>/dev/null || true
			local cidr6
			for cidr6 in $DEFAULT_BYPASS_V6; do
				ip6tables -t mangle -A GLASH_TPROXY -d "$cidr6" -j RETURN 2>/dev/null || true
			done
			if ip6tables -t mangle -A GLASH_TPROXY -p tcp -j TPROXY --on-port "${TPROXY_PORT}" --tproxy-mark "${FW_MARK}" 2>/dev/null && \
			   ip6tables -t mangle -A GLASH_TPROXY -p udp -j TPROXY --on-port "${TPROXY_PORT}" --tproxy-mark "${FW_MARK}" 2>/dev/null; then
				for iface in $(collect_lan_ifaces); do
					ip6tables -t mangle -A PREROUTING -i "$iface" -j GLASH_TPROXY -m comment --comment "glash-tproxy" 2>/dev/null || true
				done
			else
				ipt_drop_chain ip6tables mangle GLASH_TPROXY
				ip -6 rule del fwmark "$FW_MARK" table "$ROUTE_TABLE" 2>/dev/null || true
				ip -6 route flush table "$ROUTE_TABLE" 2>/dev/null || true
				glash_log warn "当前内核不支持 IPv6 TProxy，已跳过 IPv6 规则"
			fi
		fi
	fi

	apply_dns_hijack

	cat > "$GLASH_FW_STATE" <<EOF
STATE_MODE=tproxy
STATE_TPROXY_PORT=${TPROXY_PORT}
STATE_ROUTING_MARK=${ROUTING_MARK}
STATE_FW_MARK=${FW_MARK}
STATE_ROUTE_TABLE=${ROUTE_TABLE}
EOF
	glash_log info "已启用梅林全 TProxy 透明代理 (port=${TPROXY_PORT}, mark=${ROUTING_MARK}/${FW_MARK}, ipv6=${IPV6_PROXY})"
}

apply_firewall() {
	glash_load_config
	cleanup_firewall

	if [ "$ENABLED" != "1" ] || [ "$PROXY_MODE" = "off" ]; then
		return 0
	fi

	case "$PROXY_MODE" in
		tun)
			apply_tun_mode
			;;
		redir-tproxy)
			apply_redir_tproxy_mode
			;;
		tproxy)
			apply_tproxy_mode
			;;
		redir)
			apply_redir_only_mode
			;;
		*)
			glash_log warn "未知透明代理模式: ${PROXY_MODE}，保持防火墙清理状态"
			;;
	esac
}

case "${1:-}" in
	apply|start|reload)
		apply_firewall
		;;
	cleanup|stop|down)
		cleanup_firewall
		;;
	*)
		echo "Usage: $0 {apply|cleanup}" >&2
		exit 1
		;;
esac
