import type { ProxyHistoryEntry, ProxyNode } from '@/types/mihomo';

const SAME_BURST_MS = 1000;
const extraDelayCache = new WeakMap<ProxyNode, Map<string, number | undefined>>();

interface HistoryCandidate {
  delay: number;
  timeMs: number;
  isPreferred: boolean;
  isTopHistory: boolean;
}

export function isValidDelay(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0;
}

function parseEntryTime(time?: string): number {
  if (!time) return Number.NaN;
  const ms = Date.parse(time);
  return Number.isFinite(ms) ? ms : Number.NaN;
}

function lastValidEntry(entries?: ProxyHistoryEntry[]): ProxyHistoryEntry | undefined {
  if (!entries || entries.length === 0) return undefined;
  for (let i = entries.length - 1; i >= 0; i -= 1) {
    if (isValidDelay(entries[i]?.delay)) return entries[i];
  }
  return undefined;
}

function compareCandidates(a: HistoryCandidate, b: HistoryCandidate): number {
  const aHasTime = Number.isFinite(a.timeMs);
  const bHasTime = Number.isFinite(b.timeMs);

  if (aHasTime && bHasTime) {
    const diff = a.timeMs - b.timeMs;
    if (Math.abs(diff) > SAME_BURST_MS) return diff;
    if (a.isPreferred !== b.isPreferred) return a.isPreferred ? 1 : -1;
    const aOk = a.delay > 0;
    const bOk = b.delay > 0;
    if (aOk !== bOk) return aOk ? 1 : -1;
    if (diff !== 0) return diff;
  } else if (aHasTime !== bHasTime) {
    return aHasTime ? 1 : -1;
  }

  if (a.isPreferred !== b.isPreferred) return a.isPreferred ? 1 : -1;
  if (a.isTopHistory !== b.isTopHistory) return a.isTopHistory ? 1 : -1;
  const aOk = a.delay > 0;
  const bOk = b.delay > 0;
  if (aOk !== bOk) return aOk ? 1 : -1;
  return 0;
}

function computeHistoryDelayWithExtra(
  node: ProxyNode,
  targetUrl: string,
): number | undefined {
  const candidates: HistoryCandidate[] = [];

  const top = lastValidEntry(node.history);
  if (top) {
    candidates.push({
      delay: top.delay,
      timeMs: parseEntryTime(top.time),
      isPreferred: false,
      isTopHistory: true,
    });
  }

  for (const [url, entry] of Object.entries(node.extra!)) {
    const latest = lastValidEntry(entry?.history);
    if (!latest) continue;
    candidates.push({
      delay: latest.delay,
      timeMs: parseEntryTime(latest.time),
      isPreferred: Boolean(targetUrl && url === targetUrl),
      isTopHistory: false,
    });
  }

  if (candidates.length === 0) return undefined;
  let best = candidates[0];
  for (let i = 1; i < candidates.length; i += 1) {
    if (compareCandidates(candidates[i], best) > 0) best = candidates[i];
  }
  return best.delay;
}

/**
 * Resolve the latest Mihomo-recorded delay across both top-level `history`
 * and per-URL `extra[url].history`, avoiding stale timeouts when tests run
 * against different health-check URLs.
 */
export function latestNodeHistoryDelay(
  node?: ProxyNode,
  preferredUrl?: string,
): number | undefined {
  if (!node) return undefined;
  if (!node.extra || typeof node.extra !== 'object') {
    return lastValidEntry(node.history)?.delay;
  }

  const targetUrl = preferredUrl?.trim() ?? '';
  let byUrl = extraDelayCache.get(node);
  if (byUrl?.has(targetUrl)) return byUrl.get(targetUrl);

  const resolved = computeHistoryDelayWithExtra(node, targetUrl);
  if (!byUrl) {
    byUrl = new Map<string, number | undefined>();
    extraDelayCache.set(node, byUrl);
  }
  byUrl.set(targetUrl, resolved);
  return resolved;
}

export function isNodeReportedAlive(
  node?: ProxyNode,
  preferredUrl?: string,
): boolean | undefined {
  if (!node) return undefined;
  const targetUrl = preferredUrl?.trim();
  if (targetUrl && typeof node.extra?.[targetUrl]?.alive === 'boolean') {
    return node.extra[targetUrl].alive;
  }
  return node.alive;
}
