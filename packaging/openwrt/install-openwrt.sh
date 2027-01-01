#!/bin/sh
# One-command installer/upgrader for glash + luci-app-glash on OpenWrt 22.03+ (opkg & apk).
#
# Usage on OpenWrt:
#   sh -c "$(curl -fsSL https://raw.githubusercontent.com/gangz1o/clash4docker/master/packaging/openwrt/install-openwrt.sh)"
# Or with a GitHub mirror:
#   GITHUB_MIRROR=https://ghfast.top sh install-openwrt.sh [--version v3.4.1] [--uninstall]

set -eu

REPO="${GLASH_REPO:-gangz1o/clash4docker}"
MIRROR="${GITHUB_MIRROR:-}"
TARGET_TAG=""
UNINSTALL=0

while [ $# -gt 0 ]; do
	case "$1" in
		--version) TARGET_TAG="$2"; shift 2 ;;
		--mirror) MIRROR="$2"; shift 2 ;;
		--uninstall) UNINSTALL=1; shift ;;
		-h|--help)
			echo "Usage: $0 [--version v3.4.1] [--mirror https://ghfast.top] [--uninstall]"
			exit 0
			;;
		*) echo "Unknown argument: $1" >&2; exit 1 ;;
	esac
done

apply_mirror() {
	local raw="$1"
	local m
	m="$(printf '%s' "$MIRROR" | sed 's/[[:space:]]//g; s:/*$::')"
	if [ -n "$m" ]; then
		printf '%s/%s' "$m" "$raw"
	else
		printf '%s' "$raw"
	fi
}

if command -v apk >/dev/null 2>&1; then
	PKG_MGR="apk"
elif command -v opkg >/dev/null 2>&1; then
	PKG_MGR="opkg"
else
	echo "未检测到 opkg 或 apk，请确认当前设备为 OpenWrt 22.03+。" >&2
	exit 1
fi

if [ "$UNINSTALL" = "1" ]; then
	cfg_dir="$(uci -q get glash.main.config_dir 2>/dev/null || true)"
	[ -n "$cfg_dir" ] || cfg_dir="/etc/glash"
	cfg_dir="$(printf '%s' "$cfg_dir" | tr -cd 'a-zA-Z0-9_./-' | sed 's://*:/:g')"
	while [ "${cfg_dir%/}" != "$cfg_dir" ]; do cfg_dir="${cfg_dir%/}"; done
	case "$cfg_dir" in
		""|/|/etc|/usr|/var|/tmp|/root|/overlay|*..*) cfg_dir="" ;;
		/*) ;;
		*) cfg_dir="" ;;
	esac

	/etc/init.d/glash stop >/dev/null 2>&1 || true
	/usr/share/glash/lifecycle.sh down >/dev/null 2>&1 || true
	if [ "$PKG_MGR" = "apk" ]; then
		apk del luci-app-glash glash || true
	else
		opkg remove luci-app-glash glash || true
	fi

	# Idempotent runtime cleanup (also covers uninstalling older packages built before postrm cleanup).
	if [ -n "$cfg_dir" ] && [ -d "$cfg_dir" ]; then
		rm -rf "${cfg_dir}/glash/bin" "${cfg_dir}/ruleset" "${cfg_dir}/cache.db" 2>/dev/null || true
		for gf in geoip.metadb geoip.dat GeoIP.dat geosite.dat GeoSite.dat country.mmdb Country.mmdb ASN.mmdb Model.bin; do
			rm -f "${cfg_dir}/${gf}" 2>/dev/null || true
		done
	fi
	rm -rf /usr/share/glash/geodata /var/run/glash-core-dl.lock /tmp/glash-openwrt.log /var/run/glash-mihomo.pid /var/run/glash-fw.state /var/run/glash-dnsmasq.state 2>/dev/null || true
	rmdir /usr/share/glash /usr/libexec/glash 2>/dev/null || true

	echo "glash 与 luci-app-glash 已卸载（Mihomo 内核、GeoData 与运行缓存已清理，${cfg_dir:-/etc/glash} 中的订阅与配置已保留）。"
	exit 0
fi

if [ ! -f /etc/openwrt_release ]; then
	echo "警告：未检测到 /etc/openwrt_release，继续尝试安装..." >&2
fi

# Detect OpenWrt package architecture.
OW_ARCH=""
if [ "$PKG_MGR" = "apk" ]; then
	if [ -r /etc/apk/arch ]; then
		OW_ARCH="$(head -n 1 /etc/apk/arch 2>/dev/null | tr -d ' \t\r\n')"
	fi
	if [ -z "$OW_ARCH" ] && [ -r /etc/openwrt_release ]; then
		OW_ARCH="$(awk -F= '/^DISTRIB_ARCH=/{gsub(/["'\'' \t\r]/,"",$2); print $2; exit}' /etc/openwrt_release 2>/dev/null || true)"
	fi
	if [ -z "$OW_ARCH" ]; then
		OW_ARCH="$(apk --print-arch 2>/dev/null | tr -d ' \t\r\n' || true)"
	fi
else
	OW_ARCH="$(opkg print-architecture 2>/dev/null | awk '$2 != "all" && $2 != "noarch" { arch=$2 } END { print arch }')"
fi
if [ -z "$OW_ARCH" ]; then
	echo "无法识别当前 OpenWrt 软件包架构。" >&2
	exit 1
fi

# Map sub-architectures to published release package architectures.
RESOLVED_ARCH="$OW_ARCH"
FORCE_ARCH=0
case "$OW_ARCH" in
	x86_64|aarch64_generic|aarch64_cortex-a53|aarch64_cortex-a72|aarch64_cortex-a76|arm_cortex-a7_neon-vfpv4)
		;;
	aarch64_*)
		RESOLVED_ARCH="aarch64_generic"
		FORCE_ARCH=1
		;;
	arm_cortex-a*)
		RESOLVED_ARCH="arm_cortex-a7_neon-vfpv4"
		FORCE_ARCH=1
		;;
	*)
		echo "暂未预编译架构 ${OW_ARCH} 的安装包（当前支持 x86_64、aarch64_*、arm_cortex-a*）。" >&2
		exit 1
		;;
esac

# Resolve latest release tag if not specified.
if [ -z "$TARGET_TAG" ]; then
	loc="$(curl -fsSI --connect-timeout 10 --max-time 20 "$(apply_mirror "https://github.com/${REPO}/releases/latest")" 2>/dev/null \
		| awk 'tolower($1)=="location:"{print $2}' | tr -d '\r' | tail -n 1)"
	TARGET_TAG="$(basename "${loc%%\?*}")"
fi
if [ -z "$TARGET_TAG" ] || [ "$TARGET_TAG" = "latest" ]; then
	echo "获取最新 Release 版本号失败，请使用 --version vX.Y.Z 或 --mirror https://ghfast.top 重试。" >&2
	exit 1
fi
VER="${TARGET_TAG#v}"

TMP_DIR="/tmp/glash-install-$$"
mkdir -p "$TMP_DIR"
trap 'rm -rf "$TMP_DIR"' EXIT

BASE_URL="https://github.com/${REPO}/releases/download/${TARGET_TAG}"

if [ "$PKG_MGR" = "apk" ]; then
	CORE_FILE="glash-${VER}-r1-${RESOLVED_ARCH}.apk"
	LUCI_FILE="luci-app-glash-${VER}-r1-noarch.apk"
else
	CORE_FILE="glash_${VER}-r1_${RESOLVED_ARCH}.ipk"
	LUCI_FILE="luci-app-glash_${VER}-r1_all.ipk"
fi

echo "[1/3] 检测到 OpenWrt (${PKG_MGR} / ${OW_ARCH})，准备下载 glash ${TARGET_TAG}..."
curl -fsSL --retry 2 "$(apply_mirror "${BASE_URL}/${CORE_FILE}")" -o "${TMP_DIR}/${CORE_FILE}"
curl -fsSL --retry 2 "$(apply_mirror "${BASE_URL}/${LUCI_FILE}")" -o "${TMP_DIR}/${LUCI_FILE}"

echo "[2/3] 安装依赖并部署软件包..."
if [ "$PKG_MGR" = "apk" ]; then
	apk update || true
	if [ "$FORCE_ARCH" = "1" ]; then
		apk add --allow-untrusted --arch "$RESOLVED_ARCH" "${TMP_DIR}/${CORE_FILE}" "${TMP_DIR}/${LUCI_FILE}"
	else
		apk add --allow-untrusted "${TMP_DIR}/${CORE_FILE}" "${TMP_DIR}/${LUCI_FILE}"
	fi
else
	opkg update || true
	if [ "$FORCE_ARCH" = "1" ]; then
		opkg install --force-architecture "${TMP_DIR}/${CORE_FILE}" "${TMP_DIR}/${LUCI_FILE}"
	else
		opkg install "${TMP_DIR}/${CORE_FILE}" "${TMP_DIR}/${LUCI_FILE}"
	fi
fi

if [ -n "$MIRROR" ]; then
	uci set "glash.main.github_mirror=${MIRROR}"
	uci commit glash
fi

echo "[3/3] 启动 glash 服务..."
/etc/init.d/glash enable >/dev/null 2>&1 || true
/etc/init.d/glash restart >/dev/null 2>&1 || true

LAN_IP="$(uci -q get network.lan.ipaddr 2>/dev/null || echo '192.168.1.1')"
echo ""
echo "glash OpenWrt 插件安装完成！"
echo "  LuCI 入口:      http://${LAN_IP}/cgi-bin/luci/admin/services/glash"
echo "  原生 Web 面板:  http://${LAN_IP}:9090"
echo "  首次使用提示:   先在面板完成订阅导入与内核拉起，再到 LuCI「OpenWrt 集成设置」开启 TUN 或 TProxy 透明代理与 dnsmasq 转发。"
