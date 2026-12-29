function runInspect(ctx) {
  var s = ctx.settings || {};
  var groupName = String(s.targetGroup || '').trim();
  if (!groupName) throw new Error('请先选择巡检策略组');

  var proxies = ctx.mihomo.getProxies();
  var grp = proxies[groupName];
  if (!grp || !Array.isArray(grp.all)) throw new Error('未找到策略组: ' + groupName);

  var skip = { DIRECT: true, REJECT: true, 'REJECT-DROP': true, PASS: true };
  var items = [];
  var alive = 0;
  var totalDelay = 0;

  for (var i = 0; i < grp.all.length && items.length < 30; i++) {
    var name = grp.all[i];
    if (skip[name]) continue;
    var meta = proxies[name];
    if (meta && (meta.type === 'Selector' || meta.type === 'URLTest' || meta.type === 'Fallback')) continue;
    var delay = ctx.mihomo.testDelay(name, 'https://www.gstatic.com/generate_204', 4000);
    if (delay > 0) {
      alive++;
      totalDelay += delay;
    }
    items.push({ name: name, delay: delay });
  }

  var avgDelay = alive > 0 ? Math.round(totalDelay / alive) : 0;
  var report = {
    updatedAt: ctx.now(),
    groupName: groupName,
    currentNode: grp.now || '-',
    total: items.length,
    alive: alive,
    avgDelay: avgDelay,
    items: items,
  };
  ctx.storage.set('digest', report);

  var threshold = Number(s.minAliveNodes) || 3;
  var isLow = alive < threshold;
  if (isLow || s.alwaysNotify) {
    ctx.notify.send({
      title: isLow ? '⚠️ 节点存活率告警：' + groupName : '📊 节点健康巡检日报：' + groupName,
      message: '当前节点：' + report.currentNode + '\n可用节点：' + alive + '/' + items.length + '\n平均延迟：' + (avgDelay ? avgDelay + 'ms' : '无'),
      level: isLow ? 'warn' : 'info',
      key: 'health-digest:' + groupName,
      cooldownSec: 1800,
    });
  }
  ctx.log('巡检完成: ' + groupName + ' 可用 ' + alive + '/' + items.length + '，平均延迟 ' + avgDelay + 'ms');
  return '可用 ' + alive + '/' + items.length + '，平均延迟 ' + avgDelay + 'ms';
}

function onCron(ctx) {
  runInspect(ctx);
}

function onAction(actionId, payload, ctx) {
  return { message: runInspect(ctx), refreshView: true };
}

function getView(ctx) {
  var d = ctx.storage.get('digest');
  if (!d) {
    return {
      alerts: [{ tone: 'info', text: '暂无巡检记录，请点击下方「立即执行巡检」。' }],
    };
  }
  var rate = d.total > 0 ? Math.round((d.alive / d.total) * 100) + '%' : '-';
  return {
    updatedAt: d.updatedAt,
    summary: [
      { label: '当前出口', value: String(d.currentNode || '-') },
      { label: '在线率', value: rate, hint: d.alive + '/' + d.total + ' 可用' },
      { label: '平均延迟', value: d.avgDelay ? d.avgDelay + ' ms' : '—' },
    ],
    tables: [
      {
        title: '节点连通性明细（' + d.groupName + '）',
        columns: ['节点', '状态', '延迟'],
        rows: (d.items || []).map(function (it) {
          var ok = it.delay > 0;
          return [
            { text: it.name },
            { text: ok ? '在线' : '超时', badge: ok ? (it.delay < 300 ? 'ok' : 'warn') : 'err' },
            { text: ok ? it.delay + ' ms' : '—', mono: true },
          ];
        }),
      },
    ],
  };
}
