/// <reference path="../../types/glash-plugin.d.ts" />

var PROBE_HEADERS = {
  'User-Agent': 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36',
  'Accept-Language': 'en-US,en;q=0.9',
};

var SKIP_BUILTIN = {
  DIRECT: true,
  REJECT: true,
  'REJECT-DROP': true,
  PASS: true,
  COMPATIBLE: true,
  __glash_probe__: true,
};

var BLOCKED_AI_REGIONS = {
  CN: true,
  HK: true,
  RU: true,
  MO: true,
  BY: true,
  IR: true,
  KP: true,
  SY: true,
  CU: true,
  VE: true,
};

var BLOCKED_CLAUDE_REGIONS = {
  CN: true,
  HK: true,
  RU: true,
  MO: true,
  BY: true,
  IR: true,
  KP: true,
  SY: true,
  CU: true,
};

var SERVICE_LABELS = {
  chatgpt: 'ChatGPT',
  claude: 'Claude',
  gemini: 'Gemini',
  netflix: 'Netflix',
  youtube: 'YouTube',
};

var MAX_PROXY_BUDGET = 100;
var MAX_HISTORY = 15;

function checkFatalProbeError(resp) {
  if (!resp || resp.status !== 0 || !resp.error) return;
  var msg = String(resp.error);
  if (msg.indexOf('隔离探测通道尚未就绪') !== -1 || msg.indexOf('Mihomo 内核未运行') !== -1) {
    throw new Error(msg);
  }
}

function resolveCurrentLeaf(allProxies, name) {
  var cur = name;
  var visited = {};
  for (var depth = 0; depth < 8; depth++) {
    if (!cur || visited[cur]) break;
    visited[cur] = true;
    var meta = allProxies[cur];
    if (!meta || !meta.now) break;
    if (SKIP_BUILTIN[meta.now]) return meta.now;
    cur = meta.now;
  }
  return cur;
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

function probeSingleService(ctx, leafNode, svc, budget) {
  if (budget.used >= MAX_PROXY_BUDGET) {
    return { pass: false, text: '预算已满', badge: 'muted', transportErr: false, budgetExceeded: true };
  }
  budget.used++;

  if (svc === 'chatgpt') {
    var r = ctx.http.requestThroughNode(leafNode, {
      url: 'https://chatgpt.com/cdn-cgi/trace',
      headers: PROBE_HEADERS,
      timeoutMs: 6000,
    });
    checkFatalProbeError(r);
    if (r.status === 403 || r.status === 451) {
      return { pass: false, text: '拦截 (' + r.status + ')', badge: 'warn', transportErr: false };
    }
    if (!r.ok) {
      return { pass: false, text: r.status === 0 ? '超时/离线' : '失败 (' + r.status + ')', badge: 'err', transportErr: r.status === 0 };
    }
    var m = String(r.body || '').match(/loc=([A-Z]{2})/);
    var loc = m ? m[1] : '';
    if (loc && BLOCKED_AI_REGIONS[loc]) {
      return { pass: false, text: '受限 (' + loc + ')', badge: 'warn', transportErr: false };
    }
    return { pass: true, text: loc ? '支持 (' + loc + ')' : '支持', badge: 'ok', transportErr: false };
  }

  if (svc === 'claude') {
    var r2 = ctx.http.requestThroughNode(leafNode, {
      url: 'https://claude.ai/cdn-cgi/trace',
      headers: PROBE_HEADERS,
      timeoutMs: 6000,
    });
    checkFatalProbeError(r2);
    if (r2.status === 403 || r2.status === 451) {
      return { pass: false, text: '拦截 (' + r2.status + ')', badge: 'warn', transportErr: false };
    }
    if (!r2.ok) {
      return { pass: false, text: r2.status === 0 ? '超时/离线' : '失败 (' + r2.status + ')', badge: 'err', transportErr: r2.status === 0 };
    }
    var m2 = String(r2.body || '').match(/loc=([A-Z]{2})/);
    var loc2 = m2 ? m2[1] : '';
    if (loc2 && BLOCKED_CLAUDE_REGIONS[loc2]) {
      return { pass: false, text: '受限 (' + loc2 + ')', badge: 'warn', transportErr: false };
    }
    return { pass: true, text: loc2 ? '支持 (' + loc2 + ')' : '支持', badge: 'ok', transportErr: false };
  }

  if (svc === 'gemini') {
    var r3 = ctx.http.requestThroughNode(leafNode, {
      url: 'https://gemini.google.com/',
      headers: PROBE_HEADERS,
      timeoutMs: 6500,
    });
    checkFatalProbeError(r3);
    if (r3.status === 403 || r3.status === 451) {
      return { pass: false, text: '拦截 (' + r3.status + ')', badge: 'warn', transportErr: false };
    }
    if (!r3.ok) {
      return { pass: false, text: r3.status === 0 ? '超时/离线' : '失败 (' + r3.status + ')', badge: 'err', transportErr: r3.status === 0 };
    }
    var gBody = String(r3.body || '');
    if (
      gBody.indexOf("isn't currently supported") !== -1 ||
      gBody.indexOf('not available in your country') !== -1 ||
      gBody.indexOf('Unsupported country') !== -1
    ) {
      return { pass: false, text: '地区受限', badge: 'warn', transportErr: false };
    }
    return { pass: true, text: '支持', badge: 'ok', transportErr: false };
  }

  if (svc === 'netflix') {
    var r4 = ctx.http.requestThroughNode(leafNode, {
      url: 'https://www.netflix.com/title/81280792',
      headers: PROBE_HEADERS,
      timeoutMs: 6000,
      followRedirects: false,
    });
    checkFatalProbeError(r4);
    if (r4.status === 200 || r4.status === 301 || r4.status === 302) {
      return { pass: true, text: '全解锁', badge: 'ok', transportErr: false };
    }
    if (r4.status === 404) {
      return { pass: false, text: '仅自制剧', badge: 'info', transportErr: false };
    }
    if (r4.status === 403) {
      return { pass: false, text: '未解锁', badge: 'warn', transportErr: false };
    }
    return { pass: false, text: r4.status === 0 ? '超时/离线' : '失败 (' + r4.status + ')', badge: 'err', transportErr: r4.status === 0 };
  }

  if (svc === 'youtube') {
    var r5 = ctx.http.requestThroughNode(leafNode, {
      url: 'https://www.youtube.com/premium',
      headers: PROBE_HEADERS,
      timeoutMs: 6000,
    });
    checkFatalProbeError(r5);
    if (!r5.ok) {
      return { pass: false, text: r5.status === 0 ? '超时/离线' : '失败 (' + r5.status + ')', badge: 'err', transportErr: r5.status === 0 };
    }
    var yBody = String(r5.body || '');
    if (yBody.indexOf('is not available in your country') !== -1) {
      return { pass: false, text: '不支持', badge: 'warn', transportErr: false };
    }
    var glMatch = yBody.match(/"INNERTUBE_CONTEXT_GL":"([A-Z]{2})"/);
    var gl = glMatch ? glMatch[1] : '';
    return { pass: true, text: gl ? '支持 (' + gl + ')' : '支持', badge: 'ok', transportErr: false };
  }

  return { pass: false, text: '未知平台', badge: 'muted', transportErr: false };
}

function probeMember(ctx, member, leafNode, services, delayMs, budget) {
  var results = {};
  var passedAll = true;
  var failReason = '';
  var budgetExceeded = false;

  for (var i = 0; i < services.length; i++) {
    var svc = services[i];
    if (!passedAll) {
      results[svc] = { text: '已短路跳过', badge: 'muted' };
      continue;
    }
    var res = probeSingleService(ctx, leafNode, svc, budget);
    results[svc] = { text: res.text, badge: res.badge };
    if (res.budgetExceeded) {
      passedAll = false;
      failReason = '请求预算达到上限';
      budgetExceeded = true;
      continue;
    }
    if (!res.pass) {
      passedAll = false;
      failReason = (SERVICE_LABELS[svc] || svc) + ' ' + res.text;
      if (res.transportErr && typeof ctx.mihomo.testDelay === 'function') {
        var aliveDelay = ctx.mihomo.testDelay(leafNode, 'https://www.gstatic.com/generate_204', 2500);
        if (aliveDelay <= 0) {
          results[svc] = { text: '节点离线', badge: 'err' };
          failReason = '节点离线';
        }
      }
    }
  }

  return {
    member: member,
    leafNode: leafNode,
    delayMs: delayMs,
    passedAll: passedAll,
    failReason: failReason,
    budgetExceeded: budgetExceeded,
    results: results,
  };
}

function runGuard(ctx, forceReselect) {
  var s = ctx.settings || {};
  var groupName = String(s.targetGroup || '').trim();
  if (!groupName) {
    throw new Error('请先在插件配置中选择要守护的策略组');
  }
  var services = Array.isArray(s.requiredServices) && s.requiredServices.length > 0
    ? s.requiredServices
    : ['chatgpt', 'claude'];
  var maxCandidates = Math.min(Math.max(Number(s.maxProbeCandidates) || 8, 1), 20);
  var preferLowDelay = s.preferLowDelay !== false;
  var notifyOnSwitch = s.notifyOnSwitch !== false;
  var excludeRe = buildExcludeRegex(s.excludePattern, ctx);

  var allProxies = ctx.mihomo.getProxies();
  var grp = allProxies[groupName];
  if (!grp || !Array.isArray(grp.all)) {
    throw new Error('未找到策略组: ' + groupName);
  }
  if (grp.type !== 'Selector') {
    throw new Error('策略组「' + groupName + '」类型为 ' + (grp.type || '未知') + '，自愈插件仅支持手动选择（Selector）策略组');
  }

  var prevState = ctx.storage.get('state') || {};
  var history = Array.isArray(prevState.history) ? prevState.history.slice(0, MAX_HISTORY) : [];
  var switchCount = Number(prevState.switchCount) || 0;

  var currentMember = grp.now || '';
  var currentLeaf = currentMember ? resolveCurrentLeaf(allProxies, currentMember) : '';
  var budget = { used: 0 };
  var probedRows = [];
  var status = 'healthy';
  var finalMember = currentMember;
  var finalLeaf = currentLeaf;
  var summaryMsg = '';

  if (!forceReselect && currentMember && !SKIP_BUILTIN[currentLeaf]) {
    var curDelay = typeof ctx.mihomo.testDelay === 'function'
      ? ctx.mihomo.testDelay(currentLeaf, 'https://www.gstatic.com/generate_204', 3500)
      : -1;
    var curProbe = probeMember(ctx, currentMember, currentLeaf, services, curDelay, budget);
    curProbe.note = curProbe.passedAll ? '当前健康' : '当前失效';
    probedRows.push(curProbe);

    if (curProbe.passedAll) {
      summaryMsg = '当前节点「' + currentMember + '」全部 ' + services.length + ' 项解锁正常';
      var healthyState = {
        updatedAt: ctx.now(),
        groupName: groupName,
        currentMember: currentMember,
        currentLeaf: currentLeaf,
        status: 'healthy',
        requiredServices: services,
        probedRows: probedRows,
        switchCount: switchCount,
        history: history,
        lastMessage: summaryMsg,
      };
      ctx.storage.set('state', healthyState);
      ctx.log(summaryMsg);
      return summaryMsg;
    }
    ctx.warn('当前节点「' + currentMember + '」解锁失效（' + curProbe.failReason + '），开始探测候选节点');
  }

  // 收集可直接传递给 selectProxy 的 Selector 成员列表
  var candidates = [];
  for (var i = 0; i < grp.all.length; i++) {
    var member = grp.all[i];
    if (!member || SKIP_BUILTIN[member]) continue;
    if (!forceReselect && member === currentMember) continue;
    if (excludeRe && excludeRe.test(member)) continue;
    var leaf = resolveCurrentLeaf(allProxies, member);
    if (!leaf || SKIP_BUILTIN[leaf]) continue;
    candidates.push({ member: member, leaf: leaf, delay: -1 });
  }

  if (preferLowDelay && typeof ctx.mihomo.testDelay === 'function' && candidates.length > 1) {
    for (var d = 0; d < candidates.length && d < 25; d++) {
      candidates[d].delay = ctx.mihomo.testDelay(candidates[d].leaf, 'https://www.gstatic.com/generate_204', 3000);
    }
    candidates.sort(function (a, b) {
      var da = a.delay > 0 ? a.delay : 999999;
      var db = b.delay > 0 ? b.delay : 999999;
      return da - db;
    });
  }

  var picked = null;
  var limit = Math.min(candidates.length, maxCandidates);
  for (var c = 0; c < limit; c++) {
    if (budget.used >= MAX_PROXY_BUDGET) {
      ctx.warn('已达到单次代理探测预算上限（' + MAX_PROXY_BUDGET + '），停止继续探测');
      break;
    }
    var cand = candidates[c];
    var probeDelay = cand.delay;
    if (probeDelay <= 0 && !preferLowDelay && typeof ctx.mihomo.testDelay === 'function') {
      probeDelay = ctx.mihomo.testDelay(cand.leaf, 'https://www.gstatic.com/generate_204', 3000);
    }
    var pRes = probeMember(ctx, cand.member, cand.leaf, services, probeDelay, budget);
    if (pRes.budgetExceeded) break;
    if (pRes.passedAll) {
      pRes.note = '已选为新出口';
      probedRows.push(pRes);
      picked = pRes;
      break;
    }
    pRes.note = pRes.failReason || '未通过';
    probedRows.push(pRes);
  }

  if (picked) {
    if (picked.member !== currentMember) {
      ctx.mihomo.selectProxy(groupName, picked.member);
      switchCount++;
      history.unshift({
        time: ctx.now(),
        from: currentMember || '-',
        to: picked.member,
        reason: forceReselect ? '手动强制重选最优节点' : (probedRows[0] && probedRows[0].failReason ? probedRows[0].failReason : '解锁掉线自愈'),
        delay: picked.delayMs > 0 ? picked.delayMs + ' ms' : '—',
        status: 'switched',
      });
      if (history.length > MAX_HISTORY) history = history.slice(0, MAX_HISTORY);
      status = 'switched';
      finalMember = picked.member;
      finalLeaf = picked.leafNode;
      summaryMsg = '已自愈切换：「' + (currentMember || '-') + '」→「' + picked.member + '」';
      if (notifyOnSwitch && ctx.notify) {
        ctx.notify.send({
          title: '🛡️ 解锁自愈已切换：' + groupName,
          message: '原节点：' + (currentMember || '-') + '\n新节点：' + picked.member + '\n校验平台：' + services.join(', ') + (picked.delayMs > 0 ? '\n延迟：' + picked.delayMs + 'ms' : ''),
          level: 'info',
          key: 'unlock-guard-switch:' + groupName,
          cooldownSec: 300,
        });
      }
    } else {
      status = 'healthy';
      finalMember = picked.member;
      finalLeaf = picked.leafNode;
      summaryMsg = '重选完成，当前节点「' + picked.member + '」仍为最优解锁节点';
    }
    ctx.log(summaryMsg);
  } else {
    status = 'degraded';
    summaryMsg = '未能找到满足全部 ' + services.length + ' 项解锁条件的候选节点（已探测 ' + probedRows.length + ' 个）';
    history.unshift({
      time: ctx.now(),
      from: currentMember || '-',
      to: '无可用候选',
      reason: summaryMsg,
      delay: '—',
      status: 'degraded',
    });
    if (history.length > MAX_HISTORY) history = history.slice(0, MAX_HISTORY);
    ctx.warn(summaryMsg);
    if (notifyOnSwitch && ctx.notify) {
      ctx.notify.send({
        title: '⚠️ 解锁自愈告警：' + groupName,
        message: '策略组「' + groupName + '」当前节点失效，且探测的候选节点均未通过 ' + services.join(', ') + ' 解锁检测。',
        level: 'warn',
        key: 'unlock-guard-fail:' + groupName,
        cooldownSec: 1800,
      });
    }
  }

  ctx.storage.set('state', {
    updatedAt: ctx.now(),
    groupName: groupName,
    currentMember: finalMember,
    currentLeaf: finalLeaf,
    status: status,
    requiredServices: services,
    probedRows: probedRows,
    switchCount: switchCount,
    history: history,
    lastMessage: summaryMsg,
  });

  return summaryMsg;
}

function onCron(ctx) {
  runGuard(ctx, false);
}

function onAction(actionId, payload, ctx) {
  var force = actionId === 'force-reselect';
  var msg = runGuard(ctx, force);
  return { message: msg, refreshView: true };
}

function getView(ctx) {
  var st = ctx.storage.get('state');
  if (!st || !st.groupName) {
    return {
      alerts: [{ tone: 'info', text: '尚未执行过解锁自愈检测，点击下方「立即检测并自愈」即可开始守护。' }],
    };
  }

  var statusMap = {
    healthy: { text: '解锁健康', tone: 'ok' },
    switched: { text: '已自动自愈', tone: 'info' },
    degraded: { text: '无可用候选', tone: 'err' },
  };
  var sMeta = statusMap[st.status] || { text: '待检测', tone: 'neutral' };
  var services = Array.isArray(st.requiredServices) ? st.requiredServices : [];
  var alerts = [];
  if (st.lastMessage) {
    alerts.push({
      tone: st.status === 'degraded' ? 'err' : (st.status === 'switched' ? 'ok' : 'info'),
      text: st.lastMessage,
    });
  }

  var probeCols = ['节点', '延迟']
    .concat(services.map(function (k) { return SERVICE_LABELS[k] || k.toUpperCase(); }))
    .concat(['结果']);
  var probeRows = (st.probedRows || []).map(function (row) {
    var cells = [
      { text: row.member || '-' },
      { text: row.delayMs > 0 ? row.delayMs + ' ms' : '—', mono: true },
    ];
    for (var j = 0; j < services.length; j++) {
      var cell = (row.results && row.results[services[j]]) || { text: '-', badge: 'muted' };
      cells.push({ text: cell.text, badge: cell.badge });
    }
    cells.push({ text: row.note || (row.passedAll ? '通过' : '失效'), badge: row.passedAll ? 'ok' : 'warn' });
    return cells;
  });

  var tables = [
    {
      title: '最近探测明细（' + st.groupName + '）',
      columns: probeCols,
      rows: probeRows,
    },
  ];

  var history = Array.isArray(st.history) ? st.history : [];
  if (history.length > 0) {
    tables.push({
      title: '最近自愈切换日志',
      columns: ['时间', '原节点', '切换至', '原因', '状态'],
      rows: history.map(function (h) {
        var shortTime = String(h.time || '').replace('T', ' ').slice(0, 19);
        return [
          { text: shortTime, mono: true },
          { text: h.from || '-' },
          { text: h.to || '-' },
          { text: h.reason || '-' },
          { text: h.status === 'switched' ? '已切换' : '告警', badge: h.status === 'switched' ? 'ok' : 'err' },
        ];
      }),
    });
  }

  return {
    updatedAt: st.updatedAt,
    summary: [
      { label: '当前节点', value: String(st.currentMember || '-'), hint: st.groupName },
      { label: '健康状态', value: sMeta.text, tone: sMeta.tone },
      { label: '累计自愈', value: String(st.switchCount || 0) + ' 次' },
      { label: '守护平台', value: String(services.length) + ' 项', hint: services.join(' / ') },
    ],
    alerts: alerts,
    tables: tables,
  };
}
