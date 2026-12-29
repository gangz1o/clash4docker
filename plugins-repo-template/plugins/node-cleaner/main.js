function extractMultiplier(name) {
  var m = String(name).match(/(\d+(?:\.\d+)?)\s*(?:x|X|倍)/);
  return m ? parseFloat(m[1]) : 1;
}

function onCompile(config, ctx) {
  var s = ctx.settings || {};
  var rawProxies = Array.isArray(config.proxies) ? config.proxies : [];
  if (rawProxies.length === 0) return config;

  var keywords = Array.isArray(s.excludeKeywords) ? s.excludeKeywords : [];
  var maxMult = Number(s.maxMultiplier) || 0;
  var forceUDP = s.forceUDP !== false;

  var kept = [];
  var removedCount = 0;

  for (var i = 0; i < rawProxies.length; i++) {
    var p = rawProxies[i];
    if (!p || !p.name) continue;
    var drop = false;
    for (var k = 0; k < keywords.length; k++) {
      var kw = String(keywords[k] || '').trim();
      if (kw && p.name.indexOf(kw) !== -1) {
        drop = true;
        break;
      }
    }
    if (!drop && maxMult > 0 && extractMultiplier(p.name) > maxMult) {
      drop = true;
    }
    if (drop) {
      removedCount++;
      continue;
    }
    if (forceUDP) p.udp = true;
    kept.push(p);
  }

  if (kept.length > 0) {
    config.proxies = kept;
    ctx.helpers.cleanDanglingGroupRefs(config);
  }

  ctx.log('[' + (ctx.profileName || 'profile') + '] 保留 ' + kept.length + ' 个节点，过滤 ' + removedCount + ' 个无效/高倍率节点');
  return config;
}
