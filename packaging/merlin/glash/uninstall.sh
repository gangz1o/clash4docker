#!/bin/sh
# Koolcenter Software Center uninstaller for glash.
# Stops services and cleans all iptables/dnsmasq/cron/init.d hooks while preserving user data directory.
export KSROOT=/koolshare
. "$KSROOT/scripts/base.sh"

if [ -x /koolshare/scripts/glash_config.sh ]; then
	sh /koolshare/scripts/glash_config.sh stop </dev/null >/dev/null 2>&1 || true
fi
if [ -x /koolshare/scripts/glash_dnsmasq.sh ]; then
	sh /koolshare/scripts/glash_dnsmasq.sh uninstall </dev/null >/dev/null 2>&1 || true
fi
if [ -x /koolshare/scripts/glash_firewall.sh ]; then
	sh /koolshare/scripts/glash_firewall.sh cleanup </dev/null >/dev/null 2>&1 || true
fi

cru d glash_watchdog >/dev/null 2>&1 || true
find /koolshare/init.d/ -name "*glash*" -exec rm -rf {} \; >/dev/null 2>&1 || true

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

rm -rf /var/run/glash-core-dl.lock /var/run/glash-plugin-up.lock /tmp/glash-runtime 2>/dev/null || true

for field in name title description version install md5 home_url; do
	dbus remove "softcenter_module_glash_${field}" >/dev/null 2>&1 || true
done

sync
