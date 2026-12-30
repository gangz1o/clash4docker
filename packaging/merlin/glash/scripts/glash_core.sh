#!/bin/sh
# Mihomo core (Official / Smart) & GeoData downloader for glash Merlin plugin.

. /koolshare/scripts/glash_common.sh

MIHOMO_OFFICIAL_FALLBACK="v1.19.33"
MIHOMO_SMART_TAG="Prerelease-Alpha"
MIHOMO_SMART_MODEL_URL="https://github.com/vernesong/mihomo/releases/download/LightGBM-Model/Model.bin"
DEFAULT_FALLBACK_MIRROR="https://ghfast.top"

acquire_lock() {
	if mkdir "$GLASH_CORE_LOCK" 2>/dev/null; then
		printf '%s\n' "$$" > "${GLASH_CORE_LOCK}/pid"
		trap 'rm -rf "$GLASH_CORE_LOCK"' EXIT INT TERM
		return 0
	fi
	if [ -f "${GLASH_CORE_LOCK}/pid" ]; then
		local old_pid
		old_pid="$(tr -cd '0-9' < "${GLASH_CORE_LOCK}/pid" 2>/dev/null)"
		if [ -n "$old_pid" ] && ! kill -0 "$old_pid" 2>/dev/null; then
			rm -rf "$GLASH_CORE_LOCK"
			if mkdir "$GLASH_CORE_LOCK" 2>/dev/null; then
				printf '%s\n' "$$" > "${GLASH_CORE_LOCK}/pid"
				trap 'rm -rf "$GLASH_CORE_LOCK"' EXIT INT TERM
				return 0
			fi
		fi
	fi
	return 1
}

fetch_url() {
	local raw_url="$1"
	local out_file="$2"
	local mirror="$3"
	local dl_url
	dl_url="$(glash_apply_mirror "$raw_url" "$mirror")"
	local ca_opt=""
	local ca_file
	if ca_file="$(glash_detect_ca_bundle)"; then
		ca_opt="--cacert ${ca_file}"
	fi
	# shellcheck disable=SC2086
	if curl -fsSL ${ca_opt} --connect-timeout 15 --max-time 240 --retry 2 --retry-delay 2 "$dl_url" -o "$out_file"; then
		return 0
	fi
	# If direct GitHub failed and no mirror was configured, automatically fall back to China mirror.
	if [ -z "$mirror" ]; then
		local fb_url
		fb_url="$(glash_apply_mirror "$raw_url" "$DEFAULT_FALLBACK_MIRROR")"
		# shellcheck disable=SC2086
		curl -fsSL ${ca_opt} --connect-timeout 15 --max-time 240 --retry 2 --retry-delay 2 "$fb_url" -o "$out_file"
		return $?
	fi
	return 1
}

resolve_official_url() {
	local arch="$1"
	local mirror="$2"
	local tag=""
	local loc
	local ca_opt=""
	local ca_file
	if ca_file="$(glash_detect_ca_bundle)"; then
		ca_opt="--cacert ${ca_file}"
	fi
	# shellcheck disable=SC2086
	loc="$(curl -fsSI ${ca_opt} --connect-timeout 10 --max-time 20 "$(glash_apply_mirror 'https://github.com/MetaCubeX/mihomo/releases/latest' "$mirror")" 2>/dev/null | awk 'tolower($1)=="location:"{print $2}' | tr -d '\r' | tail -n 1)"
	if [ -n "$loc" ]; then
		tag="$(basename "${loc%%\?*}")"
	fi
	case "$tag" in
		v[0-9]*) ;;
		*) tag="$MIHOMO_OFFICIAL_FALLBACK" ;;
	esac
	printf 'https://github.com/MetaCubeX/mihomo/releases/download/%s/mihomo-linux-%s-%s.gz' "$tag" "$arch" "$tag"
}

resolve_smart_url() {
	local arch="$1"
	local mirror="$2"
	local asset
	local ca_opt=""
	local ca_file
	if ca_file="$(glash_detect_ca_bundle)"; then
		ca_opt="--cacert ${ca_file}"
	fi
	# shellcheck disable=SC2086
	asset="$(curl -fsSL ${ca_opt} --connect-timeout 15 --max-time 30 \
		"$(glash_apply_mirror "https://github.com/vernesong/mihomo/releases/expanded_assets/${MIHOMO_SMART_TAG}" "$mirror")" 2>/dev/null \
		| grep -oE "mihomo-linux-${arch}-alpha-smart-[0-9a-fA-F]+\.gz" | head -n 1)"
	[ -n "$asset" ] || return 1
	printf 'https://github.com/vernesong/mihomo/releases/download/%s/%s' "$MIHOMO_SMART_TAG" "$asset"
}

download_core() {
	glash_load_config
	local variant="${1:-$CORE_VARIANT}"
	local mirror="${2:-$GITHUB_MIRROR}"

	if ! acquire_lock; then
		glash_log warn "已有内核下载任务正在进行中，跳过重复执行"
		echo "已有内核下载任务正在进行中，请稍候..."
		return 0
	fi

	local arch
	arch="$(glash_detect_mihomo_arch)"
	if [ -z "$arch" ]; then
		glash_log err "当前 CPU 架构 ($(uname -m)) 暂不支持自动下载 Mihomo 内核"
		echo "错误：当前 CPU 架构 ($(uname -m)) 暂不支持自动下载 Mihomo 内核"
		return 1
	fi

	local dest_bin dest_dir avail_mb storage_label
	dest_bin="$(glash_resolve_mihomo_bin "$CONFIG_DIR" "$DATA_DIR")"
	dest_dir="$(dirname "$dest_bin")"
	if [ "$CORE_STORAGE" = "tmp" ]; then
		storage_label="内存盘 (/tmp/glash-runtime)"
		avail_mb="$(glash_df_avail_mb /tmp)"
	else
		storage_label="数据目录 (${DATA_DIR})"
		avail_mb="$(glash_df_avail_mb "$DATA_DIR")"
	fi

	if [ "${avail_mb:-0}" -lt 32 ]; then
		glash_log err "${storage_label} 可用空间仅 ${avail_mb}MB（至少需要 32MB），建议切换为「无 U 盘内存盘模式」或 USB 存储目录"
		echo "错误：${storage_label} 可用空间仅 ${avail_mb}MB（至少需要 32MB），请切换为「无 U 盘内存盘模式」或 USB 存储路径！"
		return 1
	fi

	mkdir -p "$dest_dir" "$GEODATA_DIR" "$CONFIG_DIR"
	local tmp_gz="/tmp/glash-mihomo-$$.gz"
	local tmp_bin="${dest_bin}.tmp.$$"

	echo "内核目标位置：${storage_label} -> ${dest_bin}（剩余 ${avail_mb}MB）"

	local core_url=""
	if [ "$variant" = "smart" ]; then
		echo "正在解析 Smart Mihomo 内核 (${arch})..."
		glash_log info "开始解析并下载 Smart Mihomo 内核 (${arch})..."
		core_url="$(resolve_smart_url "$arch" "$mirror")" || {
			glash_log err "解析 Smart Mihomo 下载地址失败，请检查网络或配置 GitHub 加速镜像"
			echo "错误：解析 Smart Mihomo 下载地址失败，请配置 GitHub 加速镜像后重试"
			return 1
		}
	else
		echo "正在解析官方 Mihomo 内核 (${arch})..."
		glash_log info "开始解析并下载官方 Mihomo 内核 (${arch})..."
		core_url="$(resolve_official_url "$arch" "$mirror")"
	fi

	echo "开始下载：$(glash_apply_mirror "$core_url" "$mirror")"
	if ! fetch_url "$core_url" "$tmp_gz" "$mirror"; then
		rm -f "$tmp_gz"
		glash_log err "下载 Mihomo 内核失败: ${core_url}"
		echo "错误：下载 Mihomo 内核失败，请检查网络连通性或配置 GitHub 加速镜像"
		return 1
	fi

	if ! gzip -dc "$tmp_gz" > "$tmp_bin"; then
		rm -f "$tmp_gz" "$tmp_bin"
		glash_log err "解压 Mihomo 内核失败（可能空间不足或文件损坏）"
		echo "错误：解压 Mihomo 内核失败（请检查 ${DATA_DIR} 剩余空间）"
		return 1
	fi
	rm -f "$tmp_gz"
	chmod 0755 "$tmp_bin"

	local ver
	ver="$("$tmp_bin" -v 2>/dev/null | head -n 1)"
	if [ -z "$ver" ]; then
		rm -f "$tmp_bin"
		glash_log err "下载的 Mihomo 内核无法执行（可能架构不匹配或文件损坏）"
		echo "错误：下载的 Mihomo 内核无法执行，请确认架构为 ${arch}"
		return 1
	fi

	mv -f "$tmp_bin" "$dest_bin"
	glash_log info "Mihomo 内核下载并验证成功: ${ver}"
	echo "Mihomo 内核已就绪：${ver}"

	# Download GeoData files (compact mode downloads geoip.metadb only to save JFFS space).
	local geo_list="geoip.metadb geosite.dat country.mmdb ASN.mmdb"
	if [ "$GEODATA_LITE" = "1" ]; then
		geo_list="geoip.metadb"
		echo "精简 GeoData 模式：仅下载 geoip.metadb（如需完整 geosite.dat / country.mmdb / ASN.mmdb 请关闭精简模式或改用 USB 目录）"
	fi

	local f src_f geo_url geo_tmp
	for f in $geo_list; do
		src_f="$f"
		[ "$f" = "ASN.mmdb" ] && src_f="GeoLite2-ASN.mmdb"
		if [ ! -s "${GEODATA_DIR}/${f}" ] && { [ "$CORE_STORAGE" = "tmp" ] || [ ! -s "${CONFIG_DIR}/${f}" ]; }; then
			echo "正在下载 GeoData：${f}..."
			geo_url="https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/${src_f}"
			geo_tmp="${GEODATA_DIR}/${f}.tmp.$$"
			if fetch_url "$geo_url" "$geo_tmp" "$mirror"; then
				mv -f "$geo_tmp" "${GEODATA_DIR}/${f}"
				if [ "$CORE_STORAGE" = "tmp" ]; then
					rm -f "${CONFIG_DIR}/${f}"
					ln -sf "${GEODATA_DIR}/${f}" "${CONFIG_DIR}/${f}"
				fi
				glash_log info "已下载 GeoData: ${f}"
			else
				rm -f "$geo_tmp"
				glash_log warn "下载 GeoData ${f} 失败，可在 glash 控制台手动更新"
				echo "警告：下载 ${f} 失败（可在 Glash 控制台稍后重试）"
			fi
		fi
	done

	if [ "$variant" = "smart" ] && [ ! -s "${GEODATA_DIR}/Model.bin" ] && { [ "$CORE_STORAGE" = "tmp" ] || [ ! -s "${CONFIG_DIR}/Model.bin" ]; }; then
		echo "正在下载 Smart LightGBM Model.bin..."
		geo_tmp="${GEODATA_DIR}/Model.bin.tmp.$$"
		if fetch_url "$MIHOMO_SMART_MODEL_URL" "$geo_tmp" "$mirror"; then
			mv -f "$geo_tmp" "${GEODATA_DIR}/Model.bin"
			if [ "$CORE_STORAGE" = "tmp" ]; then
				rm -f "${CONFIG_DIR}/Model.bin"
				ln -sf "${GEODATA_DIR}/Model.bin" "${CONFIG_DIR}/Model.bin"
			fi
			glash_log info "已下载 Smart LightGBM Model.bin"
		else
			rm -f "$geo_tmp"
			glash_log warn "下载 Model.bin 失败，可在 glash 控制台手动刷新"
			echo "警告：下载 Model.bin 失败（可在 Glash 控制台稍后刷新）"
		fi
	fi

	# Restart glashd if enabled so it picks up the newly installed core.
	if [ "$ENABLED" = "1" ] && [ -x /koolshare/scripts/glash_config.sh ]; then
		echo "正在重新加载 glash 服务以启用新内核..."
		/koolshare/scripts/glash_config.sh restart >/dev/null 2>&1 || true
	fi
	return 0
}

ensure_core() {
	glash_load_config
	local bin
	bin="$(glash_resolve_mihomo_bin "$CONFIG_DIR" "$DATA_DIR")"
	if [ -x "$bin" ]; then
		return 0
	fi
	local i=0
	while [ "$i" -lt 6 ]; do
		if download_core "$CORE_VARIANT" "$GITHUB_MIRROR" >/dev/null 2>&1; then
			return 0
		fi
		i=$((i + 1))
		sleep 10
	done
	return 1
}

case "${1:-}" in
	download)
		download_core "${2:-}" "${3:-}"
		;;
	ensure)
		ensure_core
		;;
	*)
		echo "Usage: $0 {download [official|smart] [mirror]|ensure}" >&2
		exit 1
		;;
esac
