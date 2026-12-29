/// <reference path="../../types/glash-plugin.d.ts" />

/**
 * 编译期钩子：每次订阅更新、配置编译或点击「试运行校验」时调用。
 * 注意：onCompile 处于严格离线沙箱（无网络/文件权限），必须同步返回修改后的 config 对象。
 */
function onCompile(config, ctx) {
  var s = ctx.settings || {};
  var target = String(s.targetGroup || 'DIRECT').trim() || 'DIRECT';
  var domains = Array.isArray(s.domains) ? s.domains : [];

  var rules = [];
  for (var i = 0; i < domains.length; i++) {
    var dom = String(domains[i] || '').trim().replace(/^\.+/, '');
    if (dom) {
      rules.push('DOMAIN-SUFFIX,' + dom + ',' + target);
    }
  }

  if (rules.length > 0) {
    // 自动去重并前置插入到 config.rules 顶部
    ctx.helpers.prependRules(config, rules);
  }

  if (s.enableUDP && Array.isArray(config.proxies)) {
    for (var j = 0; j < config.proxies.length; j++) {
      if (config.proxies[j]) config.proxies[j].udp = true;
    }
  }

  ctx.log('[' + (ctx.profileName || 'profile') + '] 注入 ' + rules.length + ' 条自定义分流规则 -> ' + target);
  return config;
}
