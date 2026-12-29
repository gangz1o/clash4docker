#!/bin/sh
# Lifecycle hook called by glashd whenever Mihomo transitions up/down,
# ensuring fw4 transparent proxying & dnsmasq forwarding ONLY activate when Mihomo is healthy.

. /usr/share/glash/common.sh

case "${1:-}" in
	up)
		glash_load_config
		[ "$ENABLED" = "1" ] || exit 0
		/usr/share/glash/firewall.sh apply
		/usr/share/glash/dnsmasq.sh apply
		;;
	down)
		/usr/share/glash/dnsmasq.sh cleanup
		/usr/share/glash/firewall.sh cleanup
		;;
	*)
		echo "Usage: $0 {up|down}" >&2
		exit 1
		;;
esac
