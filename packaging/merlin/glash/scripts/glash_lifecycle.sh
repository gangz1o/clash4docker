#!/bin/sh
# Lifecycle hook called by glashd whenever Mihomo transitions up/down,
# ensuring Merlin iptables transparent proxying & dnsmasq forwarding ONLY activate when Mihomo is healthy.

. /koolshare/scripts/glash_common.sh

case "${1:-}" in
	up)
		glash_load_config
		[ "$ENABLED" = "1" ] || exit 0
		/koolshare/scripts/glash_firewall.sh apply
		/koolshare/scripts/glash_dnsmasq.sh apply
		;;
	down)
		/koolshare/scripts/glash_dnsmasq.sh cleanup
		/koolshare/scripts/glash_firewall.sh cleanup
		;;
	*)
		echo "Usage: $0 {up|down}" >&2
		exit 1
		;;
esac
