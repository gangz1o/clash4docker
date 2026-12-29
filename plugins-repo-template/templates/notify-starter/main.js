/// <reference path="../../types/glash-plugin.d.ts" />

/**
 * 通知渠道钩子：当 Glash 发生告警或用户点击「测试通知」时调用。
 * event 包含 { category, level, title, message, timestamp }。
 */
function onNotify(event, ctx) {
  var s = ctx.settings || {};
  var url = String(s.endpointUrl || '').trim();
  if (!url) {
    throw new Error('请先配置推送接口 URL');
  }

  var headers = { 'Content-Type': 'application/json' };
  if (s.token) {
    headers.Authorization = 'Bearer ' + String(s.token).trim();
  }

  var resp = ctx.http.request({
    url: url,
    method: 'POST',
    headers: headers,
    body: {
      source: 'glash',
      category: event.category,
      level: event.level,
      title: event.title,
      message: event.message,
      timestamp: event.timestamp,
    },
    timeoutMs: 10000,
    proxy: 'auto',
  });

  if (!resp.ok) {
    throw new Error('推送失败: HTTP ' + resp.status + ' ' + (resp.error || resp.body || ''));
  }
  ctx.log('通知推送成功:', event.title);
}
