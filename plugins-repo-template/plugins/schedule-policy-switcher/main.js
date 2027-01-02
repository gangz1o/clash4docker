/// <reference path="../../types/glash-plugin.d.ts" />

var SKIP_BUILTIN = {
  DIRECT: true,
  REJECT: true,
  'REJECT-DROP': true,
  PASS: true,
  COMPATIBLE: true,
  __glash_probe__: true,
};

var MAX_HISTORY = 15;

function getClockInfo(offsetHours) {
  var off = Number(offsetHours);
  if (isNaN(off)) off = 8;
  off = Math.max(-12, Math.min(14, off));
  var shifted = new Date(Date.now() + off * 3600000);
  var hour = shifted.getUTCHours();
  var minute = shifted.getUTCMinutes();
  var hh = hour < 10 ? '0' + hour : String(hour);
  var mm = minute < 10 ? '0' + minute : String(minute);
  var sign = off >= 0 ? '+' : '';
  return {
    hour: hour,
    minute: minute,
    timeLabel: hh + ':' + mm + ' (UTC' + sign + off + ')',
  };
}

function getCurrentPeriod(hour, startHour, endHour) {
  var s = Math.max(0, Math.min(23, Math.floor(Number(startHour) || 0)));
  var e = Math.max(1, Math.min(24, Math.floor(Number(endHour) || 24)));
  if (s === e) return 'day';
  if (s < e) {
    return hour >= s && hour < e ? 'peak' : 'day';
  }
  // 跨午夜时段，例如 22 -> 2
  return hour >= s || hour < e ? 'peak' : 'day';
}

function parseBindings(rawList, ctx) {
  var out = [];
  if (!Array.isArray(rawList)) return out;
  for (var i = 0; i < rawList.length; i++) {
    var line = String(rawList[i] || '').trim();
    if (!line) continue;
    var parts = null;
    if (line.indexOf('=>') !== -1) parts = line.split('=>');
    else if (line.indexOf('->') !== -1) parts = line.split('->');
    else if (line.indexOf('=') !== -1) parts = line.split('=');
    if (!parts || parts.length < 2) {
      if (ctx && typeof ctx.warn === 'function') ctx.warn('跳过无效联动规则: ' + line);
      continue;
    }
    var gName = parts[0].trim();
    var target = parts.slice(1).join('=').trim();
    if (!gName || !target) continue;
    out.push({ group: gName, target: target });
  }
  return out;
}

function resolveMember(ctx, grp, targetExpr, preferLowestDelay) {
  var all = Array.isArray(grp.all) ? grp.all : [];
  var expr = String(targetExpr || '').trim();
  if (!expr) return { member: '', delay: -1, reason: '未指定目标' };

  // 1) 精确匹配（允许 DIRECT / REJECT 等内置项）
  for (var i = 0; i < all.length; i++) {
    if (all[i] === expr) {
      return { member: all[i], delay: -1, reason: '精确匹配' };
    }
  }

  // 2) 忽略大小写精确匹配
  var exprLower = expr.toLowerCase();
  for (var j = 0; j < all.length; j++) {
    if (String(all[j]).toLowerCase() === exprLower) {
      return { member: all[j], delay: -1, reason: '名称匹配' };
    }
  }

  // 3) 正则匹配（除非表达式明确包含 DIRECT/REJECT，否则排除内置项）
  var explicitBuiltin = /(^|\|)(DIRECT|REJECT|REJECT-DROP|PASS)(\||$)/i.test(expr);
  var re = null;
  try {
    re = new RegExp(expr, 'i');
  } catch (e) {
    return { member: '', delay: -1, reason: '正则语法错误: ' + e.message };
  }

  var matches = [];
  for (var k = 0; k < all.length; k++) {
    var name = all[k];
    if (!name) continue;
    if (!explicitBuiltin && SKIP_BUILTIN[name]) continue;
    if (re.test(name)) matches.push(name);
  }
  if (matches.length === 0) {
    return { member: '', delay: -1, reason: '未匹配到候选成员' };
  }
  if (matches.length === 1 || !preferLowestDelay || typeof ctx.mihomo.testDelay !== 'function') {
    return { member: matches[0], delay: -1, reason: '关键词命中' };
  }

  // 对前 10 个候选测速优选最低正延迟项
  var bestName = matches[0];
  var bestDelay = 999999;
  var limit = Math.min(matches.length, 10);
  for (var m = 0; m < limit; m++) {
    var d = ctx.mihomo.testDelay(matches[m], 'https://www.gstatic.com/generate_204', 2500);
    if (d > 0 && d < bestDelay) {
      bestDelay = d;
      bestName = matches[m];
    }
  }
  return {
    member: bestName,
    delay: bestDelay < 999999 ? bestDelay : -1,
    reason: bestDelay < 999999 ? '测速优选 (' + bestDelay + 'ms)' : '关键词命中（测速无响应回退首项）',
  };
}

function modeLabel(mode, customName) {
  if (mode === 'day') return '日常/省流模式';
  if (mode === 'peak') return '晚高峰/专线模式';
  if (mode === 'custom') return customName || '自定义场景';
  return mode;
}

function applyMode(ctx, mode, isManual) {
  var s = ctx.settings || {};
  var mainGroup = String(s.targetGroup || '').trim();
  var peakStart = s.peakStartHour !== undefined ? Number(s.peakStartHour) : 19;
  var peakEnd = s.peakEndHour !== undefined ? Number(s.peakEndHour) : 24;
  var tzOff = s.timezoneOffset !== undefined ? Number(s.timezoneOffset) : 8;
  var preferLowestDelay = s.preferLowestDelay !== false;
  var respectManual = s.respectManualOverride !== false;
  var customName = String(s.customSceneName || '🎮 游戏/流媒体场景').trim() || '🎮 游戏/流媒体场景';

  var clock = getClockInfo(tzOff);
  var currentPeriod = getCurrentPeriod(clock.hour, peakStart, peakEnd);
  var prevState = ctx.storage.get('state') || {};
  var history = Array.isArray(prevState.history) ? prevState.history.slice(0, MAX_HISTORY) : [];

  var targetMode = mode;
  if (targetMode === 'schedule') {
    if (!isManual && respectManual && prevState.manualLockPeriod && prevState.manualLockPeriod === currentPeriod) {
      var skipMsg = '当前处于手动锁定期（' + modeLabel(prevState.lastMode, customName) + '），本时段跳过自动切换';
      ctx.log(skipMsg);
      return skipMsg;
    }
    targetMode = currentPeriod;
  }

  var bindings = [];
  if (targetMode === 'day') {
    if (!mainGroup) throw new Error('请先选择主调度策略组');
    if (String(s.dayTarget || '').trim()) {
      bindings.push({ group: mainGroup, target: String(s.dayTarget).trim() });
    }
    bindings = bindings.concat(parseBindings(s.dayExtraBindings, ctx));
  } else if (targetMode === 'peak') {
    if (!mainGroup) throw new Error('请先选择主调度策略组');
    if (String(s.peakTarget || '').trim()) {
      bindings.push({ group: mainGroup, target: String(s.peakTarget).trim() });
    }
    bindings = bindings.concat(parseBindings(s.peakExtraBindings, ctx));
  } else if (targetMode === 'custom') {
    bindings = parseBindings(s.customSceneBindings, ctx);
    if (bindings.length === 0) {
      throw new Error('请先在配置中填写至少一条「自定义场景批量切换规则」');
    }
  }

  if (bindings.length === 0) {
    throw new Error('当前模式未配置任何有效的切换目标');
  }

  var allProxies = ctx.mihomo.getProxies();
  var switchedCount = 0;
  var keptCount = 0;
  var skippedMsgs = [];
  var managedGroups = Array.isArray(prevState.managedGroups) ? prevState.managedGroups.slice() : [];
  var mgSeen = {};
  for (var mg = 0; mg < managedGroups.length; mg++) mgSeen[managedGroups[mg]] = true;
  if (mainGroup && !mgSeen[mainGroup]) {
    managedGroups.unshift(mainGroup);
    mgSeen[mainGroup] = true;
  }

  var details = [];
  for (var i = 0; i < bindings.length; i++) {
    var b = bindings[i];
    if (!mgSeen[b.group]) {
      managedGroups.push(b.group);
      mgSeen[b.group] = true;
    }
    var grp = allProxies[b.group];
    if (!grp || !Array.isArray(grp.all)) {
      skippedMsgs.push('未找到组「' + b.group + '」');
      continue;
    }
    if (grp.type !== 'Selector') {
      skippedMsgs.push('组「' + b.group + '」不是 Selector');
      continue;
    }
    var pick = resolveMember(ctx, grp, b.target, preferLowestDelay);
    if (!pick.member) {
      skippedMsgs.push('组「' + b.group + '」' + pick.reason);
      continue;
    }
    if (grp.now === pick.member) {
      keptCount++;
      details.push(b.group + ' 保持 ' + pick.member);
      continue;
    }
    ctx.mihomo.selectProxy(b.group, pick.member);
    switchedCount++;
    details.push(b.group + ': ' + (grp.now || '-') + ' → ' + pick.member);
    history.unshift({
      time: ctx.now(),
      mode: modeLabel(targetMode, customName),
      group: b.group,
      from: grp.now || '-',
      to: pick.member,
      reason: isManual ? '手动 · ' + pick.reason : '定时 · ' + pick.reason,
    });
  }
  if (history.length > MAX_HISTORY) history = history.slice(0, MAX_HISTORY);

  var nextLock = prevState.manualLockPeriod || '';
  if (isManual) {
    if (mode === 'schedule') nextLock = '';
    else nextLock = currentPeriod;
  } else if (prevState.manualLockPeriod && prevState.manualLockPeriod !== currentPeriod) {
    nextLock = '';
  }

  var label = modeLabel(targetMode, customName);
  var summary = label + '已执行：切换 ' + switchedCount + ' 组，保持 ' + keptCount + ' 组' +
    (skippedMsgs.length > 0 ? '（跳过：' + skippedMsgs.join('；') + '）' : '');

  ctx.storage.set('state', {
    updatedAt: ctx.now(),
    lastClock: clock.timeLabel,
    lastPeriod: currentPeriod,
    lastMode: targetMode,
    manualLockPeriod: nextLock,
    managedGroups: managedGroups,
    lastMessage: summary,
    history: history,
  });

  if (switchedCount > 0 || skippedMsgs.length > 0) ctx.log(summary);
  return summary;
}

function onCron(ctx) {
  applyMode(ctx, 'schedule', false);
}

function onAction(actionId, payload, ctx) {
  var msg;
  if (actionId === 'switch-day') msg = applyMode(ctx, 'day', true);
  else if (actionId === 'switch-peak') msg = applyMode(ctx, 'peak', true);
  else if (actionId === 'switch-custom') msg = applyMode(ctx, 'custom', true);
  else msg = applyMode(ctx, 'schedule', true);
  return { message: msg, refreshView: true };
}

function getView(ctx) {
  var s = ctx.settings || {};
  var peakStart = s.peakStartHour !== undefined ? Number(s.peakStartHour) : 19;
  var peakEnd = s.peakEndHour !== undefined ? Number(s.peakEndHour) : 24;
  var tzOff = s.timezoneOffset !== undefined ? Number(s.timezoneOffset) : 8;
  var customName = String(s.customSceneName || '🎮 游戏/流媒体场景').trim() || '🎮 游戏/流媒体场景';
  var clock = getClockInfo(tzOff);
  var currentPeriod = getCurrentPeriod(clock.hour, peakStart, peakEnd);

  var dynamicActions = [
    { id: 'apply-schedule', label: '按当前时段立即执行', description: '根据当前时间自动切换至日常或晚高峰目标' },
    { id: 'switch-day', label: '切至日常/省流模式', description: '立即应用日常时段策略组配置' },
    { id: 'switch-peak', label: '切至晚高峰/专线模式', description: '立即应用晚高峰专线策略组配置' },
    { id: 'switch-custom', label: customName, description: '立即应用自定义场景的批量策略组切换规则' },
  ];

  var st = ctx.storage.get('state') || {};
  var alerts = [];
  if (st.manualLockPeriod && st.manualLockPeriod === currentPeriod) {
    alerts.push({
      tone: 'warn',
      text: '当前时段已处于手动场景锁定状态（' + modeLabel(st.lastMode, customName) + '），进入下一时段后自动恢复定时调度。',
    });
  } else if (st.lastMessage) {
    alerts.push({ tone: 'info', text: st.lastMessage });
  } else {
    alerts.push({ tone: 'info', text: '尚未执行过策略调度，点击下方按钮可立即应用或切换场景。' });
  }

  var managedGroups = Array.isArray(st.managedGroups) && st.managedGroups.length > 0
    ? st.managedGroups.slice()
    : [];
  var mainGroup = String(s.targetGroup || '').trim();
  if (mainGroup && managedGroups.indexOf(mainGroup) === -1) managedGroups.unshift(mainGroup);
  var extraList = []
    .concat(parseBindings(s.dayExtraBindings, null))
    .concat(parseBindings(s.peakExtraBindings, null))
    .concat(parseBindings(s.customSceneBindings, null));
  for (var ei = 0; ei < extraList.length; ei++) {
    if (managedGroups.indexOf(extraList[ei].group) === -1) managedGroups.push(extraList[ei].group);
  }

  var allProxies = {};
  if (ctx.mihomo && typeof ctx.mihomo.getProxies === 'function') {
    try {
      allProxies = ctx.mihomo.getProxies() || {};
    } catch (e) {
      allProxies = {};
    }
  }

  var statusRows = managedGroups.map(function (gName) {
    var grp = allProxies[gName];
    if (!grp) {
      return [
        { text: gName },
        { text: '未找到', badge: 'err' },
        { text: '—' },
      ];
    }
    return [
      { text: gName },
      { text: grp.type || '未知', badge: grp.type === 'Selector' ? 'ok' : 'warn' },
      { text: String(grp.now || '—') },
    ];
  });

  var tables = [
    {
      title: '受管策略组实时状态',
      columns: ['策略组', '类型', '当前选中'],
      rows: statusRows,
    },
  ];

  var history = Array.isArray(st.history) ? st.history : [];
  if (history.length > 0) {
    tables.push({
      title: '最近切换记录',
      columns: ['时间', '场景', '策略组', '变更明细', '触发原因'],
      rows: history.map(function (h) {
        var shortTime = String(h.time || '').replace('T', ' ').slice(0, 19);
        return [
          { text: shortTime, mono: true },
          { text: h.mode || '-' },
          { text: h.group || '-' },
          { text: (h.from || '-') + ' → ' + (h.to || '-') },
          { text: h.reason || '-' },
        ];
      }),
    });
  }

  return {
    updatedAt: st.updatedAt || ctx.now(),
    summary: [
      { label: '当前时钟', value: clock.timeLabel },
      { label: '所处时段', value: currentPeriod === 'peak' ? '晚高峰时段' : '日常时段', tone: currentPeriod === 'peak' ? 'warn' : 'ok', hint: peakStart + ':00–' + peakEnd + ':00' },
      { label: '上次模式', value: st.lastMode ? modeLabel(st.lastMode, customName) : '尚未执行' },
    ],
    alerts: alerts,
    tables: tables,
    actions: dynamicActions,
  };
}
