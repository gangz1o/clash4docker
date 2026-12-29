'use strict';
'require view';
'require rpc';
'require poll';
'require ui';

var callLogs = rpc.declare({
	object: 'luci.glash',
	method: 'logs',
	expect: {}
});

var callAction = rpc.declare({
	object: 'luci.glash',
	method: 'action',
	params: [ 'op' ],
	expect: {}
});

return view.extend({
	load: function() {
		return callLogs();
	},

	render: function(initial) {
		var data = initial || {};
		var owPre = E('textarea', {
			readonly: 'readonly',
			wrap: 'off',
			rows: 16,
			style: 'width:100%;font-family:monospace;font-size:12px;line-height:1.45;padding:8px;box-sizing:border-box;'
		}, data.openwrt || _('暂无 OpenWrt 集成日志'));

		var sysPre = E('textarea', {
			readonly: 'readonly',
			wrap: 'off',
			rows: 16,
			style: 'width:100%;font-family:monospace;font-size:12px;line-height:1.45;padding:8px;box-sizing:border-box;'
		}, data.syslog || _('暂无系统守护日志'));

		var updateLogs = function() {
			return callLogs().then(function(next) {
				if (!next) return;
				owPre.value = next.openwrt || _('暂无 OpenWrt 集成日志');
				owPre.scrollTop = owPre.scrollHeight;
				sysPre.value = next.syslog || _('暂无系统守护日志');
				sysPre.scrollTop = sysPre.scrollHeight;
			}).catch(function() {});
		};

		poll.add(updateLogs, 5);

		return E('div', { 'class': 'cbi-map' }, [
			E('h2', {}, _('Glash 运行日志')),
			E('div', { 'class': 'cbi-map-descr' },
				_('展示 OpenWrt 插件生命周期（fw4 透明代理、dnsmasq 联动、内核下载）与系统守护日志；Mihomo 实时连接与规则日志请在 glash 原生控制台中查看。')),
			E('div', { style: 'display:flex;gap:8px;margin-bottom:12px;' }, [
				E('button', {
					'class': 'btn cbi-button cbi-button-action',
					click: ui.createHandlerFn(this, updateLogs)
				}, _('立即刷新')),
				E('button', {
					'class': 'btn cbi-button cbi-button-reset',
					click: ui.createHandlerFn(this, function() {
						return callAction('clear_logs').then(function() {
							return updateLogs();
						});
					})
				}, _('清空集成日志'))
			]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('OpenWrt 集成日志 (/tmp/glash-openwrt.log)')),
				owPre
			]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('系统守护日志 (logread -e glash)')),
				sysPre
			])
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
