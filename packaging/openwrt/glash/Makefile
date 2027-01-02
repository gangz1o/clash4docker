include $(TOPDIR)/rules.mk

PKG_NAME:=glash
PKG_VERSION:=3.9.3
PKG_RELEASE:=1

PKG_LICENSE:=MIT
PKG_MAINTAINER:=gangz1o <https://github.com/gangz1o/clash4docker>

PKG_BUILD_DEPENDS:=golang/host
PKG_BUILD_PARALLEL:=1
PKG_BUILD_FLAGS:=no-mips16

GO_PKG:=github.com/gangz1o/clash4docker
GO_PKG_BUILD_PKG:=github.com/gangz1o/clash4docker/cmd/glashd
GO_PKG_LDFLAGS_X:=main.version=$(PKG_VERSION)

include $(INCLUDE_DIR)/package.mk
include $(TOPDIR)/feeds/packages/lang/golang/golang-package.mk

define Package/glash
  SECTION:=net
  CATEGORY:=Network
  SUBMENU:=Web Servers/Proxies
  TITLE:=glash - All-in-One Mihomo Control Plane & Transparent Gateway
  URL:=https://github.com/gangz1o/clash4docker
  DEPENDS:=$(GO_ARCH_DEPENDS) +ca-bundle +curl +firewall4 +ip-full +kmod-tun +kmod-nft-tproxy
endef

define Package/glash/description
  glash is a pure-Go Mihomo (Clash.Meta) control plane with an embedded Web UI,
  declarative config compiler, latency + IP risk auto-switch, multi-profile merge,
  and OpenWrt fw4 (TUN / TProxy) + dnsmasq transparent gateway integration.
endef

define Package/glash/conffiles
/etc/config/glash
endef

define Package/glash/install
	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) $(GO_PKG_BUILD_BIN_DIR)/glashd $(1)/usr/bin/glashd

	$(INSTALL_DIR) $(1)/etc/config
	$(INSTALL_CONF) ./files/etc/config/glash $(1)/etc/config/glash

	$(INSTALL_DIR) $(1)/etc/init.d
	$(INSTALL_BIN) ./files/etc/init.d/glash $(1)/etc/init.d/glash

	$(INSTALL_DIR) $(1)/etc/hotplug.d/iface
	$(INSTALL_BIN) ./files/etc/hotplug.d/iface/99-glash $(1)/etc/hotplug.d/iface/99-glash

	$(INSTALL_DIR) $(1)/usr/share/glash/geodata
	$(INSTALL_BIN) ./files/usr/share/glash/common.sh $(1)/usr/share/glash/common.sh
	$(INSTALL_BIN) ./files/usr/share/glash/firewall.sh $(1)/usr/share/glash/firewall.sh
	$(INSTALL_BIN) ./files/usr/share/glash/dnsmasq.sh $(1)/usr/share/glash/dnsmasq.sh
	$(INSTALL_BIN) ./files/usr/share/glash/lifecycle.sh $(1)/usr/share/glash/lifecycle.sh
	$(INSTALL_BIN) ./files/usr/share/glash/core.sh $(1)/usr/share/glash/core.sh
	$(INSTALL_BIN) ./files/usr/share/glash/status.sh $(1)/usr/share/glash/status.sh
endef

define Package/glash/postinst
#!/bin/sh
[ -n "$${IPKG_INSTROOT:-}" ] && exit 0
mkdir -p /etc/glash/hooks.d /usr/share/glash/geodata /usr/libexec/glash
/etc/init.d/glash enable >/dev/null 2>&1 || true
/etc/init.d/glash restart >/dev/null 2>&1 || true
exit 0
endef

define Package/glash/prerm
#!/bin/sh
[ -n "$${IPKG_INSTROOT:-}" ] && exit 0
/etc/init.d/glash stop >/dev/null 2>&1 || true
/etc/init.d/glash disable >/dev/null 2>&1 || true
/usr/share/glash/lifecycle.sh down >/dev/null 2>&1 || true
exit 0
endef

define Package/glash/postrm
#!/bin/sh
[ -n "$${IPKG_INSTROOT:-}" ] && exit 0
# Skip cleanup during opkg upgrade (opkg passes "upgrade"; apk post-deinstall only runs on apk del).
case "$${1:-}" in
	upgrade|failed-upgrade|abort-install|abort-upgrade|disappear)
		exit 0
		;;
esac
cfg_dir="$$(uci -q get glash.main.config_dir 2>/dev/null || true)"
[ -n "$$cfg_dir" ] || cfg_dir="/etc/glash"
cfg_dir="$$(printf '%s' "$$cfg_dir" | tr -cd 'a-zA-Z0-9_./-' | sed 's://*:/:g')"
while [ "$${cfg_dir%/}" != "$$cfg_dir" ]; do cfg_dir="$${cfg_dir%/}"; done
case "$$cfg_dir" in
	""|/|/etc|/usr|/var|/tmp|/root|/overlay|*..*) cfg_dir="" ;;
	/*) ;;
	*) cfg_dir="" ;;
esac
if [ -n "$$cfg_dir" ] && [ -d "$$cfg_dir" ]; then
	rm -rf "$$cfg_dir/glash/bin" "$$cfg_dir/ruleset" "$$cfg_dir/cache.db" 2>/dev/null || true
	for gf in geoip.metadb geoip.dat GeoIP.dat geosite.dat GeoSite.dat country.mmdb Country.mmdb ASN.mmdb Model.bin; do
		rm -f "$$cfg_dir/$$gf" 2>/dev/null || true
	done
fi
rm -rf /usr/share/glash/geodata /var/run/glash-core-dl.lock /tmp/glash-openwrt.log /var/run/glash-mihomo.pid /var/run/glash-fw.state /var/run/glash-dnsmasq.state 2>/dev/null || true
rmdir /usr/share/glash /usr/libexec/glash 2>/dev/null || true
exit 0
endef

$(eval $(call GoBinPackage,glash))
$(eval $(call BuildPackage,glash))
