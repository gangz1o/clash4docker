#!/bin/sh
# One-command setup script to register the official signed glash OpenWrt Feed
# (supports both OpenWrt 22.03-24.10 opkg and OpenWrt 25.12+ apk).
#
# Usage on OpenWrt:
#   curl -fsSL https://gangz1o.github.io/clash4docker/feed.sh | sh
# Remove feed:
#   curl -fsSL https://gangz1o.github.io/clash4docker/feed.sh | sh -s -- --remove

set -eu

FEED_URL="${GLASH_FEED_URL:-https://gangz1o.github.io/clash4docker}"
REMOVE=0

while [ $# -gt 0 ]; do
	case "$1" in
		--url) FEED_URL="$2"; shift 2 ;;
		--remove|--uninstall) REMOVE=1; shift ;;
		-h|--help)
			echo "Usage: $0 [--url https://gangz1o.github.io/clash4docker] [--remove]"
			exit 0
			;;
		*) echo "Unknown argument: $1" >&2; exit 1 ;;
	esac
done

FEED_URL="$(printf '%s' "$FEED_URL" | sed 's:/*$::')"

fetch_to() {
	local url="$1"
	local dest="$2"
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --connect-timeout 15 --max-time 60 --retry 2 "$url" -o "$dest"
	elif command -v uclient-fetch >/dev/null 2>&1; then
		uclient-fetch -qO "$dest" "$url"
	elif command -v wget >/dev/null 2>&1; then
		wget -qO "$dest" "$url"
	else
		echo "未找到 curl / uclient-fetch / wget，无法下载软件源密钥。" >&2
		return 1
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

if [ "$REMOVE" = "1" ]; then
	if [ "$PKG_MGR" = "apk" ]; then
		rm -f /etc/apk/repositories.d/glash.list /etc/apk/keys/glash.pem
		apk update || true
	else
		if [ -f /etc/opkg/customfeeds.conf ]; then
			sed -i '/^src\/gz glash /d' /etc/opkg/customfeeds.conf
		fi
		opkg update || true
	fi
	echo "已移除 glash OpenWrt 软件源。"
	exit 0
fi

# Detect OpenWrt package architecture accurately on both opkg and apk (25.12+).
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

case "$OW_ARCH" in
	x86_64|aarch64_generic|aarch64_cortex-a53|aarch64_cortex-a72|aarch64_cortex-a76|arm_cortex-a7_neon-vfpv4)
		FEED_ARCH="$OW_ARCH"
		;;
	*)
		echo "当前软件源暂未包含架构 ${OW_ARCH}（已内置支持 x86_64、aarch64_generic、aarch64_cortex-a53/a72/a76、arm_cortex-a7_neon-vfpv4）。" >&2
		echo "你仍可使用 install-openwrt.sh 或自行通过 build-packages.sh --arches ${OW_ARCH} 打包安装。" >&2
		exit 1
		;;
esac

echo "[1/3] 检测到 OpenWrt (${PKG_MGR} / ${FEED_ARCH})，正在导入 glash 官方签名公钥..."

if [ "$PKG_MGR" = "apk" ]; then
	mkdir -p /etc/apk/keys /etc/apk/repositories.d
	fetch_to "${FEED_URL}/public-key.pem" /etc/apk/keys/glash.pem
	echo "[2/3] 写入软件源 /etc/apk/repositories.d/glash.list..."
	printf '%s/apk/%s/packages.adb\n' "$FEED_URL" "$FEED_ARCH" > /etc/apk/repositories.d/glash.list
	echo "[3/3] 刷新软件源索引 (apk update)..."
	apk update
	echo ""
	echo "glash 软件源配置成功！"
	echo "  - 命令行安装：  apk add luci-app-glash"
	echo "  - LuCI 界面安装：进入「系统 → 软件包」刷新列表后搜索 luci-app-glash 安装"
	echo "  - 日后升级：    apk update && apk upgrade glash luci-app-glash"
else
	TMP_KEY="/tmp/glash-key-build.pub.$$"
	trap 'rm -f "$TMP_KEY"' EXIT
	fetch_to "${FEED_URL}/key-build.pub" "$TMP_KEY"
	if command -v opkg-key >/dev/null 2>&1; then
		opkg-key add "$TMP_KEY"
	elif command -v usign >/dev/null 2>&1; then
		mkdir -p /etc/opkg/keys
		fp="$(usign -F -p "$TMP_KEY")"
		cp "$TMP_KEY" "/etc/opkg/keys/${fp}"
	else
		echo "警告：未找到 opkg-key/usign，若开启了签名校验请手动信任公钥。" >&2
	fi
	rm -f "$TMP_KEY"

	echo "[2/3] 写入软件源 /etc/opkg/customfeeds.conf..."
	mkdir -p /etc/opkg
	touch /etc/opkg/customfeeds.conf
	sed -i '/^src\/gz glash /d' /etc/opkg/customfeeds.conf
	printf 'src/gz glash %s/opkg/%s\n' "$FEED_URL" "$FEED_ARCH" >> /etc/opkg/customfeeds.conf

	echo "[3/3] 刷新软件源索引 (opkg update)..."
	opkg update
	echo ""
	echo "glash 软件源配置成功！"
	echo "  - 命令行安装：  opkg install luci-app-glash"
	echo "  - LuCI 界面安装：进入「系统 → 软件包」刷新列表后搜索 luci-app-glash 安装"
	echo "  - 日后升级：    opkg update && opkg upgrade glash luci-app-glash"
fi
