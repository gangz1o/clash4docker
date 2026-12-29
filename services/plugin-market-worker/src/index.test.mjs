import assert from 'node:assert/strict';
import test from 'node:test';

// Lightweight behavioral test for the Worker's API contract using in-memory D1 & KV mocks.
// Run with: node --experimental-strip-types --test src/index.test.mjs
import worker from './index.ts';

function createMockEnv() {
  const kvStore = new Map();
  const dbRows = new Map();

  const CACHE = {
    async get(key) {
      return kvStore.has(key) ? kvStore.get(key) : null;
    },
    async put(key, value) {
      kvStore.set(key, String(value));
    },
    async delete(key) {
      kvStore.delete(key);
    },
  };

  const DB = {
    prepare(sql) {
      return {
        bind(...args) {
          return {
            async run() {
              if (sql.includes('INSERT INTO plugin_stats')) {
                const [pluginKey, repo, pluginId, version, now] = args;
                const prev = dbRows.get(pluginKey);
                dbRows.set(pluginKey, {
                  plugin_key: pluginKey,
                  repo,
                  plugin_id: pluginId,
                  downloads: prev ? prev.downloads + 1 : 1,
                  last_version: version || (prev?.last_version ?? ''),
                  updated_at: now,
                });
              }
              return { success: true };
            },
          };
        },
        async all() {
          const results = Array.from(dbRows.values()).sort((a, b) => b.downloads - a.downloads);
          return { results };
        },
      };
    },
  };

  const pending = [];
  const ctx = {
    waitUntil(p) {
      pending.push(Promise.resolve(p));
    },
    async flush() {
      await Promise.all(pending.splice(0));
    },
  };

  return { env: { DB, CACHE, DEDUP_SALT: 'unit-test-salt' }, ctx };
}

test('health, install counting, 24h dedup, and stats cache', async () => {
  const { env, ctx } = createMockEnv();

  // 1. Health endpoint
  const hRes = await worker.fetch(new Request('https://worker.test/api/v1/health'), env, ctx);
  assert.equal(hRes.status, 200);
  const hJson = await hRes.json();
  assert.equal(hJson.ok, true);

  // 2. Reject invalid pluginId
  const badRes = await worker.fetch(
    new Request('https://worker.test/api/v1/stats/install', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ repo: 'gangz1o/glash-plugins', pluginId: '../evil' }),
    }),
    env,
    ctx,
  );
  assert.equal(badRes.status, 400);

  // 3. First install counts
  const req1 = new Request('https://worker.test/api/v1/stats/install', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'CF-Connecting-IP': '203.0.113.10' },
    body: JSON.stringify({ repo: 'gangz1o/glash-plugins', pluginId: 'ai-chain-proxy', version: '1.0.0' }),
  });
  const res1 = await worker.fetch(req1, env, ctx);
  assert.equal(res1.status, 200);
  assert.deepEqual(await res1.json(), { ok: true, counted: true });
  await ctx.flush();

  // 4. Same IP same day is deduplicated
  const req2 = new Request('https://worker.test/api/v1/stats/install', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'CF-Connecting-IP': '203.0.113.10' },
    body: JSON.stringify({ repo: 'gangz1o/glash-plugins', pluginId: 'ai-chain-proxy', version: '1.0.0' }),
  });
  const res2 = await worker.fetch(req2, env, ctx);
  assert.deepEqual(await res2.json(), { ok: true, counted: false });

  // 5. Different IP counts +2
  const req3 = new Request('https://worker.test/api/v1/stats/install', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'CF-Connecting-IP': '203.0.113.20' },
    body: JSON.stringify({ repo: 'gangz1o/glash-plugins', pluginId: 'ai-chain-proxy', version: '1.0.0' }),
  });
  const res3 = await worker.fetch(req3, env, ctx);
  assert.deepEqual(await res3.json(), { ok: true, counted: true });
  await ctx.flush();

  // 6. GET /api/v1/stats returns MISS then HIT with count === 2
  const stats1 = await worker.fetch(new Request('https://worker.test/api/v1/stats'), env, ctx);
  assert.equal(stats1.headers.get('X-Cache'), 'MISS');
  const sJson = await stats1.json();
  assert.equal(sJson.stats['gangz1o/glash-plugins/ai-chain-proxy'], 2);
  await ctx.flush();

  const stats2 = await worker.fetch(new Request('https://worker.test/api/v1/stats'), env, ctx);
  assert.equal(stats2.headers.get('X-Cache'), 'HIT');
});
