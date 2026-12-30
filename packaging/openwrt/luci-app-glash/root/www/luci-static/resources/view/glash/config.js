'use strict';
'require view';
'require form';

return view.extend({
	render: function() {
		var m, s, o;

		m = new form.Map('glash', _('Glash OpenWrt 集成设置'),
			_('此处仅管理 OpenWrt 系统级参数（透明代理模式、fw4 规则、dnsmasq 转发与内存限制）；订阅源、规则覆写、智能选路与分流请在「控制台与状态」中的 glash 原生面板内配置。'));

		/* ==================== 基础与内核 ==================== */
		s = m.section(form.NamedSection, 'main', 'glash', _('基础与运行环境'));
		s.anonymous = false;
		s.addremove = false;

		s.tab('general', _('基础设置'));
		s.tab('memory', _('内存与软路由防 OOM'));

		o = s.taboption('general', form.Flag, 'enabled', _('启用 glash 服务'));
		o.default = '1';
		o.rmempty = false;

		o = s.taboption('general', form.Value, 'listen_port', _('Web 控制台监听端口'));
		o.datatype = 'port';
		o.default = '9090';
		o.rmempty = false;

		o = s.taboption('general', form.Flag, 'allow_luci_iframe', _('允许在 LuCI 页面内嵌控制台'),
			_('开启后自动为 glashd 注入同主机 CSP frame-ancestors 策略，允许 LuCI 跨端口内嵌显示。'));
		o.default = '1';
		o.rmempty = false;

		o = s.taboption('general', form.Value, 'config_dir', _('持久化配置目录'),
			_('存放编译后的 config.yaml、订阅源、覆写规则、设备统计与内核缓存。'));
		o.default = '/etc/glash';
		o.rmempty = false;

		o = s.taboption('general', form.ListValue, 'core_variant', _('Mihomo 内核变体'));
		o.value('official', _('官方 MetaCubeX/mihomo（稳定推荐）'));
		o.value('smart', _('vernesong/mihomo Smart（支持 LightGBM 权重选路）'));
		o.default = 'official';

		o = s.taboption('general', form.Flag, 'auto_download_core', _('缺少内核时启动自动下载'),
			_('首次安装尚未下载 Mihomo 内核时，在后台自动拉取对应架构二进制与 GeoData。'));
		o.default = '1';
		o.rmempty = false;

		o = s.taboption('general', form.Value, 'github_mirror', _('GitHub 加速镜像前缀（可选）'),
			_('国内无代理冷启动下载内核或 GeoData 时可填写，例如：https://ghfast.top'));
		o.placeholder = 'https://ghfast.top';

		o = s.taboption('general', form.Value, 'start_timeout', _('内核启动探活超时'),
			_('低功耗 ARM 路由器加载大规则集或 Smart 模型时可适当调大（如 45s / 60s）。'));
		o.default = '30s';

		/* Memory tab */
		o = s.taboption('memory', form.Flag, 'low_memory', _('低内存优化模式 (GLASH_LOW_MEMORY)'),
			_('推荐在 256MiB–512MiB 内存路由器上开启，自动收紧 Go GC 并避免重载双峰 OOM。'));
		o.default = '1';
		o.rmempty = false;

		o = s.taboption('memory', form.Flag, 'geodata_lite', _('精简 GeoData 模式 (仅下载 geoip.metadb)'),
			_('开启后仅下载 geoip.metadb，节省约 25MB 闪存与内存占用；如需完整 geosite.dat / ASN.mmdb 可关闭。'));
		o.default = '1';
		o.rmempty = false;

		o = s.taboption('memory', form.Value, 'glash_mem_limit', _('glashd 内存软上限 (GOMEMLIMIT)'),
			_('留空将由 memguard 根据路由器物理内存自动分层计算。'));
		o.placeholder = _('自动');
		o.rmempty = true;

		o = s.taboption('memory', form.Value, 'mihomo_mem_limit', _('Mihomo 内存软上限 (GOMEMLIMIT)'),
			_('留空自动按内存分层；手动覆盖示例：256MB 设备 96MiB–128MiB，512MB+ 设备 256MiB。'));
		o.placeholder = _('自动');
		o.rmempty = true;

		o = s.taboption('memory', form.Value, 'mihomo_gogc', _('Mihomo GC 触发阈值 (GOGC)'),
			_('留空自动调整；手动覆盖建议 30–60（越低内存越紧）。'));
		o.datatype = 'range(10,200)';
		o.placeholder = _('自动');
		o.rmempty = true;

		/* ==================== 透明代理与 DNS (fw4) ==================== */
		s = m.section(form.NamedSection, 'proxy', 'proxy', _('OpenWrt fw4 透明代理与 DNS 联动'));
		s.anonymous = false;
		s.addremove = false;

		s.tab('transparent', _('透明代理模式'));
		s.tab('dns', _('DNS 与 dnsmasq 联动'));
		s.tab('bypass', _('绕过网段与设备'));

		o = s.taboption('transparent', form.ListValue, 'mode', _('透明代理模式'),
			_('建议先保持「关闭」完成订阅向导，再切换为 TUN 或 TProxy。仅当 Mihomo 实际运行就绪后才会激活 fw4 规则，停止或崩溃自动撤回不导致断网。'));
		o.value('off', _('关闭（仅提供 HTTP/SOCKS5/Mixed 代理端口与 PAC）'));
		o.value('tun', _('TUN 模式（推荐 · fw4 自动放行 TUN 网卡 + Mihomo TUN）'));
		o.value('tproxy', _('TProxy 模式（fw4 nftables TCP+UDP 透明劫持 + 策略路由）'));
		o.default = 'off';

		o = s.taboption('transparent', form.Value, 'tun_device', _('TUN 虚拟网卡名'));
		o.default = 'glash0';
		o.depends('mode', 'tun');

		o = s.taboption('transparent', form.Value, 'tproxy_port', _('TProxy 监听端口'));
		o.datatype = 'port';
		o.default = '7894';
		o.depends('mode', 'tproxy');

		o = s.taboption('transparent', form.Value, 'routing_mark', _('Mihomo 出站防回环标记 (routing-mark)'),
			_('自动注入到 Mihomo 配置并在 nftables 中放行，必须与下方策略路由标记不同。'));
		o.datatype = 'range(1,65535)';
		o.default = '255';
		o.depends('mode', 'tproxy');

		o = s.taboption('transparent', form.Value, 'fw_mark', _('TProxy 策略路由标记 (fwmark)'));
		o.datatype = 'range(1,65535)';
		o.default = '128';
		o.depends('mode', 'tproxy');

		o = s.taboption('transparent', form.Value, 'route_table', _('策略路由表 ID'));
		o.datatype = 'range(1,252)';
		o.default = '100';
		o.depends('mode', 'tproxy');

		o = s.taboption('transparent', form.Flag, 'proxy_router', _('代理路由器本机出站流量'),
			_('通过 nftables output 链透明代理路由器自身发起的流量（已自动绕过 Mihomo 出站标记防回环）。'));
		o.default = '1';
		o.rmempty = false;
		o.depends('mode', 'tproxy');

		o = s.taboption('transparent', form.Flag, 'ipv6_proxy', _('启用 IPv6 透明代理'),
			_('仅在局域网与机场节点均支持 IPv6 时开启。'));
		o.default = '0';
		o.rmempty = false;
		o.depends({ mode: 'tun' });
		o.depends({ mode: 'tproxy' });

		o = s.taboption('transparent', form.Flag, 'bypass_quic', _('绕过 QUIC（UDP 80/443）'),
			_('强制浏览器回退 HTTPS/TCP 走代理，可改善部分节点的 YouTube / 流媒体稳定性并降低路由器 CPU 占用。'));
		o.default = '0';
		o.rmempty = false;
		o.depends('mode', 'tproxy');

		/* DNS tab */
		o = s.taboption('dns', form.ListValue, 'dns_mode', _('DNS 接管方式'),
			_('推荐选择「dnsmasq 上游转发」：通过内存 tmpfs drop-in 配置将 dnsmasq 上游指向 Mihomo，保留局域网 .lan 与 DHCP 主机名解析，停服或断电自动恢复。'));
		o.value('none', _('不接管（手动配置或依赖 TUN 内置 dns-hijack）'));
		o.value('dnsmasq', _('dnsmasq 上游转发至 Mihomo（推荐）'));
		o.value('hijack', _('不改 dnsmasq，仅通过 fw4 劫持外部 53 端口到 Mihomo'));
		o.default = 'none';

		o = s.taboption('dns', form.Value, 'dns_port', _('Mihomo DNS 监听端口'),
			_('开启 DNS 接管后，glash 会自动确保 Mihomo DNS 启用并监听此端口（避免与 dnsmasq 53 端口冲突）。'));
		o.datatype = 'port';
		o.default = '1053';
		o.depends({ dns_mode: 'dnsmasq' });
		o.depends({ dns_mode: 'hijack' });

		o = s.taboption('dns', form.Flag, 'dns_hijack', _('劫持局域网强制 53 端口 DNS'),
			_('防止 Apple TV / 智能家居等设备硬编码 8.8.8.8:53 绕过路由器 DNS。'));
		o.default = '1';
		o.rmempty = false;
		o.depends({ dns_mode: 'dnsmasq' });
		o.depends({ dns_mode: 'hijack' });

		/* Bypass tab */
		o = s.taboption('bypass', form.DynamicList, 'bypass_ipv4', _('绕过目标 IPv4 网段 (CIDR)'),
			_('TProxy 模式下直接放行不进 Mihomo 的目标网段。切勿将 Fake-IP 网段 (198.18.0.0/16) 加入此处。'));
		o.datatype = 'ip4addr';

		o = s.taboption('bypass', form.DynamicList, 'bypass_ipv6', _('绕过目标 IPv6 网段 (CIDR)'));
		o.datatype = 'ip6addr';

		o = s.taboption('bypass', form.DynamicList, 'bypass_src_ipv4', _('绕过局域网源设备 IPv4'),
			_('填入后这些设备的流量在 fw4 层完全绕过透明代理与 DNS 劫持（例如 PT 下载机，支持单 IP 或 CIDR）。'));
		o.datatype = 'ip4addr';

		o = s.taboption('bypass', form.DynamicList, 'bypass_src_ipv6', _('绕过局域网源设备 IPv6'));
		o.datatype = 'ip6addr';

		o = s.taboption('bypass', form.DynamicList, 'bypass_ifaces', _('额外绕过入站网卡名'),
			_('WAN / WAN6 接口已自动识别并排除，此处可额外填入 docker0、tailscale0、wg0 等接口。'));

		return m.render();
	}
});
