#!/bin/sh
# Lifecycle hook called by glashd whenever Mihomo transitions up/down,
# ensuring fw4 transparent proxying & dnsmasq forwarding ONLY activate when Mihomo is healthy.

. /usr/share/glash/common.sh

case "${1:-}" in
	up)
		glash_load_config
		[ "$ENABLED" = "1" ] || exit 0
		if [ -f "$GLASH_PID_FILE" ]; then
			mpid="$(cat "$GLASH_PID_FILE" 2>/dev/null | tr -cd '0-9')"
			if [ -n "$mpid" ] && [ -w "/proc/${mpid}/oom_score_adj" ]; then
				printf '500\n' > "/proc/${mpid}/oom_score_adj" 2>/dev/null || true
			fi
		fi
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
