'use strict';
'require view';
'require dom';
'require rpc';
'require poll';
'require ui';

var callStatus = rpc.declare({
	object: 'luci.glash',
	method: 'status',
	expect: {}
});

var callAction = rpc.declare({
	object: 'luci.glash',
	method: 'action',
	params: [ 'op' ],
	expect: {}
});

var callDownloadCore = rpc.declare({
	object: 'luci.glash',
	method: 'download_core',
	params: [ 'variant', 'mirror' ],
	expect: {}
});

function formatMemMB(kb) {
	if (!kb || kb <= 0) return '-';
	return (kb / 1024).toFixed(1) + ' MiB';
}

function buildPanelUrl(port) {
	var host = window.location.hostname || '192.168.1.1';
	if (host.indexOf(':') !== -1 && host.charAt(0) !== '[') {
		host = '[' + host + ']';
	}
	return 'http://' + host + ':' + (port || 9090) + '/';
}

function makeBadge(text, ok) {
	var bg = ok ? '#e6f4ea' : '#f1f3f4';
	var fg = ok ? '#137333' : '#5f6368';
	if (ok === 'warn') {
		bg = '#fef7e0';
		fg = '#b06000';
	} else if (ok === 'err') {
		bg = '#fce8e6';
		fg = '#c5221f';
	}
	return E('span', {
		style: 'display:inline-block;padding:2px 8px;border-radius:999px;font-size:12px;font-weight:600;background:' + bg + ';color:' + fg + ';margin-right:6px;'
	}, text);
}

function proxyModeLabel(mode) {
	if (mode === 'tun') return 'TUN 透明网关';
	if (mode === 'tproxy') return 'TProxy 透明代理';
	return '仅代理端口';
}

function dnsModeLabel(mode) {
	if (mode === 'dnsmasq') return 'dnsmasq 上游转发';
	if (mode === 'hijack') return '仅劫持外部 53';
	return '未接管';
}

return view.extend({
	load: function() {
		return callStatus();
	},

	renderStatusBody: function(st) {
		var rows = [
			[
				_('glash 控制面'),
				E('div', {}, [
					makeBadge(st.glashd_running ? _('运行中') : _('已停止'), !!st.glashd_running),
					st.glashd_version ? E('span', { style: 'margin-right:10px;opacity:0.85;' }, st.glashd_version) : '',
					st.glashd_running ? E('span', { style: 'opacity:0.7;font-size:12px;' }, 'PID ' + (st.glashd_pid || '-') + ' · RAM ' + formatMemMB(st.glashd_rss_kb)) : ''
				])
			],
			[
				_('Mihomo 代理内核'),
				E('div', {}, [
					st.mihomo_running
						? makeBadge(_('运行中'), true)
						: (st.mihomo_installed
							? makeBadge(st.app_mode === 'setup' ? _('待初始化配置') : _('未运行'), 'warn')
							: makeBadge(_('尚未下载内核'), 'err')),
					st.mihomo_version ? E('span', { style: 'margin-right:10px;opacity:0.85;' }, st.mihomo_version) : '',
					st.mihomo_running ? E('span', { style: 'opacity:0.7;font-size:12px;' }, 'PID ' + (st.mihomo_pid || '-') + ' · RAM ' + formatMemMB(st.mihomo_rss_kb)) : '',
					st.core_downloading ? makeBadge(_('后台下载内核中...'), 'warn') : ''
				])
			],
			[
				_('OpenWrt 网络接管'),
				E('div', {}, [
					makeBadge(proxyModeLabel(st.proxy_mode), st.proxy_mode !== 'off' ? (st.fw_active ? true : 'warn') : false),
					makeBadge('DNS: ' + dnsModeLabel(st.dns_mode), st.dns_mode === 'dnsmasq' ? (st.dnsmasq_active ? true : 'warn') : false),
					makeBadge(st.tun_present ? '/dev/net/tun 就绪' : '缺少 kmod-tun', st.tun_present ? true : 'warn'),
					makeBadge(st.nft_present ? 'fw4 nftables 就绪' : '缺少 nft', st.nft_present ? true : 'err'),
					st.proxy_mode === 'tproxy' ? makeBadge(st.tproxy_mod ? 'TProxy 模块已加载' : '待加载 TProxy 模块', st.tproxy_mod ? true : 'warn') : '',
					makeBadge(st.geodata_ready ? 'GeoData 就绪' : 'GeoData 未就绪', st.geodata_ready ? true : 'warn')
				])
			]
		];

		var table = E('table', { 'class': 'table' });
		for (var i = 0; i < rows.length; i++) {
			table.appendChild(E('tr', { 'class': 'tr' }, [
				E('td', { 'class': 'td left', style: 'width:22%;font-weight:600;' }, rows[i][0]),
				E('td', { 'class': 'td left' }, rows[i][1])
			]));
		}
		return table;
	},

	renderAlerts: function(st) {
		var box = E('div', {});
		if (!st.mihomo_installed) {
			box.appendChild(E('div', { 'class': 'alert-message warning', style: 'margin-bottom:10px;' }, [
				E('strong', {}, _('尚未检测到 Mihomo 内核：')),
				_('请点击下方「下载/更新内核与 GeoData」按钮，或在「OpenWrt 集成设置」中配置 GitHub 加速镜像后自动拉取。')
			]));
		}
		if (st.flow_offloading && st.proxy_mode && st.proxy_mode !== 'off') {
			box.appendChild(E('div', { 'class': 'alert-message warning', style: 'margin-bottom:10px;' }, [
				E('strong', {}, _('检测到防火墙已开启 Flow Offloading（软件/硬件流量分载）：')),
				_('在 TUN / TProxy 透明代理模式下可能导致部分局域网流量绕过代理规则。如遇到分流异常，请前往「网络 → 防火墙」关闭流量分载。')
			]));
		}
		if (st.proxy_mode !== 'off' && !st.mihomo_running) {
			box.appendChild(E('div', { 'class': 'alert-message info', style: 'margin-bottom:10px;' }, [
				E('strong', {}, _('断网保护已生效：')),
				_('当前 Mihomo 尚未启动运行，OpenWrt 透明代理与 dnsmasq 转发处于安全旁路状态；在下方 glash 控制台中完成订阅初始化并拉起内核后将自动接管。')
			]));
		}
		return box;
	},

	render: function(initialStatus) {
		var self = this;
		var st = initialStatus || {};
		var panelUrl = buildPanelUrl(st.listen_port);
		var isHttpsLuci = window.location.protocol === 'https:';

		var statusContainer = E('div', { id: 'glash-status-box' }, this.renderStatusBody(st));
		var alertsContainer = E('div', { id: 'glash-alerts-box' }, this.renderAlerts(st));
		var iframeEl = null;

		var runOp = function(op, label) {
			return callAction(op).then(function(res) {
				ui.addNotification(null, E('p', {}, (res && res.message) ? res.message : label), 'info');
				setTimeout(function() {
					callStatus().then(function(next) {
						dom.content(statusContainer, self.renderStatusBody(next));
						dom.content(alertsContainer, self.renderAlerts(next));
						syncEmbed(next);
					});
				}, 1500);
			}).catch(function(err) {
				ui.addNotification(null, E('p', {}, _('操作失败: ') + err.message), 'error');
			});
		};

		var toolbar = E('div', { style: 'display:flex;flex-wrap:wrap;gap:8px;margin:12px 0;' }, [
			E('a', {
				'class': 'btn cbi-button cbi-button-action',
				href: panelUrl,
				target: '_blank',
				rel: 'noopener noreferrer'
			}, _('在新标签页打开 glash 控制台 (:' + (st.listen_port || 9090) + ')')),
			E('button', {
				'class': 'btn cbi-button cbi-button-apply',
				click: ui.createHandlerFn(this, function() { return runOp('restart', _('正在重启 glash 服务')); })
			}, _('重启服务')),
			E('button', {
				'class': 'btn cbi-button cbi-button-positive',
				click: ui.createHandlerFn(this, function() { return runOp('start', _('正在启动 glash 服务')); })
			}, _('启动')),
			E('button', {
				'class': 'btn cbi-button cbi-button-reset',
				click: ui.createHandlerFn(this, function() { return runOp('stop', _('正在停止 glash 服务')); })
			}, _('停止')),
			E('button', {
				'class': 'btn cbi-button cbi-button-neutral',
				click: ui.createHandlerFn(this, function() {
					return callDownloadCore(st.core_variant || 'official', '').then(function(res) {
						ui.addNotification(null, E('p', {}, (res && res.message) ? res.message : _('已触发后台内核下载')), 'info');
					});
				})
			}, _('下载 / 更新内核与 GeoData'))
		]);

		var embedSection = E('div', { 'class': 'cbi-section', style: 'margin-top:16px;' });
		var embedBody = E('div', {});
		embedSection.appendChild(E('h3', {}, _('原生 glash Web 控制台')));
		embedSection.appendChild(embedBody);

		var renderedEmbedKey = '';
		var syncEmbed = function(cur) {
			var curUrl = buildPanelUrl(cur.listen_port);
			var modeKey = !cur.glashd_running
				? 'stopped'
				: (!cur.allow_luci_iframe
					? 'disabled:' + curUrl
					: (isHttpsLuci ? 'https:' + curUrl : 'iframe:' + curUrl));
			if (modeKey === renderedEmbedKey) {
				return;
			}
			renderedEmbedKey = modeKey;
			iframeEl = null;

			if (!cur.glashd_running) {
				dom.content(embedBody, E('div', { 'class': 'alert-message info' },
					_('glash 控制面当前未运行，请先点击上方「启动」或在「OpenWrt 集成设置」中启用服务。')));
			} else if (!cur.allow_luci_iframe) {
				dom.content(embedBody, E('div', { 'class': 'alert-message info' }, [
					_('已在设置中关闭 LuCI 内嵌显示，请点击上方按钮在新标签页打开：'),
					E('a', { href: curUrl, target: '_blank', rel: 'noopener noreferrer', style: 'margin-left:6px;font-weight:600;' }, curUrl)
				]));
			} else if (isHttpsLuci) {
				dom.content(embedBody, E('div', { 'class': 'alert-message warning' }, [
					_('当前 LuCI 正在通过 HTTPS 访问，浏览器安全策略会阻止 HTTPS 页面内嵌 HTTP (:' + (cur.listen_port || 9090) + ') 控制台。请直接点击：'),
					E('a', { href: curUrl, target: '_blank', rel: 'noopener noreferrer', style: 'margin-left:6px;font-weight:600;' }, curUrl)
				]));
			} else {
				var frameControls = E('div', { style: 'display:flex;justify-content:space-between;align-items:center;margin-bottom:8px;flex-wrap:wrap;gap:8px;' }, [
					E('span', { style: 'font-size:12px;opacity:0.75;' }, _('订阅导入、多机场融合、规则与覆写、延迟+IP 风控智能选路与设备分流均在此原生控制台内完成。')),
					E('div', { style: 'display:flex;gap:6px;' }, [
						E('button', {
							'class': 'btn cbi-button',
							click: function() {
								if (iframeEl) iframeEl.src = curUrl;
							}
						}, _('刷新面板')),
						E('button', {
							'class': 'btn cbi-button',
							click: function() {
								if (!iframeEl) return;
								iframeEl.style.height = (iframeEl.style.height === '92vh') ? '760px' : '92vh';
							}
						}, _('切换高度'))
					])
				]);
				iframeEl = E('iframe', {
					src: curUrl,
					style: 'width:100%;height:760px;border:1px solid #d0d7de;border-radius:8px;background:#ffffff;',
					loading: 'lazy'
				});
				dom.content(embedBody, [ frameControls, iframeEl ]);
			}
		};
		syncEmbed(st);

		poll.add(function() {
			return callStatus().then(function(next) {
				if (!next) return;
				st = next;
				dom.content(statusContainer, self.renderStatusBody(next));
				dom.content(alertsContainer, self.renderAlerts(next));
				syncEmbed(next);
			}).catch(function() {});
		}, 5);

		return E('div', { 'class': 'cbi-map' }, [
			E('h2', {}, _('Glash · Mihomo 代理控制中心')),
			E('div', { 'class': 'cbi-map-descr' },
				_('薄 LuCI 壳负责 OpenWrt 的 procd 守护、fw4（TUN / TProxy）透明代理与 dnsmasq 联动；完整业务配置由原生 glash Web 控制台提供。')),
			alertsContainer,
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('运行状态')),
				statusContainer,
				toolbar
			]),
			embedSection
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
