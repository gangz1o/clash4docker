#!/bin/sh
# OpenWrt fw4 (nftables) & policy routing manager for glash (TUN & TProxy modes).

. /usr/share/glash/common.sh

FW4_TUN_INPUT="/usr/share/nftables.d/chain-pre/input/10-glash-tun.nft"
FW4_TUN_FORWARD="/usr/share/nftables.d/chain-pre/forward/10-glash-tun.nft"
NFT_TMP="/tmp/glash-fw.nft"

cleanup_policy_routes() {
	local mark="$1"
	local table="$2"
	[ -n "$mark" ] || mark="128"
	[ -n "$table" ] || table="100"

	while ip -4 rule del fwmark "$mark" table "$table" 2>/dev/null; do :; done
	ip -4 route flush table "$table" 2>/dev/null || true

	while ip -6 rule del fwmark "$mark" table "$table" 2>/dev/null; do :; done
	ip -6 route flush table "$table" 2>/dev/null || true
}

cleanup_prev_policy_routes() {
	local prev_mark="$FW_MARK"
	local prev_table="$ROUTE_TABLE"
	local STATE_FW_MARK="" STATE_ROUTE_TABLE=""

	if [ -f "$GLASH_FW_STATE" ]; then
		# shellcheck disable=SC1090
		. "$GLASH_FW_STATE" 2>/dev/null || true
		[ -n "${STATE_FW_MARK:-}" ] && prev_mark="$STATE_FW_MARK"
		[ -n "${STATE_ROUTE_TABLE:-}" ] && prev_table="$STATE_ROUTE_TABLE"
	fi

	cleanup_policy_routes "$prev_mark" "$prev_table"
	if [ "$prev_mark" != "$FW_MARK" ] || [ "$prev_table" != "$ROUTE_TABLE" ]; then
		cleanup_policy_routes "$FW_MARK" "$ROUTE_TABLE"
	fi
}

cleanup_firewall() {
	glash_load_config

	if command -v nft >/dev/null 2>&1; then
		if nft list table inet glash >/dev/null 2>&1; then
			nft delete table inet glash 2>/dev/null || true
		fi
	fi

	cleanup_prev_policy_routes

	local need_fw4_reload=0
	if [ -f "$FW4_TUN_INPUT" ]; then
		rm -f "$FW4_TUN_INPUT"
		need_fw4_reload=1
	fi
	if [ -f "$FW4_TUN_FORWARD" ]; then
		rm -f "$FW4_TUN_FORWARD"
		need_fw4_reload=1
	fi
	if [ "$need_fw4_reload" = "1" ] && command -v fw4 >/dev/null 2>&1; then
		fw4 reload >/dev/null 2>&1 || true
	fi

	rm -f "$GLASH_FW_STATE" "$NFT_TMP"
	glash_log info "已清理 OpenWrt fw4 透明代理规则与策略路由"
}

collect_wan_ifaces() {
	local ifaces=""
	local net dev l3dev
	for net in wan wan6; do
		if command -v ubus >/dev/null 2>&1 && command -v jsonfilter >/dev/null 2>&1; then
			l3dev="$(ubus call "network.interface.${net}" status 2>/dev/null | jsonfilter -e '@.l3_device' 2>/dev/null)"
			dev="$(ubus call "network.interface.${net}" status 2>/dev/null | jsonfilter -e '@.device' 2>/dev/null)"
			[ -n "$l3dev" ] && ifaces="$ifaces $l3dev"
			[ -n "$dev" ] && ifaces="$ifaces $dev"
		fi
		dev="$(uci -q get "network.${net}.device" 2>/dev/null)"
		[ -n "$dev" ] || dev="$(uci -q get "network.${net}.ifname" 2>/dev/null)"
		case "$dev" in
			""|@*) ;;
			*) ifaces="$ifaces $dev" ;;
		esac
	done
	local user_ifaces
	user_ifaces="$(uci -q get glash.proxy.bypass_ifaces 2>/dev/null || true)"
	if [ -n "$user_ifaces" ]; then
		ifaces="$ifaces $user_ifaces"
	fi
	[ -n "$ifaces" ] || return 0
	# Deduplicate and strictly validate interface names in awk (avoids BusyBox tr range-parsing
	# bugs, shell glob expansion, netifd @aliases, and Linux IFNAMSIZ > 15 byte rejections in nftables).
	printf '%s\n' "$ifaces" | awk '
		{
			gsub(/[,;\t\r\n]+/, " ")
			n = split($0, parts, " ")
			for (i = 1; i <= n; i++) {
				v = parts[i]
				gsub(/^["'\'']+|["'\'']+$/, "", v)
				if (v ~ /^[a-zA-Z0-9._-]+$/ && v != "." && v != ".." && length(v) <= 15 && !seen[v]++) print v
			}
		}
	'
}

join_nft_elements() {
	awk 'BEGIN{first=1} NF { if (!first) printf ", "; printf "%s", $0; first=0 }'
}

join_nft_quoted_elements() {
	awk 'BEGIN{first=1} NF { if (!first) printf ", "; printf "\"%s\"", $0; first=0 }'
}

summarize_nft_err() {
	printf '%s\n' "$1" | awk '
		/Error:/ { msg = $0; exit }
		NF && msg == "" { msg = $0 }
		END {
			gsub(/[\t\r\n]+/, " ", msg)
			gsub(/^ +| +$/, "", msg)
			print substr(msg, 1, 200)
		}
	'
}

uci_list_values() {
	local key="$1"
	local family="any"
	case "$key" in
		*_ipv4) family="v4" ;;
		*_ipv6) family="v6" ;;
	esac
	local raw
	raw="$(uci -q get "glash.${key}" 2>/dev/null || true)"
	[ -n "$raw" ] || return 0
	# Split and validate IP/CIDR entries in awk (handles space/comma/semicolon lists safely without globbing).
	printf '%s\n' "$raw" | awk -v fam="$family" '
		{
			gsub(/[,;\t\r\n]+/, " ")
			n = split($0, parts, " ")
			for (i = 1; i <= n; i++) {
				v = parts[i]
				gsub(/^["'\'']+|["'\'']+$/, "", v)
				is_v4 = (v ~ /^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+(\/[0-9]+)?$/)
				is_v6 = ((v ~ /::/ || v ~ /[0-9a-fA-F]:[0-9a-fA-F]/) && v ~ /^[0-9a-fA-F:.]+(\/[0-9]+)?$/)
				ok = (fam == "v4" ? is_v4 : (fam == "v6" ? is_v6 : (is_v4 || is_v6)))
				if (ok && !seen[v]++) print v
			}
		}
	'
}

build_dns_hijack_chain() {
	local bypass_ifaces_elems="$1"
	local bypass_src_v4_elems="$2"
	local bypass_src_v6_elems="${3:-}"

	[ "$DNS_HIJACK" = "1" ] || return 0
	[ "$DNS_MODE" != "none" ] || return 0

	local target_port="$DNS_PORT"
	if [ "$DNS_MODE" = "dnsmasq" ]; then
		target_port="53"
	fi

	cat <<EOF
	chain dns_hijack {
		type nat hook prerouting priority dstnat; policy accept;
		iifname "lo" return
EOF
	if [ -n "$bypass_ifaces_elems" ]; then
		printf '\t\tiifname @bypass_ifaces return\n'
	fi
	printf '\t\tfib daddr type { local, broadcast, multicast, anycast } return\n'
	if [ -n "$bypass_src_v4_elems" ]; then
		printf '\t\tip saddr @bypass_src_v4 return\n'
	fi
	if [ "$IPV6_PROXY" = "1" ] && [ -n "$bypass_src_v6_elems" ]; then
		printf '\t\tip6 saddr @bypass_src_v6 return\n'
	fi
	printf '\t\tmeta nfproto ipv4 meta l4proto { tcp, udp } th dport 53 redirect to :%s\n' "$target_port"
	if [ "$IPV6_PROXY" = "1" ]; then
		printf '\t\tmeta nfproto ipv6 meta l4proto { tcp, udp } th dport 53 redirect to :%s\n' "$target_port"
	fi
	printf '\t}\n'
}

apply_tun_mode() {
	sysctl -w net.ipv4.ip_forward=1 >/dev/null 2>&1 || true
	if [ "$IPV6_PROXY" = "1" ]; then
		sysctl -w net.ipv6.conf.all.forwarding=1 >/dev/null 2>&1 || true
	fi

	# Clear any leftover TProxy policy routes when switching modes.
	cleanup_prev_policy_routes

	mkdir -p /usr/share/nftables.d/chain-pre/input /usr/share/nftables.d/chain-pre/forward
	cat > "$FW4_TUN_INPUT" <<EOF
iifname "${TUN_DEVICE}" accept comment "!glash: allow tun input"
EOF
	cat > "$FW4_TUN_FORWARD" <<EOF
iifname "${TUN_DEVICE}" accept comment "!glash: allow tun forward in"
oifname "${TUN_DEVICE}" accept comment "!glash: allow tun forward out"
EOF

	if command -v fw4 >/dev/null 2>&1; then
		fw4 reload >/dev/null 2>&1 || true
	fi

	# Optional non-local DNS hijack in TUN mode so hardcoded LAN DNS (e.g. 8.8.8.8:53) is captured cleanly.
	if [ "$DNS_HIJACK" = "1" ] && [ "$DNS_MODE" != "none" ] && command -v nft >/dev/null 2>&1; then
		local bypass_ifaces_elems bypass_src_v4_elems bypass_src_v6_elems nft_err
		bypass_ifaces_elems="$(collect_wan_ifaces | join_nft_quoted_elements)"
		bypass_src_v4_elems="$(uci_list_values proxy.bypass_src_ipv4 | join_nft_elements)"
		bypass_src_v6_elems=""
		if [ "$IPV6_PROXY" = "1" ]; then
			bypass_src_v6_elems="$(uci_list_values proxy.bypass_src_ipv6 | join_nft_elements)"
		fi

		{
			printf 'table inet glash {\n'
			if [ -n "$bypass_ifaces_elems" ]; then
				printf '\tset bypass_ifaces {\n\t\ttype ifname\n\t\telements = { %s }\n\t}\n' "$bypass_ifaces_elems"
			fi
			if [ -n "$bypass_src_v4_elems" ]; then
				printf '\tset bypass_src_v4 {\n\t\ttype ipv4_addr\n\t\tflags interval\n\t\tauto-merge\n\t\telements = { %s }\n\t}\n' "$bypass_src_v4_elems"
			fi
			if [ "$IPV6_PROXY" = "1" ] && [ -n "$bypass_src_v6_elems" ]; then
				printf '\tset bypass_src_v6 {\n\t\ttype ipv6_addr\n\t\tflags interval\n\t\tauto-merge\n\t\telements = { %s }\n\t}\n' "$bypass_src_v6_elems"
			fi
			build_dns_hijack_chain "$bypass_ifaces_elems" "$bypass_src_v4_elems" "$bypass_src_v6_elems"
			printf '}\n'
		} > "$NFT_TMP"

		nft list table inet glash >/dev/null 2>&1 && nft delete table inet glash 2>/dev/null || true
		if ! nft_err="$(nft -f "$NFT_TMP" 2>&1)"; then
			glash_log warn "加载 TUN DNS 劫持 nftables 规则失败（$(summarize_nft_err "$nft_err")），已回退到 Mihomo 内置 dns-hijack"
		fi
		rm -f "$NFT_TMP"
	elif command -v nft >/dev/null 2>&1; then
		nft list table inet glash >/dev/null 2>&1 && nft delete table inet glash 2>/dev/null || true
	fi

	cat > "$GLASH_FW_STATE" <<EOF
STATE_MODE=tun
STATE_TUN_DEVICE=${TUN_DEVICE}
STATE_FW_MARK=${FW_MARK}
STATE_ROUTE_TABLE=${ROUTE_TABLE}
EOF
	glash_log info "已启用 OpenWrt fw4 TUN 放行规则 (device=${TUN_DEVICE})"
}

apply_tproxy_mode() {
	if ! command -v nft >/dev/null 2>&1; then
		glash_log err "未找到 nft 命令，无法启用 TProxy 模式"
		return 1
	fi

	sysctl -w net.ipv4.ip_forward=1 >/dev/null 2>&1 || true
	if [ "$IPV6_PROXY" = "1" ]; then
		sysctl -w net.ipv6.conf.all.forwarding=1 >/dev/null 2>&1 || true
	fi

	# Clear any leftover TUN chain-pre rules first.
	local need_fw4_reload=0
	[ -f "$FW4_TUN_INPUT" ] && rm -f "$FW4_TUN_INPUT" && need_fw4_reload=1
	[ -f "$FW4_TUN_FORWARD" ] && rm -f "$FW4_TUN_FORWARD" && need_fw4_reload=1
	[ "$need_fw4_reload" = "1" ] && command -v fw4 >/dev/null 2>&1 && fw4 reload >/dev/null 2>&1 || true

	cleanup_prev_policy_routes
	if ! ip -4 rule add fwmark "$FW_MARK" table "$ROUTE_TABLE" pref 100 2>/dev/null; then
		glash_log err "添加 IPv4 策略路由规则失败（请确认已安装 ip-full）"
		return 1
	fi
	ip -4 route replace local 0.0.0.0/0 dev lo table "$ROUTE_TABLE"

	if [ "$IPV6_PROXY" = "1" ]; then
		ip -6 rule add fwmark "$FW_MARK" table "$ROUTE_TABLE" pref 100 2>/dev/null || true
		ip -6 route replace local ::/0 dev lo table "$ROUTE_TABLE" 2>/dev/null || true
	fi

	local bypass_v4_elems bypass_v6_elems bypass_src_v4_elems bypass_src_v6_elems bypass_ifaces_elems
	bypass_v4_elems="$(uci_list_values proxy.bypass_ipv4 | join_nft_elements)"
	if [ -z "$bypass_v4_elems" ]; then
		bypass_v4_elems="0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.168.0.0/16, 224.0.0.0/4, 240.0.0.0/4"
	fi
	bypass_v6_elems="$(uci_list_values proxy.bypass_ipv6 | join_nft_elements)"
	if [ -z "$bypass_v6_elems" ]; then
		bypass_v6_elems="::1/128, fc00::/7, fe80::/10, ff00::/8"
	fi
	bypass_src_v4_elems="$(uci_list_values proxy.bypass_src_ipv4 | join_nft_elements)"
	bypass_src_v6_elems="$(uci_list_values proxy.bypass_src_ipv6 | join_nft_elements)"
	bypass_ifaces_elems="$(collect_wan_ifaces | join_nft_quoted_elements)"

	{
		cat <<EOF
table inet glash {
	set bypass_v4 {
		type ipv4_addr
		flags interval
		auto-merge
		elements = { ${bypass_v4_elems} }
	}

	set bypass_v6 {
		type ipv6_addr
		flags interval
		auto-merge
		elements = { ${bypass_v6_elems} }
	}
EOF
		if [ -n "$bypass_ifaces_elems" ]; then
			cat <<EOF

	set bypass_ifaces {
		type ifname
		elements = { ${bypass_ifaces_elems} }
	}
EOF
		fi
		if [ -n "$bypass_src_v4_elems" ]; then
			cat <<EOF

	set bypass_src_v4 {
		type ipv4_addr
		flags interval
		auto-merge
		elements = { ${bypass_src_v4_elems} }
	}
EOF
		fi
		if [ -n "$bypass_src_v6_elems" ]; then
			cat <<EOF

	set bypass_src_v6 {
		type ipv6_addr
		flags interval
		auto-merge
		elements = { ${bypass_src_v6_elems} }
	}
EOF
		fi

		cat <<EOF

	chain prerouting {
		type filter hook prerouting priority mangle; policy accept;
		# Never recapture Mihomo's own marked outbound traffic.
		meta mark ${ROUTING_MARK} return
		# Deliver router-local packets rerouted via loopback directly to Mihomo TProxy.
		meta mark ${FW_MARK} meta nfproto ipv4 meta l4proto { tcp, udp } tproxy ip to :${TPROXY_PORT} accept
EOF
		if [ "$IPV6_PROXY" = "1" ]; then
			printf '\t\tmeta mark %s meta nfproto ipv6 meta l4proto { tcp, udp } tproxy ip6 to :%s accept\n' "$FW_MARK" "$TPROXY_PORT"
		fi
		printf '\t\tiifname "lo" return\n'
		if [ -n "$bypass_ifaces_elems" ]; then
			printf '\t\tiifname @bypass_ifaces return\n'
		fi
		cat <<EOF
		fib daddr type { local, broadcast, multicast, anycast } return
		udp dport { 53, 67, 68, 123, 546, 547 } return
		tcp dport 53 return
EOF
		if [ "$BYPASS_QUIC" = "1" ]; then
			printf '\t\tudp dport { 80, 443 } return\n'
		fi
		if [ -n "$bypass_src_v4_elems" ]; then
			printf '\t\tip saddr @bypass_src_v4 return\n'
		fi
		if [ -n "$bypass_src_v6_elems" ]; then
			printf '\t\tip6 saddr @bypass_src_v6 return\n'
		fi
		cat <<EOF
		ip daddr @bypass_v4 return
		ip6 daddr @bypass_v6 return
		meta nfproto ipv4 meta l4proto { tcp, udp } tproxy ip to :${TPROXY_PORT} meta mark set ${FW_MARK} accept
EOF
		if [ "$IPV6_PROXY" = "1" ]; then
			printf '\t\tmeta nfproto ipv6 meta l4proto { tcp, udp } tproxy ip6 to :%s meta mark set %s accept\n' "$TPROXY_PORT" "$FW_MARK"
		fi
		printf '\t}\n'

		if [ "$PROXY_ROUTER" = "1" ]; then
			cat <<EOF

	chain output {
		type route hook output priority mangle; policy accept;
		meta mark ${ROUTING_MARK} return
		oifname "lo" return
		fib daddr type { local, broadcast, multicast, anycast } return
		udp dport { 53, 67, 68, 123, 546, 547 } return
		tcp dport 53 return
EOF
			if [ "$BYPASS_QUIC" = "1" ]; then
				printf '\t\tudp dport { 80, 443 } return\n'
			fi
			cat <<EOF
		ip daddr @bypass_v4 return
		ip6 daddr @bypass_v6 return
		meta nfproto ipv4 meta l4proto { tcp, udp } meta mark set ${FW_MARK} accept
EOF
			if [ "$IPV6_PROXY" = "1" ]; then
				printf '\t\tmeta nfproto ipv6 meta l4proto { tcp, udp } meta mark set %s accept\n' "$FW_MARK"
			fi
			printf '\t}\n'
		fi

		build_dns_hijack_chain "$bypass_ifaces_elems" "$bypass_src_v4_elems" "$bypass_src_v6_elems"
		printf '}\n'
	} > "$NFT_TMP"

	nft list table inet glash >/dev/null 2>&1 && nft delete table inet glash 2>/dev/null || true
	local nft_err
	if ! nft_err="$(nft -f "$NFT_TMP" 2>&1)"; then
		glash_log err "加载 TProxy nftables 规则失败（请确认已安装 kmod-nft-tproxy；$(summarize_nft_err "$nft_err")），已回滚策略路由"
		cleanup_policy_routes "$FW_MARK" "$ROUTE_TABLE"
		rm -f "$GLASH_FW_STATE" "$NFT_TMP"
		return 1
	fi
	rm -f "$NFT_TMP"

	cat > "$GLASH_FW_STATE" <<EOF
STATE_MODE=tproxy
STATE_TPROXY_PORT=${TPROXY_PORT}
STATE_ROUTING_MARK=${ROUTING_MARK}
STATE_FW_MARK=${FW_MARK}
STATE_ROUTE_TABLE=${ROUTE_TABLE}
EOF
	glash_log info "已启用 OpenWrt fw4 TProxy 透明代理 (port=${TPROXY_PORT}, routing-mark=${ROUTING_MARK}, fwmark=${FW_MARK}, ipv6=${IPV6_PROXY})"
}

apply_firewall() {
	glash_load_config
	if [ "$ENABLED" != "1" ] || [ "$PROXY_MODE" = "off" ]; then
		cleanup_firewall
		return 0
	fi
	case "$PROXY_MODE" in
		tun)
			apply_tun_mode
			;;
		tproxy)
			apply_tproxy_mode
			;;
		*)
			glash_log warn "未知透明代理模式: ${PROXY_MODE}，已清理防火墙规则"
			cleanup_firewall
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
