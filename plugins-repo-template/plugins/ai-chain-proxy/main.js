function onCompile(config, ctx) {
  var s = ctx.settings || {};
  var groupName = String(s.aiGroupName || '🤖 AI 专属').trim();
  var landingNode = String(s.landingNode || '').trim();
  var dialerGroup = String(s.dialerGroup || '').trim();
  var proxies = Array.isArray(config.proxies) ? config.proxies : [];
  var groups = Array.isArray(config['proxy-groups']) ? config['proxy-groups'] : [];

  var candidateProxies = [];
  if (landingNode) {
    var found = false;
    for (var i = 0; i < proxies.length; i++) {
      if (proxies[i] && proxies[i].name === landingNode) {
        found = true;
        if (dialerGroup) {
          proxies[i]['dialer-proxy'] = dialerGroup;
          ctx.log('已为落地节点 [' + landingNode + '] 绑定前置中转组 [' + dialerGroup + ']');
        }
        break;
      }
    }
    if (found) {
      candidateProxies.push(landingNode);
    } else {
      ctx.warn('未在当前订阅中找到落地节点:', landingNode);
    }
  }

  for (var g = 0; g < groups.length; g++) {
    if (groups[g] && groups[g].name && groups[g].name !== groupName) {
      if (groups[g].name.indexOf('香港') === -1) {
        candidateProxies.push(groups[g].name);
      }
    }
  }
  if (candidateProxies.length === 0) {
    for (var p = 0; p < proxies.length; p++) {
      if (proxies[p] && proxies[p].name) candidateProxies.push(proxies[p].name);
    }
  }
  if (candidateProxies.length === 0) candidateProxies.push('DIRECT');

  ctx.helpers.upsertProxyGroup(
    config,
    { name: groupName, type: 'select', proxies: candidateProxies },
    'top'
  );

  var rules = [
    'GEOSITE,openai,' + groupName,
    'GEOSITE,anthropic,' + groupName,
    'GEOSITE,google-gemini,' + groupName,
  ];
  var extras = Array.isArray(s.extraDomains) ? s.extraDomains : [];
  for (var e = 0; e < extras.length; e++) {
    var dom = String(extras[e] || '').trim();
    if (dom) rules.push('DOMAIN-SUFFIX,' + dom + ',' + groupName);
  }
  ctx.helpers.prependRules(config, rules);
  ctx.log('已注入 AI 专属策略组 [' + groupName + '] 与 ' + rules.length + ' 条优先规则');
  return config;
}
