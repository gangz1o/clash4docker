/// <reference path="../../types/glash-plugin.d.ts" />

var DOWNLOAD_PROVIDERS = [
  {
    name: 'glash_game_dl_cn',
    behavior: 'classical',
    format: 'yaml',
    url: 'https://raw.githubusercontent.com/blackmatrix7/ios_rule_script/master/rule/Clash/Game/GameDownloadCN/GameDownloadCN.yaml',
    path: './ruleset/glash_game_dl_cn.yaml',
  },
  {
    name: 'glash_game_steam_cn',
    behavior: 'domain',
    format: 'mrs',
    url: 'https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/steam@cn.mrs',
    path: './ruleset/glash_game_steam_cn.mrs',
  },
  {
    name: 'glash_game_cat_cn',
    behavior: 'domain',
    format: 'mrs',
    url: 'https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/category-games@cn.mrs',
    path: './ruleset/glash_game_cat_cn.mrs',
  },
];

var PLATFORM_MAP = {
  steam: { slug: 'steam', name: 'glash_game_steam' },
  epic: { slug: 'epicgames', name: 'glash_game_epic' },
  playstation: { slug: 'playstation', name: 'glash_game_playstation' },
  xbox: { slug: 'xbox', name: 'glash_game_xbox' },
  nintendo: { slug: 'nintendo', name: 'glash_game_nintendo' },
  ea: { slug: 'ea', name: 'glash_game_ea' },
  ubisoft: { slug: 'ubisoft', name: 'glash_game_ubisoft' },
  blizzard: { slug: 'blizzard', name: 'glash_game_blizzard' },
};

var JUNK_NODE_RE = /剩余|到期|官网|流量|重置|过期|套餐|频道|群组|通知|维护/i;
var AUTO_GROUP_NAME = '⚡ 游戏自动低延迟';

function applyMirror(url, mirror) {
  var m = String(mirror || '').trim().replace(/\/+$/, '');
  if (!m) return url;
  return m + '/' + url;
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

function pushUnique(list, seen, value) {
  if (!value || seen[value]) return;
  seen[value] = true;
  list.push(value);
}

function onCompile(config, ctx) {
  var s = ctx.settings || {};
  var gameGroupName = String(s.gameGroupName || '🎮 游戏联机').trim() || '🎮 游戏联机';
  var downloadTarget = String(s.downloadTarget || 'DIRECT').trim() || 'DIRECT';
  var mirror = String(s.githubMirror || '').trim();
  var forceUDP = s.forceUDP !== false;
  var autoTestGroup = s.autoTestGroup !== false;
  var blockQuic = Boolean(s.blockQuic);

  var proxies = Array.isArray(config.proxies) ? config.proxies : [];
  if (forceUDP) {
    for (var p = 0; p < proxies.length; p++) {
      if (proxies[p]) proxies[p].udp = true;
    }
  }

  var usableNames = [];
  for (var i = 0; i < proxies.length; i++) {
    var pr = proxies[i];
    if (pr && pr.name && !JUNK_NODE_RE.test(pr.name)) {
      usableNames.push(pr.name);
    }
  }

  var regionPattern = String(s.includeRegionPattern || '').trim();
  var filteredNodes = usableNames;
  if (regionPattern && usableNames.length > 0) {
    try {
      var re = new RegExp(regionPattern, 'i');
      var matched = usableNames.filter(function (n) { return re.test(n); });
      if (matched.length > 0) {
        filteredNodes = matched;
      } else {
        ctx.warn('低延迟节点正则未命中任何节点，已自动回退全部可用节点');
      }
    } catch (e) {
      ctx.warn('低延迟节点正则无效，已忽略: ' + e.message);
    }
  }

  var createdAuto = false;
  if (autoTestGroup && filteredNodes.length > 0) {
    ctx.helpers.upsertProxyGroup(
      config,
      {
        name: AUTO_GROUP_NAME,
        type: 'url-test',
        url: 'https://www.gstatic.com/generate_204',
        interval: 180,
        tolerance: 30,
        proxies: filteredNodes.slice(),
      },
      'top'
    );
    createdAuto = true;
  }

  var gameMembers = [];
  var seenMember = {};
  if (createdAuto) pushUnique(gameMembers, seenMember, AUTO_GROUP_NAME);

  var existingGroups = Array.isArray(config['proxy-groups']) ? config['proxy-groups'] : [];
  for (var g = 0; g < existingGroups.length; g++) {
    var grp = existingGroups[g];
    if (!grp || !grp.name) continue;
    if (grp.name === gameGroupName || grp.name === AUTO_GROUP_NAME) continue;
    if (!isNonProxyUtilityGroup(grp.name)) {
      pushUnique(gameMembers, seenMember, grp.name);
    }
  }
  for (var fn = 0; fn < filteredNodes.length; fn++) {
    pushUnique(gameMembers, seenMember, filteredNodes[fn]);
  }
  pushUnique(gameMembers, seenMember, 'DIRECT');

  ctx.helpers.upsertProxyGroup(
    config,
    {
      name: gameGroupName,
      type: 'select',
      proxies: gameMembers,
    },
    'top'
  );

  // 校验下载目标存在性（避免用户在旧订阅选过自定义组后报错）
  var dlTargetValid = downloadTarget === 'DIRECT' || downloadTarget === 'REJECT';
  if (!dlTargetValid) {
    var allGroups = Array.isArray(config['proxy-groups']) ? config['proxy-groups'] : [];
    for (var ag = 0; ag < allGroups.length; ag++) {
      if (allGroups[ag] && allGroups[ag].name === downloadTarget) {
        dlTargetValid = true;
        break;
      }
    }
  }
  if (!dlTargetValid) {
    ctx.warn('未找到下载策略组 [' + downloadTarget + ']，已安全回退为 DIRECT');
    downloadTarget = 'DIRECT';
  }

  var rules = [];
  var providerCount = 0;

  // 1. 可选拦截 QUIC (UDP/443)
  if (blockQuic) {
    rules.push('AND,((NETWORK,UDP),(DST-PORT,443)),REJECT');
  }

  // 2. 游戏主机局域网源 IP 整机路由（SRC-IP-CIDR 不加 no-resolve）
  var rawConsoleIps = Array.isArray(s.consoleIps) ? s.consoleIps : [];
  for (var ci = 0; ci < rawConsoleIps.length; ci++) {
    var rawIp = String(rawConsoleIps[ci] || '').trim();
    if (!rawIp) continue;
    var cidr = normalizeCIDR(rawIp);
    if (!cidr) {
      ctx.warn('跳过无效主机 IP/CIDR: ' + rawIp);
      continue;
    }
    rules.push('SRC-IP-CIDR,' + cidr + ',' + gameGroupName);
  }

  // 3. 下载直连规则集（优先级高于各平台联机代理规则）
  for (var dp = 0; dp < DOWNLOAD_PROVIDERS.length; dp++) {
    var prov = DOWNLOAD_PROVIDERS[dp];
    ctx.helpers.upsertRuleProvider(config, prov.name, {
      type: 'http',
      behavior: prov.behavior,
      format: prov.format,
      url: applyMirror(prov.url, mirror),
      path: prov.path,
      interval: 86400,
    });
    providerCount++;
    rules.push('RULE-SET,' + prov.name + ',' + downloadTarget);
  }

  // 4. 各游戏平台 .mrs 规则集 -> 游戏联机策略组
  var selectedPlatforms = Array.isArray(s.platforms) ? s.platforms : ['steam', 'epic', 'playstation', 'xbox', 'nintendo'];
  var seenPlat = {};
  for (var sp = 0; sp < selectedPlatforms.length; sp++) {
    var key = String(selectedPlatforms[sp] || '').toLowerCase().trim();
    var meta = PLATFORM_MAP[key];
    if (!meta || seenPlat[key]) continue;
    seenPlat[key] = true;
    var pUrl = 'https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/' + meta.slug + '.mrs';
    ctx.helpers.upsertRuleProvider(config, meta.name, {
      type: 'http',
      behavior: 'domain',
      format: 'mrs',
      url: applyMirror(pUrl, mirror),
      path: './ruleset/' + meta.name + '.mrs',
      interval: 86400,
    });
    providerCount++;
    rules.push('RULE-SET,' + meta.name + ',' + gameGroupName);
  }

  ctx.helpers.prependRules(config, rules);
  ctx.log(
    '[' + (ctx.profileName || 'profile') + '] 已启用游戏联机分流加速：挂载 ' +
      providerCount + ' 组规则集，注入 ' + rules.length + ' 条优先规则' +
      (createdAuto ? '（含低延迟自动组）' : '')
  );
  return config;
}
