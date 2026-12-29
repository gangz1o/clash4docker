#!/bin/sh
# One-click online version checker and in-place self-updater for glash Koolcenter Merlin plugin.
# Downloads glash_merlin_<target>.tar.gz into /tmp RAM, verifies SHA256 and executable arch,
# and invokes the package's install.sh atomically with zero extra JFFS footprint.

. /koolshare/scripts/glash_common.sh

GLASH_REPO="${GLASH_REPO:-gangz1o/clash4docker}"
GLASH_UP_LOCK="/var/run/glash-plugin-up.lock"
DEFAULT_FALLBACK_MIRROR="https://ghfast.top"

acquire_up_lock() {
	if mkdir "$GLASH_UP_LOCK" 2>/dev/null; then
		printf '%s\n' "$$" > "${GLASH_UP_LOCK}/pid"
		trap 'rm -rf "$GLASH_UP_LOCK" "${UP_TMP_DIR:-}"' EXIT INT TERM
		return 0
	fi
	if [ -f "${GLASH_UP_LOCK}/pid" ]; then
		local old_pid
		old_pid="$(tr -cd '0-9' < "${GLASH_UP_LOCK}/pid" 2>/dev/null)"
		if [ -n "$old_pid" ] && ! kill -0 "$old_pid" 2>/dev/null; then
			rm -rf "$GLASH_UP_LOCK"
			if mkdir "$GLASH_UP_LOCK" 2>/dev/null; then
				printf '%s\n' "$$" > "${GLASH_UP_LOCK}/pid"
				trap 'rm -rf "$GLASH_UP_LOCK" "${UP_TMP_DIR:-}"' EXIT INT TERM
				return 0
			fi
		fi
	fi
	return 1
}

detect_merlin_target() {
	local saved
	saved="$(dbus get glash_target 2>/dev/null || true)"
	case "$saved" in
		hnd_arm64|hnd_armv7|mtk_arm64|ipq64_arm64|qca_armv7|ipq32_armv7)
			printf '%s' "$saved"
			return 0
			;;
	esac

	local plat="hnd"
	if [ -x /koolshare/bin/sc-endpoint ]; then
		case "$(/koolshare/bin/sc-endpoint platform 2>/dev/null || true)" in
			rogsoft) plat="hnd" ;;
			mtksoft) plat="mtk" ;;
			qcasoft) plat="qca" ;;
			ipq64soft) plat="ipq64" ;;
			ipq32soft) plat="ipq32" ;;
		esac
	fi

	local arch="arm64"
	case "$(uname -m 2>/dev/null || true)" in
		aarch64|arm64) arch="arm64" ;;
		armv7*) arch="armv7" ;;
	esac

	case "${plat}_${arch}" in
		hnd_arm64|hnd_armv7|mtk_arm64|ipq64_arm64|qca_armv7|ipq32_armv7)
			printf '%s' "${plat}_${arch}"
			;;
		qca_arm64) printf '%s' "qca_armv7" ;;
		ipq32_arm64) printf '%s' "ipq32_armv7" ;;
		*) printf '%s' "hnd_${arch}" ;;
	esac
}

curl_ca_opt() {
	local ca_file
	if ca_file="$(glash_detect_ca_bundle)"; then
		printf -- '--cacert %s' "$ca_file"
	fi
}

fetch_with_fallback() {
	local raw_url="$1"
	local out_file="$2"
	local mirror="$3"
	local ca_opt dl_url
	ca_opt="$(curl_ca_opt)"
	dl_url="$(glash_apply_mirror "$raw_url" "$mirror")"
	# shellcheck disable=SC2086
	if curl -fsSL ${ca_opt} --connect-timeout 15 --max-time 180 --retry 2 --retry-delay 2 "$dl_url" -o "$out_file"; then
		return 0
	fi
	if [ -z "$mirror" ]; then
		local fb_url
		fb_url="$(glash_apply_mirror "$raw_url" "$DEFAULT_FALLBACK_MIRROR")"
		# shellcheck disable=SC2086
		curl -fsSL ${ca_opt} --connect-timeout 15 --max-time 180 --retry 2 --retry-delay 2 "$fb_url" -o "$out_file"
		return $?
	fi
	return 1
}

resolve_latest_tag() {
	local mirror="$1"
	if [ -n "${GLASH_UPDATE_TAG:-}" ]; then
		printf '%s' "$GLASH_UPDATE_TAG"
		return 0
	fi
	local ca_opt loc tag=""
	ca_opt="$(curl_ca_opt)"
	local base_url="https://github.com/${GLASH_REPO}/releases/latest"

	# 1. Try preferred URL (configured mirror or direct GitHub).
	# shellcheck disable=SC2086
	loc="$(curl -fsSI ${ca_opt} --connect-timeout 10 --max-time 20 "$(glash_apply_mirror "$base_url" "$mirror")" 2>/dev/null \
		| awk 'tolower($1)=="location:"{print $2}' | tr -d '\r' | tail -n 1)"
	if [ -n "$loc" ]; then
		tag="$(basename "${loc%%\?*}")"
	fi

	# 2. Fallback to China mirror if direct GitHub failed and no custom mirror was set.
	case "$tag" in
		v[0-9]*)
			printf '%s' "$tag"
			return 0
			;;
	esac
	if [ -z "$mirror" ]; then
		# shellcheck disable=SC2086
		loc="$(curl -fsSI ${ca_opt} --connect-timeout 10 --max-time 20 "$(glash_apply_mirror "$base_url" "$DEFAULT_FALLBACK_MIRROR")" 2>/dev/null \
			| awk 'tolower($1)=="location:"{print $2}' | tr -d '\r' | tail -n 1)"
		if [ -n "$loc" ]; then
			tag="$(basename "${loc%%\?*}")"
		fi
	fi

	case "$tag" in
		v[0-9]*) printf '%s' "$tag"; return 0 ;;
		*) return 1 ;;
	esac
}

normalize_ver() {
	printf '%s' "${1#v}" | tr -d ' \t\r\n'
}

# Compare semver A vs B: prints -1 if A < B, 0 if equal, 1 if A > B.
compare_ver() {
	awk -v a="$1" -v b="$2" 'BEGIN {
		sub(/^v/, "", a); sub(/^v/, "", b)
		split(a, pa, /[-+]/); split(b, pb, /[-+]/)
		na = split(pa[1], va, "."); nb = split(pb[1], vb, ".")
		n = (na > nb ? na : nb)
		for (i = 1; i <= n; i++) {
			ai = (i <= na ? va[i] + 0 : 0)
			bi = (i <= nb ? vb[i] + 0 : 0)
			if (ai < bi) { print -1; exit }
			if (ai > bi) { print 1; exit }
		}
		if (a == b) { print 0; exit }
		if (pa[2] != "" && pb[2] == "") { print -1; exit }
		if (pa[2] == "" && pb[2] != "") { print 1; exit }
		print (a < b ? -1 : 1)
	}'
}

do_check() {
	glash_load_config
	local cur_ver target latest_tag latest_ver cmp
	cur_ver="$(normalize_ver "$(dbus get softcenter_module_glash_version 2>/dev/null || dbus get glash_version 2>/dev/null || echo 0.0.0)")"
	target="$(detect_merlin_target)"
	if ! latest_tag="$(resolve_latest_tag "$GITHUB_MIRROR")"; then
		echo "检查最新版本失败，请检查网络连接或配置 GitHub 加速镜像"
		return 1
	fi
	latest_ver="$(normalize_ver "$latest_tag")"
	cmp="$(compare_ver "$cur_ver" "$latest_ver")"
	echo "当前版本：v${cur_ver} | 最新版本：v${latest_ver} | 平台包：glash_merlin_${target}.tar.gz"
	if [ "$cmp" = "-1" ]; then
		echo "UPDATE_AVAILABLE=1"
	else
		echo "UPDATE_AVAILABLE=0"
	fi
	return 0
}

do_upgrade() {
	glash_load_config
	local force="${1:-0}"

	if ! acquire_up_lock; then
		echo "已有插件更新任务正在进行中，请稍候..."
		return 1
	fi

	local cur_ver target latest_tag latest_ver cmp
	cur_ver="$(normalize_ver "$(dbus get softcenter_module_glash_version 2>/dev/null || dbus get glash_version 2>/dev/null || echo 0.0.0)")"
	target="$(detect_merlin_target)"

	echo "正在检查 Glash 最新版本（当前 v${cur_ver}，平台 ${target}）..."
	if ! latest_tag="$(resolve_latest_tag "$GITHUB_MIRROR")"; then
		glash_log err "检查 Glash 最新版本失败"
		echo "错误：无法连接 GitHub 获取最新版本，请在设置中填写 GitHub 加速镜像（如 https://ghfast.top）后重试。"
		return 1
	fi
	latest_ver="$(normalize_ver "$latest_tag")"
	cmp="$(compare_ver "$cur_ver" "$latest_ver")"
	echo "检测到最新 Release：v${latest_ver}（当前已安装：v${cur_ver}）"

	if [ "$force" != "1" ] && [ "$cmp" != "-1" ]; then
		echo "当前已是最新版本 v${cur_ver}，无需重复更新。"
		return 0
	fi

	local tmp_avail
	tmp_avail="$(glash_df_avail_mb /tmp)"
	if [ "${tmp_avail:-0}" -lt 25 ]; then
		echo "错误：/tmp 内存盘剩余仅 ${tmp_avail}MB（至少需要 25MB 临时解压空间）。"
		return 1
	fi

	UP_TMP_DIR="/tmp/glash-up-$$"
	mkdir -p "$UP_TMP_DIR"

	local pkg_name="glash_merlin_${target}.tar.gz"
	local base_dl
	if [ -n "${GLASH_UPDATE_BASE_URL:-}" ]; then
		base_dl="${GLASH_UPDATE_BASE_URL%/}"
	else
		base_dl="https://github.com/${GLASH_REPO}/releases/download/${latest_tag}"
	fi

	local pkg_url="${base_dl}/${pkg_name}"
	local sum_url="${base_dl}/merlin-checksums.txt"
	local pkg_file="${UP_TMP_DIR}/${pkg_name}"
	local sum_file="${UP_TMP_DIR}/merlin-checksums.txt"

	echo "正在下载 ${pkg_name}..."
	if ! fetch_with_fallback "$pkg_url" "$pkg_file" "$GITHUB_MIRROR"; then
		glash_log err "下载梅林更新包失败: ${pkg_url}"
		echo "错误：下载 ${pkg_name} 失败（该 Release 可能尚未生成梅林包或网络波动）。"
		return 1
	fi

	# Verify SHA256 checksum when merlin-checksums.txt and sha256sum are available.
	if command -v sha256sum >/dev/null 2>&1; then
		if fetch_with_fallback "$sum_url" "$sum_file" "$GITHUB_MIRROR" 2>/dev/null; then
			local expected actual
			expected="$(awk -v f="$pkg_name" '$2==f || $2=="*"f {print $1; exit}' "$sum_file" 2>/dev/null || true)"
			if [ -n "$expected" ]; then
				actual="$(sha256sum "$pkg_file" | awk '{print $1}')"
				if [ "$expected" != "$actual" ]; then
					glash_log err "更新包 SHA256 校验失败: expected=${expected} actual=${actual}"
					echo "错误：安装包 SHA256 校验不一致，已中止升级！"
					return 1
				fi
				echo "SHA256 完整性校验通过。"
			fi
		fi
	fi

	echo "正在解压并校验新版安装包..."
	if ! tar -zxf "$pkg_file" -C "$UP_TMP_DIR" 2>/dev/null; then
		echo "错误：解压 ${pkg_name} 失败（文件可能损坏）。"
		return 1
	fi

	local pkg_dir="${UP_TMP_DIR}/glash"
	if [ ! -f "${pkg_dir}/install.sh" ] || [ ! -f "${pkg_dir}/webs/Module_glash.asp" ] || [ ! -f "${pkg_dir}/bin/glashd" ]; then
		echo "错误：更新包内容不完整，已中止升级。"
		return 1
	fi

	chmod 0755 "${pkg_dir}/bin/glashd" "${pkg_dir}/install.sh" 2>/dev/null || true
	local new_bin_ver
	new_bin_ver="$("${pkg_dir}/bin/glashd" --version 2>/dev/null | head -n 1)"
	if [ -z "$new_bin_ver" ]; then
		echo "错误：新版 glashd 无法在当前架构 ($(uname -m)) 上执行，已中止升级！"
		return 1
	fi
	echo "新版二进制探活通过：${new_bin_ver}"

	echo "开始执行原地覆盖升级（自动保留全部配置与订阅）..."
	if sh "${pkg_dir}/install.sh"; then
		glash_log info "Glash 梅林插件已在线升级：v${cur_ver} -> v${latest_ver}"
		echo "升级成功！v${cur_ver} -> v${latest_ver}，请刷新浏览器页面以加载新版界面。"
		return 0
	else
		glash_log err "执行新版 install.sh 失败"
		echo "错误：升级脚本执行失败，请查看上方日志。"
		return 1
	fi
}

case "${1:-}" in
	check)
		do_check
		;;
	upgrade)
		do_upgrade "${2:-0}"
		;;
	force)
		do_upgrade 1
		;;
	*)
		echo "Usage: $0 {check|upgrade|force}" >&2
		exit 1
		;;
esac
