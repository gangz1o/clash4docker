package plugins

// runtimePolyfills provides ES2020-2023 helpers commonly used in modern JS plugins inside Goja.
const runtimePolyfills = `
(function () {
  function def(target, name, fn) {
    if (target && typeof target[name] !== 'function') {
      Object.defineProperty(target, name, {
        value: fn,
        writable: true,
        configurable: true,
        enumerable: false,
      });
    }
  }
  def(String.prototype, 'replaceAll', function (search, replacement) {
    if (search instanceof RegExp) {
      if (!search.global) {
        throw new TypeError('String.prototype.replaceAll called with a non-global RegExp argument');
      }
      return this.replace(search, replacement);
    }
    var s = String(this);
    var find = String(search);
    if (find === '') {
      var rep = String(replacement);
      return rep + s.split('').join(rep) + rep;
    }
    if (typeof replacement === 'function') {
      var res = '';
      var pos = 0;
      while (true) {
        var idx = s.indexOf(find, pos);
        if (idx === -1) return res + s.slice(pos);
        res += s.slice(pos, idx) + String(replacement(find, idx, s));
        pos = idx + find.length;
      }
    }
    return s.split(find).join(String(replacement));
  });
  def(Array.prototype, 'at', function (n) {
    var len = this.length >>> 0;
    var k = Math.trunc(Number(n)) || 0;
    if (k < 0) k += len;
    return k < 0 || k >= len ? undefined : this[k];
  });
  def(String.prototype, 'at', function (n) {
    var s = String(this);
    var k = Math.trunc(Number(n)) || 0;
    if (k < 0) k += s.length;
    return k < 0 || k >= s.length ? undefined : s.charAt(k);
  });
  def(Array.prototype, 'findLast', function (predicate, thisArg) {
    for (var i = this.length - 1; i >= 0; i--) {
      if (predicate.call(thisArg, this[i], i, this)) return this[i];
    }
    return undefined;
  });
  def(Array.prototype, 'findLastIndex', function (predicate, thisArg) {
    for (var i = this.length - 1; i >= 0; i--) {
      if (predicate.call(thisArg, this[i], i, this)) return i;
    }
    return -1;
  });
  def(Object, 'hasOwn', function (obj, prop) {
    return Object.prototype.hasOwnProperty.call(obj, prop);
  });
  if (typeof globalThis.structuredClone !== 'function') {
    globalThis.structuredClone = function (val) {
      return val === undefined ? undefined : JSON.parse(JSON.stringify(val));
    };
  }
})();
`

const compileHelpersJS = `
(function () {
  return {
    ensureArray: function (obj, key) {
      if (!obj || typeof obj !== 'object') return [];
      if (!Array.isArray(obj[key])) obj[key] = [];
      return obj[key];
    },
    prependRules: function (config, rules) {
      if (!config || !Array.isArray(rules) || rules.length === 0) return;
      var existing = Array.isArray(config.rules) ? config.rules : [];
      var set = {};
      for (var i = 0; i < existing.length; i++) set[existing[i]] = true;
      var toAdd = [];
      for (var j = 0; j < rules.length; j++) {
        var r = String(rules[j] || '').trim();
        if (r && !set[r]) {
          toAdd.push(r);
          set[r] = true;
        }
      }
      config.rules = toAdd.concat(existing);
    },
    upsertRuleProvider: function (config, name, def) {
      if (!config || !name || !def) return;
      if (!config['rule-providers'] || typeof config['rule-providers'] !== 'object' || Array.isArray(config['rule-providers'])) {
        config['rule-providers'] = {};
      }
      config['rule-providers'][name] = def;
    },
    upsertProxyGroup: function (config, group, position) {
      if (!config || !group || !group.name) return;
      var list = Array.isArray(config['proxy-groups']) ? config['proxy-groups'] : [];
      var idx = -1;
      for (var i = 0; i < list.length; i++) {
        if (list[i] && list[i].name === group.name) { idx = i; break; }
      }
      if (idx >= 0) {
        list[idx] = group;
      } else if (position === 'top') {
        list.unshift(group);
      } else {
        list.push(group);
      }
      config['proxy-groups'] = list;
    },
    cleanDanglingGroupRefs: function (config) {
      if (!config || !Array.isArray(config['proxy-groups'])) return;
      var valid = { DIRECT: true, REJECT: true, 'REJECT-DROP': true, PASS: true, COMPATIBLE: true };
      var proxies = Array.isArray(config.proxies) ? config.proxies : [];
      for (var i = 0; i < proxies.length; i++) {
        if (proxies[i] && proxies[i].name) valid[proxies[i].name] = true;
      }
      var groups = config['proxy-groups'];
      for (var g = 0; g < groups.length; g++) {
        if (groups[g] && groups[g].name) valid[groups[g].name] = true;
      }
      for (var k = 0; k < groups.length; k++) {
        var grp = groups[k];
        if (!grp || !Array.isArray(grp.proxies)) continue;
        grp.proxies = grp.proxies.filter(function (n) { return !!valid[n]; });
        if (grp.proxies.length === 0 && (!Array.isArray(grp.use) || grp.use.length === 0) && !grp['include-all']) {
          grp.proxies = ['DIRECT'];
        }
      }
    }
  };
})();
`
