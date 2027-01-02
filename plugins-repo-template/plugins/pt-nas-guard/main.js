/// <reference path="../../types/glash-plugin.d.ts" />

var RULE_URLS = {
  ptMcx: 'https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/category-pt.mrs',
  ptBm7: 'https://raw.githubusercontent.com/blackmatrix7/ios_rule_script/master/rule/Clash/PrivateTracker/PrivateTracker.yaml',
  btApps: 'https://raw.githubusercontent.com/Loyalsoldier/clash-rules/release/applications.txt',
  mediaEmby: 'https://raw.githubusercontent.com/blackmatrix7/ios_rule_script/master/rule/Clash/Emby/Emby.yaml',
};

var BT_PROCESSES = [
  'qbittorrent',
  'qbittorrent-nox',
  'qbittorrent.exe',
  'transmission-daemon',
  'transmission-qt',
  'aria2c',
  'deluged',
  'BitComet.exe',
  'uTorrent.exe',
  'Motrix',
  'Motrix.exe',
];

var MEDIA_DOMAINS = [
  'themoviedb.org',
  'tmdb.org',
  'thetvdb.com',
  'fanart.tv',
  'opensubtitles.org',
  'subhd.tv',
  'omdbapi.com',
  'plex.tv',
  'plex.direct',
];

function applyMirror(url, mirror) {
  var m = String(mirror || '').trim().replace(/\/+$/, '');
  if (!m) return url;
  return m + '/' + url;
}

function cleanDomain(raw) {
  return String(raw || '')
    .trim()
    .toLowerCase()
    .replace(/^https?:\/\//i, '')
    .replace(/\/.*$/, '')
    .replace(/:\d+$/, '')
    .replace(/^\.+/, '');
}

function isValidIPv4(ip) {
  var parts = ip.split('.');
  if (parts.length !== 4) return false;
  for (var i = 0; i < 4; i++) {
    if (!/^\d+$/.test(parts[i])) return false;
    var n = Number(parts[i]);
    if (n < 0 || n > 255) return false;
  }
  return true;
}

function isValidIPv6(ip) {
  if (!ip || ip.indexOf(':') === -1) return false;
  if (!/^[0-9a-fA-F:]+$/.test(ip)) return false;
  var dbl = ip.split('::');
  if (dbl.length > 2) return false;
  var left = dbl[0] ? dbl[0].split(':') : [];
  var right = dbl.length === 2 && dbl[1] ? dbl[1].split(':') : [];
  if (dbl.length === 1 && left.length !== 8) return false;
  if (dbl.length === 2 && left.length + right.length >= 8) return false;
  var all = left.concat(right);
  for (var i = 0; i < all.length; i++) {
    if (!/^[0-9a-fA-F]{1,4}$/.test(all[i])) return false;
  }
  return true;
}

function normalizeCIDR(raw) {
  var text = String(raw || '').trim();
  if (!text) return '';
  var slash = text.indexOf('/');
  var addr = slash >= 0 ? text.slice(0, slash).trim() : text;
  var maskStr = slash >= 0 ? text.slice(slash + 1).trim() : '';

  if (isValidIPv4(addr)) {
    if (slash < 0) return addr + '/32';
    if (!/^\d+$/.test(maskStr)) return '';
    var m4 = Number(maskStr);
    if (m4 < 0 || m4 > 32) return '';
    return addr + '/' + m4;
  }
  if (isValidIPv6(addr)) {
    if (slash < 0) return addr + '/128';
    if (!/^\d+$/.test(maskStr)) return '';
    var m6 = Number(maskStr);
    if (m6 < 0 || m6 > 128) return '';
    return addr + '/' + m6;
  }
  return '';
}

function normalizePortSpec(raw) {
  var text = String(raw || '').trim();
  if (!text) return '';
  if (/^\d+$/.test(text)) {
    var p = Number(text);
    return p >= 1 && p <= 65535 ? String(p) : '';
  }
  var m = text.match(/^(\d+)-(\d+)$/);
  if (m) {
    var a = Number(m[1]);
    var b = Number(m[2]);
    if (a >= 1 && b >= 1 && a <= 65535 && b <= 65535 && a <= b) {
      return a === b ? String(a) : a + '-' + b;
    }
  }
  return '';
}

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

function listProxyGroupNames(config) {
  var groups = Array.isArray(config['proxy-groups']) ? config['proxy-groups'] : [];
  var out = [];
  var seen = {};
  for (var i = 0; i < groups.length; i++) {
    var g = groups[i];
    if (!g || !g.name || seen[g.name] || isNonProxyUtilityGroup(g.name)) continue;
    seen[g.name] = true;
    out.push(g.name);
  }
  return out;
}

function resolveFallbackProxyGroup(config) {
  var names = listProxyGroupNames(config);
  return names.length > 0 ? names[0] : 'DIRECT';
}

function hasGroupName(config, name) {
  if (!name) return false;
  var groups = Array.isArray(config['proxy-groups']) ? config['proxy-groups'] : [];
  for (var i = 0; i < groups.length; i++) {
    if (groups[i] && groups[i].name === name) return true;
  }
  return false;
}

function onCompile(config, ctx) {
  var s = ctx.settings || {};
  var mirror = String(s.githubMirror || '').trim();
  var ptRuleMode = String(s.ptRuleMode || 'mrs');
  var directBtProcesses = s.directBtProcesses !== false;
  var enableMediaRouting = s.enableMediaRouting !== false;

  var rules = [];
  var providerCount = 0;

  // 1. 纯下载机局域网源 IP 直连（SRC-IP-CIDR 不加 no-resolve）
  var rawIps = Array.isArray(s.nasDirectIps) ? s.nasDirectIps : [];
  for (var i = 0; i < rawIps.length; i++) {
    var rawIp = String(rawIps[i] || '').trim();
    if (!rawIp) continue;
    var cidr = normalizeCIDR(rawIp);
    if (!cidr) {
      ctx.warn('跳过无效下载机 IP/CIDR: ' + rawIp);
      continue;
    }
    rules.push('SRC-IP-CIDR,' + cidr + ',DIRECT');
  }

  // 2. BT / PT 监听端口双向直连
  var rawPorts = Array.isArray(s.btPorts) ? s.btPorts : [];
  for (var p = 0; p < rawPorts.length; p++) {
    var rawPort = String(rawPorts[p] || '').trim();
    if (!rawPort) continue;
    var portSpec = normalizePortSpec(rawPort);
    if (!portSpec) {
      ctx.warn('跳过无效端口或端口范围: ' + rawPort);
      continue;
    }
    rules.push('SRC-PORT,' + portSpec + ',DIRECT');
    rules.push('DST-PORT,' + portSpec + ',DIRECT');
  }

  // 3. 常见下载进程直连 + Loyalsoldier applications 规则集
  if (directBtProcesses) {
    for (var bp = 0; bp < BT_PROCESSES.length; bp++) {
      rules.push('PROCESS-NAME,' + BT_PROCESSES[bp] + ',DIRECT');
    }
    ctx.helpers.upsertRuleProvider(config, 'glash_bt_apps', {
      type: 'http',
      behavior: 'classical',
      format: 'yaml',
      url: applyMirror(RULE_URLS.btApps, mirror),
      path: './ruleset/glash_bt_apps.yaml',
      interval: 86400,
    });
    providerCount++;
    rules.push('RULE-SET,glash_bt_apps,DIRECT');
  }

  // 4. 需走代理的 PT 站点网页（自动保持 tracker.<域名> 直连）
  var rawWebDomains = Array.isArray(s.ptWebDomains) ? s.ptWebDomains : [];
  var webTarget = String(s.ptWebTarget || '').trim();
  if (!webTarget || (webTarget !== 'DIRECT' && webTarget !== 'REJECT' && !hasGroupName(config, webTarget))) {
    webTarget = resolveFallbackProxyGroup(config);
  }
  for (var w = 0; w < rawWebDomains.length; w++) {
    var wd = cleanDomain(rawWebDomains[w]);
    if (!wd) continue;
    if (wd.indexOf('tracker.') !== 0) {
      rules.push('DOMAIN-SUFFIX,tracker.' + wd + ',DIRECT');
    }
    rules.push('DOMAIN-SUFFIX,' + wd + ',' + webTarget);
  }

  // 5. PT 站点与 Tracker 直连规则集
  if (ptRuleMode === 'mrs' || ptRuleMode === 'both') {
    ctx.helpers.upsertRuleProvider(config, 'glash_pt_mcx', {
      type: 'http',
      behavior: 'domain',
      format: 'mrs',
      url: applyMirror(RULE_URLS.ptMcx, mirror),
      path: './ruleset/glash_pt_mcx.mrs',
      interval: 86400,
    });
    providerCount++;
    rules.push('RULE-SET,glash_pt_mcx,DIRECT');
  }
  if (ptRuleMode === 'bm7' || ptRuleMode === 'both') {
    ctx.helpers.upsertRuleProvider(config, 'glash_pt_bm7', {
      type: 'http',
      behavior: 'classical',
      format: 'yaml',
      url: applyMirror(RULE_URLS.ptBm7, mirror),
      path: './ruleset/glash_pt_bm7.yaml',
      interval: 86400,
    });
    providerCount++;
    rules.push('RULE-SET,glash_pt_bm7,DIRECT');
  }

  // 6. Emby / Plex / TMDB / TVDB 影音与刮削独立分流
  if (enableMediaRouting) {
    var mediaTarget = String(s.mediaGroup || '').trim();
    if (!mediaTarget || (mediaTarget !== 'DIRECT' && mediaTarget !== 'REJECT' && !hasGroupName(config, mediaTarget))) {
      mediaTarget = '🎬 影音与刮削';
      var candidates = listProxyGroupNames(config).filter(function (n) {
        return n !== mediaTarget;
      });
      if (candidates.indexOf('DIRECT') === -1) candidates.push('DIRECT');
      ctx.helpers.upsertProxyGroup(
        config,
        { name: mediaTarget, type: 'select', proxies: candidates },
        'top'
      );
      ctx.log('已自动创建策略组 [' + mediaTarget + ']');
    }

    var rawExtraMedia = Array.isArray(s.extraMediaDomains) ? s.extraMediaDomains : [];
    for (var em = 0; em < rawExtraMedia.length; em++) {
      var emd = cleanDomain(rawExtraMedia[em]);
      if (emd) rules.push('DOMAIN-SUFFIX,' + emd + ',' + mediaTarget);
    }
    for (var md = 0; md < MEDIA_DOMAINS.length; md++) {
      rules.push('DOMAIN-SUFFIX,' + MEDIA_DOMAINS[md] + ',' + mediaTarget);
    }
    ctx.helpers.upsertRuleProvider(config, 'glash_media_emby', {
      type: 'http',
      behavior: 'classical',
      format: 'yaml',
      url: applyMirror(RULE_URLS.mediaEmby, mirror),
      path: './ruleset/glash_media_emby.yaml',
      interval: 86400,
    });
    providerCount++;
    rules.push('RULE-SET,glash_media_emby,' + mediaTarget);
  }

  ctx.helpers.prependRules(config, rules);
  ctx.log(
    '[' + (ctx.profileName || 'profile') + '] 已启用 PT / BT 防偷跑与影音护航：挂载 ' +
      providerCount + ' 组规则集，注入 ' + rules.length + ' 条优先规则'
  );
  return config;
}
