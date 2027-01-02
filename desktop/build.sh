#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
VERSION="${GLASH_VERSION:-3.9.3}"
DIST_DIR="${SCRIPT_DIR}/dist"
CACHE_DIR="${SCRIPT_DIR}/.cache"
SKIP_WEB_BUILD="${SKIP_WEB_BUILD:-0}"

# 内核打包配置（与 Dockerfile 保持一致，默认内置对应平台官方 Mihomo 内核）
BUNDLE_CORE="${BUNDLE_CORE:-1}"
MIHOMO_VARIANT="${MIHOMO_VARIANT:-official}"       # official | smart
MIHOMO_VERSION="${MIHOMO_VERSION:-v1.19.33}"       # 官方内核版本号
MIHOMO_SMART_TAG="${MIHOMO_SMART_TAG:-Prerelease-Alpha}"
MIHOMO_AMD64_LEVEL="${MIHOMO_AMD64_LEVEL:-compatible}"
MYGO_CLI_VERSION="${MYGO_CLI_VERSION:-v1.0.0-beta.19}"

# macOS 正式分发签名与 Apple 公证配置（检测到本机 Developer ID Application 证书时自动启用）
MACOS_SIGN_IDENTITY="${MACOS_SIGN_IDENTITY:-}"
MACOS_NOTARY_PROFILE="${MACOS_NOTARY_PROFILE:-glash-notary}"
SKIP_NOTARIZE="${SKIP_NOTARIZE:-0}"

# 目标平台参数：默认本机，传 "all" 打包 macOS + Linux + Windows，或逗号分隔列表
PLATFORMS_ARG="${1:-$(go env GOOS)/$(go env GOARCH)}"
if [[ "${PLATFORMS_ARG}" == "all" ]]; then
  PLATFORMS_ARG="darwin/arm64,linux/amd64,windows/amd64"
fi

# 备份占位文件，构建完成后自动恢复工作区干净状态
BACKUP_DIR="$(mktemp -d)"
if [[ -f "${SCRIPT_DIR}/webdist/index.html" ]]; then
  cp "${SCRIPT_DIR}/webdist/index.html" "${BACKUP_DIR}/index.html"
fi
restore_embedded_dirs() {
  rm -rf "${SCRIPT_DIR}/webdist"
  mkdir -p "${SCRIPT_DIR}/webdist"
  if [[ -f "${BACKUP_DIR}/index.html" ]]; then
    cp "${BACKUP_DIR}/index.html" "${SCRIPT_DIR}/webdist/index.html"
  fi
  rm -rf "${SCRIPT_DIR}/corebin"
  mkdir -p "${SCRIPT_DIR}/corebin"
  touch "${SCRIPT_DIR}/corebin/.gitkeep"
  rm -rf "${BACKUP_DIR}"
}
trap restore_embedded_dirs EXIT

resolve_mygo_cli() {
  if command -v mygo >/dev/null 2>&1; then
    command -v mygo
    return 0
  fi
  local gopath_bin="$(go env GOPATH)/bin/mygo"
  if [[ -x "${gopath_bin}" ]]; then
    echo "${gopath_bin}"
    return 0
  fi
  echo "    正在安装 mygo 打包 CLI (${MYGO_CLI_VERSION})..." >&2
  go install "github.com/egoist/mygo/cmd/mygo@${MYGO_CLI_VERSION}" >&2
  echo "${gopath_bin}"
}

resolve_macos_sign_identity() {
  if [[ -n "${MACOS_SIGN_IDENTITY}" ]]; then
    echo "${MACOS_SIGN_IDENTITY}"
    return 0
  fi
  if [[ "$(uname -s)" != "Darwin" ]]; then
    return 0
  fi
  security find-identity -v -p codesigning 2>/dev/null \
    | sed -n 's/.*"\(Developer ID Application: [^"]*\)".*/\1/p' \
    | head -n1 || true
}

write_core_sha256() {
  local gz_file="$1"
  local sha_file="${gz_file}.sha256"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "${gz_file}" | awk '{print $1}' > "${sha_file}"
  else
    shasum -a 256 "${gz_file}" | awk '{print $1}' > "${sha_file}"
  fi
}

prepare_core_for_target() {
  local target_os="$1"
  local target_arch="$2"
  local sign_identity="${3:-}"

  rm -rf "${SCRIPT_DIR}/corebin"
  mkdir -p "${SCRIPT_DIR}/corebin" "${CACHE_DIR}"
  touch "${SCRIPT_DIR}/corebin/.gitkeep"

  if [[ "${BUNDLE_CORE}" == "0" ]]; then
    echo "    已跳过内置内核 (BUNDLE_CORE=0)"
    return 0
  fi

  if [[ -n "${MIHOMO_BIN:-}" ]]; then
    if [[ ! -f "${MIHOMO_BIN}" ]]; then
      echo "ERROR: 指定的 MIHOMO_BIN 不存在: ${MIHOMO_BIN}" >&2
      exit 1
    fi
    echo "    压缩本地内核: ${MIHOMO_BIN}"
    gzip -9 -c "${MIHOMO_BIN}" > "${SCRIPT_DIR}/corebin/mihomo.gz"
    write_core_sha256 "${SCRIPT_DIR}/corebin/mihomo.gz"
    return 0
  fi

  local arch_token=""
  local archive_ext="gz"
  case "${target_os}/${target_arch}" in
    darwin/arm64)   arch_token="darwin-arm64"; archive_ext="gz" ;;
    darwin/amd64)   arch_token="darwin-amd64-${MIHOMO_AMD64_LEVEL}"; archive_ext="gz" ;;
    linux/arm64)    arch_token="linux-arm64"; archive_ext="gz" ;;
    linux/amd64)    arch_token="linux-amd64-${MIHOMO_AMD64_LEVEL}"; archive_ext="gz" ;;
    windows/amd64)  arch_token="windows-amd64-${MIHOMO_AMD64_LEVEL}"; archive_ext="zip" ;;
    windows/arm64)  arch_token="windows-arm64"; archive_ext="zip" ;;
    *)
      echo "ERROR: 暂未自动匹配 ${target_os}/${target_arch} 的内置内核，请手动设置 MIHOMO_BIN" >&2
      exit 1
      ;;
  esac

  local cache_gz=""
  local dl_url=""
  case "${MIHOMO_VARIANT}" in
    official)
      local asset="mihomo-${arch_token}-${MIHOMO_VERSION}.${archive_ext}"
      cache_gz="${CACHE_DIR}/mihomo-${arch_token}-${MIHOMO_VERSION}.embedded.gz"
      dl_url="https://github.com/MetaCubeX/mihomo/releases/download/${MIHOMO_VERSION}/${asset}"
      ;;
    smart)
      local pattern="mihomo-${arch_token}-alpha-smart-[0-9a-fA-F]+\.${archive_ext}"
      local smart_asset=""
      smart_asset="$(curl -fsSL --retry 2 -H "Accept: application/vnd.github+json" \
        "https://api.github.com/repos/vernesong/mihomo/releases/tags/${MIHOMO_SMART_TAG}" 2>/dev/null \
        | grep -oE "${pattern}" | head -n1 || true)"
      if [[ -z "${smart_asset}" ]]; then
        smart_asset="$(curl -fsSL --retry 3 --retry-delay 2 \
          "https://github.com/vernesong/mihomo/releases/expanded_assets/${MIHOMO_SMART_TAG}" \
          | grep -oE "${pattern}" | head -n1 || true)"
      fi
      if [[ -z "${smart_asset}" ]]; then
        echo "ERROR: 未能解析 ${arch_token} 的 Smart Mihomo 资产" >&2
        exit 1
      fi
      cache_gz="${CACHE_DIR}/${smart_asset%.zip}.embedded.gz"
      cache_gz="${cache_gz%.gz}.gz"
      dl_url="https://github.com/vernesong/mihomo/releases/download/${MIHOMO_SMART_TAG}/${smart_asset}"
      ;;
    *)
      echo "ERROR: 不支持的 MIHOMO_VARIANT=${MIHOMO_VARIANT}（仅支持 official 或 smart）" >&2
      exit 1
      ;;
  esac

  # 复用先前直接下载的 .gz 缓存（向后兼容旧缓存文件名）
  local legacy_gz="${CACHE_DIR}/mihomo-${arch_token}-${MIHOMO_VERSION}.gz"
  if [[ ! -s "${cache_gz}" && "${archive_ext}" == "gz" && -s "${legacy_gz}" ]]; then
    cache_gz="${legacy_gz}"
  fi

  if [[ ! -s "${cache_gz}" ]]; then
    echo "    正在下载 ${dl_url} ..."
    local tmp_dl="${CACHE_DIR}/.dl-$$.${archive_ext}"
    curl -fL --progress-bar --retry 3 --retry-delay 2 "${dl_url}" -o "${tmp_dl}"
    if [[ "${archive_ext}" == "gz" ]]; then
      gzip -t "${tmp_dl}"
      mv "${tmp_dl}" "${cache_gz}"
    else
      # Windows 官方发布包为 .zip，解压出 .exe 后统一用 gzip -9 压缩内嵌（运行时由 core_manager.go 跨平台秒级解压）
      local tmp_unzip="$(mktemp -d)"
      unzip -q "${tmp_dl}" -d "${tmp_unzip}"
      local exe_file
      exe_file="$(find "${tmp_unzip}" -maxdepth 2 -type f -name '*.exe' | head -n1 || true)"
      if [[ -z "${exe_file}" || ! -s "${exe_file}" ]]; then
        rm -rf "${tmp_dl}" "${tmp_unzip}"
        echo "ERROR: Windows Mihomo zip 包中未找到 .exe 内核" >&2
        exit 1
      fi
      gzip -9 -c "${exe_file}" > "${cache_gz}.tmp"
      gzip -t "${cache_gz}.tmp"
      mv "${cache_gz}.tmp" "${cache_gz}"
      rm -rf "${tmp_dl}" "${tmp_unzip}"
    fi
  else
    echo "    命中本地内核缓存: $(basename "${cache_gz}")"
  fi

  if [[ "${target_os}" == "darwin" && -n "${sign_identity}" && "${sign_identity}" != "-" && "$(uname -s)" == "Darwin" ]]; then
    echo "    使用 Developer ID 签名内置 Mihomo 内核 (Hardened Runtime + Timestamp)..."
    local tmp_core_dir="$(mktemp -d)"
    gunzip -c "${cache_gz}" > "${tmp_core_dir}/mihomo"
    chmod +x "${tmp_core_dir}/mihomo"
    codesign --force --options runtime --timestamp --sign "${sign_identity}" "${tmp_core_dir}/mihomo"
    gzip -9 -c "${tmp_core_dir}/mihomo" > "${SCRIPT_DIR}/corebin/mihomo.gz"
    rm -rf "${tmp_core_dir}"
  else
    cp "${cache_gz}" "${SCRIPT_DIR}/corebin/mihomo.gz"
  fi
  write_core_sha256 "${SCRIPT_DIR}/corebin/mihomo.gz"
  echo "    已准备内置内核压缩包: $(du -h "${SCRIPT_DIR}/corebin/mihomo.gz" | awk '{print $1}')"
}

echo "==> [1/2] 准备前端构建产物 (web/dist -> desktop/webdist)"
if [[ "${SKIP_WEB_BUILD}" != "1" ]] && [[ ! -f "${ROOT_DIR}/web/dist/index.html.gz" ]]; then
  echo "    未找到 web/dist，正在执行 pnpm build..."
  pnpm --dir "${ROOT_DIR}/web" build
fi

if [[ ! -d "${ROOT_DIR}/web/dist" ]]; then
  echo "ERROR: ${ROOT_DIR}/web/dist 不存在，请先运行 pnpm --dir web build" >&2
  exit 1
fi

rm -rf "${SCRIPT_DIR}/webdist"
mkdir -p "${SCRIPT_DIR}/webdist" "${DIST_DIR}"
cp -R "${ROOT_DIR}/web/dist/." "${SCRIPT_DIR}/webdist/"

MYGO_BIN="$(resolve_mygo_cli)"
echo "==> [2/2] 使用 mygo CLI 打包目标平台: ${PLATFORMS_ARG}"

IFS=',' read -ra TARGET_LIST <<< "${PLATFORMS_ARG}"
for raw_target in "${TARGET_LIST[@]}"; do
  target="$(echo "${raw_target}" | xargs)"
  [[ -z "${target}" ]] && continue
  target_os="${target%/*}"
  target_arch="${target#*/}"

  echo ""
  echo "----------------------------------------------------------------"
  echo "==> 构建 ${target_os}/${target_arch} (v${VERSION}, variant=${MIHOMO_VARIANT})"
  echo "----------------------------------------------------------------"

  sign_identity=""
  if [[ "${target_os}" == "darwin" ]]; then
    sign_identity="$(resolve_macos_sign_identity)"
  fi

  prepare_core_for_target "${target_os}" "${target_arch}" "${sign_identity}"

  extra_flags=()
  if [[ "${target_os}" == "darwin" ]]; then
    if [[ -n "${sign_identity}" ]]; then
      echo "    检测到 macOS 分发签名证书: ${sign_identity}"
      extra_flags+=("-sign" "${sign_identity}")
    else
      echo "    提示: 本机钥匙串未检测到 Developer ID Application 证书，将使用 ad-hoc 临时签名（发给其他 Mac 需先导入 Developer ID Application 证书）"
    fi
  fi
  if [[ "${target_os}" == "windows" ]] && ! command -v makensis >/dev/null 2>&1; then
    echo "    提示: 未检测到 makensis，跳过 NSIS 安装包，仅生成带图标的 Glash.exe 与绿色便携压缩包"
    extra_flags+=("-skip-installer")
  fi

  (
    cd "${SCRIPT_DIR}"
    "${MYGO_BIN}" build \
      -platform "${target}" \
      -version "${VERSION}" \
      -skip-build-command \
      -o "${DIST_DIR}" \
      ${extra_flags[@]+"${extra_flags[@]}"}
  )

  # macOS 正式签名构建完成后自动提交 Apple 公证并装订票据（确保任意 Mac 下载不报移到废纸篓）
  if [[ "${target_os}" == "darwin" && -n "${sign_identity}" && "${sign_identity}" != "-" && "${SKIP_NOTARIZE}" != "1" && "$(uname -s)" == "Darwin" ]]; then
    dmg_path="${DIST_DIR}/darwin-${target_arch}/glash-${VERSION}-${target_arch}.dmg"
    app_path="${DIST_DIR}/darwin-${target_arch}/Glash.app"
    if [[ -f "${dmg_path}" ]]; then
      echo "    正在提交 Apple 公证 (${MACOS_NOTARY_PROFILE}): $(basename "${dmg_path}") ..."
      xcrun notarytool submit "${dmg_path}" --keychain-profile "${MACOS_NOTARY_PROFILE}" --wait
      echo "    正在装订公证票据 (Staple)..."
      xcrun stapler staple "${dmg_path}"
      xcrun stapler validate "${dmg_path}"
      if [[ -d "${app_path}" ]]; then
        xcrun stapler staple "${app_path}" >/dev/null 2>&1 || true
      fi
      spctl --assess --type open --context context:primary-signature -vv "${dmg_path}" || true
      echo "    ✓ macOS 正式签名与 Apple 公证完成: ${dmg_path}"
    fi
  fi

  # Windows 额外生成一份绿色便携 zip，方便免安装直接解压运行
  if [[ "${target_os}" == "windows" ]]; then
    win_exe=""
    for cand in \
      "${DIST_DIR}/windows-${target_arch}/Glash.exe" \
      "${DIST_DIR}/windows-${target_arch}/glash.exe" \
      "${DIST_DIR}/Glash.exe"; do
      if [[ -f "${cand}" ]]; then
        win_exe="${cand}"
        break
      fi
    done
    if [[ -n "${win_exe}" ]]; then
      portable_zip="$(dirname "${win_exe}")/glash-${VERSION}-windows-${target_arch}-portable.zip"
      rm -f "${portable_zip}"
      (cd "$(dirname "${win_exe}")" && zip -q -9 "${portable_zip}" "$(basename "${win_exe}")")
      echo "    额外生成 Windows 绿色便携包: ${portable_zip} ($(du -h "${portable_zip}" | awk '{print $1}'))"
    fi
  fi
done

echo ""
echo "==> 全部目标平台构建完成，产物汇总 (${DIST_DIR}):"
ls -lh "${DIST_DIR}"
