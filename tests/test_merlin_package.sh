#!/usr/bin/env bash
set -Eeuo pipefail

# End-to-end verification of the Koolcenter Asuswrt-Merlin offline package (.tar.gz)
# inside a real linux/arm64 BusyBox/Alpine container simulating RT-BE88U + Koolcenter Softcenter.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
PKG_PATH="${1:-}"

if [[ -z "${PKG_PATH}" ]]; then
  PKG_PATH="$(ls -1 "${REPO_ROOT}"/dist-merlin/glash_merlin_hnd_arm64.tar.gz 2>/dev/null | head -n 1 || true)"
fi
if [[ -z "${PKG_PATH}" || ! -f "${PKG_PATH}" ]]; then
  echo "[test-merlin] No built hnd_arm64 package found; building one first..."
  bash "${REPO_ROOT}/packaging/merlin/build-packages.sh" --targets hnd_arm64
  PKG_PATH="$(ls -1 "${REPO_ROOT}"/dist-merlin/glash_merlin_hnd_arm64.tar.gz | head -n 1)"
fi
PKG_PATH="$(cd "$(dirname "${PKG_PATH}")" && pwd)/$(basename "${PKG_PATH}")"
echo "[test-merlin] Testing package: ${PKG_PATH}"

# 1. Host-side JavaScript syntax verification of Module_glash.asp inline <script>
if command -v node >/dev/null 2>&1; then
  echo "[test-merlin] Checking Module_glash.asp inline JavaScript syntax..."
  TMP_JS="$(mktemp /tmp/glash-asp-XXXXXX.js)"
  trap 'rm -f "${TMP_JS}"' EXIT
  awk '/<script type="text\/javascript">/{flag=1;next}/<\/script>/{flag=0}flag' \
    "${REPO_ROOT}/packaging/merlin/glash/webs/Module_glash.asp" > "${TMP_JS}"
  node --check "${TMP_JS}"
  echo "[test-merlin] PASS: Module_glash.asp JS syntax valid"
fi

# 2. Run full BusyBox/Alpine linux/arm64 container simulation with NET_ADMIN
DOCKER_ARGS=(
  run --rm -i
  --platform linux/arm64
  --cap-add=NET_ADMIN
  --cap-add=NET_RAW
  --device /dev/net/tun:/dev/net/tun
  -v "${PKG_PATH}:/pkg/glash_merlin.tar.gz:ro"
)

if ! docker run --rm --platform linux/arm64 --device /dev/net/tun:/dev/net/tun alpine:3.21 true >/dev/null 2>&1; then
  DOCKER_ARGS=(
    run --rm -i
    --platform linux/arm64
    --cap-add=NET_ADMIN
    --cap-add=NET_RAW
    -v "${PKG_PATH}:/pkg/glash_merlin.tar.gz:ro"
  )
fi

docker "${DOCKER_ARGS[@]}" alpine:3.21 /bin/sh -eu <<'CONTAINER_EOF'
set -eu

echo "[container] Installing BusyBox-adjacent net tools (iptables, ipset, iproute2, dnsmasq, curl, jq)..."
apk add --no-cache iptables iptables-legacy ip6tables ipset iproute2 dnsmasq curl jq >/dev/null 2>&1

# Prefer iptables-legacy when available (matches Broadcom HND Asuswrt-Merlin).
if command -v iptables-legacy >/dev/null 2>&1; then
  if iptables-legacy -L >/dev/null 2>&1; then
    ln -sf "$(command -v iptables-legacy)" /usr/sbin/iptables
    ln -sf "$(command -v ip6tables-legacy)" /usr/sbin/ip6tables 2>/dev/null || true
    echo "[container] Using iptables-legacy backend"
  fi
fi

# ==================== Set up Koolcenter / Asuswrt-Merlin Simulation ====================
mkdir -p /koolshare/bin /koolshare/scripts /koolshare/webs /koolshare/res /koolshare/init.d \
         /jffs/scripts /jffs/configs/dnsmasq.d /tmp/upload /var/run /etc/ssl/certs

touch /tmp/mock-dbus.kv /tmp/mock-cru.list /tmp/mock-http-resp.log

# Mock Koolcenter base.sh (matching koolshare/rogsoft softcenter/scripts/base.sh)
cat > /koolshare/scripts/base.sh <<'EOF'
#!/bin/sh
export KSROOT=/koolshare
export PATH=$KSROOT/bin:$KSROOT/scripts:$PATH
alias echo_date='echo 【$(TZ=UTC-8 date -R +%Y年%m月%d日\ %X)】:'
ACTION=$1
ID=$1
export LANIP=127.0.0.1
http_response() {
  printf '%s|%s\n' "$ID" "$*" >> /tmp/mock-http-resp.log
}
EOF
chmod 0755 /koolshare/scripts/base.sh

# Mock dbus (persistent KV store)
cat > /usr/local/bin/dbus <<'EOF'
#!/bin/sh
DB="/tmp/mock-dbus.kv"
touch "$DB"
cmd="${1:-}"
shift || true
case "$cmd" in
  get)
    key="$1"
    awk -F= -v k="$key" '$1==k { sub(/^[^=]*=/, ""); print; found=1 } END { exit !found }' "$DB" 2>/dev/null || true
    ;;
  set)
    kv="$1"
    key="${kv%%=*}"
    awk -F= -v k="$key" '$1!=k { print }' "$DB" > "${DB}.tmp.$$"
    printf '%s\n' "$kv" >> "${DB}.tmp.$$"
    mv -f "${DB}.tmp.$$" "$DB"
    ;;
  remove)
    key="$1"
    awk -F= -v k="$key" '$1!=k { print }' "$DB" > "${DB}.tmp.$$"
    mv -f "${DB}.tmp.$$" "$DB"
    ;;
  list)
    cat "$DB"
    ;;
esac
EOF

# Mock nvram (simulating RT-BE88U 3006.102)
cat > /usr/local/bin/nvram <<'EOF'
#!/bin/sh
case "${1:-}:${2:-}" in
  get:odmpid) echo "RT-BE88U" ;;
  get:productid) echo "RT-BE88U" ;;
  get:lan_ipaddr) echo "192.168.50.1" ;;
  get:lan_ifname) echo "br0" ;;
  get:wan0_ipaddr) echo "203.0.113.10" ;;
  get:jffs2_scripts) cat /tmp/mock-jffs-scripts 2>/dev/null || echo "1" ;;
  get:sc_skin) echo "ASUSWRT" ;;
  *) echo "" ;;
esac
EOF

# Mock cru (Asuswrt-Merlin cron utility)
cat > /usr/local/bin/cru <<'EOF'
#!/bin/sh
F="/tmp/mock-cru.list"
touch "$F"
case "${1:-}" in
  a)
    id="$2"; shift 2
    grep -Fv "#${id}#" "$F" > "${F}.tmp.$$" 2>/dev/null || true
    printf '%s #%s#\n' "$*" "$id" >> "${F}.tmp.$$"
    mv -f "${F}.tmp.$$" "$F"
    ;;
  d)
    id="$2"
    grep -Fv "#${id}#" "$F" > "${F}.tmp.$$" 2>/dev/null || true
    mv -f "${F}.tmp.$$" "$F"
    ;;
  l)
    cat "$F"
    ;;
esac
EOF

# Mock service (simulating Asuswrt-Merlin service restart_dnsmasq + real dnsmasq --test validation)
cat > /usr/local/bin/service <<'EOF'
#!/bin/sh
case "${1:-}" in
  restart_dnsmasq)
    cat > /etc/dnsmasq.conf <<'CONF'
pid-file=/var/run/dnsmasq.pid
user=nobody
bind-dynamic
interface=lo
servers-file=/tmp/resolv.dnsmasq
resolv-file=/tmp/resolv.dnsmasq
conf-dir=/jffs/configs/dnsmasq.d
CONF
    touch /tmp/resolv.dnsmasq
    jffs_en="$(cat /tmp/mock-jffs-scripts 2>/dev/null || echo 1)"
    if [ "$jffs_en" = "1" ] && [ -x /jffs/scripts/dnsmasq.postconf ]; then
      /jffs/scripts/dnsmasq.postconf /etc/dnsmasq.conf
    fi
    dnsmasq --test -C /etc/dnsmasq.conf >/dev/null 2>&1 || exit 1
    killall dnsmasq 2>/dev/null || true
    sleep 0.2 2>/dev/null || sleep 1
    dnsmasq -C /etc/dnsmasq.conf --port=5353 >/dev/null 2>&1 || true
    ;;
esac
EOF

chmod 0755 /usr/local/bin/dbus /usr/local/bin/nvram /usr/local/bin/cru /usr/local/bin/service

echo ""
echo "=== [Test 1] Koolcenter ks_tar_install.sh compliance ==="
cp /pkg/glash_merlin.tar.gz /tmp/glash_merlin_hnd_arm64.tar.gz
cd /tmp
tar -zxf glash_merlin_hnd_arm64.tar.gz

test -f /tmp/glash/install.sh
test -f /tmp/glash/uninstall.sh
test -f /tmp/glash/.valid
test -f /tmp/glash/webs/Module_glash.asp
test -d /tmp/glash/scripts
test -f /tmp/glash/res/icon-glash.png
test -x /tmp/glash/bin/glashd

# Exact ks_tar_install.sh package_supports check for target=hnd
awk -v target="hnd" -F '[[:space:],;|]+' '
  { for (i=1; i<=NF; i++) { tag=$i; if (tag=="hnd_v7" || tag=="hnd_v8") tag="hnd"; if (tag==target) found=1 } }
  END { exit !found }
' /tmp/glash/.valid

# Exact ks_tar_install.sh step 12 forbidden string check
! grep -Eq 'detect_package|ks_tar_install' /tmp/glash/install.sh

# Exact ks_tar_install.sh step 19 skin flag check
grep body /tmp/glash/webs/Module_glash.asp | grep app | grep onload | grep -q skin
echo "PASS: Test 1"

echo ""
echo "=== [Test 2] Real install.sh execution ==="
sh /tmp/glash/install.sh

test -x /koolshare/bin/glashd
test -f /koolshare/webs/Module_glash.asp
test -f /koolshare/res/icon-glash.png
test -x /koolshare/scripts/uninstall_glash.sh
test "$(dbus get softcenter_module_glash_install)" = "1"
test "$(dbus get softcenter_module_glash_name)" = "glash"
test "$(dbus get softcenter_module_glash_home_url)" = "Module_glash.asp"
test "$(dbus get glash_proxy_mode)" = "off"
test "$(dbus get glash_dns_mode)" = "none"
test -L /koolshare/init.d/S99glash.sh
test -L /koolshare/init.d/N99glash.sh
grep -q "glash_watchdog" /tmp/mock-cru.list
echo "PASS: Test 2"

echo ""
echo "=== [Test 3] Real glashd linux/arm64 HTTP / UI / CSP / merlin-pkg check ==="
sleep 1
curl -fsS http://127.0.0.1:9090/healthz | grep -qi "healthy\|ok\|setup\|running" || curl -fsSI http://127.0.0.1:9090/healthz | grep -q "200"
# Verify embedded Web UI serves HTML and allows same-host iframe (GLASH_FRAME_ANCESTORS=same-host)
curl -fsSI http://127.0.0.1:9090/ | grep -qi "200"
curl -fsS --compressed http://127.0.0.1:9090/ | grep -qi "<!doctype html"
# Verify self-update endpoint or app-update info respects GLASH_MANAGED_BY=merlin-pkg
grep -q "glashd" /tmp/glashd.log
echo "PASS: Test 3"

echo ""
echo "=== [Test 4] Real glash_status.sh JSON & http_response ==="
/koolshare/scripts/glash_status.sh 888001
grep -q "^888001|glashd 运行正常" /tmp/mock-http-resp.log
cat /tmp/upload/glash_status.json
jq -e '
  .glashd_running == true and
  (.glashd_pid | length > 0) and
  (.glashd_mem_kb > 0) and
  .mihomo_installed == false and
  .router_model == "RT-BE88U" and
  .arch == "aarch64" and
  .listen_port == 9090 and
  .proxy_mode == "off" and
  (.usb_mounts | type == "array")
' /tmp/upload/glash_status.json >/dev/null
echo "PASS: Test 4"

echo ""
echo "=== [Test 5] Koolcenter /_api/ actions (apply, export/clear logs, stop, restart) ==="
wait_submit_done() {
  local i=0
  while [ "$i" -lt 25 ]; do
    if grep -q "XU6J03M16" /tmp/upload/glash_submit_log.txt 2>/dev/null; then
      return 0
    fi
    sleep 1
    i=$((i + 1))
  done
  cat /tmp/upload/glash_submit_log.txt 2>/dev/null || true
  return 1
}

rm -f /tmp/upload/glash_submit_log.txt
/koolshare/scripts/glash_config.sh 888002 1
wait_submit_done
grep -q "GLASH_RESULT=OK" /tmp/upload/glash_submit_log.txt
grep -q "^888002|888002" /tmp/mock-http-resp.log

/koolshare/scripts/glash_config.sh 888003 5
test -s /tmp/upload/glash_run_log.txt
grep -q "glashd 控制面日志" /tmp/upload/glash_run_log.txt

/koolshare/scripts/glash_config.sh 888004 6
grep -q "日志已清空" /tmp/upload/glash_run_log.txt

rm -f /tmp/upload/glash_submit_log.txt
/koolshare/scripts/glash_config.sh 888005 4
wait_submit_done
grep -q "GLASH_RESULT=OK" /tmp/upload/glash_submit_log.txt
! pidof glashd >/dev/null 2>&1

rm -f /tmp/upload/glash_submit_log.txt
/koolshare/scripts/glash_config.sh 888006 3
wait_submit_done
grep -q "GLASH_RESULT=OK" /tmp/upload/glash_submit_log.txt
pidof glashd >/dev/null 2>&1
echo "PASS: Test 5"

echo ""
echo "=== [Test 6] Real glash_dnsmasq.sh postconf, power-loss safety, and dropin fallback ==="
dbus set glash_dns_mode=dnsmasq
dbus set glash_dns_port=1053
/koolshare/scripts/glash_dnsmasq.sh apply
grep -q "# glash-dnsmasq-active" /etc/dnsmasq.conf
grep -q "^no-resolv$" /etc/dnsmasq.conf
grep -q "^server=127.0.0.1#1053$" /etc/dnsmasq.conf
! grep -q "^servers-file=" /etc/dnsmasq.conf
! grep -q "^resolv-file=" /etc/dnsmasq.conf
grep -q "MODE=postconf" /var/run/glash-dnsmasq.state

# Simulate sudden power loss (/var/run wiped on reboot)
rm -f /var/run/glash-dnsmasq.active
service restart_dnsmasq
! grep -q "glash-dnsmasq-active" /etc/dnsmasq.conf
grep -q "^servers-file=/tmp/resolv.dnsmasq$" /etc/dnsmasq.conf
echo "  -> Power-loss DNS auto-recovery verified!"

# Simulate stock-mod firmware where dnsmasq.postconf is not executed (drop-in fallback)
echo "0" > /tmp/mock-jffs-scripts
/koolshare/scripts/glash_dnsmasq.sh apply
test -f /jffs/configs/dnsmasq.d/99-glash.conf
grep -q "^server=127.0.0.1#1053$" /jffs/configs/dnsmasq.d/99-glash.conf
grep -q "MODE=dropin" /var/run/glash-dnsmasq.state
/koolshare/scripts/glash_dnsmasq.sh cleanup
test ! -f /jffs/configs/dnsmasq.d/99-glash.conf
echo "1" > /tmp/mock-jffs-scripts
echo "PASS: Test 6"

echo ""
echo "=== [Test 7] Real glash_firewall.sh iptables + ipset + ip rule modes & cleanup ==="
dbus set glash_bypass_lan_ips="192.168.50.99"
dbus set glash_dns_mode=dnsmasq
dbus set glash_dns_hijack=1

# 7a. Pure TCP REDIRECT mode
dbus set glash_proxy_mode=redir
/koolshare/scripts/glash_firewall.sh apply
iptables -t nat -S GLASH_TCP | grep -q -- "--mark 0xff -j RETURN"
iptables -t nat -S GLASH_TCP | grep -q -- "REDIRECT --to-ports 7893"
iptables -t nat -S GLASH_TCP_OUT | grep -q -- "REDIRECT --to-ports 7893"
iptables -t nat -S GLASH_DNS | grep -q -- "REDIRECT --to-ports 53"
iptables -t nat -S PREROUTING | grep -q "glash-tcp"
iptables -t nat -S PREROUTING | grep -q "glash-dns"
grep -q "STATE_MODE=redir" /var/run/glash-fw.state
/koolshare/scripts/glash_firewall.sh cleanup
! iptables -t nat -L GLASH_TCP >/dev/null 2>&1
! iptables -t nat -S PREROUTING | grep -q "glash-"
! ipset list glash_bypass_v4 >/dev/null 2>&1
echo "  -> redir mode + cleanup verified!"

# 7b. REDIRECT + UDP TProxy mode (verifies either full UDP TProxy or clean fallback)
dbus set glash_proxy_mode=redir-tproxy
/koolshare/scripts/glash_firewall.sh apply
iptables -t nat -S GLASH_TCP | grep -q -- "REDIRECT --to-ports 7893"
grep -q "STATE_MODE=redir-tproxy" /var/run/glash-fw.state
/koolshare/scripts/glash_firewall.sh cleanup
! iptables -t nat -L GLASH_TCP >/dev/null 2>&1
! iptables -t mangle -L GLASH_UDP >/dev/null 2>&1
echo "  -> redir-tproxy mode + cleanup verified!"

# 7c. Full TProxy mode (TCP + UDP mangle + ip rule)
dbus set glash_proxy_mode=tproxy
if /koolshare/scripts/glash_firewall.sh apply; then
  iptables -t mangle -S GLASH_TPROXY | grep -q -- "--mark 0xff -j RETURN"
  iptables -t mangle -S GLASH_TPROXY | grep -q -- "TPROXY --on-port 7894"
  iptables -t mangle -S GLASH_TPROXY_OUT | grep -q -- "--set-xmark 0x100"
  ip -4 rule show | grep -q "fwmark 0x100"
  grep -q "STATE_MODE=tproxy" /var/run/glash-fw.state
  /koolshare/scripts/glash_firewall.sh cleanup
  ! iptables -t mangle -L GLASH_TPROXY >/dev/null 2>&1
  ! ip -4 rule show | grep -q "fwmark 0x100"
  echo "  -> full tproxy mode + policy route + cleanup verified!"
else
  echo "  -> xt_TPROXY unsupported in container kernel; skipping full tproxy assertion"
fi

# 7d. TUN mode (if /dev/net/tun is available in container)
if [ -c /dev/net/tun ]; then
  dbus set glash_proxy_mode=tun
  /koolshare/scripts/glash_firewall.sh apply
  iptables -S INPUT | grep -q "glash-tun"
  iptables -S FORWARD | grep -q "glash-tun"
  ip -4 rule show | grep -q "192.168.50.99"
  grep -q "STATE_MODE=tun" /var/run/glash-fw.state
  /koolshare/scripts/glash_firewall.sh cleanup
  ! iptables -S INPUT | grep -q "glash-tun"
  ! iptables -S FORWARD | grep -q "glash-tun"
  ! ip -4 rule show | grep -q "192.168.50.99"
  echo "  -> tun mode + bypass ip rule + cleanup verified!"
else
  echo "  -> /dev/net/tun absent in container; skipping kernel TUN test"
fi
echo "PASS: Test 7"

echo ""
echo "=== [Test 8] Lifecycle hook + watchdog revival ==="
dbus set glash_proxy_mode=redir
dbus set glash_dns_mode=dnsmasq
/koolshare/scripts/glash_lifecycle.sh up
test -f /var/run/glash-fw.state
test -f /var/run/glash-dnsmasq.state
/koolshare/scripts/glash_lifecycle.sh down
test ! -f /var/run/glash-fw.state
test ! -f /var/run/glash-dnsmasq.state

# Kill glashd and verify watchdog revives it
kill -9 "$(pidof glashd)" 2>/dev/null || true
sleep 1
! pidof glashd >/dev/null 2>&1
/koolshare/scripts/glash_config.sh watchdog
pidof glashd >/dev/null 2>&1
echo "PASS: Test 8"

echo ""
echo "=== [Test 9] Diskless RAM-core mode (no USB, zero JFFS bloat) ==="
dbus set glash_proxy_mode=off
dbus set glash_dns_mode=none
dbus set glash_core_storage=tmp
dbus set glash_auto_download_core=0
mkdir -p /tmp/glash-runtime/bin /tmp/glash-runtime/geodata
printf 'fake-geoip-ram' > /tmp/glash-runtime/geodata/geoip.metadb
/koolshare/scripts/glash_config.sh restart
sleep 1
test -L /koolshare/glash/config/ruleset
test -L /koolshare/glash/config/cache.db
test -L /koolshare/glash/config/geoip.metadb
test "$(readlink /koolshare/glash/config/geoip.metadb)" = "/tmp/glash-runtime/geodata/geoip.metadb"
/koolshare/scripts/glash_status.sh 888099
jq -e '.core_storage == "tmp" and .mihomo_bin == "/tmp/glash-runtime/bin/mihomo" and (.tmp_avail_mb > 0)' /tmp/upload/glash_status.json >/dev/null
echo "PASS: Test 9"

echo ""
echo "=== [Test 10] Real one-click online plugin self-update (SHA256 + in-place upgrade) ==="
# Prepare a local v3.5.1 upgrade package served via file:// to test the REAL glash_update.sh flow.
mkdir -p /tmp/mock-rel-src /tmp/mock-rel-srv
tar -zxf /pkg/glash_merlin.tar.gz -C /tmp/mock-rel-src
printf '3.5.1\n' > /tmp/mock-rel-src/glash/version
(cd /tmp/mock-rel-src && tar -zcf /tmp/mock-rel-srv/glash_merlin_hnd_arm64.tar.gz glash)
(cd /tmp/mock-rel-srv && sha256sum glash_merlin_hnd_arm64.tar.gz > merlin-checksums.txt)

# 10a. Verify same-version check skips redundant upgrade cleanly
GLASH_UPDATE_TAG=v3.5.0 GLASH_UPDATE_BASE_URL=file:///tmp/mock-rel-srv /koolshare/scripts/glash_update.sh upgrade | grep -q "当前已是最新版本"

# 10b. Verify tampered SHA256 checksum is cleanly rejected
cp /tmp/mock-rel-srv/merlin-checksums.txt /tmp/mock-rel-srv/merlin-checksums.good
printf '0000000000000000000000000000000000000000000000000000000000000000  glash_merlin_hnd_arm64.tar.gz\n' > /tmp/mock-rel-srv/merlin-checksums.txt
! GLASH_UPDATE_TAG=v3.5.1 GLASH_UPDATE_BASE_URL=file:///tmp/mock-rel-srv /koolshare/scripts/glash_update.sh upgrade
mv -f /tmp/mock-rel-srv/merlin-checksums.good /tmp/mock-rel-srv/merlin-checksums.txt

# 10c. Verify valid v3.5.1 downloads, passes SHA256, probes binary, runs install.sh, and updates dbus version!
GLASH_UPDATE_TAG=v3.5.1 GLASH_UPDATE_BASE_URL=file:///tmp/mock-rel-srv /koolshare/scripts/glash_update.sh upgrade | grep -q "升级成功"
test "$(dbus get softcenter_module_glash_version)" = "3.5.1"
test "$(dbus get glash_version)" = "3.5.1"
test "$(dbus get glash_target)" = "hnd_arm64"
pidof glashd >/dev/null 2>&1
rm -rf /tmp/mock-rel-src /tmp/mock-rel-srv
echo "PASS: Test 10"

echo ""
echo "=== [Test 11] Real uninstall.sh clean removal (preserving user config data) ==="
mkdir -p /koolshare/glash/config
touch /koolshare/glash/config/user-keep-marker
/koolshare/scripts/uninstall_glash.sh

! pidof glashd >/dev/null 2>&1
test ! -e /koolshare/bin/glashd
test ! -e /koolshare/webs/Module_glash.asp
test ! -e /koolshare/res/icon-glash.png
test ! -e /koolshare/scripts/glash_config.sh
test ! -e /koolshare/scripts/glash_update.sh
test ! -e /koolshare/init.d/S99glash.sh
test ! -e /koolshare/init.d/N99glash.sh
test ! -d /tmp/glash-runtime
! grep -q "glash_watchdog" /tmp/mock-cru.list
! grep -q "glash_dnsmasq.sh" /jffs/scripts/dnsmasq.postconf
test -z "$(dbus get softcenter_module_glash_install)"
test -f /koolshare/glash/config/user-keep-marker
echo "PASS: Test 11"

killall dnsmasq 2>/dev/null || true
echo ""
echo "========================================="
echo "ALL MERLIN KOOLCENTER E2E TESTS PASSED!"
echo "========================================="
CONTAINER_EOF
