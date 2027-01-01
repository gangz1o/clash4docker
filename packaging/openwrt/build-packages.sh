#!/usr/bin/env bash
set -Eeuo pipefail

# Build OpenWrt .ipk (opkg) and .apk (OpenWrt 25.12+ APKv3 via apk mkpkg) packages
# for glash (core) and luci-app-glash (LuCI2 UI).
#
# Usage:
#   bash packaging/openwrt/build-packages.sh [options]
#
# Options:
#   --version <ver>       Package version without leading 'v' (default: read from cmd/glashd/main.go)
#   --release <num>       Package release number (default: 1)
#   --arches <csv>        Comma-separated OpenWrt target arches
#                         (default: x86_64,aarch64_generic,aarch64_cortex-a53,aarch64_cortex-a72,aarch64_cortex-a76,arm_cortex-a7_neon-vfpv4)
#   --format <fmt>        ipk | apk | all (default: all)
#   --apk-sign-key <file> Optional PEM private key to sign generated .apk packages
#   --bin-dir <dir>       Optional directory containing prebuilt glashd-linux-{amd64,arm64,armv7} binaries
#   --skip-web            Skip building web UI (use existing internal/api/webdist)
#   --out-dir <dir>       Output directory (default: dist-openwrt)

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

VERSION=""
RELEASE="1"
ARCHES="x86_64,aarch64_generic,aarch64_cortex-a53,aarch64_cortex-a72,aarch64_cortex-a76,arm_cortex-a7_neon-vfpv4"
FORMAT="all"
APK_SIGN_KEY=""
BIN_DIR=""
SKIP_WEB=false
OUT_DIR="${REPO_ROOT}/dist-openwrt"
APK_IMAGE="${APK_IMAGE:-alpine:edge}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version) VERSION="${2#v}"; shift 2 ;;
    --release) RELEASE="$2"; shift 2 ;;
    --arches) ARCHES="$2"; shift 2 ;;
    --format) FORMAT="$2"; shift 2 ;;
    --apk-sign-key) APK_SIGN_KEY="$2"; shift 2 ;;
    --bin-dir) BIN_DIR="$2"; shift 2 ;;
    --skip-web) SKIP_WEB=true; shift ;;
    --out-dir) OUT_DIR="$2"; shift 2 ;;
    -h|--help)
      sed -n '3,19p' "$0"
      exit 0
      ;;
    *) echo "Unknown option: $1" >&2; exit 1 ;;
  esac
done

if [[ -z "${VERSION}" ]]; then
  VERSION="$(sed -n 's/^var version = "\(.*\)"/\1/p' "${REPO_ROOT}/cmd/glashd/main.go" | head -n 1)"
fi
if [[ -z "${VERSION}" ]]; then
  echo "Unable to determine glash version; pass --version <ver>" >&2
  exit 1
fi

case "${FORMAT}" in
  ipk|apk|all) ;;
  *) echo "Unsupported --format: ${FORMAT} (expected ipk, apk, or all)" >&2; exit 1 ;;
esac

# Detect GNU vs BSD tar flags for zero-uid/gid archives.
if tar --version 2>/dev/null | grep -qi "GNU tar"; then
  TAR_KIND="gnu"
else
  TAR_KIND="bsd"
fi

pack_targz() {
  local src_dir="$1"
  local out_file="$2"
  shift 2
  if [[ "${TAR_KIND}" == "gnu" ]]; then
    (cd "${src_dir}" && tar --format=ustar --numeric-owner --owner=0 --group=0 -czf "${out_file}" "$@")
  else
    (cd "${src_dir}" && COPYFILE_DISABLE=1 tar --format ustar --uid 0 --gid 0 -czf "${out_file}" "$@")
  fi
}

map_openwrt_to_goarch() {
  case "$1" in
    x86_64) echo "amd64:" ;;
    aarch64|aarch64_*) echo "arm64:" ;;
    arm_cortex-a*|arm_arm11*|armv7*) echo "arm:7" ;;
    *) echo "Unsupported OpenWrt architecture: $1" >&2; return 1 ;;
  esac
}

map_goarch_to_suffix() {
  case "$1" in
    amd64:) echo "linux-amd64" ;;
    arm64:) echo "linux-arm64" ;;
    arm:7) echo "linux-armv7" ;;
    *) echo "Unsupported goarch spec: $1" >&2; return 1 ;;
  esac
}

WORK_DIR="$(mktemp -d)"
WEBDIST_BACKUP=""
cleanup_work() {
  if [[ -n "${WEBDIST_BACKUP}" && -d "${WEBDIST_BACKUP}" ]]; then
    rm -rf "${REPO_ROOT}/internal/api/webdist"
    cp -R "${WEBDIST_BACKUP}" "${REPO_ROOT}/internal/api/webdist"
  fi
  rm -rf "${WORK_DIR}"
}
trap cleanup_work EXIT
mkdir -p "${OUT_DIR}" "${WORK_DIR}/bins" "${WORK_DIR}/scripts"
OUT_DIR="$(cd "${OUT_DIR}" && pwd)"
if [[ -n "${BIN_DIR}" ]]; then
  BIN_DIR="$(cd "${BIN_DIR}" && pwd)"
fi
if [[ -n "${APK_SIGN_KEY}" ]]; then
  APK_SIGN_KEY="$(cd "$(dirname "${APK_SIGN_KEY}")" && pwd)/$(basename "${APK_SIGN_KEY}")"
fi

# Determine which Go architectures are needed.
NEED_GOARCHES=""
IFS=',' read -r -a ARCH_LIST <<< "${ARCHES}"
for ow_arch in "${ARCH_LIST[@]}"; do
  ow_arch="$(echo "${ow_arch}" | tr -d ' \t\r\n')"
  [[ -n "${ow_arch}" ]] || continue
  spec="$(map_openwrt_to_goarch "${ow_arch}")"
  if [[ " ${NEED_GOARCHES} " != *" ${spec} "* ]]; then
    NEED_GOARCHES="${NEED_GOARCHES} ${spec}"
  fi
done

ensure_webdist() {
  if [[ "${SKIP_WEB}" == "true" ]]; then
    return 0
  fi
  if [[ -d "${REPO_ROOT}/internal/api/webdist/assets" ]]; then
    return 0
  fi
  if [[ -z "${WEBDIST_BACKUP}" && -d "${REPO_ROOT}/internal/api/webdist" ]]; then
    WEBDIST_BACKUP="${WORK_DIR}/webdist-backup"
    cp -R "${REPO_ROOT}/internal/api/webdist" "${WEBDIST_BACKUP}"
  fi
  if [[ -d "${REPO_ROOT}/web/dist/assets" ]]; then
    rm -rf "${REPO_ROOT}/internal/api/webdist"
    cp -R "${REPO_ROOT}/web/dist" "${REPO_ROOT}/internal/api/webdist"
    return 0
  fi
  echo "[openwrt] Building embedded Web UI..."
  (cd "${REPO_ROOT}/web" && pnpm install --frozen-lockfile && pnpm build)
  rm -rf "${REPO_ROOT}/internal/api/webdist"
  cp -R "${REPO_ROOT}/web/dist" "${REPO_ROOT}/internal/api/webdist"
}

# Prepare or cross-compile required glashd binaries.
for spec in ${NEED_GOARCHES}; do
  suffix="$(map_goarch_to_suffix "${spec}")"
  target_bin="${WORK_DIR}/bins/glashd-${suffix}"

  if [[ -n "${BIN_DIR}" && -f "${BIN_DIR}/glashd-${suffix}" ]]; then
    cp "${BIN_DIR}/glashd-${suffix}" "${target_bin}"
    chmod 0755 "${target_bin}"
  elif [[ -n "${BIN_DIR}" && -f "${BIN_DIR}/glashd-${suffix}-v${VERSION}.gz" ]]; then
    gzip -dc "${BIN_DIR}/glashd-${suffix}-v${VERSION}.gz" > "${target_bin}"
    chmod 0755 "${target_bin}"
  else
    ensure_webdist
    goarch="${spec%%:*}"
    goarm="${spec#*:}"
    echo "[openwrt] Cross-compiling glashd ${VERSION} (${suffix})..."
    (
      cd "${REPO_ROOT}"
      CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" GOARM="${goarm}" \
        go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
        -o "${target_bin}" ./cmd/glashd
    )
    chmod 0755 "${target_bin}"
  fi
done

extract_makefile_script() {
  local makefile="$1"
  local block_name="$2"
  local out_file="$3"
  awk -v hdr="define ${block_name}" '
    $0 == hdr { flag = 1; next }
    $0 == "endef" && flag { flag = 0; exit }
    flag { gsub(/\$\$/, "$"); print }
  ' "${makefile}" > "${out_file}"
  if [[ ! -s "${out_file}" ]]; then
    echo "ERROR: failed to extract ${block_name} from ${makefile}" >&2
    exit 1
  fi
  sh -n "${out_file}"
}

# Extract canonical glash maintainer scripts from packaging/openwrt/glash/Makefile (single source of truth).
extract_makefile_script "${SCRIPT_DIR}/glash/Makefile" "Package/glash/postinst" "${WORK_DIR}/scripts/glash.postinst"
extract_makefile_script "${SCRIPT_DIR}/glash/Makefile" "Package/glash/prerm" "${WORK_DIR}/scripts/glash.prerm"
extract_makefile_script "${SCRIPT_DIR}/glash/Makefile" "Package/glash/postrm" "${WORK_DIR}/scripts/glash.postrm"

cat > "${WORK_DIR}/scripts/luci.postinst" <<'EOF'
#!/bin/sh
[ -n "${IPKG_INSTROOT}" ] && exit 0
rm -rf /tmp/luci-indexcache* /tmp/luci-modulecache/* 2>/dev/null || true
/etc/init.d/rpcd restart >/dev/null 2>&1 || true
exit 0
EOF

cat > "${WORK_DIR}/scripts/luci.postrm" <<'EOF'
#!/bin/sh
[ -n "${IPKG_INSTROOT}" ] && exit 0
rm -rf /tmp/luci-indexcache* /tmp/luci-modulecache/* 2>/dev/null || true
/etc/init.d/rpcd restart >/dev/null 2>&1 || true
exit 0
EOF
chmod 0755 "${WORK_DIR}/scripts/"*

stage_glash_root() {
  local root_dir="$1"
  local bin_path="$2"
  rm -rf "${root_dir}"
  mkdir -p \
    "${root_dir}/usr/bin" \
    "${root_dir}/etc/config" \
    "${root_dir}/etc/init.d" \
    "${root_dir}/etc/hotplug.d/iface" \
    "${root_dir}/usr/share/glash/geodata"

  cp "${bin_path}" "${root_dir}/usr/bin/glashd"
  chmod 0755 "${root_dir}/usr/bin/glashd"

  cp "${SCRIPT_DIR}/glash/files/etc/config/glash" "${root_dir}/etc/config/glash"
  chmod 0644 "${root_dir}/etc/config/glash"

  cp "${SCRIPT_DIR}/glash/files/etc/init.d/glash" "${root_dir}/etc/init.d/glash"
  chmod 0755 "${root_dir}/etc/init.d/glash"

  cp "${SCRIPT_DIR}/glash/files/etc/hotplug.d/iface/99-glash" "${root_dir}/etc/hotplug.d/iface/99-glash"
  chmod 0755 "${root_dir}/etc/hotplug.d/iface/99-glash"

  for f in common.sh firewall.sh dnsmasq.sh lifecycle.sh core.sh status.sh; do
    cp "${SCRIPT_DIR}/glash/files/usr/share/glash/${f}" "${root_dir}/usr/share/glash/${f}"
    chmod 0755 "${root_dir}/usr/share/glash/${f}"
  done
}

stage_luci_root() {
  local root_dir="$1"
  rm -rf "${root_dir}"
  mkdir -p \
    "${root_dir}/etc/uci-defaults" \
    "${root_dir}/usr/libexec/rpcd" \
    "${root_dir}/usr/share/luci/menu.d" \
    "${root_dir}/usr/share/rpcd/acl.d" \
    "${root_dir}/www/luci-static/resources/view/glash"

  cp "${SCRIPT_DIR}/luci-app-glash/root/etc/uci-defaults/40_luci-glash" "${root_dir}/etc/uci-defaults/40_luci-glash"
  chmod 0755 "${root_dir}/etc/uci-defaults/40_luci-glash"

  cp "${SCRIPT_DIR}/luci-app-glash/root/usr/libexec/rpcd/luci.glash" "${root_dir}/usr/libexec/rpcd/luci.glash"
  chmod 0755 "${root_dir}/usr/libexec/rpcd/luci.glash"

  cp "${SCRIPT_DIR}/luci-app-glash/root/usr/share/luci/menu.d/luci-app-glash.json" "${root_dir}/usr/share/luci/menu.d/luci-app-glash.json"
  chmod 0644 "${root_dir}/usr/share/luci/menu.d/luci-app-glash.json"

  cp "${SCRIPT_DIR}/luci-app-glash/root/usr/share/rpcd/acl.d/luci-app-glash.json" "${root_dir}/usr/share/rpcd/acl.d/luci-app-glash.json"
  chmod 0644 "${root_dir}/usr/share/rpcd/acl.d/luci-app-glash.json"

  for f in overview.js config.js log.js; do
    cp "${SCRIPT_DIR}/luci-app-glash/root/www/luci-static/resources/view/glash/${f}" \
      "${root_dir}/www/luci-static/resources/view/glash/${f}"
    chmod 0644 "${root_dir}/www/luci-static/resources/view/glash/${f}"
  done
}

build_ipk() {
  local pkg_name="$1"
  local pkg_arch="$2"
  local pkg_depends="$3"
  local pkg_desc="$4"
  local root_dir="$5"
  local postinst="$6"
  local prerm="$7"
  local postrm="$8"
  local conffiles="$9"
  local out_ipk="${10}"

  local stage="${WORK_DIR}/ipk-${pkg_name}-${pkg_arch}"
  local ctrl_dir="${stage}/control"
  rm -rf "${stage}"
  mkdir -p "${ctrl_dir}"

  local installed_size
  installed_size="$(du -sk "${root_dir}" | awk '{print $1}')"

  cat > "${ctrl_dir}/control" <<EOF
Package: ${pkg_name}
Version: ${VERSION}-r${RELEASE}
Depends: ${pkg_depends}
Section: $( [[ "${pkg_name}" == luci-* ]] && echo "luci" || echo "net" )
Architecture: ${pkg_arch}
Installed-Size: ${installed_size}
License: MIT
Maintainer: gangz1o <https://github.com/gangz1o/clash4docker>
Description: ${pkg_desc}
EOF

  local ctrl_files=("./control")
  if [[ -n "${conffiles}" ]]; then
    printf '%s\n' "${conffiles}" > "${ctrl_dir}/conffiles"
    ctrl_files+=("./conffiles")
  fi
  if [[ -n "${postinst}" ]]; then
    cp "${postinst}" "${ctrl_dir}/postinst"
    chmod 0755 "${ctrl_dir}/postinst"
    ctrl_files+=("./postinst")
  fi
  if [[ -n "${prerm}" ]]; then
    cp "${prerm}" "${ctrl_dir}/prerm"
    chmod 0755 "${ctrl_dir}/prerm"
    ctrl_files+=("./prerm")
  fi
  if [[ -n "${postrm}" ]]; then
    cp "${postrm}" "${ctrl_dir}/postrm"
    chmod 0755 "${ctrl_dir}/postrm"
    ctrl_files+=("./postrm")
  fi

  printf '2.0\n' > "${stage}/debian-binary"
  pack_targz "${ctrl_dir}" "${stage}/control.tar.gz" "${ctrl_files[@]}"
  pack_targz "${root_dir}" "${stage}/data.tar.gz" .
  pack_targz "${stage}" "${out_ipk}" ./debian-binary ./control.tar.gz ./data.tar.gz
  echo "[openwrt] Built IPK: $(basename "${out_ipk}")"
}

APK_MODE="none"
if [[ "${FORMAT}" == "apk" || "${FORMAT}" == "all" ]]; then
  if command -v apk >/dev/null 2>&1 && apk mkpkg --help >/dev/null 2>&1; then
    APK_MODE="native"
  elif command -v docker >/dev/null 2>&1; then
    APK_MODE="docker"
  else
    echo "ERROR: Building OpenWrt APKv3 (.apk) requires apk-tools v3 ('apk mkpkg') or Docker (${APK_IMAGE})." >&2
    exit 1
  fi
fi

run_apk_mkpkg_batch() {
  local batch_dir="$1"
  local batch_script="${batch_dir}/run-mkpkg.sh"
  chmod 0755 "${batch_script}"
  if [[ "${APK_MODE}" == "native" ]]; then
    "${batch_script}" "${batch_dir}" "${OUT_DIR}"
  elif [[ "${APK_MODE}" == "docker" ]]; then
    docker run --rm \
      -v "${batch_dir}:/work:ro" \
      -v "${OUT_DIR}:/out" \
      "${APK_IMAGE}" \
      sh /work/run-mkpkg.sh /work /out
  fi
}

APK_BATCH_DIR="${WORK_DIR}/apk-batch"
mkdir -p "${APK_BATCH_DIR}/roots" "${APK_BATCH_DIR}/scripts"
cp "${WORK_DIR}/scripts/"* "${APK_BATCH_DIR}/scripts/"
APK_SIGN_FLAG=""
if [[ -n "${APK_SIGN_KEY}" ]]; then
  cp "${APK_SIGN_KEY}" "${APK_BATCH_DIR}/apk-signing.pem"
  chmod 0600 "${APK_BATCH_DIR}/apk-signing.pem"
  APK_SIGN_FLAG=' --sign-key "${WORK}/apk-signing.pem"'
fi

cat > "${APK_BATCH_DIR}/run-mkpkg.sh" <<'EOF'
#!/bin/sh
set -eu
WORK="$1"
OUT="$2"
EOF

queue_apk() {
  local pkg_name="$1"
  local pkg_arch="$2"
  local pkg_depends="$3"
  local pkg_desc="$4"
  local root_dir="$5"
  local postinst_name="$6"
  local prerm_name="$7"
  local postrm_name="$8"
  local out_filename="$9"

  local rel_root="roots/${pkg_name}-${pkg_arch}"
  rm -rf "${APK_BATCH_DIR}/${rel_root}"
  cp -R "${root_dir}" "${APK_BATCH_DIR}/${rel_root}"

  {
    printf 'apk mkpkg --xattrs=no%s --files "${WORK}/%s"' "${APK_SIGN_FLAG}" "${rel_root}"
    printf ' --info "name:%s"' "${pkg_name}"
    printf ' --info "version:%s-r%s"' "${VERSION}" "${RELEASE}"
    printf ' --info "arch:%s"' "${pkg_arch}"
    printf ' --info "description:%s"' "${pkg_desc}"
    printf ' --info "license:MIT"'
    printf ' --info "url:https://github.com/gangz1o/clash4docker"'
    printf ' --info "depends:%s"' "${pkg_depends}"
    if [[ -n "${postinst_name}" ]]; then
      printf ' --script "post-install:${WORK}/scripts/%s"' "${postinst_name}"
      printf ' --script "post-upgrade:${WORK}/scripts/%s"' "${postinst_name}"
    fi
    if [[ -n "${prerm_name}" ]]; then
      printf ' --script "pre-deinstall:${WORK}/scripts/%s"' "${prerm_name}"
    fi
    if [[ -n "${postrm_name}" ]]; then
      printf ' --script "post-deinstall:${WORK}/scripts/%s"' "${postrm_name}"
    fi
    printf ' --output "${OUT}/%s"\n' "${out_filename}"
    printf 'echo "[openwrt] Built APK: %s"\n' "${out_filename}"
  } >> "${APK_BATCH_DIR}/run-mkpkg.sh"
}

GLASH_DESC="All-in-One Mihomo Control Plane & OpenWrt fw4 Transparent Gateway"
LUCI_DESC="LuCI2 Web Interface for glash (Mihomo Control Plane & Transparent Gateway)"
GLASH_IPK_DEPS="ca-bundle, curl, firewall4, ip-full, kmod-tun, kmod-nft-tproxy"
GLASH_APK_DEPS="ca-bundle curl firewall4 ip-full kmod-tun kmod-nft-tproxy"

# 1. Package glash core for every requested OpenWrt architecture.
for ow_arch in "${ARCH_LIST[@]}"; do
  ow_arch="$(echo "${ow_arch}" | tr -d ' \t\r\n')"
  [[ -n "${ow_arch}" ]] || continue
  spec="$(map_openwrt_to_goarch "${ow_arch}")"
  suffix="$(map_goarch_to_suffix "${spec}")"

  root_dir="${WORK_DIR}/root-glash-${ow_arch}"
  stage_glash_root "${root_dir}" "${WORK_DIR}/bins/glashd-${suffix}"

  if [[ "${FORMAT}" == "ipk" || "${FORMAT}" == "all" ]]; then
    build_ipk \
      "glash" \
      "${ow_arch}" \
      "${GLASH_IPK_DEPS}" \
      "${GLASH_DESC}" \
      "${root_dir}" \
      "${WORK_DIR}/scripts/glash.postinst" \
      "${WORK_DIR}/scripts/glash.prerm" \
      "${WORK_DIR}/scripts/glash.postrm" \
      "/etc/config/glash" \
      "${OUT_DIR}/glash_${VERSION}-r${RELEASE}_${ow_arch}.ipk"
  fi

  if [[ "${FORMAT}" == "apk" || "${FORMAT}" == "all" ]]; then
    queue_apk \
      "glash" \
      "${ow_arch}" \
      "${GLASH_APK_DEPS}" \
      "${GLASH_DESC}" \
      "${root_dir}" \
      "glash.postinst" \
      "glash.prerm" \
      "glash.postrm" \
      "glash-${VERSION}-r${RELEASE}-${ow_arch}.apk"
  fi
done

# 2. Package architecture-independent luci-app-glash.
LUCI_ROOT="${WORK_DIR}/root-luci"
stage_luci_root "${LUCI_ROOT}"

if [[ "${FORMAT}" == "ipk" || "${FORMAT}" == "all" ]]; then
  build_ipk \
    "luci-app-glash" \
    "all" \
    "glash, luci-base" \
    "${LUCI_DESC}" \
    "${LUCI_ROOT}" \
    "${WORK_DIR}/scripts/luci.postinst" \
    "" \
    "${WORK_DIR}/scripts/luci.postrm" \
    "" \
    "${OUT_DIR}/luci-app-glash_${VERSION}-r${RELEASE}_all.ipk"
fi

if [[ "${FORMAT}" == "apk" || "${FORMAT}" == "all" ]]; then
  queue_apk \
    "luci-app-glash" \
    "noarch" \
    "glash luci-base" \
    "${LUCI_DESC}" \
    "${LUCI_ROOT}" \
    "luci.postinst" \
    "" \
    "luci.postrm" \
    "luci-app-glash-${VERSION}-r${RELEASE}-noarch.apk"
fi

if [[ "${FORMAT}" == "apk" || "${FORMAT}" == "all" ]]; then
  run_apk_mkpkg_batch "${APK_BATCH_DIR}"
fi

# Generate SHA256 checksums for all produced packages.
(
  cd "${OUT_DIR}"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum *.ipk *.apk 2>/dev/null > openwrt-checksums.txt || true
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 *.ipk *.apk 2>/dev/null > openwrt-checksums.txt || true
  fi
)

echo ""
echo "[openwrt] Packaging completed in: ${OUT_DIR}"
ls -lh "${OUT_DIR}"
