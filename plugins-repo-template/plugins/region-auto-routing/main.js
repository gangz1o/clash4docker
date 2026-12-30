const REGION_RULES = [
  { name: '🇭🇰 香港', regex: /🇭🇰|香港|港|HK|Hong\s?Kong/i },
  { name: '🇹🇼 台湾', regex: /🇹🇼|台湾|台|新北|彰化|TW|Taiwan/i },
  { name: '🇯🇵 日本', regex: /🇯🇵|日本|东京|大阪|埼玉|JP|Japan/i },
  { name: '🇸🇬 新加坡', regex: /🇸🇬|新加坡|狮城|坡|SG|Singapore/i },
  { name: '🇰🇷 韩国', regex: /🇰🇷|韩国|首尔|韩|KR|Korea/i },
  { name: '🇺🇸 美国', regex: /🇺🇸|美国|美|洛杉矶|硅谷|西雅图|圣何塞|芝加哥|达拉斯|凤凰城|US|United\s?States/i },
  { name: '🇬🇧 英国', regex: /🇬🇧|英国|伦敦|英|UK|Britain/i },
  { name: '🇩🇪 德国', regex: /🇩🇪|德国|法兰克福|德|DE|Germany/i },
  { name: '🇫🇷 法国', regex: /🇫🇷|法国|巴黎|FR|France/i },
  { name: '🇳🇱 荷兰', regex: /🇳🇱|荷兰|阿姆斯特丹|NL|Netherlands/i },
  { name: '🇮🇳 印度', regex: /🇮🇳|印度|孟买|IN|India/i },
  { name: '🇹🇷 土耳其', regex: /🇹🇷|土耳其|TR|Turkey/i },
];

function extractRuleTarget(rule) {
  var parts = String(rule || '').split(',');
  if (parts.length < 2) return '';
  var last = parts[parts.length - 1].trim();
  if (last.toLowerCase() === 'no-resolve' && parts.length >= 3) {
    return parts[parts.length - 2].trim();
  }
  return last;
}

function onCompile(config, ctx) {
  const s = ctx.settings || {};
  const rawProxies = Array.isArray(config.proxies) ? config.proxies : [];
  let excludeRe = null;
  if (s.excludePattern) {
    try {
      excludeRe = new RegExp(String(s.excludePattern), 'i');
    } catch (e) {
      ctx.warn('排除正则无效，已跳过过滤:', e.message);
    }
  }

  const proxies = rawProxies.filter(function (p) {
    return p && p.name && (!excludeRe || !excludeRe.test(p.name));
  });
  if (proxies.length === 0) {
    ctx.warn('未检测到可用内联节点，保留原始策略组与规则');
    return config;
  }

  if (s.enableUDP !== false) {
    for (var i = 0; i < proxies.length; i++) proxies[i].udp = true;
  }
  config.proxies = proxies;

  const testUrl = String(s.testUrl || 'https://www.gstatic.com/generate_204');
  const interval = Number(s.interval) || 300;
  const allNames = proxies.map(function (p) { return p.name; });
  const regionGroups = [];
  const matched = {};

  for (var r = 0; r < REGION_RULES.length; r++) {
    var rule = REGION_RULES[r];
    var names = proxies.filter(function (p) { return rule.regex.test(p.name); }).map(function (p) { return p.name; });
    if (names.length === 0) continue;
    for (var k = 0; k < names.length; k++) matched[names[k]] = true;
    regionGroups.push({
      name: rule.name,
      type: 'url-test',
      url: testUrl,
      interval: interval,
      tolerance: 50,
      proxies: names,
    });
  }

  const others = allNames.filter(function (n) { return !matched[n]; });
  if (others.length > 0) {
    regionGroups.push({ name: '🌐 其他地区', type: 'select', proxies: others });
  }

  const regionNames = regionGroups.map(function (g) { return g.name; });
  const aiFiltered = s.aiExcludeHK !== false
    ? regionNames.filter(function (n) { return n.indexOf('香港') === -1; })
    : regionNames;
  const aiChoices = (aiFiltered.length > 0 ? aiFiltered : regionNames).concat(['🚀 节点选择']);

  // Preserve safe adblock / reject / whitelist rules injected by prior compile plugins (e.g. adguard-adblock)
  // so plugin compilation order never silently discards ad-blocking rules.
  var existingRules = Array.isArray(config.rules) ? config.rules : [];
  var preservedLeading = [];
  var preservedSeen = {};
  for (var er = 0; er < existingRules.length; er++) {
    var line = String(existingRules[er] || '').trim();
    if (!line || preservedSeen[line]) continue;
    var upper = line.toUpperCase();
    var target = extractRuleTarget(line);
    var isAdblockRule = upper.indexOf('RULE-SET,GLASH_ADGUARD_') === 0;
    var isRejectRule = target === 'REJECT' || target === 'REJECT-DROP' || target === 'PASS';
    if (isAdblockRule || isRejectRule) {
      preservedLeading.push(line);
      preservedSeen[line] = true;
    }
  }

  config['proxy-groups'] = [
    { name: '🚀 节点选择', type: 'select', proxies: ['♻️ 自动选择'].concat(regionNames, ['DIRECT']) },
    { name: '♻️ 自动选择', type: 'url-test', url: testUrl, interval: interval, tolerance: 50, proxies: allNames },
    { name: '🤖 AI 服务', type: 'select', proxies: aiChoices },
    { name: '🎬 流媒体', type: 'select', proxies: ['🚀 节点选择'].concat(regionNames, ['DIRECT']) },
    { name: '💬 Telegram', type: 'select', proxies: ['🚀 节点选择'].concat(regionNames) },
  ].concat(regionGroups);

  var baseRules = [
    'IP-CIDR,127.0.0.0/8,DIRECT,no-resolve',
    'IP-CIDR,10.0.0.0/8,DIRECT,no-resolve',
    'IP-CIDR,172.16.0.0/12,DIRECT,no-resolve',
    'IP-CIDR,192.168.0.0/16,DIRECT,no-resolve',
    'GEOIP,LAN,DIRECT,no-resolve',
    'GEOSITE,openai,🤖 AI 服务',
    'GEOSITE,anthropic,🤖 AI 服务',
    'GEOSITE,google-gemini,🤖 AI 服务',
    'GEOSITE,netflix,🎬 流媒体',
    'GEOSITE,youtube,🎬 流媒体',
    'GEOSITE,disney,🎬 流媒体',
    'GEOSITE,spotify,🎬 流媒体',
    'GEOSITE,telegram,💬 Telegram',
    'GEOIP,telegram,💬 Telegram,no-resolve',
    'GEOSITE,cn,DIRECT',
    'GEOIP,CN,DIRECT,no-resolve',
    'MATCH,🚀 节点选择',
  ];

  config.rules = preservedLeading.concat(baseRules);

  ctx.log(
    '[' + (ctx.profileName || 'profile') + '] 整理 ' + proxies.length + ' 个节点，生成 ' +
      regionGroups.length + ' 个地区分组' +
      (preservedLeading.length > 0 ? '（保留 ' + preservedLeading.length + ' 条前置拦截规则）' : '')
  );
  return config;
}
