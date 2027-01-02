/// <reference path="../../types/glash-plugin.d.ts" />

var SKIP_BUILTIN = {
  DIRECT: true,
  REJECT: true,
  'REJECT-DROP': true,
  PASS: true,
  COMPATIBLE: true,
  __glash_probe__: true,
};

var GROUP_TYPES = {
  Selector: true,
  URLTest: true,
  Fallback: true,
  LoadBalance: true,
  Relay: true,
};

var HOSTING_KEYWORDS_RE = /(amazon|aws|google\s?cloud|gcp|azure|microsoft\s?corp|digitalocean|linode|akamai\s?connected|vultr|choopa|oracle\s?cloud|alibaba|aliyun|tencent|huawei\s?cloud|hetzner|ovh|contabo|hostinger|racknerd|bandwagon|it7|colocrossing|kamatera|scaleway|upcloud|cogent|cloudflare|fastly|datacamp|m247|zenlayer|sharktech|psychz|quadranet|leaseweb|buyvm|frantech|server|hosting|vps|cloud|datacenter|data\s?center|dedi)/i;

var MAX_PROXY_BUDGET = 108;
var MAX_HISTORY_KEYS = 200;

function checkFatalProbeError(resp) {
  if (!resp || resp.status !== 0 || !resp.error) return;
  var msg = String(resp.error);
  if (msg.indexOf('隔离探测通道尚未就绪') !== -1 || msg.indexOf('Mihomo 内核未运行') !== -1) {
    throw new Error(msg);
  }
}

function buildExcludeRegex(pattern, ctx) {
  var text = String(pattern || '').trim();
  if (!text) return null;
  try {
    return new RegExp(text, 'i');
  } catch (e) {
    if (ctx && typeof ctx.warn === 'function') {
      ctx.warn('排除正则无效，已忽略: ' + e.message);
    }
    return null;
  }
}

function collectLeafNodes(allProxies, groupName, maxNodes, excludeRe) {
  var nodes = [];
  var seenNodes = {};
  var visitedGroups = {};

  function walk(gName) {
    if (nodes.length >= maxNodes || visitedGroups[gName]) return;
    visitedGroups[gName] = true;
    var grp = allProxies[gName];
    if (!grp || !Array.isArray(grp.all)) return;

    var childGroups = [];
    for (var i = 0; i < grp.all.length && nodes.length < maxNodes; i++) {
      var name = grp.all[i];
      if (!name || SKIP_BUILTIN[name]) continue;
      var meta = allProxies[name];
      if (meta && GROUP_TYPES[meta.type]) {
        childGroups.push(name);
        continue;
      }
      if (excludeRe && excludeRe.test(name)) continue;
      if (!seenNodes[name]) {
        seenNodes[name] = true;
        nodes.push(name);
      }
    }
    for (var c = 0; c < childGroups.length && nodes.length < maxNodes; c++) {
      walk(childGroups[c]);
    }
  }

  walk(groupName);
  return nodes;
}

function tryParseJSON(str) {
  if (!str) return null;
  var text = String(str).trim();
  if (!text || (text.charAt(0) !== '{' && text.charAt(0) !== '[')) return null;
  try {
    return JSON.parse(text);
  } catch (e) {
    return null;
  }
}

function parseTraceText(text) {
  var out = {};
  var lines = String(text || '').split(/\r?\n/);
  for (var i = 0; i < lines.length; i++) {
    var line = lines[i].trim();
    var eq = line.indexOf('=');
    if (eq > 0) {
      out[line.slice(0, eq).trim()] = line.slice(eq + 1).trim();
    }
  }
  return out;
}

function normalizeASN(raw) {
  var text = String(raw || '').trim();
  if (!text) return '';
  var m = text.match(/AS\d+/i);
  if (m) return m[0].toUpperCase();
  if (/^\d+$/.test(text)) return 'AS' + text;
  return text;
}

function probeNodePurity(ctx, node, budget) {
  // 1) 主源: my.ippure.com
  if (budget.used < MAX_PROXY_BUDGET) {
    budget.used++;
    var r1 = ctx.http.requestThroughNode(node, {
      url: 'https://my.ippure.com/v1/info',
      headers: { Accept: 'application/json', 'User-Agent': 'glash-ip-audit/1.0' },
      timeoutMs: 6000,
    });
    checkFatalProbeError(r1);
    if (r1.ok) {
      var j1 = tryParseJSON(r1.body);
      if (j1 && j1.ip) {
        var org1 = String(j1.asOrganization || '').trim();
        var isDC1 = j1.isResidential === false || HOSTING_KEYWORDS_RE.test(org1);
        var score1 = typeof j1.fraudScore === 'number' && !isNaN(j1.fraudScore)
          ? Math.max(0, Math.min(100, Math.round(j1.fraudScore)))
          : (isDC1 ? 45 : 15);
        return {
          ok: true,
          ip: String(j1.ip).trim(),
          countryCode: String(j1.countryCode || '').toUpperCase(),
          country: String(j1.country || '').trim(),
          asn: normalizeASN(j1.asn),
          org: org1,
          ipType: isDC1 ? 'datacenter' : 'residential',
          riskScore: score1,
          source: 'ippure.com',
          isBroadcast: Boolean(j1.isBroadcast),
        };
      }
      // 兼容本地沙箱 mock 直接返回 trace 文本的场景
      var trace1 = parseTraceText(r1.body);
      if (trace1.ip || trace1.loc) {
        return {
          ok: true,
          ip: trace1.ip || '未知',
          countryCode: String(trace1.loc || '').toUpperCase(),
          country: '',
          asn: '',
          org: '',
          ipType: 'unknown',
          riskScore: -1,
          source: 'cf-trace',
          isBroadcast: false,
        };
      }
    } else if (r1.status === 0 && typeof ctx.mihomo.testDelay === 'function') {
      var alive = ctx.mihomo.testDelay(node, 'https://www.gstatic.com/generate_204', 2500);
      if (alive <= 0) {
        return { ok: false, error: '节点离线' };
      }
    }
  }

  // 2) 备源: ip-api.com
  if (budget.used < MAX_PROXY_BUDGET) {
    budget.used++;
    var r2 = ctx.http.requestThroughNode(node, {
      url: 'http://ip-api.com/json/?fields=status,country,countryCode,isp,org,as,mobile,proxy,hosting,query',
      headers: { Accept: 'application/json', 'User-Agent': 'glash-ip-audit/1.0' },
      timeoutMs: 5000,
    });
    checkFatalProbeError(r2);
    if (r2.ok) {
      var j2 = tryParseJSON(r2.body);
      if (j2 && j2.status === 'success' && j2.query) {
        var org2 = String(j2.org || j2.isp || '').trim();
        var isDC2 = Boolean(j2.hosting) || HOSTING_KEYWORDS_RE.test(org2);
        var score2 = j2.proxy ? 65 : (isDC2 ? 40 : 12);
        return {
          ok: true,
          ip: String(j2.query).trim(),
          countryCode: String(j2.countryCode || '').toUpperCase(),
          country: String(j2.country || '').trim(),
          asn: normalizeASN(j2.as),
          org: org2,
          ipType: isDC2 ? 'datacenter' : (org2 ? 'residential' : 'unknown'),
          riskScore: score2,
          source: 'ip-api.com',
          isBroadcast: false,
        };
      }
    }
  }

  // 3) 保底源: cloudflare trace
  if (budget.used < MAX_PROXY_BUDGET) {
    budget.used++;
    var r3 = ctx.http.requestThroughNode(node, {
      url: 'https://www.cloudflare.com/cdn-cgi/trace',
      headers: { 'User-Agent': 'glash-ip-audit/1.0' },
      timeoutMs: 5000,
    });
    checkFatalProbeError(r3);
    if (r3.ok) {
      var t3 = parseTraceText(r3.body);
      if (t3.ip || t3.loc) {
        return {
          ok: true,
          ip: t3.ip || '未知',
          countryCode: String(t3.loc || '').toUpperCase(),
          country: '',
          asn: '',
          org: '',
          ipType: 'unknown',
          riskScore: -1,
          source: 'cf-trace',
          isBroadcast: false,
        };
      }
    }
  }

  return { ok: false, error: '探测超时或接口受限' };
}

function ipTypeBadge(ipType) {
  if (ipType === 'residential') return { text: '家宽/住宅', badge: 'ok' };
  if (ipType === 'datacenter') return { text: '机房/托管', badge: 'warn' };
  if (ipType === 'offline') return { text: '离线/失败', badge: 'err' };
  return { text: '未知', badge: 'muted' };
}

function runAudit(ctx) {
  var s = ctx.settings || {};
  var groupName = String(s.targetGroup || '').trim();
  if (!groupName) {
    throw new Error('请先在插件配置中选择待体检策略组');
  }
  var maxNodes = Math.min(Math.max(Number(s.maxNodes) || 12, 1), 30);
  var highRiskThreshold = Math.min(Math.max(Number(s.highRiskThreshold) || 70, 10), 100);
  var alertOnIpChange = s.alertOnIpChange !== false;
  var alertOnDuplicateIp = Boolean(s.alertOnDuplicateIp);
  var excludeRe = buildExcludeRegex(s.excludePattern, ctx);

  var allProxies = ctx.mihomo.getProxies();
  var grp = allProxies[groupName];
  if (!grp || !Array.isArray(grp.all)) {
    throw new Error('未找到策略组: ' + groupName);
  }

  var nodes = collectLeafNodes(allProxies, groupName, maxNodes, excludeRe);
  if (nodes.length === 0) {
    throw new Error('策略组「' + groupName + '」中未找到可体检的节点');
  }

  var prevHistory = ctx.storage.get('ipHistory');
  var ipHistory = prevHistory && typeof prevHistory === 'object' ? prevHistory : {};
  var budget = { used: 0 };
  var records = [];
  var ipGroups = {};
  var changedNotes = [];
  var downgradedNotes = [];
  var residentialCount = 0;
  var highRiskCount = 0;
  var onlineCount = 0;

  for (var i = 0; i < nodes.length; i++) {
    var node = nodes[i];
    if (budget.used >= MAX_PROXY_BUDGET) {
      ctx.warn('已达到单次探测请求预算上限（' + MAX_PROXY_BUDGET + '），提前结束体检');
      break;
    }
    var info = probeNodePurity(ctx, node, budget);
    if (!info.ok) {
      records.push({
        node: node,
        ip: '',
        location: '-',
        asn: '',
        org: '',
        ipType: 'offline',
        riskScore: -1,
        source: info.error || '失败',
        changeNote: '',
      });
      continue;
    }

    onlineCount++;
    if (info.ipType === 'residential') residentialCount++;
    if (info.riskScore >= highRiskThreshold) highRiskCount++;

    var realIP = info.ip && info.ip !== '未知' ? info.ip : '';
    if (realIP) {
      if (!ipGroups[realIP]) ipGroups[realIP] = [];
      ipGroups[realIP].push(node);
    }

    var changeNote = '';
    var prev = ipHistory[node];
    if (prev && realIP) {
      if (prev.ip && prev.ip !== realIP) {
        changeNote = 'IP变动: ' + prev.ip + ' → ' + realIP;
        changedNotes.push(node + ' (' + prev.ip + ' → ' + realIP + ')');
      }
      if (prev.ipType === 'residential' && info.ipType === 'datacenter') {
        changeNote = changeNote ? changeNote + ' · 降级机房' : '家宽降级为机房';
        downgradedNotes.push(node + ' (' + realIP + ')');
      }
    }

    if (realIP) {
      ipHistory[node] = {
        ip: realIP,
        ipType: info.ipType,
        riskScore: info.riskScore,
        updatedAt: ctx.now(),
      };
    }

    var locParts = [];
    if (info.countryCode) locParts.push(info.countryCode);
    if (info.country && info.country !== info.countryCode) locParts.push(info.country);
    var locText = locParts.join(' ') || '-';

    records.push({
      node: node,
      ip: info.ip || '-',
      location: locText,
      asn: info.asn || '',
      org: info.org || '',
      ipType: info.ipType,
      riskScore: info.riskScore,
      source: info.source,
      changeNote: changeNote,
    });
  }

  // 控制 ipHistory 最大键数不超过 200，防止存储膨胀
  var histKeys = Object.keys(ipHistory);
  if (histKeys.length > MAX_HISTORY_KEYS) {
    histKeys.sort(function (a, b) {
      return String(ipHistory[b].updatedAt || '').localeCompare(String(ipHistory[a].updatedAt || ''));
    });
    var trimmed = {};
    for (var hk = 0; hk < MAX_HISTORY_KEYS; hk++) {
      trimmed[histKeys[hk]] = ipHistory[histKeys[hk]];
    }
    ipHistory = trimmed;
  }
  ctx.storage.set('ipHistory', ipHistory);

  var uniqueIps = Object.keys(ipGroups);
  var duplicates = [];
  for (var ui = 0; ui < uniqueIps.length; ui++) {
    var ipKey = uniqueIps[ui];
    if (ipGroups[ipKey].length >= 2) {
      duplicates.push({ ip: ipKey, count: ipGroups[ipKey].length, nodes: ipGroups[ipKey] });
    }
  }
  duplicates.sort(function (a, b) { return b.count - a.count; });

  var report = {
    updatedAt: ctx.now(),
    groupName: groupName,
    totalNodes: records.length,
    onlineCount: onlineCount,
    residentialCount: residentialCount,
    uniqueIpCount: uniqueIps.length,
    highRiskCount: highRiskCount,
    highRiskThreshold: highRiskThreshold,
    duplicates: duplicates,
    changedNotes: changedNotes,
    downgradedNotes: downgradedNotes,
    records: records,
  };
  ctx.storage.set('latestAudit', report);

  if (alertOnIpChange && (changedNotes.length > 0 || downgradedNotes.length > 0) && ctx.notify) {
    var lines = [];
    if (downgradedNotes.length > 0) lines.push('家宽降级：' + downgradedNotes.slice(0, 5).join('、'));
    if (changedNotes.length > 0) lines.push('IP 变动：' + changedNotes.slice(0, 5).join('、'));
    ctx.notify.send({
      title: '⚠️ 节点 IP 变动/降级告警：' + groupName,
      message: lines.join('\n'),
      level: 'warn',
      key: 'ip-purity-change:' + groupName,
      cooldownSec: 1800,
    });
  }
  if (alertOnDuplicateIp && duplicates.length > 0 && ctx.notify) {
    var dupText = duplicates.slice(0, 5).map(function (d) {
      return d.ip + ' (' + d.count + ' 个节点)';
    }).join('、');
    ctx.notify.send({
      title: '🔎 检测到节点同 IP 套壳复用：' + groupName,
      message: '发现 ' + duplicates.length + ' 组共享出口 IP：\n' + dupText,
      level: 'info',
      key: 'ip-purity-dup:' + groupName,
      cooldownSec: 1800,
    });
  }

  var msg = '已完成 ' + records.length + ' 个节点体检（独立 IP ' + uniqueIps.length + ' 个，套壳组 ' + duplicates.length + ' 组）';
  ctx.log(msg);
  return msg;
}

function onCron(ctx) {
  runAudit(ctx);
}

function onAction(actionId, payload, ctx) {
  return { message: runAudit(ctx), refreshView: true };
}

function getView(ctx) {
  var report = ctx.storage.get('latestAudit');
  if (!report || !Array.isArray(report.records)) {
    return {
      alerts: [{ tone: 'info', text: '尚未执行过 IP 体检，点击下方「立即执行全组 IP 体检」即可开始检测。' }],
    };
  }

  var alerts = [];
  if (Array.isArray(report.downgradedNotes) && report.downgradedNotes.length > 0) {
    alerts.push({ tone: 'err', text: '家宽降级提醒：' + report.downgradedNotes.slice(0, 5).join('；') });
  }
  if (Array.isArray(report.changedNotes) && report.changedNotes.length > 0) {
    alerts.push({ tone: 'warn', text: '出口 IP 变动：' + report.changedNotes.slice(0, 5).join('；') });
  }
  if (Array.isArray(report.duplicates) && report.duplicates.length > 0) {
    alerts.push({ tone: 'info', text: '检测到 ' + report.duplicates.length + ' 组多节点共享同一出口 IP（套壳复用），详情见下方复用清单。' });
  }

  var threshold = Number(report.highRiskThreshold) || 70;
  var rows = report.records.map(function (rec) {
    var tInfo = ipTypeBadge(rec.ipType);
    var riskCell = { text: '—', badge: 'muted', mono: true };
    if (typeof rec.riskScore === 'number' && rec.riskScore >= 0) {
      riskCell = {
        text: rec.riskScore + '/100',
        badge: rec.riskScore >= threshold ? 'err' : (rec.riskScore >= 40 ? 'warn' : 'ok'),
        mono: true,
      };
    }
    var locAsn = rec.location + (rec.asn ? ' · ' + rec.asn : '');
    var srcNote = rec.source + (rec.changeNote ? ' · ' + rec.changeNote : '');
    return [
      { text: rec.node },
      { text: rec.ip || '-', mono: true },
      { text: locAsn },
      { text: tInfo.text, badge: tInfo.badge },
      riskCell,
      { text: srcNote },
    ];
  });

  var tables = [
    {
      title: '节点 IP 质量明细（' + report.groupName + '）',
      columns: ['节点', '出口 IP', '归属地 / ASN', 'IP 类型', '风控分', '来源与变动'],
      rows: rows,
    },
  ];

  if (Array.isArray(report.duplicates) && report.duplicates.length > 0) {
    tables.push({
      title: '同 IP 复用清单（套壳检测）',
      columns: ['共享出口 IP', '复用节点数', '关联节点列表'],
      rows: report.duplicates.map(function (d) {
        return [
          { text: d.ip, mono: true },
          { text: d.count + ' 个节点', badge: 'warn' },
          { text: (d.nodes || []).join('、') },
        ];
      }),
    });
  }

  var dupHint = report.duplicates && report.duplicates.length > 0
    ? '含 ' + report.duplicates.length + ' 组复用'
    : '无套壳复用';

  return {
    updatedAt: report.updatedAt,
    summary: [
      { label: '体检节点数', value: String(report.totalNodes), hint: '在线 ' + report.onlineCount },
      { label: '家宽/住宅 IP', value: String(report.residentialCount), tone: report.residentialCount > 0 ? 'ok' : 'neutral' },
      { label: '独立出口 IP', value: String(report.uniqueIpCount), hint: dupHint },
      { label: '高风控节点', value: String(report.highRiskCount), tone: report.highRiskCount > 0 ? 'err' : 'ok', hint: '≥ ' + threshold + ' 分' },
    ],
    alerts: alerts,
    tables: tables,
  };
}
