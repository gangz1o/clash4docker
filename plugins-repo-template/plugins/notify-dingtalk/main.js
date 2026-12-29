function onNotify(event, ctx) {
  var s = ctx.settings || {};
  var baseUrl = String(s.webhookUrl || '').trim();
  if (!baseUrl) {
    throw new Error('请先配置钉钉机器人 Webhook URL');
  }

  var targetUrl = baseUrl;
  var secret = String(s.secret || '').trim();
  if (secret) {
    var ts = String(Date.now());
    var signRaw = ctx.hash.hmacSha256Base64(secret, ts + '\n' + secret);
    var sep = baseUrl.indexOf('?') === -1 ? '?' : '&';
    targetUrl = baseUrl + sep + 'timestamp=' + ts + '&sign=' + encodeURIComponent(signRaw);
  }

  var kw = String(s.keyword || '').trim();
  var title = (kw ? '[' + kw + '] ' : '') + (event.title || 'glash 通知');
  var body = {
    msgtype: 'markdown',
    markdown: {
      title: title,
      text: '### ' + title + '\n\n' + (event.message || ''),
    },
  };

  var resp = ctx.http.request({
    url: targetUrl,
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: body,
    timeoutMs: 10000,
    proxy: 'direct',
  });

  if (!resp.ok) {
    throw new Error('钉钉接口请求失败: HTTP ' + resp.status + ' ' + (resp.error || resp.body || ''));
  }
  try {
    var parsed = JSON.parse(resp.body || '{}');
    if (parsed.errcode && parsed.errcode !== 0) {
      throw new Error('钉钉返回错误 (' + parsed.errcode + '): ' + parsed.errmsg);
    }
  } catch (e) {
    if (String(e.message || '').indexOf('钉钉返回错误') !== -1) throw e;
  }
  ctx.log('已推送钉钉通知:', title);
}
