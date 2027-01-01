#!/usr/bin/env bash
set -Eeuo pipefail

# Regression tests for OpenWrt (and BusyBox-compatible) shell scripts
# inside an authentic OpenWrt 24.10 rootfs container (real BusyBox ash/tr/awk/uci/nft/jshn).

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

case "$(uname -m)" in
  arm64|aarch64) OW_IMG="${OPENWRT_TEST_IMAGE:-openwrt/rootfs:armsr-armv8-openwrt-24.10}" ;;
  *) OW_IMG="${OPENWRT_TEST_IMAGE:-openwrt/rootfs:x86-64-openwrt-24.10}" ;;
esac

echo "[test-openwrt] Running OpenWrt BusyBox + nftables regression suite in ${OW_IMG}..."

docker run --rm -i \
  --cap-add=NET_ADMIN \
  --cap-add=NET_RAW \
  -v "${REPO_ROOT}:/repo:ro" \
  "${OW_IMG}" /bin/sh -eu <<'CONTAINER_EOF'
set -eu

echo "=== [Test 1] BusyBox ash -n syntax check on all OpenWrt & Merlin /bin/sh scripts ==="
for f in \
  /repo/packaging/openwrt/feed.sh \
  /repo/packaging/openwrt/install-openwrt.sh \
  /repo/packaging/openwrt/glash/files/etc/init.d/glash \
  /repo/packaging/openwrt/glash/files/etc/hotplug.d/iface/99-glash \
  /repo/packaging/openwrt/glash/files/usr/share/glash/*.sh \
  /repo/packaging/openwrt/luci-app-glash/root/etc/uci-defaults/40_luci-glash \
  /repo/packaging/openwrt/luci-app-glash/root/usr/libexec/rpcd/luci.glash \
  /repo/packaging/merlin/glash/install.sh \
  /repo/packaging/merlin/glash/uninstall.sh \
  /repo/packaging/merlin/glash/scripts/*.sh \
  /repo/scripts/update_sub.sh
do
  sh -n "$f"
done
echo "PASS: Test 1"

echo "=== [Test 2] Stage OpenWrt scripts & mock network UCI + ubus/fw4/ip/nft wrapper ==="
mkdir -p /usr/share/glash/geodata /etc/config /var/run /tmp/mock-bin /tmp/captured-nft
cp /repo/packaging/openwrt/glash/files/usr/share/glash/*.sh /usr/share/glash/
cp /repo/packaging/openwrt/glash/files/etc/config/glash /etc/config/glash
chmod 0755 /usr/share/glash/*.sh

cat > /etc/config/network <<'EOF'
config interface 'wan'
	option device 'eth1'
	option proto 'pppoe'

config interface 'wan6'
	option device '@wan'
	option proto 'dhcpv6'
EOF

# Mock ubus returning pppoe-wan + eth1 + eth0_1 to exercise hyphen, underscore, dot, and dedup.
cat > /tmp/mock-bin/ubus <<'EOF'
#!/bin/sh
case "$*" in
  *"network.interface.wan "*)
    printf '{"l3_device":"pppoe-wan","device":"eth1"}\n'
    ;;
  *"network.interface.wan6 "*)
    printf '{"l3_device":"pppoe-wan","device":"eth0_1.20"}\n'
    ;;
  *)
    printf '{}\n'
    ;;
esac
EOF

# Mock fw4 so apply_tun_mode reload succeeds cleanly.
cat > /tmp/mock-bin/fw4 <<'EOF'
#!/bin/sh
printf 'fw4 %s\n' "$*" >> /tmp/mock-fw4.log
exit 0
EOF

# Mock ip to record policy route add/del/flush calls without requiring kernel route table mutation.
cat > /tmp/mock-bin/ip <<'EOF'
#!/bin/sh
printf 'ip %s\n' "$*" >> /tmp/mock-ip.log
case "$*" in
  *"rule del"*) exit 1 ;;
  *) exit 0 ;;
esac
EOF

# Wrap real OpenWrt nft: validate every generated .nft file via real `nft -c -f` and archive it.
REAL_NFT="$(command -v nft)"
cat > /tmp/mock-bin/nft <<EOF
#!/bin/sh
case "\$1" in
  -f)
    cp "\$2" /tmp/captured-nft/last.nft
    "${REAL_NFT}" -c -f "\$2"
    rc=\$?
    [ "\$rc" -eq 0 ] && touch /tmp/captured-nft/table-active
    exit "\$rc"
    ;;
  list)
    [ -f /tmp/captured-nft/table-active ]
    exit \$?
    ;;
  delete)
    rm -f /tmp/captured-nft/table-active
    printf 'nft %s\n' "\$*" >> /tmp/mock-nft-delete.log
    exit 0
    ;;
  *)
    exec "${REAL_NFT}" "\$@"
    ;;
esac
EOF

chmod 0755 /tmp/mock-bin/ubus /tmp/mock-bin/fw4 /tmp/mock-bin/ip /tmp/mock-bin/nft
export PATH="/tmp/mock-bin:${PATH}"

echo "=== [Test 3] Verify common.sh sanitization (TUN_DEVICE 15-byte cap, mirror trim) ==="
uci set glash.proxy.tun_device='glash-0_very_long_device_name_overflow!@#'
uci commit glash
. /usr/share/glash/common.sh
glash_load_config
test "$TUN_DEVICE" = "glash-0_very_lo"
test "$(glash_apply_mirror 'https://example.com/a' '  https://ghfast.top///  ')" = "https://ghfast.top/https://example.com/a"
uci set glash.proxy.tun_device='glash0'
uci commit glash
echo "PASS: Test 3"

echo "=== [Test 4] Verify collect_wan_ifaces & uci_list_values (BusyBox tr bug regression) ==="
uci add_list glash.proxy.bypass_ifaces='wg-0'
uci add_list glash.proxy.bypass_ifaces='docker0,tailscale0'
uci add_list glash.proxy.bypass_ifaces='@wan'
uci add_list glash.proxy.bypass_ifaces='this_interface_name_is_over_15_chars'
uci add_list glash.proxy.bypass_ifaces='eth*'
uci add_list glash.proxy.bypass_src_ipv4='192.168.1.50,192.168.1.0/24,bad-ip,fe80::1'
uci add_list glash.proxy.bypass_src_ipv6='fe80::1;fd00::/8;not-an-ip;192.168.1.1;:'
uci commit glash

# Source firewall.sh functions via a subshell guard (strip the trailing case dispatcher).
sed '/^case "\${1:-}" in/,$d' /usr/share/glash/firewall.sh > /tmp/fw-funcs.sh
ifaces_out="$(sh -c '. /tmp/fw-funcs.sh; collect_wan_ifaces')"
printf 'Collected ifaces:\n%s\n' "$ifaces_out"

# Must keep hyphens, underscores, dots on separate lines; must exclude @wan, wildcards, and >15-byte names.
printf '%s\n' "$ifaces_out" | grep -qx 'pppoe-wan'
printf '%s\n' "$ifaces_out" | grep -qx 'eth1'
printf '%s\n' "$ifaces_out" | grep -qx 'eth0_1.20'
printf '%s\n' "$ifaces_out" | grep -qx 'wg-0'
printf '%s\n' "$ifaces_out" | grep -qx 'docker0'
printf '%s\n' "$ifaces_out" | grep -qx 'tailscale0'
! printf '%s\n' "$ifaces_out" | grep -qx 'wan'
! printf '%s\n' "$ifaces_out" | grep -qx 'eth'
! printf '%s\n' "$ifaces_out" | grep -q 'this_interface_name'

src_v4_out="$(sh -c '. /tmp/fw-funcs.sh; uci_list_values proxy.bypass_src_ipv4')"
printf '%s\n' "$src_v4_out" | grep -qx '192.168.1.50'
printf '%s\n' "$src_v4_out" | grep -qx '192.168.1.0/24'
! printf '%s\n' "$src_v4_out" | grep -q 'bad'
! printf '%s\n' "$src_v4_out" | grep -q 'fe80'

src_v6_out="$(sh -c '. /tmp/fw-funcs.sh; uci_list_values proxy.bypass_src_ipv6')"
printf '%s\n' "$src_v6_out" | grep -qx 'fe80::1'
printf '%s\n' "$src_v6_out" | grep -qx 'fd00::/8'
! printf '%s\n' "$src_v6_out" | grep -q 'not'
! printf '%s\n' "$src_v6_out" | grep -q '192.168'
! printf '%s\n' "$src_v6_out" | grep -qx ':'

err_summary="$(sh -c '. /tmp/fw-funcs.sh; summarize_nft_err "$(printf "/tmp/x.nft:4:1: Error: bad element\n\tline2\n\t^^^\n")"')"
test "$(printf '%s\n' "$err_summary" | wc -l | tr -d ' ')" = "1"
printf '%s\n' "$err_summary" | grep -q 'Error: bad element'
echo "PASS: Test 4"

echo "=== [Test 5] Verify apply_tproxy_mode generates valid OpenWrt nftables ruleset ==="
uci set glash.proxy.mode='tproxy'
uci set glash.proxy.ipv6_proxy='1'
uci set glash.proxy.bypass_quic='1'
uci set glash.proxy.dns_mode='dnsmasq'
uci set glash.proxy.dns_hijack='1'
uci commit glash

/usr/share/glash/firewall.sh apply
test -f /var/run/glash-fw.state
grep -q 'STATE_MODE=tproxy' /var/run/glash-fw.state
grep -q '"pppoe-wan", "eth1", "eth0_1.20", "wg-0", "docker0", "tailscale0"' /tmp/captured-nft/last.nft
grep -q 'ip6 saddr @bypass_src_v6 return' /tmp/captured-nft/last.nft
echo "PASS: Test 5"

echo "=== [Test 6] Verify apply_tun_mode (with DNS hijack + overlapping CIDRs + IPv6) ==="
uci set glash.proxy.mode='tun'
uci commit glash

: > /tmp/mock-ip.log
/usr/share/glash/firewall.sh apply
test -f /usr/share/nftables.d/chain-pre/input/10-glash-tun.nft
test -f /usr/share/nftables.d/chain-pre/forward/10-glash-tun.nft
grep -q 'STATE_MODE=tun' /var/run/glash-fw.state
grep -q 'auto-merge' /tmp/captured-nft/last.nft
grep -q 'ip6 saddr @bypass_src_v6 return' /tmp/captured-nft/last.nft
# Verify stale TProxy policy routes were cleaned up on mode switch.
grep -q 'ip -4 rule del fwmark 128 table 100' /tmp/mock-ip.log
echo "PASS: Test 6"

echo "=== [Test 7] Verify mode switch tproxy -> tun (DNS_HIJACK=0) removes stale table inet glash ==="
uci set glash.proxy.mode='tproxy'
uci commit glash
/usr/share/glash/firewall.sh apply
test -f /tmp/captured-nft/table-active

uci set glash.proxy.mode='tun'
uci set glash.proxy.dns_hijack='0'
uci commit glash
/usr/share/glash/firewall.sh apply
test ! -f /tmp/captured-nft/table-active
echo "PASS: Test 7"

echo "=== [Test 8] Verify cleanup_firewall tears down all state cleanly ==="
/usr/share/glash/firewall.sh cleanup
test ! -f /var/run/glash-fw.state
test ! -f /usr/share/nftables.d/chain-pre/input/10-glash-tun.nft
test ! -f /usr/share/nftables.d/chain-pre/forward/10-glash-tun.nft
test ! -f /tmp/captured-nft/table-active
echo "PASS: Test 8"

echo "=== [Test 9] Verify status.sh JSON output & DISTRIB_ARCH awk portability ==="
status_out="$(/usr/share/glash/status.sh)"
printf '%s\n' "$status_out" | jsonfilter -e '@.proxy_mode' | grep -qx 'tun'
printf '%s\n' "$status_out" | jsonfilter -e '@.nft_present' | grep -qx 'true'

for line in "DISTRIB_ARCH='x86_64'" 'DISTRIB_ARCH="aarch64_cortex-a72"' "DISTRIB_ARCH='arm_cortex-a7_neon-vfpv4' "; do
  parsed="$(printf '%s\r\n' "$line" | awk -F= '/^DISTRIB_ARCH=/{gsub(/["'\'' \t\r]/,"",$2); print $2; exit}')"
  case "$parsed" in
    x86_64|aarch64_cortex-a72|arm_cortex-a7_neon-vfpv4) ;;
    *) echo "Unexpected DISTRIB_ARCH parse result: [$parsed]" >&2; exit 1 ;;
  esac
done
echo "PASS: Test 9"

echo "=== [Test 10] Verify glash Makefile maintainer scripts & postrm upgrade vs remove/apk-del ==="
# Verify build-packages.sh extracts canonical maintainer scripts from Makefile (no duplicate copy).
for blk in postinst prerm postrm; do
  grep -Fq "Package/glash/${blk}" /repo/packaging/openwrt/build-packages.sh
  awk -v hdr="define Package/glash/${blk}" '
    $0 == hdr { flag = 1; next }
    $0 == "endef" && flag { flag = 0; exit }
    flag { gsub(/\$\$/, "$"); print }
  ' /repo/packaging/openwrt/glash/Makefile > "/tmp/test-glash-${blk}.sh"
  test -s "/tmp/test-glash-${blk}.sh"
  sh -n "/tmp/test-glash-${blk}.sh"
done

seed_openwrt_runtime() {
  mkdir -p /etc/glash/glash/bin /etc/glash/ruleset /usr/share/glash/geodata /usr/libexec/glash /usr/bin
  printf 'user-config\n' > /etc/glash/config.yaml
  printf '{"profiles":[]}\n' > /etc/glash/glash/state.json
  printf 'managed-mihomo' > /etc/glash/glash/bin/mihomo
  printf '{"version":"v1.19.33"}\n' > /etc/glash/glash/bin/meta.json
  printf 'cache-data' > /etc/glash/cache.db
  printf 'rule-data' > /etc/glash/ruleset/proxy.mrs
  printf 'geoip-data' > /etc/glash/geoip.metadb
  printf 'model-data' > /etc/glash/Model.bin
  printf 'geoip-share' > /usr/share/glash/geodata/geoip.metadb
  printf 'manual-libexec' > /usr/libexec/glash/mihomo
  printf 'external-usrbin' > /usr/bin/mihomo
}

# 10a. opkg upgrade MUST NOT remove managed core/GeoData/cache
seed_openwrt_runtime
sh /tmp/test-glash-postrm.sh upgrade
test -f /etc/glash/glash/bin/mihomo
test -f /usr/share/glash/geodata/geoip.metadb
test -f /etc/glash/cache.db
test -f /etc/glash/ruleset/proxy.mrs

# 10b. opkg remove MUST remove managed core/GeoData/cache while keeping user configs & external binaries
sh /tmp/test-glash-postrm.sh remove
test ! -e /etc/glash/glash/bin
test ! -e /etc/glash/ruleset
test ! -e /etc/glash/cache.db
test ! -e /etc/glash/geoip.metadb
test ! -e /etc/glash/Model.bin
test ! -e /usr/share/glash/geodata
test -f /etc/glash/config.yaml
test -f /etc/glash/glash/state.json
test -f /etc/config/glash
test -f /usr/libexec/glash/mihomo
test -f /usr/bin/mihomo

# 10c. APKv3 post-deinstall (passes old package version, e.g. 3.9.0-r1) MUST also clean managed runtime assets
seed_openwrt_runtime
sh /tmp/test-glash-postrm.sh 3.9.0-r1
test ! -e /etc/glash/glash/bin
test ! -e /etc/glash/ruleset
test ! -e /etc/glash/cache.db
test ! -e /etc/glash/geoip.metadb
test ! -e /usr/share/glash/geodata
test -f /etc/glash/config.yaml
test -f /etc/glash/glash/state.json
test -f /usr/libexec/glash/mihomo
test -f /usr/bin/mihomo
echo "PASS: Test 10"

echo ""
echo "========================================="
echo "ALL OPENWRT BUSYBOX & NFT TESTS PASSED!"
echo "========================================="
CONTAINER_EOF
