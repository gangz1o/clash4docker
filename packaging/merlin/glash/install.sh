#!/bin/sh
# Koolcenter Software Center offline installer for glash.
export KSROOT=/koolshare
. /koolshare/scripts/base.sh
alias echo_date='echo 【$(TZ=UTC-8 date -R +%Y年%m月%d日\ %X)】:'

DIR="$(cd "$(dirname "$0")" && pwd)"
module="${DIR##*/}"

set_default_db() {
	local key="$1"
	local val="$2"
	local cur
	cur="$(dbus get "$key" 2>/dev/null || true)"
	if [ -z "$cur" ]; then
		dbus set "${key}=${val}"
	fi
}

install_now() {
	local TITLE="Glash"
	local DESCR="一体化 Mihomo 代理控制中心与梅林透明网关"
	local PLVER
	PLVER="$(tr -d ' \r\n' < "${DIR}/version" 2>/dev/null)"
	[ -n "${PLVER}" ] || PLVER="3.5.0"

	if [ ! -f "${DIR}/bin/glashd" ]; then
		echo_date "错误：安装包缺少 bin/glashd 二进制文件！"
		exit 1
	fi

	# Verify binary compatibility on this router before modifying installed files.
	chmod 0755 "${DIR}/bin/glashd" 2>/dev/null || true
	local BINVER
	BINVER="$("${DIR}/bin/glashd" --version 2>/dev/null | head -n 1)"
	if [ -z "${BINVER}" ]; then
		echo_date "错误：当前离线包中的 glashd 无法在本机架构 ($(uname -m)) 上运行！"
		echo_date "请确认下载与本机 CPU 架构匹配的离线包（如 BE88U / AX86U / AX88U Pro / GT-AX6000 请使用 hnd_arm64 包，32位老机型使用 hnd_armv7 包）。"
		exit 1
	fi
	echo_date "架构校验通过：${BINVER} (host=$(uname -m), kernel=$(uname -r))"

	local PREV_INSTALL
	PREV_INSTALL="$(dbus get softcenter_module_${module}_install 2>/dev/null || true)"
	local PREV_ENABLE
	PREV_ENABLE="$(dbus get ${module}_enable 2>/dev/null || true)"
	local TARGET=""
	[ -f "${DIR}/.target" ] && TARGET="$(tr -d ' \t\r\n' < "${DIR}/.target" 2>/dev/null || true)"

	mkdir -p /koolshare/bin /koolshare/scripts /koolshare/webs /koolshare/res /koolshare/init.d /tmp/upload

	# Check JFFS free space dynamically against the incoming glashd size (+4MB safety margin).
	# When tight during an upgrade, back up old glashd to /tmp RAM so in-place upgrade needs 0 extra JFFS.
	local pre_jffs_mb new_bin_mb need_atomic_mb swap_mode="atomic"
	pre_jffs_mb="$(df -k /jffs 2>/dev/null | awk 'NR==2 { printf "%d", int($4 / 1024) }' || echo 0)"
	new_bin_mb="$(du -k "${DIR}/bin/glashd" 2>/dev/null | awk '{ printf "%d", int(($1 + 1023) / 1024) }' || echo 18)"
	need_atomic_mb=$((new_bin_mb + 4))
	if [ -f "/koolshare/bin/glashd" ] && [ "${pre_jffs_mb:-0}" -lt "${need_atomic_mb}" ]; then
		swap_mode="inplace"
		echo_date "检测到 JFFS 剩余 ${pre_jffs_mb}MB（新版约 ${new_bin_mb}MB），自动启用「零额外空间原地替换」模式..."
	fi

	if [ "${swap_mode}" = "atomic" ]; then
		if ! cp -fp "${DIR}/bin/glashd" "/koolshare/bin/glashd.new" || ! chmod 0755 "/koolshare/bin/glashd.new"; then
			rm -f "/koolshare/bin/glashd.new"
			echo_date "错误：复制 glashd 失败（请检查 JFFS 剩余空间）！"
			exit 1
		fi
	fi

	# Gracefully stop existing glashd + mihomo (and clean up rules) to avoid ETXTBSY.
	if [ -x /koolshare/scripts/glash_config.sh ] && pidof glashd >/dev/null 2>&1; then
		echo_date "升级前先优雅停止运行中的 ${TITLE} 服务..."
		sh /koolshare/scripts/glash_config.sh stop </dev/null >/dev/null 2>&1 || true
	elif pidof glashd >/dev/null 2>&1; then
		killall glashd >/dev/null 2>&1 || true
		sleep 2
	fi

	if [ "${swap_mode}" = "atomic" ]; then
		if ! mv -f "/koolshare/bin/glashd.new" "/koolshare/bin/glashd"; then
			rm -f "/koolshare/bin/glashd.new"
			echo_date "错误：替换 /koolshare/bin/glashd 失败！"
			exit 1
		fi
	else
		cp -fp "/koolshare/bin/glashd" "/tmp/glashd.rollback.$$" 2>/dev/null || true
		rm -f "/koolshare/bin/glashd"
		if ! cp -fp "${DIR}/bin/glashd" "/koolshare/bin/glashd" || ! chmod 0755 "/koolshare/bin/glashd"; then
			echo_date "错误：原地替换 glashd 失败，正在从内存回滚旧版本..."
			[ -f "/tmp/glashd.rollback.$$" ] && mv -f "/tmp/glashd.rollback.$$" "/koolshare/bin/glashd" && chmod 0755 "/koolshare/bin/glashd"
			exit 1
		fi
		rm -f "/tmp/glashd.rollback.$$"
	fi

	echo_date "安装插件脚本、图标与 Web 页面..."
	cp -rf "${DIR}/res/"* /koolshare/res/ && \
	cp -rf "${DIR}/scripts/"* /koolshare/scripts/ && \
	cp -rf "${DIR}/webs/"* /koolshare/webs/ && \
	cp -rf "${DIR}/uninstall.sh" "/koolshare/scripts/uninstall_${module}.sh" || {
		echo_date "错误：复制插件文件失败！"
		exit 1
	}

	chmod 0755 /koolshare/bin/glashd /koolshare/scripts/glash_*.sh "/koolshare/scripts/uninstall_${module}.sh" 2>/dev/null || true
	chmod 0644 "/koolshare/webs/Module_${module}.asp" "/koolshare/res/icon-${module}.png" 2>/dev/null || true

	# Initialize safe zero-outage defaults on first install (preserve existing settings on upgrade).
	local mem_mb jffs_avail_mb def_core_storage def_auto_dl
	mem_mb="$(awk '/^MemTotal:/ { printf "%d", int($2 / 1024); exit }' /proc/meminfo 2>/dev/null || echo 512)"
	jffs_avail_mb="$(df -k /jffs 2>/dev/null | awk 'NR==2 { printf "%d", int($4 / 1024) }' || echo 0)"
	if [ "${jffs_avail_mb:-0}" -lt 45 ]; then
		def_core_storage="tmp"
		def_auto_dl="1"
		echo_date "检测到 JFFS 剩余约 ${jffs_avail_mb}MB，已自动启用「无 U 盘内存盘内核模式」（配置永久存 JFFS，内核与 GeoData 放 /tmp 内存盘，开机自动恢复）！"
	else
		def_core_storage="data"
		def_auto_dl="0"
	fi

	set_default_db glash_enable "1"
	set_default_db glash_listen_port "9090"
	set_default_db glash_data_dir "/koolshare/glash"
	set_default_db glash_core_storage "${def_core_storage}"
	set_default_db glash_core_variant "official"
	set_default_db glash_auto_download_core "${def_auto_dl}"
	set_default_db glash_geodata_lite "1"
	set_default_db glash_start_timeout "30s"
	set_default_db glash_allow_iframe "1"
	set_default_db glash_watchdog_cron "1"
	if [ "${mem_mb:-512}" -lt 900 ]; then
		set_default_db glash_low_memory "1"
		set_default_db glash_mem_limit "20MiB"
		set_default_db glash_mihomo_mem_limit "128MiB"
		set_default_db glash_mihomo_gogc "40"
	else
		set_default_db glash_low_memory "0"
		set_default_db glash_mem_limit "32MiB"
		set_default_db glash_mihomo_mem_limit "256MiB"
		set_default_db glash_mihomo_gogc "60"
	fi
	set_default_db glash_proxy_mode "off"
	set_default_db glash_tun_device "glash0"
	set_default_db glash_redir_port "7893"
	set_default_db glash_tproxy_port "7894"
	set_default_db glash_routing_mark "255"
	set_default_db glash_fw_mark "256"
	set_default_db glash_route_table "100"
	set_default_db glash_ipv6_proxy "0"
	set_default_db glash_proxy_router "1"
	set_default_db glash_bypass_quic "0"
	set_default_db glash_dns_mode "none"
	set_default_db glash_dns_port "1053"
	set_default_db glash_dns_hijack "1"

	echo_date "注册软件中心插件元数据..."
	dbus set glash_version="${PLVER}"
	[ -n "${TARGET}" ] && dbus set glash_target="${TARGET}"
	dbus set softcenter_module_${module}_version="${PLVER}"
	dbus set softcenter_module_${module}_install="1"
	dbus set softcenter_module_${module}_name="${module}"
	dbus set softcenter_module_${module}_title="${TITLE}"
	dbus set softcenter_module_${module}_description="${DESCR}"
	dbus set softcenter_module_${module}_home_url="Module_${module}.asp"

	# Start glash on fresh install (proxy_mode=off, zero disruption) or if previously enabled.
	if [ -z "${PREV_INSTALL}" ] || [ "${PREV_ENABLE}" = "1" ]; then
		echo_date "启动 ${TITLE} 控制面服务..."
		sh /koolshare/scripts/glash_config.sh start </dev/null >/dev/null 2>&1 || true
	fi

	sync
	echo_date "${TITLE} 插件 v${PLVER} 安装完成！首次使用请在插件页下载 Mihomo 内核并打开 :$(dbus get glash_listen_port 2>/dev/null || echo 9090) 控制台。"
}

install_now
rm -rf "/tmp/${module}" >/dev/null 2>&1 || true
exit 0
