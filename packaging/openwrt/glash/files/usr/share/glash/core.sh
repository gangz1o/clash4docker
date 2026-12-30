#!/bin/sh
# Mihomo core & GeoData downloader for OpenWrt glash package.

. /usr/share/glash/common.sh

MIHOMO_OFFICIAL_FALLBACK="v1.19.33"
MIHOMO_SMART_TAG="Prerelease-Alpha"
MIHOMO_SMART_MODEL_URL="https://github.com/vernesong/mihomo/releases/download/LightGBM-Model/Model.bin"

acquire_lock() {
	if mkdir "$GLASH_CORE_LOCK" 2>/dev/null; then
		printf '%s\n' "$$" > "${GLASH_CORE_LOCK}/pid"
		trap 'rm -rf "$GLASH_CORE_LOCK"' EXIT INT TERM
		return 0
	fi
	if [ -f "${GLASH_CORE_LOCK}/pid" ]; then
		local old_pid
		old_pid="$(cat "${GLASH_CORE_LOCK}/pid" 2>/dev/null | tr -cd '0-9')"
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
	curl -fsSL --connect-timeout 15 --max-time 240 --retry 2 --retry-delay 2 "$dl_url" -o "$out_file"
}

resolve_official_url() {
	local arch="$1"
	local mirror="$2"
	local tag=""
	local loc
	loc="$(curl -fsSI --connect-timeout 10 --max-time 20 "$(glash_apply_mirror 'https://github.com/MetaCubeX/mihomo/releases/latest' "$mirror")" 2>/dev/null | awk 'tolower($1)=="location:"{print $2}' | tr -d '\r' | tail -n 1)"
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
	asset="$(curl -fsSL --connect-timeout 15 --max-time 30 \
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
		return 0
	fi

	local arch
	arch="$(glash_detect_mihomo_arch)"
	if [ -z "$arch" ]; then
		glash_log err "当前 CPU 架构 ($(uname -m)) 暂不支持自动下载 Mihomo 内核，请手动放置至 /usr/libexec/glash/mihomo"
		return 1
	fi

	mkdir -p "${CONFIG_DIR}/glash/bin" "$GLASH_GEODATA_DIR" /usr/libexec/glash
	local dest_bin="${CONFIG_DIR}/glash/bin/mihomo"
	local tmp_gz="/tmp/glash-mihomo-$$.gz"
	local tmp_bin="${dest_bin}.tmp.$$"

	local core_url=""
	if [ "$variant" = "smart" ]; then
		glash_log info "开始解析并下载 Smart Mihomo 内核 (${arch})..."
		core_url="$(resolve_smart_url "$arch" "$mirror")" || {
			glash_log err "解析 Smart Mihomo 下载地址失败，请检查网络或配置 GitHub 加速镜像"
			return 1
		}
	else
		glash_log info "开始解析并下载官方 Mihomo 内核 (${arch})..."
		core_url="$(resolve_official_url "$arch" "$mirror")"
	fi

	if ! fetch_url "$core_url" "$tmp_gz" "$mirror"; then
		rm -f "$tmp_gz"
		glash_log err "下载 Mihomo 内核失败: ${core_url}"
		return 1
	fi

	if ! gzip -dc "$tmp_gz" > "$tmp_bin"; then
		rm -f "$tmp_gz" "$tmp_bin"
		glash_log err "解压 Mihomo 内核失败"
		return 1
	fi
	rm -f "$tmp_gz"
	chmod 0755 "$tmp_bin"

	local ver
	ver="$("$tmp_bin" -v 2>/dev/null | head -n 1)"
	if [ -z "$ver" ]; then
		rm -f "$tmp_bin"
		glash_log err "下载的 Mihomo 内核无法执行（可能架构不匹配或文件损坏）"
		return 1
	fi

	mv -f "$tmp_bin" "$dest_bin"
	glash_log info "Mihomo 内核下载并验证成功: ${ver}"

	# Download GeoData files (geodata_lite=1 downloads geoip.metadb only to save flash/RAM on routers).
	local geo_list="geoip.metadb geosite.dat country.mmdb ASN.mmdb"
	if [ "${GEODATA_LITE:-1}" = "1" ]; then
		geo_list="geoip.metadb"
		glash_log info "精简 GeoData 模式：仅下载 geoip.metadb（如需完整 geosite.dat / country.mmdb / ASN.mmdb 请关闭 geodata_lite）"
	fi
	local f src_f geo_url geo_tmp
	for f in $geo_list; do
		src_f="$f"
		[ "$f" = "ASN.mmdb" ] && src_f="GeoLite2-ASN.mmdb"
		if [ ! -s "${GLASH_GEODATA_DIR}/${f}" ] && [ ! -s "${CONFIG_DIR}/${f}" ]; then
			geo_url="https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/${src_f}"
			geo_tmp="${GLASH_GEODATA_DIR}/${f}.tmp.$$"
			if fetch_url "$geo_url" "$geo_tmp" "$mirror"; then
				mv -f "$geo_tmp" "${GLASH_GEODATA_DIR}/${f}"
				glash_log info "已下载 GeoData: ${f}"
			else
				rm -f "$geo_tmp"
				glash_log warn "下载 GeoData ${f} 失败，可在 glash 控制台手动更新"
			fi
		fi
	done

	if [ "$variant" = "smart" ] && [ ! -s "${GLASH_GEODATA_DIR}/Model.bin" ] && [ ! -s "${CONFIG_DIR}/Model.bin" ]; then
		geo_tmp="${GLASH_GEODATA_DIR}/Model.bin.tmp.$$"
		if fetch_url "$MIHOMO_SMART_MODEL_URL" "$geo_tmp" "$mirror"; then
			mv -f "$geo_tmp" "${GLASH_GEODATA_DIR}/Model.bin"
			glash_log info "已下载 Smart LightGBM Model.bin"
		else
			rm -f "$geo_tmp"
			glash_log warn "下载 Model.bin 失败，可在 glash 控制台手动刷新"
		fi
	fi

	# Restart glash if enabled so glashd picks up the newly installed core.
	if [ "$ENABLED" = "1" ] && [ -x /etc/init.d/glash ]; then
		/etc/init.d/glash restart >/dev/null 2>&1 || true
	fi
}

ensure_core() {
	glash_load_config
	local bin
	bin="$(glash_resolve_mihomo_bin "$CONFIG_DIR")"
	if [ -x "$bin" ]; then
		return 0
	fi
	# Wait briefly on router cold boot for WAN connectivity before downloading.
	local i=0
	while [ "$i" -lt 6 ]; do
		if download_core "$CORE_VARIANT" "$GITHUB_MIRROR"; then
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
