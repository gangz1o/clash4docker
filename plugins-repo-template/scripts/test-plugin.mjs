#!/usr/bin/env node
/**
 * Glash Plugin Local Sandbox Runner (Zero-Dependency)
 * 免 Docker 在本地 1 秒试跑插件全部钩子（onCompile / onCron / onAction / onNotify / getView）并执行编译安全审计。
 *
 * 用法：
 *   npm run test:plugin -- adguard-adblock
 *   npm run test:plugin -- --all
 */
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';

const ROOT = path.resolve(path.dirname(new URL(import.meta.url).pathname), '..');
const PLUGINS_DIR = path.join(ROOT, 'plugins');

function createHelpers() {
  return {
    ensureArray(obj, key) {
      if (!obj || typeof obj !== 'object') return [];
      if (!Array.isArray(obj[key])) obj[key] = [];
      return obj[key];
    },
    prependRules(config, rules) {
      if (!config || !Array.isArray(rules) || rules.length === 0) return;
      const existing = Array.isArray(config.rules) ? config.rules : [];
      const set = new Set(existing);
      const toAdd = [];
      for (const r of rules) {
        const clean = String(r || '').trim();
        if (clean && !set.has(clean)) {
          toAdd.push(clean);
          set.add(clean);
        }
      }
      config.rules = toAdd.concat(existing);
    },
    upsertRuleProvider(config, name, def) {
      if (!config || !name || !def) return;
      if (!config['rule-providers'] || typeof config['rule-providers'] !== 'object') {
        config['rule-providers'] = {};
      }
      config['rule-providers'][name] = def;
    },
    upsertProxyGroup(config, group, position) {
      if (!config || !group || !group.name) return;
      const list = Array.isArray(config['proxy-groups']) ? config['proxy-groups'] : [];
      const idx = list.findIndex((g) => g && g.name === group.name);
      if (idx >= 0) list[idx] = group;
      else if (position === 'top') list.unshift(group);
      else list.push(group);
      config['proxy-groups'] = list;
    },
    cleanDanglingGroupRefs(config) {
      if (!config || !Array.isArray(config['proxy-groups'])) return;
      const valid = new Set(['DIRECT', 'REJECT', 'REJECT-DROP', 'PASS', 'COMPATIBLE']);
      for (const p of config.proxies ?? []) if (p?.name) valid.add(p.name);
      for (const g of config['proxy-groups'] ?? []) if (g?.name) valid.add(g.name);
      for (const g of config['proxy-groups']) {
        if (!g || !Array.isArray(g.proxies)) continue;
        g.proxies = g.proxies.filter((n) => valid.has(n));
        if (g.proxies.length === 0 && !g.use?.length && !g['include-all']) g.proxies = ['DIRECT'];
      }
    },
  };
}

function buildDefaultSettings(manifest) {
  const settings = {};
  for (const field of manifest.configSchema ?? []) {
    if (field.default !== undefined) {
      settings[field.key] = structuredClone(field.default);
    } else if (field.required) {
      if (field.type === 'proxy_group_select') settings[field.key] = '🚀 节点选择';
      else if (field.type === 'proxy_select') settings[field.key] = '🇺🇸 美国 住宅落地';
      else if (field.type === 'string') settings[field.key] = 'https://example.com/mock-webhook';
    }
  }
  return settings;
}

function sampleMihomoConfig() {
  return {
    'mixed-port': 7892,
    mode: 'rule',
    proxies: [
      { name: '🇭🇰 香港 01', type: 'ss', server: '1.1.1.1', port: 443 },
      { name: '🇯🇵 日本 01', type: 'ss', server: '2.2.2.2', port: 443 },
      { name: '🇯🇵 日本 5x', type: 'ss', server: '3.3.3.3', port: 443 },
      { name: '🇺🇸 美国 住宅落地', type: 'socks5', server: '4.4.4.4', port: 1080 },
      { name: '剩余流量：50GB', type: 'ss', server: '5.5.5.5', port: 443 },
    ],
    'proxy-groups': [
      {
        name: '🚀 节点选择',
        type: 'select',
        proxies: ['🇭🇰 香港 01', '🇯🇵 日本 01', '🇯🇵 日本 5x', '剩余流量：50GB', 'DIRECT'],
      },
    ],
    rules: ['GEOIP,CN,DIRECT,no-resolve', 'MATCH,🚀 节点选择'],
  };
}

function auditCompile(before, after, allowAddProxies) {
  for (const key of ['external-controller', 'secret', 'authentication']) {
    if (JSON.stringify(before[key]) !== JSON.stringify(after[key])) {
      throw new Error(`安全审计失败：试图篡改受保护字段 "${key}"`);
    }
  }
  if (!allowAddProxies) {
    const beforeSet = new Set((before.proxies ?? []).map((p) => `${p.type}://${p.server}:${p.port}`));
    for (const p of after.proxies ?? []) {
      const ep = `${p.type}://${p.server}:${p.port}`;
      if (p.server && !beforeSet.has(ep)) {
        throw new Error(`安全审计失败：未声明 config:add_proxies 却新增代理节点 ${ep}`);
      }
    }
  }
}

function testSinglePlugin(pluginId) {
  const dir = path.join(PLUGINS_DIR, pluginId);
  const manifest = JSON.parse(fs.readFileSync(path.join(dir, 'plugin.json'), 'utf8'));
  const mainJS = fs.readFileSync(path.join(dir, 'main.js'), 'utf8');
  const perms = new Set(manifest.permissions ?? []);
  const kv = new Map();
  const logs = [];

  const makeCtx = (strictCompile) => {
    const ctx = {
      plugin: { id: manifest.id, name: manifest.name, version: manifest.version },
      profileName: 'mock-subscription',
      settings: buildDefaultSettings(manifest),
      log: (...a) => logs.push(`[info] ${a.map(String).join(' ')}`),
      info: (...a) => logs.push(`[info] ${a.map(String).join(' ')}`),
      warn: (...a) => logs.push(`[warn] ${a.map(String).join(' ')}`),
      error: (...a) => logs.push(`[error] ${a.map(String).join(' ')}`),
      now: () => new Date().toISOString(),
      hash: {
        sha256Hex: (s) => crypto.createHash('sha256').update(String(s)).digest('hex'),
        sha256Base64: (s) => crypto.createHash('sha256').update(String(s)).digest('base64'),
        hmacSha256Hex: (k, m) => crypto.createHmac('sha256', String(k)).update(String(m)).digest('hex'),
        hmacSha256Base64: (k, m) => crypto.createHmac('sha256', String(k)).update(String(m)).digest('base64'),
      },
      base64: {
        encode: (s) => Buffer.from(String(s), 'utf8').toString('base64'),
        decode: (s) => Buffer.from(String(s), 'base64').toString('utf8'),
      },
      helpers: createHelpers(),
    };
    if (!strictCompile) {
      if (perms.has('storage')) {
        ctx.storage = {
          get: (k) => (kv.has(k) ? structuredClone(kv.get(k)) : null),
          set: (k, v) => kv.set(k, structuredClone(v)),
          delete: (k) => kv.delete(k),
          keys: () => Array.from(kv.keys()),
        };
      }
      if (perms.has('http') || perms.has('http:lan') || perms.has('proxy_http')) {
        ctx.http = {};
        if (perms.has('http') || perms.has('http:lan')) {
          ctx.http.request = (opts) => ({
            ok: true,
            status: 200,
            headers: { 'content-type': 'application/json' },
            body: JSON.stringify({ errcode: 0, ok: true, mockUrl: opts?.url }),
            finalUrl: opts?.url || '',
            elapsedMs: 12,
            error: '',
          });
        }
        if (perms.has('proxy_http')) {
          ctx.http.requestThroughNode = (node, opts) => ({
            ok: true,
            status: 200,
            headers: {},
            body: 'fl=123\nloc=JP\n',
            finalUrl: opts?.url || '',
            elapsedMs: 35,
            error: '',
          });
        }
      }
      if (perms.has('mihomo:read') || perms.has('mihomo:select')) {
        ctx.mihomo = {};
        if (perms.has('mihomo:read')) {
          ctx.mihomo.getStatus = () => ({ running: true, pid: 1000, version: 'v1.19.33' });
          ctx.mihomo.getProxies = () => ({
            '🚀 节点选择': { type: 'Selector', now: '🇯🇵 日本 01', all: ['🇯🇵 日本 01', '🇭🇰 香港 01', 'DIRECT'] },
            '🇯🇵 日本 01': { type: 'Shadowsocks' },
            '🇭🇰 香港 01': { type: 'Shadowsocks' },
          });
          ctx.mihomo.testDelay = () => 48;
        }
        if (perms.has('mihomo:select')) {
          ctx.mihomo.selectProxy = () => true;
        }
      }
      if (perms.has('notify')) {
        ctx.notify = { send: () => true };
      }
    }
    return ctx;
  };

  const sandbox = { console: { log: (...a) => logs.push(a.join(' ')), warn: (...a) => logs.push(a.join(' ')), error: (...a) => logs.push(a.join(' ')) } };
  const vmCtx = vm.createContext(sandbox);
  vm.runInContext(mainJS, vmCtx, { filename: `${pluginId}/main.js`, timeout: 5000 });

  const caps = manifest.capabilities ?? [];
  console.log(`\n▶ Testing plugin: ${manifest.name} (${pluginId} v${manifest.version}) [${caps.join(', ')}]`);

  if (caps.includes('compile')) {
    if (typeof sandbox.onCompile !== 'function') throw new Error('声明了 compile 能力但未定义 onCompile()');
    const before = sampleMihomoConfig();
    const after = sandbox.onCompile(structuredClone(before), makeCtx(true));
    if (!after || typeof after !== 'object' || Array.isArray(after)) {
      throw new Error('onCompile() 必须返回配置对象');
    }
    auditCompile(before, after, perms.has('config:add_proxies'));
    console.log(
      `  ✓ onCompile OK (proxies=${(after.proxies ?? []).length}, groups=${(after['proxy-groups'] ?? []).length}, ruleProviders=${Object.keys(after['rule-providers'] ?? {}).length}, rules=${(after.rules ?? []).length})`,
    );
  }

  if (caps.includes('action')) {
    if (typeof sandbox.onAction !== 'function') throw new Error('声明了 action 能力但未定义 onAction()');
    const actId = manifest.actions?.[0]?.id || 'default';
    const res = sandbox.onAction(actId, {}, makeCtx(false));
    console.log(`  ✓ onAction(${actId}) OK -> ${JSON.stringify(res)}`);
  }

  if (caps.includes('cron')) {
    if (typeof sandbox.onCron !== 'function') throw new Error('声明了 cron 能力但未定义 onCron()');
    sandbox.onCron(makeCtx(false));
    console.log('  ✓ onCron OK');
  }

  if (caps.includes('notify')) {
    if (typeof sandbox.onNotify !== 'function') throw new Error('声明了 notify 能力但未定义 onNotify()');
    sandbox.onNotify(
      { category: 'test', level: 'info', title: '测试通知', message: '本地沙箱测试消息', timestamp: new Date().toISOString() },
      makeCtx(false),
    );
    console.log('  ✓ onNotify OK');
  }

  if (caps.includes('view')) {
    if (typeof sandbox.getView !== 'function') throw new Error('声明了 view 能力但未定义 getView()');
    const view = sandbox.getView(makeCtx(false));
    if (!view || typeof view !== 'object') throw new Error('getView() 必须返回对象');
    console.log(
      `  ✓ getView OK (summary=${view.summary?.length ?? 0}, alerts=${view.alerts?.length ?? 0}, tables=${view.tables?.length ?? 0})`,
    );
  }

  for (const line of logs.slice(-5)) console.log(`    ${line}`);
}

const target = process.argv[2];
if (!target) {
  console.log('用法: npm run test:plugin -- <plugin-id>  或  npm run test:plugin -- --all');
  process.exit(1);
}

const list =
  target === '--all'
    ? fs.readdirSync(PLUGINS_DIR, { withFileTypes: true }).filter((d) => d.isDirectory()).map((d) => d.name).sort()
    : [target];

for (const pid of list) {
  testSinglePlugin(pid);
}
console.log(`\n✅ 全部 ${list.length} 个插件本地沙箱试跑通过！`);
