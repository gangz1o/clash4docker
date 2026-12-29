export interface Env {
  DB: D1Database;
  CACHE: KVNamespace;
  STATS_CACHE_TTL_SEC?: string;
  DEDUP_TTL_SEC?: string;
  /** Configure via `wrangler secret put DEDUP_SALT` in production. */
  DEDUP_SALT?: string;
}

const STATS_CACHE_KEY = 'stats:all:v1';
const MAX_BODY_BYTES = 2048;
const PLUGIN_ID_RE = /^[a-z0-9][a-z0-9-]{1,48}$/;
const REPO_SLUG_RE = /^[a-z0-9._-]{1,80}\/[a-z0-9._-]{1,100}$/;
const VERSION_RE = /^v?[0-9A-Za-z._+-]{1,32}$/;

const CORS_HEADERS: Record<string, string> = {
  'Access-Control-Allow-Origin': '*',
  'Access-Control-Allow-Methods': 'GET, POST, OPTIONS',
  'Access-Control-Allow-Headers': 'Content-Type',
};

function jsonResponse(body: unknown, status = 200, extraHeaders?: Record<string, string>): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      'Content-Type': 'application/json; charset=utf-8',
      ...CORS_HEADERS,
      ...extraHeaders,
    },
  });
}

function logEvent(event: string, fields: Record<string, unknown>): void {
  console.log(JSON.stringify({ event, ts: new Date().toISOString(), ...fields }));
}

function parsePositiveInt(raw: string | undefined, fallback: number): number {
  const n = Number(raw);
  return Number.isInteger(n) && n > 0 ? n : fallback;
}

async function sha256Hex(input: string): Promise<string> {
  const bytes = new TextEncoder().encode(input);
  const digest = await crypto.subtle.digest('SHA-256', bytes);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('');
}

async function readBoundedJSON(request: Request, maxBytes: number): Promise<unknown> {
  const contentLength = request.headers.get('Content-Length');
  if (contentLength && Number(contentLength) > maxBytes) {
    throw new Error('payload_too_large');
  }
  const reader = request.body?.getReader();
  if (!reader) return {};

  const chunks: Uint8Array[] = [];
  let total = 0;
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    if (value) {
      total += value.byteLength;
      if (total > maxBytes) {
        await reader.cancel();
        throw new Error('payload_too_large');
      }
      chunks.push(value);
    }
  }
  const merged = new Uint8Array(total);
  let offset = 0;
  for (const c of chunks) {
    merged.set(c, offset);
    offset += c.byteLength;
  }
  const text = new TextDecoder().decode(merged).trim();
  return text ? JSON.parse(text) : {};
}

async function loadAllStatsFromDB(env: Env): Promise<{ updatedAt: string; stats: Record<string, number> }> {
  const rows = await env.DB.prepare(
    'SELECT plugin_key, downloads FROM plugin_stats ORDER BY downloads DESC LIMIT 5000',
  ).all<{ plugin_key: string; downloads: number }>();

  const stats: Record<string, number> = {};
  for (const row of rows.results ?? []) {
    stats[row.plugin_key] = Number(row.downloads) || 0;
  }
  return {
    updatedAt: new Date().toISOString(),
    stats,
  };
}

async function handleGetStats(env: Env, ctx: ExecutionContext): Promise<Response> {
  const cacheTtl = parsePositiveInt(env.STATS_CACHE_TTL_SEC, 300);
  const cached = await env.CACHE.get(STATS_CACHE_KEY);
  if (cached) {
    return new Response(cached, {
      status: 200,
      headers: {
        'Content-Type': 'application/json; charset=utf-8',
        'Cache-Control': `public, max-age=${cacheTtl}`,
        'X-Cache': 'HIT',
        ...CORS_HEADERS,
      },
    });
  }

  const payload = await loadAllStatsFromDB(env);
  const serialized = JSON.stringify(payload);
  ctx.waitUntil(env.CACHE.put(STATS_CACHE_KEY, serialized, { expirationTtl: cacheTtl }));

  return new Response(serialized, {
    status: 200,
    headers: {
      'Content-Type': 'application/json; charset=utf-8',
      'Cache-Control': `public, max-age=${cacheTtl}`,
      'X-Cache': 'MISS',
      ...CORS_HEADERS,
    },
  });
}

async function handleReportInstall(request: Request, env: Env, ctx: ExecutionContext): Promise<Response> {
  let raw: unknown;
  try {
    raw = await readBoundedJSON(request, MAX_BODY_BYTES);
  } catch (err) {
    const code = err instanceof Error ? err.message : 'invalid_json';
    return jsonResponse(
      { ok: false, error: code === 'payload_too_large' ? 'Payload too large' : 'Invalid JSON' },
      code === 'payload_too_large' ? 413 : 400,
    );
  }

  const body = (typeof raw === 'object' && raw !== null ? raw : {}) as Record<string, unknown>;
  const repo = typeof body.repo === 'string' ? body.repo.trim().toLowerCase() : '';
  const pluginId = typeof body.pluginId === 'string' ? body.pluginId.trim().toLowerCase() : '';
  const version = typeof body.version === 'string' ? body.version.trim() : '';

  if (!REPO_SLUG_RE.test(repo) || !PLUGIN_ID_RE.test(pluginId)) {
    return jsonResponse({ ok: false, error: 'Invalid repo or pluginId' }, 400);
  }
  if (version && !VERSION_RE.test(version)) {
    return jsonResponse({ ok: false, error: 'Invalid version' }, 400);
  }

  const pluginKey = `${repo}/${pluginId}`;
  const dedupTtl = parsePositiveInt(env.DEDUP_TTL_SEC, 86400);
  const dayBucket = new Date().toISOString().slice(0, 10);
  const clientIP = request.headers.get('CF-Connecting-IP') || 'unknown';
  const salt = env.DEDUP_SALT || 'glash-default-salt';
  const dedupHash = await sha256Hex(`${dayBucket}:${salt}:${clientIP}:${pluginKey}`);
  const dedupKey = `dedup:${dedupHash}`;

  const alreadyCounted = await env.CACHE.get(dedupKey);
  if (alreadyCounted) {
    return jsonResponse({ ok: true, counted: false });
  }

  const now = new Date().toISOString();
  await env.DB.prepare(
    `INSERT INTO plugin_stats (plugin_key, repo, plugin_id, downloads, last_version, updated_at)
     VALUES (?, ?, ?, 1, ?, ?)
     ON CONFLICT(plugin_key) DO UPDATE SET
       downloads = downloads + 1,
       last_version = CASE WHEN excluded.last_version != '' THEN excluded.last_version ELSE plugin_stats.last_version END,
       updated_at = excluded.updated_at`,
  )
    .bind(pluginKey, repo, pluginId, version, now)
    .run();

  ctx.waitUntil(
    Promise.all([
      env.CACHE.put(dedupKey, '1', { expirationTtl: dedupTtl }),
      env.CACHE.delete(STATS_CACHE_KEY),
    ]),
  );

  logEvent('plugin_install_counted', { pluginKey, version });
  return jsonResponse({ ok: true, counted: true });
}

export default {
  async fetch(request: Request, env: Env, ctx: ExecutionContext): Promise<Response> {
    if (request.method === 'OPTIONS') {
      return new Response(null, { status: 204, headers: CORS_HEADERS });
    }

    const url = new URL(request.url);
    try {
      if (url.pathname === '/api/v1/health' && request.method === 'GET') {
        return jsonResponse({ ok: true, service: 'glash-plugin-market-stats' });
      }
      if (url.pathname === '/api/v1/stats' && request.method === 'GET') {
        return await handleGetStats(env, ctx);
      }
      if (url.pathname === '/api/v1/stats/install' && request.method === 'POST') {
        return await handleReportInstall(request, env, ctx);
      }
      return jsonResponse({ ok: false, error: 'Not found' }, 404);
    } catch (err) {
      logEvent('worker_error', {
        path: url.pathname,
        method: request.method,
        error: err instanceof Error ? err.message : String(err),
      });
      return jsonResponse({ ok: false, error: 'Internal server error' }, 500);
    }
  },
} satisfies ExportedHandler<Env>;
