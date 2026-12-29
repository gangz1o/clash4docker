function probeService(ctx, node, svc) {
  if (svc === 'chatgpt') {
    var r = ctx.http.requestThroughNode(node, {
      url: 'https://chatgpt.com/cdn-cgi/trace',
      timeoutMs: 8000,
    });
    if (!r.ok) return { text: '超时/受限', badge: 'err' };
    var m = String(r.body || '').match(/loc=([A-Z]{2})/);
    var loc = m ? m[1] : '';
    if (loc === 'CN' || loc === 'HK' || loc === 'RU' || loc === 'MO') {
      return { text: '受限 (' + loc + ')', badge: 'warn' };
    }
    return { text: loc ? '支持 (' + loc + ')' : '支持', badge: 'ok' };
  }
  if (svc === 'claude') {
    var r2 = ctx.http.requestThroughNode(node, {
      url: 'https://claude.ai/cdn-cgi/trace',
      timeoutMs: 8000,
    });
    if (!r2.ok) return { text: '超时/受限', badge: 'err' };
    var m2 = String(r2.body || '').match(/loc=([A-Z]{2})/);
    var loc2 = m2 ? m2[1] : '';
    if (loc2 === 'CN' || loc2 === 'HK' || loc2 === 'RU' || loc2 === 'MO') {
      return { text: '受限 (' + loc2 + ')', badge: 'warn' };
    }
    return { text: loc2 ? '支持 (' + loc2 + ')' : '支持', badge: 'ok' };
  }
  if (svc === 'netflix') {
    var r3 = ctx.http.requestThroughNode(node, {
      url: 'https://www.netflix.com/title/81280792',
      timeoutMs: 8000,
      followRedirects: false,
    });
    if (r3.status === 200 || r3.status === 301 || r3.status === 302) {
      return { text: '全解锁', badge: 'ok' };
    }
    if (r3.status === 404) return { text: '仅自制剧', badge: 'info' };
    if (r3.status === 403) return { text: '未解锁', badge: 'warn' };
    return { text: '失败 (' + r3.status + ')', badge: 'err' };
  }
  if (svc === 'youtube') {
    var r4 = ctx.http.requestThroughNode(node, {
      url: 'https://www.youtube.com/premium',
      timeoutMs: 8000,
    });
    if (!r4.ok) return { text: '失败', badge: 'err' };
    var body = String(r4.body || '');
    if (body.indexOf('Premium is not available in your country') !== -1) {
      return { text: '不支持', badge: 'warn' };
    }
    return { text: '支持', badge: 'ok' };
  }
  return { text: '-', badge: 'muted' };
}

function runCheck(ctx) {
  var s = ctx.settings || {};
  var groupName = String(s.targetGroup || '').trim();
  if (!groupName) {
    throw new Error('请先在插件配置中选择待检测策略组');
  }
  var services = Array.isArray(s.services) && s.services.length > 0 ? s.services : ['chatgpt', 'netflix'];
  var maxNodes = Math.min(Math.max(Number(s.maxNodes) || 10, 1), 25);

  var allProxies = ctx.mihomo.getProxies();
  var grp = allProxies[groupName];
  if (!grp || !Array.isArray(grp.all)) {
    throw new Error('未找到策略组: ' + groupName);
  }

  var skip = { DIRECT: true, REJECT: true, 'REJECT-DROP': true, PASS: true };
  var nodes = [];
  for (var i = 0; i < grp.all.length && nodes.length < maxNodes; i++) {
    var name = grp.all[i];
    if (skip[name]) continue;
    var meta = allProxies[name];
    if (meta && (meta.type === 'Selector' || meta.type === 'URLTest' || meta.type === 'Fallback' || meta.type === 'LoadBalance')) {
      continue;
    }
    nodes.push(name);
  }

  var records = [];
  var okCounts = {};
  for (var si = 0; si < services.length; si++) okCounts[services[si]] = 0;

  for (var n = 0; n < nodes.length; n++) {
    var node = nodes[n];
    var row = { node: node, results: {} };
    for (var j = 0; j < services.length; j++) {
      var svc = services[j];
      var res = probeService(ctx, node, svc);
      row.results[svc] = res;
      if (res.badge === 'ok') okCounts[svc]++;
    }
    records.push(row);
    ctx.log('检测完成: ' + node);
  }

  var report = {
    updatedAt: ctx.now(),
    groupName: groupName,
    services: services,
    okCounts: okCounts,
    records: records,
  };
  ctx.storage.set('latestReport', report);

  if (s.notifyOnComplete) {
    var parts = services.map(function (k) { return k + ': ' + okCounts[k] + '/' + nodes.length; });
    ctx.notify.send({
      title: '流媒体与 AI 解锁检测完成',
      message: '策略组「' + groupName + '」共检测 ' + nodes.length + ' 个节点\n' + parts.join(' · '),
      level: 'info',
      key: 'media-unlock:' + groupName,
      cooldownSec: 600,
    });
  }
  return '已完成 ' + nodes.length + ' 个节点解锁探测';
}

function onCron(ctx) {
  runCheck(ctx);
}

function onAction(actionId, payload, ctx) {
  var msg = runCheck(ctx);
  return { message: msg, refreshView: true };
}

function getView(ctx) {
  var report = ctx.storage.get('latestReport');
  if (!report || !Array.isArray(report.records)) {
    return {
      alerts: [{ tone: 'info', text: '尚未执行过解锁检测，点击下方「立即检测解锁」即可开始。' }],
      tables: [{ title: '节点解锁矩阵', columns: ['节点', '状态'], rows: [] }],
    };
  }
  var services = report.services || [];
  var summary = [{ label: '检测节点数', value: String(report.records.length), hint: report.groupName }];
  for (var i = 0; i < services.length; i++) {
    var k = services[i];
    summary.push({
      label: k.toUpperCase() + ' 解锁',
      value: String((report.okCounts && report.okCounts[k]) || 0) + '/' + report.records.length,
    });
  }
  var columns = ['节点'].concat(services.map(function (k) { return k.toUpperCase(); }));
  var rows = report.records.map(function (rec) {
    var cells = [{ text: rec.node }];
    for (var j = 0; j < services.length; j++) {
      var cell = (rec.results && rec.results[services[j]]) || { text: '-', badge: 'muted' };
      cells.push({ text: cell.text, badge: cell.badge });
    }
    return cells;
  });

  return {
    updatedAt: report.updatedAt,
    summary: summary,
    tables: [{ title: '节点解锁矩阵（' + report.groupName + '）', columns: columns, rows: rows }],
  };
}
