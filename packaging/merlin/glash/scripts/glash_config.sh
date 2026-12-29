#!/bin/sh
# Main service controller, Koolcenter /_api/ dispatcher, and init.d / nat-start hook for glash.

ORIG_ARG1="${1:-}"
ORIG_ARG2="${2:-}"

. /koolshare/scripts/glash_common.sh
mkdir -p /tmp/upload

submit_echo() {
	printf '【%s】: %s\n' "$(TZ=UTC-8 date '+%Y-%m-%d %H:%M:%S' 2>/dev/null || date '+%H:%M:%S')" "$*"
}

wait_for_storage() {
	case "$DATA_DIR" in
		/tmp/mnt/*|/mnt/*)
			local mp i
			mp="$(printf '%s' "$DATA_DIR" | awk -F/ '{print "/"$2"/"$3"/"$4}')"
			i=0
			while [ "$i" -lt 15 ]; do
				if [ -d "$mp" ] && awk -v p="$mp" '$2==p{found=1} END{exit !found}' /proc/mounts 2>/dev/null; then
					return 0
				fi
				sleep 1
				i=$((i + 1))
			done
			glash_log warn "等待 USB 挂载点 ${mp} 超时，将尝试直接创建目录"
			;;
	esac
}

manage_init_links() {
	if [ "$ENABLED" = "1" ]; then
		ln -sf /koolshare/scripts/glash_config.sh /koolshare/init.d/S99glash.sh
		ln -sf /koolshare/scripts/glash_config.sh /koolshare/init.d/N99glash.sh
	else
		rm -f /koolshare/init.d/S99glash.sh /koolshare/init.d/N99glash.sh /koolshare/init.d/V99glash.sh 2>/dev/null || true
	fi
}

manage_watchdog_cron() {
	if [ "$ENABLED" = "1" ] && [ "$WATCHDOG_CRON" = "1" ]; then
		cru a glash_watchdog "* * * * * /bin/sh /koolshare/scripts/glash_config.sh watchdog" >/dev/null 2>&1 || true
	else
		cru d glash_watchdog >/dev/null 2>&1 || true
	fi
}

stop_glash() {
	local pid
	pid="$(glash_glashd_pid 2>/dev/null || true)"
	if [ -n "$pid" ]; then
		glash_log info "正在停止 glashd (PID=${pid})..."
		kill -TERM "$pid" 2>/dev/null || true
		local i=0
		while [ "$i" -lt 10 ]; do
			if ! kill -0 "$pid" 2>/dev/null; then
				break
			fi
			sleep 1
			i=$((i + 1))
		done
		if kill -0 "$pid" 2>/dev/null; then
			kill -KILL "$pid" 2>/dev/null || true
		fi
	fi

	# Ensure any orphaned Mihomo process started by glash is stopped.
	local mpid
	mpid="$(glash_mihomo_pid 2>/dev/null || true)"
	if [ -n "$mpid" ]; then
		kill -TERM "$mpid" 2>/dev/null || true
		sleep 1
		kill -0 "$mpid" 2>/dev/null && kill -KILL "$mpid" 2>/dev/null || true
	fi

	rm -f "$GLASH_PID_FILE" "$GLASH_MIHOMO_PID_FILE"
	/koolshare/scripts/glash_lifecycle.sh down >/dev/null 2>&1 || true
	glash_log info "glash 服务已停止"
}

start_glash() {
	glash_load_config
	manage_init_links
	manage_watchdog_cron

	if [ "$ENABLED" != "1" ]; then
		stop_glash
		return 0
	fi

	if [ ! -x "$GLASH_BIN" ]; then
		glash_log err "未找到可执行文件 ${GLASH_BIN}"
		return 1
	fi

	# Cold-boot safety: always clear stale dnsmasq drop-in / active marker before glashd brings Mihomo up.
	/koolshare/scripts/glash_dnsmasq.sh cleanup >/dev/null 2>&1 || true

	wait_for_storage
	mkdir -p "${CONFIG_DIR}/hooks.d" "$GEODATA_DIR"

	# In diskless RAM-core mode, keep large Mihomo runtime assets (binary, geodata, rulesets, cache.db)
	# in /tmp tmpfs while persistent YAML configs stay safely on JFFS (< 2MB).
	if [ "$CORE_STORAGE" = "tmp" ]; then
		mkdir -p "${GLASH_TMP_RUNTIME}/bin" "${GLASH_TMP_RUNTIME}/geodata" "${GLASH_TMP_RUNTIME}/ruleset"
		# Link ruleset directory to RAM tmpfs when not already a non-empty persistent directory.
		if [ -L "${CONFIG_DIR}/ruleset" ] || [ ! -e "${CONFIG_DIR}/ruleset" ]; then
			rm -f "${CONFIG_DIR}/ruleset"
			ln -sf "${GLASH_TMP_RUNTIME}/ruleset" "${CONFIG_DIR}/ruleset"
		fi
		if [ -L "${CONFIG_DIR}/cache.db" ] || [ ! -e "${CONFIG_DIR}/cache.db" ]; then
			rm -f "${CONFIG_DIR}/cache.db"
			ln -sf "${GLASH_TMP_RUNTIME}/cache.db" "${CONFIG_DIR}/cache.db"
		fi
		# Symlink any downloaded geodata files into CONFIG_DIR with zero JFFS writes.
		local gf
		for gf in geoip.metadb geosite.dat country.mmdb Model.bin; do
			if [ -s "${GEODATA_DIR}/${gf}" ]; then
				rm -f "${CONFIG_DIR}/${gf}"
				ln -sf "${GEODATA_DIR}/${gf}" "${CONFIG_DIR}/${gf}"
			elif [ -L "${CONFIG_DIR}/${gf}" ] && [ ! -e "${CONFIG_DIR}/${gf}" ]; then
				rm -f "${CONFIG_DIR}/${gf}"
			fi
		done
	fi

	local mihomo_bin
	mihomo_bin="$(glash_resolve_mihomo_bin "$CONFIG_DIR" "$DATA_DIR")"
	if [ ! -x "$mihomo_bin" ] && [ "$AUTO_DOWNLOAD_CORE" = "1" ]; then
		glash_log info "未检测到 Mihomo 内核 (${mihomo_bin})，已在后台触发自动下载 (${CORE_VARIANT})..."
		/koolshare/scripts/glash_core.sh ensure >/dev/null 2>&1 &
	fi

	# Trim daemon log on startup so /tmp stays small.
	if [ -f "$GLASH_DAEMON_LOG" ]; then
		local sz
		sz="$(wc -c < "$GLASH_DAEMON_LOG" 2>/dev/null || echo 0)"
		if [ "${sz:-0}" -gt 262144 ]; then
			tail -n 200 "$GLASH_DAEMON_LOG" > "${GLASH_DAEMON_LOG}.tmp" 2>/dev/null && \
				mv -f "${GLASH_DAEMON_LOG}.tmp" "$GLASH_DAEMON_LOG" 2>/dev/null || true
		fi
	fi

	local ca_file
	ca_file="$(glash_detect_ca_bundle 2>/dev/null || true)"

	# Export glashd runtime configuration.
	export GLASH_LISTEN=":${LISTEN_PORT}"
	export CONFIG_DIR="${CONFIG_DIR}"
	export GEODATA_DIR="${GEODATA_DIR}"
	export HOOK_DIR="${CONFIG_DIR}/hooks.d"
	export MIHOMO_BIN="${mihomo_bin}"
	export PID_FILE="${GLASH_MIHOMO_PID_FILE}"
	export GLASH_CORE_VARIANT="${CORE_VARIANT}"
	export GLASH_START_TIMEOUT="${START_TIMEOUT}"
	export GLASH_MANAGED_BY="merlin-pkg"
	export GLASH_LIFECYCLE_HOOK="/koolshare/scripts/glash_lifecycle.sh"
	export GLASH_PROXY_MODE="${PROXY_MODE}"

	if [ "$CORE_STORAGE" = "tmp" ]; then
		export GLASH_MANAGED_MIHOMO_BIN="${GLASH_TMP_RUNTIME}/bin/mihomo"
		export GLASH_SYMLINK_GEODATA="1"
	else
		unset GLASH_MANAGED_MIHOMO_BIN GLASH_SYMLINK_GEODATA
	fi

	if [ -n "$ca_file" ]; then
		export SSL_CERT_FILE="$ca_file"
	else
		unset SSL_CERT_FILE
	fi

	if [ "$ALLOW_IFRAME" = "1" ]; then
		export GLASH_FRAME_ANCESTORS="same-host"
	else
		unset GLASH_FRAME_ANCESTORS
	fi

	if [ "$LOW_MEMORY" = "1" ]; then
		export GLASH_LOW_MEMORY="true"
	else
		export GLASH_LOW_MEMORY="false"
	fi
	[ -n "$GLASH_MEM_LIMIT" ] && export GLASH_MEM_LIMIT || unset GLASH_MEM_LIMIT
	[ -n "$MIHOMO_MEM_LIMIT" ] && export MIHOMO_MEM_LIMIT || unset MIHOMO_MEM_LIMIT
	[ -n "$MIHOMO_GOGC" ] && export MIHOMO_GOGC || unset MIHOMO_GOGC

	unset GLASH_TUN_DEVICE GLASH_TUN_NO_AUTO_REDIRECT GLASH_REDIR_PORT GLASH_TPROXY_PORT GLASH_ROUTING_MARK GLASH_ENSURE_DNS_LISTEN
	case "$PROXY_MODE" in
		tun)
			export GLASH_TUN_DEVICE="${TUN_DEVICE}"
			export GLASH_TUN_NO_AUTO_REDIRECT="1"
			export GLASH_ROUTING_MARK="${ROUTING_MARK}"
			;;
		redir-tproxy)
			export GLASH_REDIR_PORT="${REDIR_PORT}"
			export GLASH_TPROXY_PORT="${TPROXY_PORT}"
			export GLASH_ROUTING_MARK="${ROUTING_MARK}"
			;;
		tproxy)
			export GLASH_TPROXY_PORT="${TPROXY_PORT}"
			export GLASH_ROUTING_MARK="${ROUTING_MARK}"
			;;
		redir)
			export GLASH_REDIR_PORT="${REDIR_PORT}"
			export GLASH_ROUTING_MARK="${ROUTING_MARK}"
			;;
	esac

	if [ "$DNS_MODE" != "none" ]; then
		export GLASH_ENSURE_DNS_LISTEN=":${DNS_PORT}"
	fi

	# Ensure existing instance is stopped before spawning a new one.
	if glash_glashd_pid >/dev/null 2>&1; then
		stop_glash
	fi

	ulimit -n 1048576 2>/dev/null || ulimit -n 65536 2>/dev/null || true

	# Avoid BusyBox start-stop-daemon -x /bin/sh false-positive match against running shell processes.
	(
		trap '' HUP
		cd "$CONFIG_DIR" 2>/dev/null || true
		exec "$GLASH_BIN" >>"$GLASH_DAEMON_LOG" 2>&1 </dev/null
	) &
	printf '%s\n' "$!" > "$GLASH_PID_FILE"

	local i=0 pid=""
	while [ "$i" -lt 8 ]; do
		sleep 1
		pid="$(glash_glashd_pid 2>/dev/null || true)"
		if [ -n "$pid" ]; then
			glash_log info "glashd 已启动 (PID=${pid}, port=${LISTEN_PORT}, proxy=${PROXY_MODE}, dns=${DNS_MODE}, data=${DATA_DIR})"
			return 0
		fi
		i=$((i + 1))
	done

	glash_log err "glashd 启动失败，请查看 ${GLASH_DAEMON_LOG}"
	return 1
}

export_logs() {
	local tmp="${GLASH_RUN_LOG_EXPORT}.tmp.$$"
	{
		echo "===== 插件运行日志 (${GLASH_LOG_FILE}) ====="
		if [ -r "$GLASH_LOG_FILE" ]; then
			tail -n 120 "$GLASH_LOG_FILE" 2>/dev/null || true
		else
			echo "（暂无插件日志）"
		fi
		echo ""
		echo "===== glashd 控制面日志 (${GLASH_DAEMON_LOG}) ====="
		if [ -r "$GLASH_DAEMON_LOG" ]; then
			tail -n 150 "$GLASH_DAEMON_LOG" 2>/dev/null || true
		else
			echo "（暂无 glashd 日志）"
		fi
	} > "$tmp"
	mv -f "$tmp" "$GLASH_RUN_LOG_EXPORT"
}

clear_logs() {
	: > "$GLASH_LOG_FILE" 2>/dev/null || true
	: > "$GLASH_DAEMON_LOG" 2>/dev/null || true
	printf '日志已清空。\n' > "$GLASH_RUN_LOG_EXPORT"
}

# 1. Handle Koolcenter Web UI /_api/ invocations: $1=<request_id>, $2=<action_code>
case "$ORIG_ARG2" in
	1)
		# Save & Apply configuration
		(
			glash_load_config
			submit_echo "正在应用 Glash 配置（模式：${PROXY_MODE}，DNS：${DNS_MODE}，端口：${LISTEN_PORT}）..."
			if [ "$ENABLED" = "1" ]; then
				if start_glash; then
					pid="$(glash_glashd_pid 2>/dev/null || true)"
					submit_echo "glashd 启动成功（PID: ${pid}），Web 控制台：http://$(glash_lan_ip):${LISTEN_PORT}"
					if [ "$PROXY_MODE" != "off" ] || [ "$DNS_MODE" != "none" ]; then
						submit_echo "透明代理与 DNS 接管将在 Mihomo 内核就绪后自动激活（Mihomo 未就绪时不会改动网络）。"
					fi
					echo "GLASH_RESULT=OK"
				else
					submit_echo "glashd 启动失败，请检查日志！"
					tail -n 20 "$GLASH_DAEMON_LOG" 2>/dev/null || true
					echo "GLASH_RESULT=FAIL"
				fi
			else
				stop_glash
				manage_init_links
				manage_watchdog_cron
				submit_echo "Glash 已停用，防火墙规则与 dnsmasq 配置已自动撤回。"
				echo "GLASH_RESULT=OK"
			fi
			/koolshare/scripts/glash_status.sh cli >/dev/null 2>&1 || true
			echo "XU6J03M16"
		) > "$GLASH_SUBMIT_LOG" 2>&1 &
		http_response "$ORIG_ARG1"
		exit 0
		;;
	2)
		# Download / Update Mihomo core & GeoData
		(
			glash_load_config
			submit_echo "开始下载 Mihomo 内核（变体：${CORE_VARIANT}，数据目录：${DATA_DIR}）..."
			if /koolshare/scripts/glash_core.sh download "$CORE_VARIANT" "$GITHUB_MIRROR"; then
				submit_echo "Mihomo 内核与 GeoData 下载完成！"
				echo "GLASH_RESULT=OK"
			else
				submit_echo "下载失败，请检查路由器网络或填写 GitHub 加速镜像（如 https://ghfast.top）后重试。"
				echo "GLASH_RESULT=FAIL"
			fi
			/koolshare/scripts/glash_status.sh cli >/dev/null 2>&1 || true
			echo "XU6J03M16"
		) > "$GLASH_SUBMIT_LOG" 2>&1 &
		http_response "$ORIG_ARG1"
		exit 0
		;;
	3)
		# Restart service
		(
			glash_load_config
			submit_echo "正在重启 Glash 服务..."
			if start_glash; then
				submit_echo "Glash 重启成功！"
				echo "GLASH_RESULT=OK"
			else
				submit_echo "Glash 重启失败，请查看运行日志。"
				echo "GLASH_RESULT=FAIL"
			fi
			/koolshare/scripts/glash_status.sh cli >/dev/null 2>&1 || true
			echo "XU6J03M16"
		) > "$GLASH_SUBMIT_LOG" 2>&1 &
		http_response "$ORIG_ARG1"
		exit 0
		;;
	4)
		# Stop service
		(
			submit_echo "正在停止 Glash 服务并清理透明代理规则..."
			stop_glash
			submit_echo "Glash 已停止，网络已恢复默认直连。"
			echo "GLASH_RESULT=OK"
			/koolshare/scripts/glash_status.sh cli >/dev/null 2>&1 || true
			echo "XU6J03M16"
		) > "$GLASH_SUBMIT_LOG" 2>&1 &
		http_response "$ORIG_ARG1"
		exit 0
		;;
	5)
		export_logs
		http_response "ok"
		exit 0
		;;
	6)
		clear_logs
		http_response "ok"
		exit 0
		;;
	7)
		# Emergency cleanup firewall + dnsmasq without stopping glashd control plane
		(
			submit_echo "正在执行紧急网络恢复（清理全部透明代理规则与 dnsmasq 接管）..."
			/koolshare/scripts/glash_lifecycle.sh down
			submit_echo "已恢复默认防火墙与 DNS，Glash 管理面板保持在线。"
			echo "GLASH_RESULT=OK"
			/koolshare/scripts/glash_status.sh cli >/dev/null 2>&1 || true
			echo "XU6J03M16"
		) > "$GLASH_SUBMIT_LOG" 2>&1 &
		http_response "$ORIG_ARG1"
		exit 0
		;;
	8)
		# Check & one-click online upgrade of glash Merlin plugin
		(
			glash_load_config
			submit_echo "开始在线检查并更新 Glash 梅林插件..."
			if /koolshare/scripts/glash_update.sh upgrade; then
				echo "GLASH_RESULT=OK"
			else
				echo "GLASH_RESULT=FAIL"
			fi
			/koolshare/scripts/glash_status.sh cli >/dev/null 2>&1 || true
			echo "XU6J03M16"
		) > "$GLASH_SUBMIT_LOG" 2>&1 &
		http_response "$ORIG_ARG1"
		exit 0
		;;
esac

# 2. Handle CLI / init.d / nat-start / cron invocations: $1=<action>
case "$ORIG_ARG1" in
	start)
		start_glash
		;;
	restart|reload)
		stop_glash
		start_glash
		;;
	stop)
		stop_glash
		cru d glash_watchdog >/dev/null 2>&1 || true
		;;
	start_nat)
		glash_load_config
		if [ "$ENABLED" = "1" ]; then
			if ! glash_glashd_pid >/dev/null 2>&1; then
				start_glash
			elif glash_mihomo_running && [ "$PROXY_MODE" != "off" ]; then
				glash_log info "检测到 nat-start 事件，重新挂载梅林透明代理规则 (${PROXY_MODE})"
				/koolshare/scripts/glash_firewall.sh apply
			fi
		fi
		;;
	watchdog)
		glash_load_config
		if [ "$ENABLED" = "1" ] && ! glash_glashd_pid >/dev/null 2>&1; then
			glash_log warn "看门狗检测到 glashd 未运行，正在自动拉起..."
			start_glash
		fi
		;;
	*)
		echo "Usage: $0 {start|stop|restart|start_nat|watchdog}" >&2
		exit 1
		;;
esac
