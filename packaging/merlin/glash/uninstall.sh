#!/bin/sh
# Koolcenter Software Center uninstaller for glash.
# Stops services, cleans iptables/dnsmasq/cron/init.d hooks and Glash-managed
# runtime assets (Mihomo core, GeoData, ruleset/cache), while preserving user
# configs, subscriptions, and non-lifecycle dbus settings.
export KSROOT=/koolshare
[ -f "$KSROOT/scripts/base.sh" ] && . "$KSROOT/scripts/base.sh"

sanitize_data_dir() {
	local raw="$1"
	raw="$(printf '%s' "$raw" | tr -cd 'a-zA-Z0-9_./-' | sed 's://*:/:g')"
	while [ "${raw%/}" != "$raw" ]; do
		raw="${raw%/}"
	done
	case "$raw" in
		""|/|/jffs|/koolshare|/tmp|/tmp/mnt|/mnt|/etc|/usr|/var|/opt|*..*)
			printf '%s' ""
			;;
		/*)
			printf '%s' "$raw"
			;;
		*)
			printf '%s' ""
			;;
	esac
}

# Read configured data directory before removing helper scripts (non-lifecycle dbus keys are preserved).
RAW_DATA_DIR="$(dbus get glash_data_dir 2>/dev/null || true)"
[ -n "$RAW_DATA_DIR" ] || RAW_DATA_DIR="/koolshare/glash"
DATA_DIR="$(sanitize_data_dir "$RAW_DATA_DIR")"

# Mark disabled and drop watchdog/init links first so nothing can revive glash mid-uninstall.
dbus set glash_enable=0 >/dev/null 2>&1 || true
cru d glash_watchdog >/dev/null 2>&1 || true
find /koolshare/init.d/ -name "*glash*" -exec rm -rf {} \; >/dev/null 2>&1 || true

if [ -x /koolshare/scripts/glash_config.sh ]; then
	sh /koolshare/scripts/glash_config.sh stop </dev/null >/dev/null 2>&1 || true
fi
if [ -x /koolshare/scripts/glash_dnsmasq.sh ]; then
	sh /koolshare/scripts/glash_dnsmasq.sh uninstall </dev/null >/dev/null 2>&1 || true
fi
if [ -x /koolshare/scripts/glash_firewall.sh ]; then
	sh /koolshare/scripts/glash_firewall.sh cleanup </dev/null >/dev/null 2>&1 || true
fi

# Fallback direct cleanup in case helper scripts were missing or damaged.
killall glashd >/dev/null 2>&1 || true
if [ -f /var/run/glash-mihomo.pid ]; then
	mpid="$(tr -cd '0-9' < /var/run/glash-mihomo.pid 2>/dev/null || true)"
	if [ -n "$mpid" ] && kill -0 "$mpid" 2>/dev/null; then
		kill -TERM "$mpid" 2>/dev/null || true
		sleep 1
		kill -0 "$mpid" 2>/dev/null && kill -KILL "$mpid" 2>/dev/null || true
	fi
fi
dns_dirty=0
if [ -f /var/run/glash-dnsmasq.active ] || [ -f /jffs/configs/dnsmasq.d/99-glash.conf ]; then
	rm -f /var/run/glash-dnsmasq.active /jffs/configs/dnsmasq.d/99-glash.conf
	dns_dirty=1
fi
if [ -f /jffs/scripts/dnsmasq.postconf ] && grep -Fq "glash_dnsmasq.sh postconf" /jffs/scripts/dnsmasq.postconf 2>/dev/null; then
	grep -Fv "glash_dnsmasq.sh postconf" /jffs/scripts/dnsmasq.postconf > /jffs/scripts/dnsmasq.postconf.tmp.$$ 2>/dev/null && \
		mv -f /jffs/scripts/dnsmasq.postconf.tmp.$$ /jffs/scripts/dnsmasq.postconf && \
		chmod 0755 /jffs/scripts/dnsmasq.postconf
	dns_dirty=1
fi
if [ "$dns_dirty" = "1" ] && command -v service >/dev/null 2>&1; then
	service restart_dnsmasq >/dev/null 2>&1 || true
fi

rm -f \
	/koolshare/res/icon-glash.png \
	/koolshare/bin/glashd \
	/koolshare/bin/glashd.new \
	/koolshare/scripts/glash_common.sh \
	/koolshare/scripts/glash_config.sh \
	/koolshare/scripts/glash_core.sh \
	/koolshare/scripts/glash_dnsmasq.sh \
	/koolshare/scripts/glash_firewall.sh \
	/koolshare/scripts/glash_lifecycle.sh \
	/koolshare/scripts/glash_status.sh \
	/koolshare/scripts/glash_update.sh \
	/koolshare/scripts/uninstall_glash.sh \
	/koolshare/webs/Module_glash.asp \
	/var/run/glashd.pid \
	/var/run/glash-mihomo.pid \
	/var/run/glash-fw.state \
	/var/run/glash-dnsmasq.active \
	/var/run/glash-dnsmasq.state \
	/tmp/upload/glash_status.json \
	/tmp/upload/glash_submit_log.txt \
	/tmp/upload/glash_run_log.txt \
	/tmp/glash-merlin.log \
	/tmp/glashd.log

rm -rf /var/run/glash-core-dl.lock /var/run/glash-plugin-up.lock /var/run/glash-ctl.lock /tmp/glash-runtime 2>/dev/null || true

# Clean Glash-managed runtime artifacts (Mihomo core, GeoData, ruleset/cache, dangling RAM symlinks)
# while preserving user subscriptions/configs and any external or manually placed binaries.
if [ -n "$DATA_DIR" ] && [ -d "$DATA_DIR" ]; then
	CONFIG_DIR="${DATA_DIR}/config"
	rm -rf "${DATA_DIR}/geodata" 2>/dev/null || true
	if [ -d "$CONFIG_DIR" ]; then
		rm -rf "${CONFIG_DIR}/glash/bin" "${CONFIG_DIR}/ruleset" "${CONFIG_DIR}/cache.db" 2>/dev/null || true
		for gf in geoip.metadb geoip.dat GeoIP.dat geosite.dat GeoSite.dat country.mmdb Country.mmdb ASN.mmdb Model.bin; do
			rm -f "${CONFIG_DIR}/${gf}" 2>/dev/null || true
		done
	fi
fi

for field in name title description version install md5 home_url; do
	dbus remove "softcenter_module_glash_${field}" >/dev/null 2>&1 || true
done
dbus remove glash_enable >/dev/null 2>&1 || true

sync
exit 0
