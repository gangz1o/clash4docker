#!/bin/sh
# Non-destructive OpenWrt dnsmasq upstream forwarding manager for glash.
# Writes drop-in configs to tmpfs conf-dir(s) so /etc/config/dhcp is never corrupted on power loss.

. /usr/share/glash/common.sh

DNSMASQ_DROPIN_NAME="99-glash.conf"

discover_dnsmasq_confdirs() {
	local dirs=""
	local conf dir
	for conf in /var/etc/dnsmasq.conf*; do
		[ -f "$conf" ] || continue
		dir="$(awk -F= '/^conf-dir=/{print $2; exit}' "$conf" 2>/dev/null | cut -d',' -f1)"
		if [ -n "$dir" ]; then
			dirs="$dirs $dir"
		fi
	done
	if [ -z "$dirs" ]; then
		dirs="/tmp/dnsmasq.d"
	fi
	printf '%s\n' $dirs | awk 'NF && !seen[$0]++'
}

cleanup_dnsmasq() {
	local removed=0
	local dir file

	if [ -f "$GLASH_DNSMASQ_STATE" ]; then
		while IFS= read -r file; do
			[ -n "$file" ] || continue
			if [ -f "$file" ]; then
				rm -f "$file"
				removed=1
			fi
		done < "$GLASH_DNSMASQ_STATE"
		rm -f "$GLASH_DNSMASQ_STATE"
	fi

	for dir in $(discover_dnsmasq_confdirs) /tmp/dnsmasq.d /tmp/dnsmasq.*.d; do
		[ -d "$dir" ] || continue
		if [ -f "${dir}/${DNSMASQ_DROPIN_NAME}" ]; then
			rm -f "${dir}/${DNSMASQ_DROPIN_NAME}"
			removed=1
		fi
	done

	if [ "$removed" = "1" ] && [ -x /etc/init.d/dnsmasq ]; then
		/etc/init.d/dnsmasq restart >/dev/null 2>&1 || true
		glash_log info "已恢复 OpenWrt dnsmasq 默认上游 DNS"
	fi
}

apply_dnsmasq() {
	glash_load_config
	if [ "$ENABLED" != "1" ] || [ "$DNS_MODE" != "dnsmasq" ]; then
		cleanup_dnsmasq
		return 0
	fi
	if [ ! -x /etc/init.d/dnsmasq ]; then
		glash_log warn "未检测到 /etc/init.d/dnsmasq，跳过 dnsmasq 联动"
		return 0
	fi

	local changed=0
	local dirs dir target tmpfile
	dirs="$(discover_dnsmasq_confdirs)"
	: > "${GLASH_DNSMASQ_STATE}.new"

	for dir in $dirs; do
		mkdir -p "$dir"
		target="${dir}/${DNSMASQ_DROPIN_NAME}"
		tmpfile="${target}.tmp"
		cat > "$tmpfile" <<EOF
# Managed by glash OpenWrt plugin - removed automatically on service stop.
no-resolv
server=127.0.0.1#${DNS_PORT}
EOF
		if [ ! -f "$target" ] || ! cmp -s "$tmpfile" "$target"; then
			mv -f "$tmpfile" "$target"
			changed=1
		else
			rm -f "$tmpfile"
		fi
		printf '%s\n' "$target" >> "${GLASH_DNSMASQ_STATE}.new"
	done
	mv -f "${GLASH_DNSMASQ_STATE}.new" "$GLASH_DNSMASQ_STATE"

	if [ "$changed" = "1" ]; then
		if ! /etc/init.d/dnsmasq restart >/dev/null 2>&1; then
			glash_log err "重启 dnsmasq 失败，已自动回滚上游接管配置以防断网"
			cleanup_dnsmasq
			return 1
		fi
		glash_log info "已将 OpenWrt dnsmasq 上游转发至 127.0.0.1#${DNS_PORT}"
	fi
}

case "${1:-}" in
	apply|start|reload)
		apply_dnsmasq
		;;
	cleanup|stop|down)
		cleanup_dnsmasq
		;;
	*)
		echo "Usage: $0 {apply|cleanup}" >&2
		exit 1
		;;
esac
