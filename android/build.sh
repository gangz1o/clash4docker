#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
GO_DAEMON_DIR="${SCRIPT_DIR}/go-daemon"
ANDROID_APP_DIR="${SCRIPT_DIR}/app"
DIST_DIR="${SCRIPT_DIR}/dist"
CACHE_DIR="${SCRIPT_DIR}/.cache"

VERSION="${GLASH_VERSION:-3.9.2-android}"
VERSION_CODE="${GLASH_VERSION_CODE:-30902}"
ABIS="${ABIS:-arm64-v8a}"                         # 支持 arm64-v8a, armeabi-v7a, x86_64（逗号或空格分隔）
BUILD_TYPE="${BUILD_TYPE:-release}"               # release | debug
SKIP_WEB_BUILD="${SKIP_WEB_BUILD:-0}"
BUNDLE_GEODATA="${BUNDLE_GEODATA:-0}"
INSTALL="${INSTALL:-0}"

# 内核配置（与 desktop/build.sh 保持一致）
MIHOMO_VARIANT="${MIHOMO_VARIANT:-official}"      # official | smart
MIHOMO_VERSION="${MIHOMO_VERSION:-v1.19.33}"
MIHOMO_SMART_TAG="${MIHOMO_SMART_TAG:-Prerelease-Alpha}"

# 解析 ANDROID_HOME / NDK
ANDROID_SDK="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
if [[ -z "${ANDROID_SDK}" ]]; then
  if [[ -d "${HOME}/Library/Android/sdk" ]]; then
    ANDROID_SDK="${HOME}/Library/Android/sdk"
  elif [[ -d "${HOME}/Android/Sdk" ]]; then
    ANDROID_SDK="${HOME}/Android/Sdk"
  fi
fi
if [[ -z "${ANDROID_SDK}" || ! -d "${ANDROID_SDK}" ]]; then
  echo "ERROR: 未找到 Android SDK，请设置 ANDROID_HOME" >&2
  exit 1
fi
export ANDROID_HOME="${ANDROID_SDK}"
export ANDROID_SDK_ROOT="${ANDROID_SDK}"

NDK_DIR="${ANDROID_NDK_HOME:-}"
if [[ -z "${NDK_DIR}" && -d "${ANDROID_SDK}/ndk" ]]; then
  NDK_DIR="$(ls -1d "${ANDROID_SDK}/ndk"/* 2>/dev/null | sort -V | tail -n1 || true)"
fi
if [[ -z "${NDK_DIR}" || ! -d "${NDK_DIR}" ]]; then
  echo "ERROR: 未找到 Android NDK，请在 SDK Manager 中安装 NDK 或设置 ANDROID_NDK_HOME" >&2
  exit 1
fi

HOST_OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
NDK_PREBUILT_TAG="${HOST_OS}-x86_64"
if [[ ! -d "${NDK_DIR}/toolchains/llvm/prebuilt/${NDK_PREBUILT_TAG}/bin" ]]; then
  NDK_PREBUILT_TAG="$(ls -1 "${NDK_DIR}/toolchains/llvm/prebuilt" | head -n1)"
fi
NDK_BIN="${NDK_DIR}/toolchains/llvm/prebuilt/${NDK_PREBUILT_TAG}/bin"

# 备份占位 webdist，构建完成后自动还原保持工作区干净
BACKUP_DIR="$(mktemp -d)"
if [[ -f "${GO_DAEMON_DIR}/webdist/index.html" ]]; then
  cp "${GO_DAEMON_DIR}/webdist/index.html" "${BACKUP_DIR}/index.html"
fi
restore_workspace() {
  rm -rf "${GO_DAEMON_DIR}/webdist"
  mkdir -p "${GO_DAEMON_DIR}/webdist"
  if [[ -f "${BACKUP_DIR}/index.html" ]]; then
    cp "${BACKUP_DIR}/index.html" "${GO_DAEMON_DIR}/webdist/index.html"
  fi
  rm -rf "${BACKUP_DIR}"
}
trap restore_workspace EXIT

echo "==> [1/4] 准备前端构建产物 (web/dist -> android/go-daemon/webdist)"
if [[ "${SKIP_WEB_BUILD}" != "1" ]] && [[ ! -f "${ROOT_DIR}/web/dist/index.html.gz" ]]; then
  echo "    未找到 web/dist，正在执行 pnpm build..."
  pnpm --dir "${ROOT_DIR}/web" build
fi
if [[ ! -d "${ROOT_DIR}/web/dist" ]]; then
  echo "ERROR: ${ROOT_DIR}/web/dist 不存在，请先运行 pnpm --dir web build" >&2
  exit 1
fi

rm -rf "${GO_DAEMON_DIR}/webdist"
mkdir -p "${GO_DAEMON_DIR}/webdist"
cp -R "${ROOT_DIR}/web/dist/." "${GO_DAEMON_DIR}/webdist/"

JNILIBS_DIR="${ANDROID_APP_DIR}/app/src/main/jniLibs"
rm -rf "${JNILIBS_DIR}"
mkdir -p "${JNILIBS_DIR}" "${CACHE_DIR}" "${DIST_DIR}"

prepare_mihomo_for_abi() {
  local abi="$1"
  local out_path="$2"

  if [[ -n "${MIHOMO_BIN:-}" && -f "${MIHOMO_BIN}" ]]; then
    echo "    [${abi}] 使用本地 MIHOMO_BIN: ${MIHOMO_BIN}"
    cp "${MIHOMO_BIN}" "${out_path}"
    chmod 755 "${out_path}"
    return 0
  fi

  local mihomo_token=""
  case "${abi}" in
    arm64-v8a)   mihomo_token="android-arm64-v8" ;;
    armeabi-v7a) mihomo_token="android-armv7" ;;
    x86_64)      mihomo_token="android-amd64" ;;
    x86)         mihomo_token="android-386" ;;
    *)
      echo "ERROR: 不支持的 Android ABI: ${abi}" >&2
      exit 1
      ;;
  esac

  local cache_file=""
  local dl_url=""
  case "${MIHOMO_VARIANT}" in
    official)
      local asset="mihomo-${mihomo_token}-${MIHOMO_VERSION}.gz"
      cache_file="${CACHE_DIR}/${asset}"
      dl_url="https://github.com/MetaCubeX/mihomo/releases/download/${MIHOMO_VERSION}/${asset}"
      ;;
    smart)
      local pattern="mihomo-${mihomo_token}-alpha-smart-[0-9a-fA-F]+\.gz"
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
        echo "ERROR: 未找到 ${mihomo_token} 的 Smart Mihomo 资产（可改用 MIHOMO_VARIANT=official）" >&2
        exit 1
      fi
      cache_file="${CACHE_DIR}/${smart_asset}"
      dl_url="https://github.com/vernesong/mihomo/releases/download/${MIHOMO_SMART_TAG}/${smart_asset}"
      ;;
    *)
      echo "ERROR: 不支持的 MIHOMO_VARIANT=${MIHOMO_VARIANT}（仅支持 official 或 smart）" >&2
      exit 1
      ;;
  esac

  if [[ ! -s "${cache_file}" ]]; then
    echo "    [${abi}] 下载 ${dl_url} ..."
    local tmp_dl="${cache_file}.tmp"
    curl -fL --progress-bar --retry 3 --retry-delay 2 "${dl_url}" -o "${tmp_dl}"
    gzip -t "${tmp_dl}"
    mv "${tmp_dl}" "${cache_file}"
  else
    echo "    [${abi}] 命中 Mihomo 缓存: $(basename "${cache_file}")"
  fi

  gzip -dc "${cache_file}" > "${out_path}"
  chmod 755 "${out_path}"
  echo "    [${abi}] libmihomo.so 就绪 ($(du -h "${out_path}" | awk '{print $1}'))"
}

compile_glashd_for_abi() {
  local abi="$1"
  local out_path="$2"

  local goarch=""
  local goarm=""
  local cc=""
  case "${abi}" in
    arm64-v8a)
      goarch="arm64"
      cc="${NDK_BIN}/aarch64-linux-android24-clang"
      ;;
    armeabi-v7a)
      goarch="arm"
      goarm="7"
      cc="${NDK_BIN}/armv7a-linux-androideabi24-clang"
      ;;
    x86_64)
      goarch="amd64"
      cc="${NDK_BIN}/x86_64-linux-android24-clang"
      ;;
    x86)
      goarch="386"
      cc="${NDK_BIN}/i686-linux-android24-clang"
      ;;
    *)
      echo "ERROR: 不支持的 Android ABI: ${abi}" >&2
      exit 1
      ;;
  esac

  if [[ ! -x "${cc}" ]]; then
    echo "ERROR: 未找到 NDK 编译器: ${cc}" >&2
    exit 1
  fi

  echo "    [${abi}] NDK 编译 libglashd.so (GOOS=android GOARCH=${goarch})..."
  (
    cd "${GO_DAEMON_DIR}"
    CGO_ENABLED=1 \
    GOOS=android \
    GOARCH="${goarch}" \
    GOARM="${goarm}" \
    CC="${cc}" \
    CGO_LDFLAGS="-Wl,-z,max-page-size=16384" \
    go build \
      -trimpath \
      -ldflags="-s -w -X main.androidVersion=${VERSION}" \
      -o "${out_path}" \
      .
  )
  chmod 755 "${out_path}"
  echo "    [${abi}] libglashd.so 就绪 ($(du -h "${out_path}" | awk '{print $1}'))"
}

echo "==> [2/4] 准备各 ABI 原生核心与控制面 (ABIS=${ABIS}, variant=${MIHOMO_VARIANT})"
ABI_LIST="$(echo "${ABIS}" | tr ',' ' ')"
for abi in ${ABI_LIST}; do
  mkdir -p "${JNILIBS_DIR}/${abi}"
  prepare_mihomo_for_abi "${abi}" "${JNILIBS_DIR}/${abi}/libmihomo.so"
  compile_glashd_for_abi "${abi}" "${JNILIBS_DIR}/${abi}/libglashd.so"
done

GEODATA_ASSETS_DIR="${ANDROID_APP_DIR}/app/src/main/assets/geodata"
rm -rf "${GEODATA_ASSETS_DIR}"
if [[ "${BUNDLE_GEODATA}" == "1" ]]; then
  echo "==> [2.5/4] 准备离线 GeoData (assets/geodata)"
  mkdir -p "${CACHE_DIR}/geodata" "${GEODATA_ASSETS_DIR}"
  declare -a GEO_FILES=(
    "geoip.metadb|https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geoip.metadb"
    "geosite.dat|https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/geosite.dat"
    "country.mmdb|https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/country.mmdb"
    "ASN.mmdb|https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/GeoLite2-ASN.mmdb"
  )
  for entry in "${GEO_FILES[@]}"; do
    fname="${entry%%|*}"
    furl="${entry#*|}"
    if [[ ! -s "${CACHE_DIR}/geodata/${fname}" ]]; then
      curl -fsSL --retry 3 --retry-delay 2 "${furl}" -o "${CACHE_DIR}/geodata/${fname}.tmp"
      mv "${CACHE_DIR}/geodata/${fname}.tmp" "${CACHE_DIR}/geodata/${fname}"
    fi
    cp "${CACHE_DIR}/geodata/${fname}" "${GEODATA_ASSETS_DIR}/${fname}"
  done
fi

echo "==> [3/4] 打包 Android APK (${BUILD_TYPE})"
printf "sdk.dir=%s\n" "${ANDROID_SDK}" > "${ANDROID_APP_DIR}/local.properties"

GRADLE_TASK="assembleRelease"
APK_SRC="${ANDROID_APP_DIR}/app/build/outputs/apk/release/app-release.apk"
if [[ "${BUILD_TYPE}" == "debug" ]]; then
  GRADLE_TASK="assembleDebug"
  APK_SRC="${ANDROID_APP_DIR}/app/build/outputs/apk/debug/app-debug.apk"
fi

(
  cd "${ANDROID_APP_DIR}"
  GLASH_VERSION="${VERSION}" GLASH_VERSION_CODE="${VERSION_CODE}" ./gradlew "${GRADLE_TASK}"
)

ABI_SLUG="$(echo "${ABI_LIST}" | xargs | tr ' ' '-')"
APK_OUT="${DIST_DIR}/Glash-${VERSION}-${ABI_SLUG}-${BUILD_TYPE}.apk"
cp "${APK_SRC}" "${APK_OUT}"

echo "==> [4/4] 构建完成！"
echo "    APK 输出: ${APK_OUT} ($(du -h "${APK_OUT}" | awk '{print $1}'))"

if [[ "${INSTALL}" == "1" ]]; then
  echo "    正在通过 adb 安装并启动..."
  adb install -r "${APK_OUT}"
  adb shell am start -n dev.glash.android/.MainActivity
fi
