#!/usr/bin/env bash
set -Eeuo pipefail

# Build Koolcenter Software Center offline packages (.tar.gz) for Asuswrt-Merlin / ASUSWRT routers.
#
# Usage:
#   bash packaging/merlin/build-packages.sh [options]
#
# Options:
#   --version <ver>    Plugin version without leading 'v' (default: read from cmd/glashd/main.go)
#   --targets <csv>    Comma-separated target platforms
#                      (default: hnd_arm64,hnd_armv7,mtk_arm64,ipq64_arm64,qca_armv7)
#   --bin-dir <dir>    Optional directory containing prebuilt glashd-linux-{arm64,armv7}[.gz] binaries
#   --skip-web         Skip building embedded Web UI (use existing internal/api/webdist)
#   --out-dir <dir>    Output directory (default: dist-merlin)

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

VERSION=""
TARGETS="hnd_arm64,hnd_armv7,mtk_arm64,ipq64_arm64,qca_armv7"
BIN_DIR=""
SKIP_WEB=false
OUT_DIR="${REPO_ROOT}/dist-merlin"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version) VERSION="${2#v}"; shift 2 ;;
    --targets) TARGETS="$2"; shift 2 ;;
    --bin-dir) BIN_DIR="$2"; shift 2 ;;
    --skip-web) SKIP_WEB=true; shift ;;
    --out-dir) OUT_DIR="$2"; shift 2 ;;
    -h|--help)
      sed -n '3,16p' "$0"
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

if tar --version 2>/dev/null | grep -qi "GNU tar"; then
  TAR_KIND="gnu"
else
  TAR_KIND="bsd"
fi

pack_merlin_targz() {
  local src_dir="$1"
  local out_file="$2"
  if [[ "${TAR_KIND}" == "gnu" ]]; then
    (cd "${src_dir}" && tar --format=ustar --numeric-owner --owner=0 --group=0 -czf "${out_file}" glash)
  else
    # Disable AppleDouble (._*) and xattr headers so BusyBox tar & ks_tar_install.sh parse cleanly.
    (cd "${src_dir}" && COPYFILE_DISABLE=1 tar --no-xattrs --format ustar --uid 0 --gid 0 -czf "${out_file}" glash)
  fi
}

map_target() {
  # Outputs: "<valid_tag> <goarch_spec>"
  case "$1" in
    hnd_arm64)   echo "hnd arm64:" ;;
    hnd_armv7)   echo "hnd arm:7" ;;
    mtk_arm64)   echo "mtk arm64:" ;;
    ipq64_arm64) echo "ipq64 arm64:" ;;
    qca_armv7)   echo "qca arm:7" ;;
    ipq32_armv7) echo "ipq32 arm:7" ;;
    *) echo "Unsupported Merlin target: $1" >&2; return 1 ;;
  esac
}

map_goarch_to_suffix() {
  case "$1" in
    arm64:) echo "linux-arm64" ;;
    arm:7)  echo "linux-armv7" ;;
    *) echo "Unsupported goarch spec: $1" >&2; return 1 ;;
  esac
}

# Syntax-check all bundled shell scripts before packaging.
echo "[merlin] Checking shell script syntax..."
for sh_file in \
  "${SCRIPT_DIR}/glash/install.sh" \
  "${SCRIPT_DIR}/glash/uninstall.sh" \
  "${SCRIPT_DIR}/glash/scripts/"*.sh
do
  sh -n "${sh_file}"
done

# Ensure install.sh does not contain strings blocked by Koolcenter offline installer security checks.
if grep -Eq 'detect_package|ks_tar_install' "${SCRIPT_DIR}/glash/install.sh"; then
  echo "ERROR: packaging/merlin/glash/install.sh contains strings blocked by Koolcenter offline installer!" >&2
  exit 1
fi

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

mkdir -p "${OUT_DIR}" "${WORK_DIR}/bins"
OUT_DIR="$(cd "${OUT_DIR}" && pwd)"
if [[ -n "${BIN_DIR}" ]]; then
  BIN_DIR="$(cd "${BIN_DIR}" && pwd)"
fi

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
  echo "[merlin] Building embedded Web UI..."
  (cd "${REPO_ROOT}/web" && pnpm install --frozen-lockfile && pnpm build)
  rm -rf "${REPO_ROOT}/internal/api/webdist"
  cp -R "${REPO_ROOT}/web/dist" "${REPO_ROOT}/internal/api/webdist"
}

NEED_GOARCHES=""
IFS=',' read -r -a TARGET_LIST <<< "${TARGETS}"
for target in "${TARGET_LIST[@]}"; do
  target="$(echo "${target}" | tr -d ' \t\r\n')"
  [[ -n "${target}" ]] || continue
  read -r _valid spec <<< "$(map_target "${target}")"
  if [[ " ${NEED_GOARCHES} " != *" ${spec} "* ]]; then
    NEED_GOARCHES="${NEED_GOARCHES} ${spec}"
  fi
done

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
    echo "[merlin] Cross-compiling glashd ${VERSION} (${suffix})..."
    (
      cd "${REPO_ROOT}"
      CGO_ENABLED=0 GOOS=linux GOARCH="${goarch}" GOARM="${goarm}" \
        go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
        -o "${target_bin}" ./cmd/glashd
    )
    chmod 0755 "${target_bin}"
  fi
done

for target in "${TARGET_LIST[@]}"; do
  target="$(echo "${target}" | tr -d ' \t\r\n')"
  [[ -n "${target}" ]] || continue
  read -r valid_tag spec <<< "$(map_target "${target}")"
  suffix="$(map_goarch_to_suffix "${spec}")"

  stage="${WORK_DIR}/stage-${target}"
  pkg_root="${stage}/glash"
  rm -rf "${stage}"
  mkdir -p "${pkg_root}/bin" "${pkg_root}/scripts" "${pkg_root}/webs" "${pkg_root}/res"

  cp "${WORK_DIR}/bins/glashd-${suffix}" "${pkg_root}/bin/glashd"
  cp "${SCRIPT_DIR}/glash/install.sh" "${pkg_root}/install.sh"
  cp "${SCRIPT_DIR}/glash/uninstall.sh" "${pkg_root}/uninstall.sh"
  cp "${SCRIPT_DIR}/glash/scripts/"*.sh "${pkg_root}/scripts/"
  cp "${SCRIPT_DIR}/glash/webs/Module_glash.asp" "${pkg_root}/webs/Module_glash.asp"
  cp "${SCRIPT_DIR}/glash/res/icon-glash.png" "${pkg_root}/res/icon-glash.png"

  # Stamp version, target platform, and Koolcenter platform marker.
  printf '%s\n' "${VERSION}" > "${pkg_root}/version"
  printf '%s\n' "${target}" > "${pkg_root}/.target"
  printf '%s\n' "${valid_tag}" > "${pkg_root}/.valid"

  # Update initial badge version inside Module_glash.asp so first paint matches package version.
  sed -i.bak "s/插件 v[0-9][0-9A-Za-z._-]*/插件 v${VERSION}/g" "${pkg_root}/webs/Module_glash.asp"
  rm -f "${pkg_root}/webs/Module_glash.asp.bak"

  chmod 0755 "${pkg_root}/bin/glashd" "${pkg_root}/install.sh" "${pkg_root}/uninstall.sh" "${pkg_root}/scripts/"*.sh
  chmod 0644 "${pkg_root}/webs/Module_glash.asp" "${pkg_root}/res/icon-glash.png" "${pkg_root}/version" "${pkg_root}/.target" "${pkg_root}/.valid"

  out_tar="${OUT_DIR}/glash_merlin_${target}.tar.gz"
  pack_merlin_targz "${stage}" "${out_tar}"

  # Verify tarball integrity & Koolcenter compliance.
  listing="$(tar -tzf "${out_tar}")"
  for req in "glash/install.sh" "glash/.valid" "glash/webs/Module_glash.asp" "glash/scripts/glash_config.sh" "glash/bin/glashd" "glash/res/icon-glash.png"; do
    if ! printf '%s\n' "${listing}" | grep -qx "${req}"; then
      echo "ERROR: ${out_tar} is missing required entry: ${req}" >&2
      exit 1
    fi
  done
  if printf '%s\n' "${listing}" | grep -qE '(^|/)\._|\.DS_Store'; then
    echo "ERROR: ${out_tar} contains macOS metadata files!" >&2
    exit 1
  fi

  echo "[merlin] Built offline package: $(basename "${out_tar}") (valid=${valid_tag}, arch=${suffix})"
done

(
  cd "${OUT_DIR}"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum glash_merlin_*.tar.gz > merlin-checksums.txt
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 glash_merlin_*.tar.gz > merlin-checksums.txt
  fi
  if command -v md5sum >/dev/null 2>&1; then
    md5sum glash_merlin_*.tar.gz > merlin-md5sums.txt
  elif command -v md5 >/dev/null 2>&1; then
    md5 -r glash_merlin_*.tar.gz > merlin-md5sums.txt
  fi
)

echo ""
echo "[merlin] Packaging completed in: ${OUT_DIR}"
ls -lh "${OUT_DIR}"
