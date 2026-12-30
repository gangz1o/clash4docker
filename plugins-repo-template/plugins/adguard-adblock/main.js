/// <reference path="../../types/glash-plugin.d.ts" />

const RULE_URLS = {
  adguardDns: 'https://raw.githubusercontent.com/217heidai/adblockfilters/main/rules/adblockmihomolite.mrs',
  awavenue: 'https://raw.githubusercontent.com/TG-Twilight/AWAvenue-Ads-Rule/main/Filters/AWAvenue-Ads-Rule-Clash.mrs',
  adsAll: 'https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/category-ads-all.mrs',
  privacy: 'https://raw.githubusercontent.com/blackmatrix7/ios_rule_script/master/rule/Clash/Privacy/Privacy_Domain.yaml',
  hijacking: 'https://raw.githubusercontent.com/blackmatrix7/ios_rule_script/master/rule/Clash/Hijacking/Hijacking.yaml',
};

function applyMirror(url, mirror) {
  var m = String(mirror || '').trim().replace(/\/+$/, '');
  if (!m) return url;
  return m + '/' + url;
}

function cleanDomain(raw) {
  return String(raw || '')
    .trim()
    .replace(/^https?:\/\//i, '')
    .replace(/\/.*$/, '')
    .replace(/^\.+/, '');
}

function onCompile(config, ctx) {
  var s = ctx.settings || {};
  var level = String(s.level || 'standard');
  var action = String(s.rejectAction || 'REJECT') === 'REJECT-DROP' ? 'REJECT-DROP' : 'REJECT';
  var mirror = String(s.githubMirror || '').trim();
  var blockPrivacy = Boolean(s.blockPrivacy) || level === 'strict';
  var dnsBlock = s.dnsBlock !== false;

  var providers = [
    {
      name: 'glash_adguard_dns',
      behavior: 'domain',
      format: 'mrs',
      url: applyMirror(RULE_URLS.adguardDns, mirror),
      path: './ruleset/glash_adguard_dns.mrs',
      interval: 86400,
    },
  ];

  if (level === 'standard' || level === 'strict') {
    providers.push({
      name: 'glash_adguard_awavenue',
      behavior: 'domain',
      format: 'mrs',
      url: applyMirror(RULE_URLS.awavenue, mirror),
      path: './ruleset/glash_adguard_awavenue.mrs',
      interval: 86400,
    });
  }

  if (level === 'strict') {
    providers.push({
      name: 'glash_adguard_all',
      behavior: 'domain',
      format: 'mrs',
      url: applyMirror(RULE_URLS.adsAll, mirror),
      path: './ruleset/glash_adguard_all.mrs',
      interval: 86400,
    });
  }

  if (blockPrivacy) {
    providers.push({
      name: 'glash_adguard_privacy',
      behavior: 'domain',
      format: 'yaml',
      url: applyMirror(RULE_URLS.privacy, mirror),
      path: './ruleset/glash_adguard_privacy.yaml',
      interval: 86400,
    });
    providers.push({
      name: 'glash_adguard_hijacking',
      behavior: 'classical',
      format: 'yaml',
      url: applyMirror(RULE_URLS.hijacking, mirror),
      path: './ruleset/glash_adguard_hijacking.yaml',
      interval: 86400,
    });
  }

  for (var i = 0; i < providers.length; i++) {
    var p = providers[i];
    ctx.helpers.upsertRuleProvider(config, p.name, {
      type: 'http',
      behavior: p.behavior,
      format: p.format,
      url: p.url,
      path: p.path,
      interval: p.interval,
    });
  }

  var whitelist = [];
  var rawWl = Array.isArray(s.whitelistDomains) ? s.whitelistDomains : [];
  for (var w = 0; w < rawWl.length; w++) {
    var dom = cleanDomain(rawWl[w]);
    if (dom) whitelist.push(dom);
  }

  var blacklist = [];
  var rawBl = Array.isArray(s.blacklistDomains) ? s.blacklistDomains : [];
  for (var b = 0; b < rawBl.length; b++) {
    var bdom = cleanDomain(rawBl[b]);
    if (bdom) blacklist.push(bdom);
  }

  var rules = [];
  var whiteTarget = String(s.whitelistTarget || 'DIRECT').trim() || 'DIRECT';
  for (var wi = 0; wi < whitelist.length; wi++) {
    rules.push('DOMAIN-SUFFIX,' + whitelist[wi] + ',' + whiteTarget);
  }
  for (var bi = 0; bi < blacklist.length; bi++) {
    rules.push('DOMAIN-SUFFIX,' + blacklist[bi] + ',' + action);
  }
  for (var r = 0; r < providers.length; r++) {
    rules.push('RULE-SET,' + providers[r].name + ',' + action);
  }

  ctx.helpers.prependRules(config, rules);

  var aghDns = String(s.adguardHomeDns || '').trim();
  if (aghDns) {
    if (!config.dns || typeof config.dns !== 'object' || Array.isArray(config.dns)) {
      config.dns = {
        enable: true,
        'default-nameserver': ['223.5.5.5', '119.29.29.29'],
        nameserver: [],
      };
    }
    if (!Array.isArray(config.dns['default-nameserver']) || config.dns['default-nameserver'].length === 0) {
      config.dns['default-nameserver'] = ['223.5.5.5', '119.29.29.29'];
    }
    var nsList = Array.isArray(config.dns.nameserver) ? config.dns.nameserver : [];
    if (nsList.indexOf(aghDns) === -1) {
      config.dns.nameserver = [aghDns].concat(nsList);
    }
    ctx.log('已将 AdGuard Home DNS (' + aghDns + ') 注入至 dns.nameserver 首位');
  }

  // Safe DNS-layer 0ms ad blocking (rcode://success):
  // 1) Never force-enable DNS if the config does not already have an active Mihomo DNS with valid upstream nameservers.
  // 2) Only attach domain-behavior rule-sets (Mihomo rejects classical rule-sets in nameserver-policy).
  // 3) Prepend whitelist -> blacklist -> adguard rule-sets BEFORE existing broad policies (e.g. rule-set:gfw / geosite:cn)
  //    because Mihomo evaluates nameserver-policy top-to-bottom as an OrderedMap.
  var dnsInjected = 0;
  if (dnsBlock) {
    var hasActiveDns =
      config.dns &&
      typeof config.dns === 'object' &&
      config.dns.enable === true &&
      Array.isArray(config.dns.nameserver) &&
      config.dns.nameserver.length > 0;

    if (!hasActiveDns) {
      ctx.log('当前配置未启用 Mihomo DNS，已自动保持仅规则层 ' + action + ' 拦截（确保不影响正常上网）');
    } else {
      var prevPolicy =
        config.dns['nameserver-policy'] &&
        typeof config.dns['nameserver-policy'] === 'object' &&
        !Array.isArray(config.dns['nameserver-policy'])
          ? config.dns['nameserver-policy']
          : {};
      var orderedPolicy = {};
      var normalUpstreams = config.dns.nameserver.slice(0, 3);

      for (var dw = 0; dw < whitelist.length; dw++) {
        orderedPolicy['+.' + whitelist[dw]] = normalUpstreams;
      }
      for (var dj = 0; dj < blacklist.length; dj++) {
        var blkKey = '+.' + blacklist[dj];
        if (!Object.hasOwn(orderedPolicy, blkKey)) {
          orderedPolicy[blkKey] = 'rcode://success';
        }
      }
      for (var dp = 0; dp < providers.length; dp++) {
        if (providers[dp].behavior !== 'domain') continue;
        var rsKey = 'rule-set:' + providers[dp].name;
        if (!Object.hasOwn(orderedPolicy, rsKey)) {
          orderedPolicy[rsKey] = 'rcode://success';
          dnsInjected++;
        }
      }

      var prevKeys = Object.keys(prevPolicy);
      for (var pk = 0; pk < prevKeys.length; pk++) {
        var key = prevKeys[pk];
        if (Object.hasOwn(orderedPolicy, key)) continue;
        // Skip any stale glash_adguard_* policy keys from prior compilations
        if (key.indexOf('rule-set:glash_adguard_') === 0) continue;
        orderedPolicy[key] = prevPolicy[key];
      }
      config.dns['nameserver-policy'] = orderedPolicy;
    }
  }

  ctx.log(
    '[' + (ctx.profileName || 'profile') + '] 已启用 AdGuard 去广告 (' + level + '/' + action + ')：挂载 ' +
      providers.length + ' 组规则集，注入 ' + rules.length + ' 条优先规则' +
      (dnsInjected > 0 ? ' + ' + dnsInjected + ' 组 DNS 0ms 拦截' : '')
  );
  return config;
}
