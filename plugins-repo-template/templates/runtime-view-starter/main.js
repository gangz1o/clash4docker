/// <reference path="../../types/glash-plugin.d.ts" />

function runTask(ctx) {
  var s = ctx.settings || {};
  var groupName = String(s.targetGroup || '').trim();
  if (!groupName) {
    throw new Error('请先在插件配置中选择观察策略组');
  }

  var proxies = ctx.mihomo.getProxies();
  var grp = proxies[groupName];
  if (!grp || !Array.isArray(grp.all)) {
    throw new Error('未找到策略组: ' + groupName);
  }

  var rows = [];
  for (var i = 0; i < grp.all.length && rows.length < 20; i++) {
    var name = grp.all[i];
    var delay = ctx.mihomo.testDelay(name, 'https://www.gstatic.com/generate_204', 4000);
    rows.push({ name: name, delay: delay });
  }

  var snapshot = {
    updatedAt: ctx.now(),
    groupName: groupName,
    current: grp.now || '-',
    rows: rows,
  };
  ctx.storage.set('snapshot', snapshot);

  if (s.notifyWhenDone) {
    ctx.notify.send({
      title: ctx.plugin.name + ' 执行完成',
      message: '策略组「' + groupName + '」共检测 ' + rows.length + ' 项，当前节点：' + snapshot.current,
      level: 'info',
      key: ctx.plugin.id + ':' + groupName,
      cooldownSec: 300,
    });
  }

  ctx.log('巡检完成: ' + groupName + ' (' + rows.length + ' 项)');
  return '已完成 ' + rows.length + ' 项检测';
}

function onCron(ctx) {
  runTask(ctx);
}

function onAction(actionId, payload, ctx) {
  var msg = runTask(ctx);
  return { message: msg, refreshView: true };
}

function getView(ctx) {
  var snap = ctx.storage.get('snapshot');
  if (!snap) {
    return {
      alerts: [{ tone: 'info', text: '暂无数据，请点击底部「立即执行一次」开始。' }],
      tables: [{ title: '巡检结果', columns: ['节点', '状态', '延迟'], rows: [] }],
    };
  }
  return {
    updatedAt: snap.updatedAt,
    summary: [
      { label: '策略组', value: String(snap.groupName) },
      { label: '当前节点', value: String(snap.current) },
      { label: '检测数', value: String(snap.rows.length) },
    ],
    tables: [
      {
        title: '节点明细',
        columns: ['节点', '状态', '延迟'],
        rows: snap.rows.map(function (r) {
          var ok = r.delay > 0;
          return [
            { text: r.name },
            { text: ok ? '在线' : '超时', badge: ok ? 'ok' : 'err' },
            { text: ok ? r.delay + ' ms' : '—', mono: true },
          ];
        }),
      },
    ],
  };
}
