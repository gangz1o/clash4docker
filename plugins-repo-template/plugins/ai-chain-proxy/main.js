function isNonProxyUtilityGroup(name) {
  var n = String(name || '');
  return (
    n === '__glash_probe__' ||
    n.indexOf('广告') !== -1 ||
    n.indexOf('拦截') !== -1 ||
    n.indexOf('全球直连') !== -1 ||
    n.indexOf('国内直连') !== -1 ||
    /^DIRECT$/i.test(n) ||
    /^REJECT/i.test(n)
  );
}

function onCompile(config, ctx) {
  var s = ctx.settings || {};
  var groupName = String(s.aiGroupName || '🤖 AI 专属').trim() || '🤖 AI 专属';
  var landingNode = String(s.landingNode || '').trim();
  var dialerGroup = String(s.dialerGroup || '').trim();
  var proxies = Array.isArray(config.proxies) ? config.proxies : [];
  var groups = Array.isArray(config['proxy-groups']) ? config['proxy-groups'] : [];

  var validDialers = {};
  var groupByName = {};
  for (var gi = 0; gi < groups.length; gi++) {
    if (groups[gi] && groups[gi].name) {
      validDialers[groups[gi].name] = true;
      groupByName[groups[gi].name] = groups[gi];
    }
  }
  for (var pi = 0; pi < proxies.length; pi++) {
    if (proxies[pi] && proxies[pi].name) {
      validDialers[proxies[pi].name] = true;
    }
  }

  var candidateProxies = [];
  if (landingNode) {
    var found = false;
    for (var i = 0; i < proxies.length; i++) {
      if (proxies[i] && proxies[i].name === landingNode) {
        found = true;
        if (dialerGroup) {
          if (dialerGroup === landingNode) {
            ctx.warn('前置中转组不能与落地节点同名，已跳过 dialer-proxy 绑定');
          } else if (!validDialers[dialerGroup]) {
            ctx.warn('当前配置中未找到前置中转组 [' + dialerGroup + ']，已跳过 dialer-proxy 绑定以避免校验失败');
          } else {
            var dg = groupByName[dialerGroup];
            var onlySelf =
              dg &&
              Array.isArray(dg.proxies) &&
              dg.proxies.length === 1 &&
              dg.proxies[0] === landingNode &&
              !dg['include-all'] &&
              (!Array.isArray(dg.use) || dg.use.length === 0);
            if (onlySelf) {
              ctx.warn('前置中转组 [' + dialerGroup + '] 仅包含落地节点本身，已跳过以防止自环');
            } else {
              proxies[i]['dialer-proxy'] = dialerGroup;
              ctx.log('已为落地节点 [' + landingNode + '] 绑定前置中转组 [' + dialerGroup + ']');
            }
          }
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
      if (groups[g].name.indexOf('香港') === -1 && !isNonProxyUtilityGroup(groups[g].name)) {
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
