#!/usr/bin/env bash
set -Eeuo pipefail

# Build a static signed OpenWrt opkg + apk package repository (Feed) suitable for
# GitHub Pages / Cloudflare Pages from built .ipk and .apk packages.
#
# Usage:
#   bash packaging/openwrt/build-feed.sh \
#     --pkg-dir dist-openwrt \
#     --out-dir dist-feed \
#     [--version 3.5.0] \
#     [--usign-key /path/to/key-build] \
#     [--apk-sign-key /path/to/apk-signing.pem] \
#     [--feed-url https://gangz1o.github.io/clash4docker]

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

PKG_DIR="${REPO_ROOT}/dist-openwrt"
OUT_DIR="${REPO_ROOT}/dist-feed"
VERSION=""
USIGN_KEY=""
APK_SIGN_KEY=""
FEED_URL="https://gangz1o.github.io/clash4docker"
APK_IMAGE="${APK_IMAGE:-alpine:edge}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --pkg-dir) PKG_DIR="$2"; shift 2 ;;
    --out-dir) OUT_DIR="$2"; shift 2 ;;
    --version) VERSION="${2#v}"; shift 2 ;;
    --usign-key) USIGN_KEY="$2"; shift 2 ;;
    --apk-sign-key) APK_SIGN_KEY="$2"; shift 2 ;;
    --feed-url) FEED_URL="${2%/}"; shift 2 ;;
    -h|--help)
      sed -n '3,16p' "$0"
      exit 0
      ;;
    *) echo "Unknown option: $1" >&2; exit 1 ;;
  esac
done

PKG_DIR="$(cd "${PKG_DIR}" && pwd)"
mkdir -p "${OUT_DIR}"
OUT_DIR="$(cd "${OUT_DIR}" && pwd)"

if [[ -z "${VERSION}" ]]; then
  VERSION="$(sed -n 's/^var version = "\(.*\)"/\1/p' "${REPO_ROOT}/cmd/glashd/main.go" | head -n 1)"
fi
if [[ -n "${USIGN_KEY}" ]]; then
  USIGN_KEY="$(cd "$(dirname "${USIGN_KEY}")" && pwd)/$(basename "${USIGN_KEY}")"
fi
if [[ -n "${APK_SIGN_KEY}" ]]; then
  APK_SIGN_KEY="$(cd "$(dirname "${APK_SIGN_KEY}")" && pwd)/$(basename "${APK_SIGN_KEY}")"
fi

# Pick matching OpenWrt rootfs image for running authentic OpenWrt /usr/bin/usign natively.
detect_openwrt_usign_image() {
  case "$(uname -m)" in
    arm64|aarch64) echo "openwrt/rootfs:armsr-armv8-openwrt-24.10" ;;
    *) echo "openwrt/rootfs:x86-64-openwrt-24.10" ;;
  esac
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}

file_size() {
  wc -c < "$1" | tr -d ' \t\r\n'
}

WORK_DIR="$(mktemp -d)"
trap 'rm -rf "${WORK_DIR}"' EXIT

rm -rf "${OUT_DIR}/opkg" "${OUT_DIR}/apk"
mkdir -p "${OUT_DIR}/opkg" "${OUT_DIR}/apk"

# Copy public keys and feed installer script to feed root.
cp "${SCRIPT_DIR}/keys/key-build.pub" "${OUT_DIR}/key-build.pub"
cp "${SCRIPT_DIR}/keys/public-key.pem" "${OUT_DIR}/public-key.pem"
cp "${SCRIPT_DIR}/feed.sh" "${OUT_DIR}/feed.sh"
chmod 0644 "${OUT_DIR}/key-build.pub" "${OUT_DIR}/public-key.pem"
chmod 0755 "${OUT_DIR}/feed.sh"
touch "${OUT_DIR}/.nojekyll"

# Discover all architectures present in PKG_DIR.
OPKG_ARCHES=()
for f in "${PKG_DIR}"/glash_*_*.ipk; do
  [[ -f "$f" ]] || continue
  base="$(basename "$f" .ipk)"
  # glash_<ver>-r<rel>_<arch>
  arch="${base#glash_}"
  arch="${arch#*_}"
  OPKG_ARCHES+=("${arch}")
done

LUCI_IPK="$(ls "${PKG_DIR}"/luci-app-glash_*_all.ipk 2>/dev/null | head -n 1 || true)"

# 1. Build opkg/<arch> feeds (Packages, Packages.gz, optional Packages.sig).
USIGN_TARGETS=()
for arch in "${OPKG_ARCHES[@]}"; do
  dir="${OUT_DIR}/opkg/${arch}"
  mkdir -p "${dir}"

  core_ipk="$(ls "${PKG_DIR}/glash_"*"_${arch}.ipk" 2>/dev/null | head -n 1 || true)"
  [[ -n "${core_ipk}" ]] || continue
  cp "${core_ipk}" "${dir}/"
  if [[ -n "${LUCI_IPK}" ]]; then
    cp "${LUCI_IPK}" "${dir}/"
  fi

  pkg_idx="${dir}/Packages"
  : > "${pkg_idx}"

  for ipk in "${dir}"/*.ipk; do
    [[ -f "$ipk" ]] || continue
    fname="$(basename "$ipk")"
    fsize="$(file_size "$ipk")"
    fsha="$(sha256_file "$ipk")"

    # Extract ./control cleanly and append Filename / Size / SHA256sum.
    ctrl="$(tar -xOzf "$ipk" ./control.tar.gz | tar -xOzf - ./control | sed '/^[[:space:]]*$/d')"
    {
      printf '%s\n' "${ctrl}"
      printf 'Filename: %s\n' "${fname}"
      printf 'Size: %s\n' "${fsize}"
      printf 'SHA256sum: %s\n\n' "${fsha}"
    } >> "${pkg_idx}"
  done

  gzip -9 -c "${pkg_idx}" > "${dir}/Packages.gz"
  USIGN_TARGETS+=("opkg/${arch}/Packages")
  echo "[feed] Built opkg index: opkg/${arch} ($(ls "${dir}"/*.ipk | wc -l | tr -d ' ') pkgs)"
done

if [[ -n "${USIGN_KEY}" && "${#USIGN_TARGETS[@]}" -gt 0 ]]; then
  cp "${USIGN_KEY}" "${WORK_DIR}/key-build"
  chmod 0600 "${WORK_DIR}/key-build"
  cat > "${WORK_DIR}/sign-opkg.sh" <<'EOF'
#!/bin/sh
set -eu
for rel in "$@"; do
  usign -S -m "/out/${rel}" -s /work/key-build -x "/out/${rel}.sig"
  echo "[feed] Signed /out/${rel}.sig"
done
EOF
  chmod 0755 "${WORK_DIR}/sign-opkg.sh"
  if command -v usign >/dev/null 2>&1; then
    for rel in "${USIGN_TARGETS[@]}"; do
      usign -S -m "${OUT_DIR}/${rel}" -s "${WORK_DIR}/key-build" -x "${OUT_DIR}/${rel}.sig"
      echo "[feed] Signed ${rel}.sig"
    done
  else
    USIGN_IMG="$(detect_openwrt_usign_image)"
    docker run --rm \
      -v "${WORK_DIR}:/work:ro" \
      -v "${OUT_DIR}:/out" \
      "${USIGN_IMG}" \
      sh /work/sign-opkg.sh "${USIGN_TARGETS[@]}"
  fi
fi

# 2. Build apk/<arch> feeds (packages.adb via apk mkndx).
APK_ARCHES=()
for f in "${PKG_DIR}"/glash-*-r*-*.apk; do
  [[ -f "$f" ]] || continue
  base="$(basename "$f" .apk)"
  # glash-<ver>-r<rel>-<arch>
  arch="${base#glash-*-r*-}"
  APK_ARCHES+=("${arch}")
done

LUCI_APK="$(ls "${PKG_DIR}"/luci-app-glash-*-noarch.apk 2>/dev/null | head -n 1 || true)"

APK_MKNDX_BATCH="${WORK_DIR}/run-mkndx.sh"
cat > "${APK_MKNDX_BATCH}" <<'EOF'
#!/bin/sh
set -eu
WORK="$1"
OUT="$2"
EOF

if [[ -n "${APK_SIGN_KEY}" ]]; then
  cp "${APK_SIGN_KEY}" "${WORK_DIR}/apk-signing.pem"
  chmod 0600 "${WORK_DIR}/apk-signing.pem"
fi

APK_COUNT=0
for arch in "${APK_ARCHES[@]}"; do
  dir="${OUT_DIR}/apk/${arch}"
  mkdir -p "${dir}"

  core_apk="$(ls "${PKG_DIR}/glash-"*"-${arch}.apk" 2>/dev/null | head -n 1 || true)"
  [[ -n "${core_apk}" ]] || continue
  # Standard OpenWrt APK repository filename is <name>-<version>.apk inside each <arch> folder.
  core_base="$(basename "${core_apk}" "-${arch}.apk").apk"
  cp "${core_apk}" "${dir}/${core_base}"

  pkgs_arg="\"${core_base}\""
  if [[ -n "${LUCI_APK}" ]]; then
    luci_base="$(basename "${LUCI_APK}" "-noarch.apk").apk"
    cp "${LUCI_APK}" "${dir}/${luci_base}"
    pkgs_arg="${pkgs_arg} \"${luci_base}\""
  fi

  if [[ -n "${APK_SIGN_KEY}" ]]; then
    printf '(cd "${OUT}/apk/%s" && apk mkndx --allow-untrusted --sign-key "${WORK}/apk-signing.pem" --description "glash OpenWrt Feed (%s)" --output packages.adb %s)\n' \
      "${arch}" "${arch}" "${pkgs_arg}" >> "${APK_MKNDX_BATCH}"
  else
    printf '(cd "${OUT}/apk/%s" && apk mkndx --allow-untrusted --description "glash OpenWrt Feed (%s)" --output packages.adb %s)\n' \
      "${arch}" "${arch}" "${pkgs_arg}" >> "${APK_MKNDX_BATCH}"
  fi
  printf 'echo "[feed] Built apk index: apk/%s/packages.adb"\n' "${arch}" >> "${APK_MKNDX_BATCH}"
  APK_COUNT=$((APK_COUNT + 1))
done

if [[ "${APK_COUNT}" -gt 0 ]]; then
  chmod 0755 "${APK_MKNDX_BATCH}"
  if command -v apk >/dev/null 2>&1 && apk mkndx --help >/dev/null 2>&1; then
    "${APK_MKNDX_BATCH}" "${WORK_DIR}" "${OUT_DIR}"
  else
    docker run --rm \
      -v "${WORK_DIR}:/work:ro" \
      -v "${OUT_DIR}:/out" \
      "${APK_IMAGE}" \
      sh /work/run-mkndx.sh /work /out
  fi
fi

# 2.5 Publish stable unversioned direct-download links under latest/ (auto-tracks latest release).
rm -rf "${OUT_DIR}/latest"
mkdir -p "${OUT_DIR}/latest"
for arch in "${OPKG_ARCHES[@]}"; do
  core_ipk="$(ls "${PKG_DIR}/glash_"*"_${arch}.ipk" 2>/dev/null | head -n 1 || true)"
  [[ -n "${core_ipk}" ]] && cp "${core_ipk}" "${OUT_DIR}/latest/glash_${arch}.ipk"
done
[[ -n "${LUCI_IPK}" ]] && cp "${LUCI_IPK}" "${OUT_DIR}/latest/luci-app-glash_all.ipk"

for arch in "${APK_ARCHES[@]}"; do
  core_apk="$(ls "${PKG_DIR}/glash-"*"-${arch}.apk" 2>/dev/null | head -n 1 || true)"
  [[ -n "${core_apk}" ]] && cp "${core_apk}" "${OUT_DIR}/latest/glash-${arch}.apk"
done
[[ -n "${LUCI_APK}" ]] && cp "${LUCI_APK}" "${OUT_DIR}/latest/luci-app-glash-noarch.apk"
echo "[feed] Published unversioned latest/ direct-download packages ($(ls "${OUT_DIR}/latest" | wc -l | tr -d ' ') files)"

# 3. Generate a clean landing page for GitHub Pages.
ARCH_BADGES=""
for arch in "${OPKG_ARCHES[@]}"; do
  ARCH_BADGES="${ARCH_BADGES}<code>${arch}</code> "
done
BUILD_DATE="$(date -u '+%Y-%m-%d %H:%M UTC')"

cat > "${OUT_DIR}/index.html" <<EOF
<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>glash OpenWrt 官方软件源 (opkg &amp; apk)</title>
  <style>
    :root { color-scheme: light dark; --bg:#fafaf8; --card:#fff; --ink:#171717; --muted:#5c616a; --line:#e5e7eb; --accent:#107c4e; --code-bg:#f3f4f6; }
    @media (prefers-color-scheme: dark) {
      :root { --bg:#0d1117; --card:#161b22; --ink:#e6edf3; --muted:#8b949e; --line:#30363d; --accent:#3fb950; --code-bg:#0d1117; }
    }
    body { margin:0; font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif; background:var(--bg); color:var(--ink); line-height:1.6; }
    main { max-width:780px; margin:48px auto; padding:0 20px; }
    .card { background:var(--card); border:1px solid var(--line); border-radius:14px; padding:24px; margin-bottom:18px; }
    h1 { margin:0 0 8px; font-size:26px; }
    h2 { margin:0 0 12px; font-size:17px; }
    p { margin:0 0 12px; color:var(--muted); }
    pre { background:var(--code-bg); border:1px solid var(--line); border-radius:10px; padding:14px; overflow-x:auto; font-size:13px; margin:8px 0 12px; }
    code { font-family:ui-monospace,SFMono-Regular,Menlo,monospace; font-size:13px; background:var(--code-bg); padding:2px 6px; border-radius:6px; }
    pre code { background:none; padding:0; }
    .pill { display:inline-block; font-size:12px; font-weight:600; color:var(--accent); border:1px solid var(--line); border-radius:999px; padding:2px 10px; margin-bottom:12px; }
    .btn { cursor:pointer; background:var(--accent); color:#fff; border:none; border-radius:8px; padding:7px 14px; font-size:13px; font-weight:600; }
    .btn:hover { opacity:0.9; }
    .row { display:flex; justify-content:space-between; align-items:center; gap:12px; flex-wrap:wrap; margin-bottom:8px; }
    a { color:var(--accent); text-decoration:none; }
    a:hover { text-decoration:underline; }
  </style>
</head>
<body>
  <main>
    <div class="card">
      <span class="pill">glash v${VERSION} · OpenWrt 22.03+ Signed Feed</span>
      <h1>glash OpenWrt 官方软件源</h1>
      <p>支持 OpenWrt 22.03 / 23.05 / 24.10（<code>opkg</code> / <code>.ipk</code>）与 OpenWrt 25.12+（<code>apk</code> / <code>.apk</code>），签名校验通过后可直接在 LuCI「系统 → 软件包」中搜索安装与一键升级。</p>
      <p>支持架构：${ARCH_BADGES}</p>
      <p>项目主页：<a href="https://github.com/gangz1o/clash4docker">github.com/gangz1o/clash4docker</a> · 索引更新时间：${BUILD_DATE}</p>
    </div>

    <div class="card">
      <div class="row">
        <h2 style="margin:0;">小白强烈推荐：复制 Prompt 让 AI Agent 帮你全自动安装</h2>
        <button class="btn" id="copy-prompt" type="button">一键复制 Prompt</button>
      </div>
      <p>直接粘贴给 <strong>Claude Code / Codex / Antigravity / Cursor / OpenClaw</strong> 等 AI Agent，自动检测架构与冲突插件、零断网安装并验收：</p>
      <pre><code id="agent-prompt">请通过 SSH 帮我在 OpenWrt 路由器（&lt;填写 root@192.168.1.1&gt;）上安装开源代理控制中心 glash（https://github.com/gangz1o/clash4docker）：
1. 先只读体检：检查 /etc/openwrt_release、fw4 (nft)、架构（25.12+ 读 /etc/apk/arch，24.10 及以前跑 opkg print-architecture）、内存/闪存、/dev/net/tun，以及是否已装 OpenClash / PassWall / Nikki / HomeProxy（若有冲突先汇报并等我确认）。
2. 优先运行官方签名源 curl -fsSL ${FEED_URL}/feed.sh | sh（无 curl 用 uclient-fetch -qO-），然后安装 opkg install luci-app-glash（22.03–24.10）或 apk add luci-app-glash（25.12+）；若不可达则用 GITHUB_MIRROR=https://ghfast.top 回退执行 install-openwrt.sh。
3. 严守零断网原则：安装后保持 proxy.mode=off 与 dns_mode=none，不要在导入订阅前劫持防火墙或修改 dnsmasq。
4. 验证 ubus call luci.glash status 与 :9090/healthz 正常后，把 LuCI 入口与原生面板地址发给我，并指导我导入订阅后开启 TUN/TProxy。</code></pre>
    </div>

    <div class="card">
      <h2>1. 手动一键添加软件源（自动识别 opkg / apk 与架构）</h2>
      <pre><code>curl -fsSL ${FEED_URL}/feed.sh | sh</code></pre>
      <p>如已安装 <code>uclient-fetch</code> 且无 <code>curl</code>：</p>
      <pre><code>uclient-fetch -qO- ${FEED_URL}/feed.sh | sh</code></pre>
    </div>

    <div class="card">
      <h2>2. 安装与后续升级</h2>
      <p>添加软件源后，可直接打开 LuCI <strong>「系统 → 软件包」</strong>搜索 <code>luci-app-glash</code> 安装，或在终端执行：</p>
      <pre><code># OpenWrt 22.03 / 23.05 / 24.10 (opkg)
opkg install luci-app-glash

# OpenWrt 25.12+ (apk，已完整签名无需 --allow-untrusted)
apk add luci-app-glash</code></pre>
    </div>

    <div class="card">
      <h2>3. 签名公钥</h2>
      <p>
        opkg (usign) 公钥：<a href="./key-build.pub">key-build.pub</a> ·
        apk (ECDSA P-256) 公钥：<a href="./public-key.pem">public-key.pem</a>
      </p>
    </div>
  </main>
  <script>
    document.getElementById('copy-prompt').addEventListener('click', function () {
      var text = document.getElementById('agent-prompt').innerText;
      var btn = this;
      navigator.clipboard.writeText(text).then(function () {
        btn.textContent = '已复制 ✓';
        setTimeout(function () { btn.textContent = '一键复制 Prompt'; }, 2000);
      });
    });
  </script>
</body>
</html>
EOF

echo ""
echo "[feed] OpenWrt Feed generated in: ${OUT_DIR}"
ls -la "${OUT_DIR}"
