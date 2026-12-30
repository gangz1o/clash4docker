#!/usr/bin/env bash
set -Eeuo pipefail

# glash Native Linux Installer (systemd)
# Usage:
#   sudo bash scripts/install-linux.sh [--variant official|smart] [--mirror https://ghfast.top] [--uninstall]

VARIANT="official"
MIRROR=""
UNINSTALL=false
CONFIG_DIR="/etc/glash"
GEODATA_DIR="/var/lib/glash/geodata"
BIN_DIR="/usr/local/bin"
SERVICE_FILE="/etc/systemd/system/glashd.service"
MIHOMO_VERSION="${MIHOMO_VERSION:-v1.19.33}"
MIHOMO_SMART_TAG="${MIHOMO_SMART_TAG:-Prerelease-Alpha}"
MIHOMO_SMART_VERSION="${MIHOMO_SMART_VERSION:-alpha-smart-15d3fbb}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --variant) VARIANT="${2:-official}"; shift 2 ;;
    --mirror) MIRROR="${2:-}"; shift 2 ;;
    --uninstall) UNINSTALL=true; shift ;;
    -h|--help)
      echo "Usage: sudo $0 [--variant official|smart] [--mirror https://ghfast.top] [--uninstall]"
      exit 0
      ;;
    *) echo "Unknown argument: $1" >&2; exit 1 ;;
  esac
done

if [[ "$(id -u)" -ne 0 ]]; then
  echo "请使用 root / sudo 运行此脚本。" >&2
  exit 1
fi

if [[ "${UNINSTALL}" == "true" ]]; then
  systemctl disable --now glashd 2>/dev/null || true
  rm -f "${SERVICE_FILE}" "${BIN_DIR}/glashd" "${BIN_DIR}/mihomo"
  systemctl daemon-reload 2>/dev/null || true
  echo "glash 已卸载（配置目录 ${CONFIG_DIR} 已保留，如需彻底清理请手动删除）。"
  exit 0
fi

apply_mirror() {
  local raw="$1"
  if [[ -n "${MIRROR}" ]]; then
    echo "${MIRROR%/}/${raw}"
  else
    echo "${raw}"
  fi
}

ARCH_RAW="$(uname -m)"
case "${ARCH_RAW}" in
  x86_64|amd64) GOARCH="amd64"; MIHOMO_ARCH="amd64-compatible" ;;
  aarch64|arm64) GOARCH="arm64"; MIHOMO_ARCH="arm64" ;;
  armv7l|armv7) GOARCH="arm"; MIHOMO_ARCH="armv7" ;;
  *) echo "暂不支持的架构: ${ARCH_RAW}" >&2; exit 1 ;;
esac

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
mkdir -p "${CONFIG_DIR}/hooks.d" "${GEODATA_DIR}" "${BIN_DIR}"

if [[ -f "${REPO_ROOT}/cmd/glashd/main.go" ]] && command -v go >/dev/null 2>&1; then
  echo "[1/4] 从本地源码构建 glashd (${GOARCH})..."
  if [[ -d "${REPO_ROOT}/web" ]] && command -v pnpm >/dev/null 2>&1; then
    (cd "${REPO_ROOT}/web" && pnpm install --frozen-lockfile && pnpm build)
    rm -rf "${REPO_ROOT}/internal/api/webdist"
    cp -r "${REPO_ROOT}/web/dist" "${REPO_ROOT}/internal/api/webdist"
  fi
  (cd "${REPO_ROOT}" && CGO_ENABLED=0 GOOS=linux GOARCH="${GOARCH}" go build -trimpath -ldflags="-s -w" -o "${BIN_DIR}/glashd" ./cmd/glashd)
  chmod 755 "${BIN_DIR}/glashd"
else
  echo "未找到本地源码与 Go 工具链，请先将预编译的 glashd 放置到 ${BIN_DIR}/glashd 后重跑。" >&2
  exit 1
fi

echo "[2/4] 下载 Mihomo 内核 (${VARIANT} / ${MIHOMO_ARCH})..."
if [[ "${VARIANT}" == "smart" ]]; then
  DL_URL="$(apply_mirror "https://github.com/vernesong/mihomo/releases/download/${MIHOMO_SMART_TAG}/mihomo-linux-${MIHOMO_ARCH}-${MIHOMO_SMART_VERSION}.gz")"
else
  DL_URL="$(apply_mirror "https://github.com/MetaCubeX/mihomo/releases/download/${MIHOMO_VERSION}/mihomo-linux-${MIHOMO_ARCH}-${MIHOMO_VERSION}.gz")"
fi
curl -fsSL "${DL_URL}" | gunzip > "${BIN_DIR}/mihomo.tmp"
chmod 755 "${BIN_DIR}/mihomo.tmp"
mv -f "${BIN_DIR}/mihomo.tmp" "${BIN_DIR}/mihomo"

echo "[3/4] 下载 GeoData 规则数据库..."
for f in geoip.metadb geosite.dat country.mmdb; do
  if [[ ! -f "${GEODATA_DIR}/${f}" ]]; then
    curl -fsSL "$(apply_mirror "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/${f}")" -o "${GEODATA_DIR}/${f}.tmp"
    mv -f "${GEODATA_DIR}/${f}.tmp" "${GEODATA_DIR}/${f}"
  fi
done
if [[ ! -f "${GEODATA_DIR}/ASN.mmdb" ]]; then
  curl -fsSL "$(apply_mirror "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/GeoLite2-ASN.mmdb")" -o "${GEODATA_DIR}/ASN.mmdb.tmp"
  mv -f "${GEODATA_DIR}/ASN.mmdb.tmp" "${GEODATA_DIR}/ASN.mmdb"
fi
if [[ "${VARIANT}" == "smart" && ! -f "${GEODATA_DIR}/Model.bin" ]]; then
  curl -fsSL "$(apply_mirror "https://github.com/vernesong/mihomo/releases/download/LightGBM-Model/Model.bin")" -o "${GEODATA_DIR}/Model.bin.tmp"
  mv -f "${GEODATA_DIR}/Model.bin.tmp" "${GEODATA_DIR}/Model.bin"
fi

echo "[4/4] 安装并启动 systemd 服务..."
cp "${REPO_ROOT}/packaging/systemd/glashd.service" "${SERVICE_FILE}"
sed -i "s/GLASH_CORE_VARIANT=official/GLASH_CORE_VARIANT=${VARIANT}/" "${SERVICE_FILE}"
systemctl daemon-reload
systemctl enable --now glashd

echo ""
echo "glash 已安装并启动！"
echo "  控制台地址: http://$(hostname -I 2>/dev/null | awk '{print $1}' || echo '127.0.0.1'):9090"
echo "  服务状态:   systemctl status glashd"
echo "  查看日志:   journalctl -u glashd -f"
echo "  旁路由提示: 如需作为局域网透明代理网关，请开启 IP 转发: sysctl -w net.ipv4.ip_forward=1"
