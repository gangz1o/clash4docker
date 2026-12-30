import { GROUP_TYPES, NON_TESTABLE_BUILTINS } from '@/features/proxies/proxyTestOpts';
import { delayBadgeTone, type DelayBadgeTone } from '@/lib/delayTone';
import { resolveProxyChain } from '@/lib/proxyMatcher';
import type { ProxyNode } from '@/types/mihomo';

const OK_BUILTINS = new Set(['DIRECT', 'PASS', 'COMPATIBLE']);
const OK_BUILTIN_TYPES = new Set(['Direct', 'Pass', 'Compatible']);
const MUTE_BUILTINS = new Set(['REJECT', 'REJECT-DROP']);
const MUTE_BUILTIN_TYPES = new Set(['Reject', 'RejectDrop']);

export interface SelectedChainStatus {
  tone: DelayBadgeTone;
  statusLabel?: string;
  isNumericDelay?: boolean;
  tooltipSuffix?: string;
}

function isValidDelay(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0;
}

function hasOwn(obj: Record<string, number>, key: string): boolean {
  return Object.prototype.hasOwnProperty.call(obj, key);
}

function latestHistoryDelay(node?: ProxyNode): number | undefined {
  const history = node?.history;
  if (!history || history.length === 0) return undefined;
  const d = history[history.length - 1]?.delay;
  return isValidDelay(d) ? d : undefined;
}

/**
 * Resolve the effective latency for a proxy chain `[group, hop1, ..., leaf]`.
 * Prefers fresh in-session `delays` (leaf-first), then Mihomo `history` (leaf-first).
 */
export function resolveChainDelay(
  chain: string[],
  allProxies: Record<string, ProxyNode>,
  delays: Record<string, number>,
): number | undefined {
  for (let i = chain.length - 1; i >= 1; i -= 1) {
    const key = chain[i];
    if (hasOwn(delays, key) && isValidDelay(delays[key])) return delays[key];
  }
  for (let i = chain.length - 1; i >= 1; i -= 1) {
    const d = latestHistoryDelay(allProxies[chain[i]]);
    if (d !== undefined) return d;
  }
  return undefined;
}

export function resolveSelectedChainStatus(
  chain: string[],
  allProxies: Record<string, ProxyNode>,
  delays: Record<string, number>,
): SelectedChainStatus {
  if (chain.length <= 1) return { tone: 'mute' };

  const leafName = chain[chain.length - 1];
  const leafNode = allProxies[leafName];

  if (OK_BUILTINS.has(leafName) || (leafNode?.type && OK_BUILTIN_TYPES.has(leafNode.type))) {
    return { tone: 'ok' };
  }
  if (MUTE_BUILTINS.has(leafName) || (leafNode?.type && MUTE_BUILTIN_TYPES.has(leafNode.type))) {
    return { tone: 'mute' };
  }

  const delay = resolveChainDelay(chain, allProxies, delays);
  if (delay === 0 || (delay === undefined && leafNode?.alive === false)) {
    return { tone: 'err', statusLabel: '超时', tooltipSuffix: '超时' };
  }
  if (delay !== undefined && delay > 0) {
    const rounded = Math.round(delay);
    return {
      tone: delayBadgeTone(rounded),
      statusLabel: `${rounded}ms`,
      isNumericDelay: true,
      tooltipSuffix: `${rounded} ms`,
    };
  }
  return { tone: 'mute', tooltipSuffix: '未测速' };
}

export function clearStaleGroupDelays(
  prev: Record<string, number>,
  groupName: string,
  proxies: Record<string, ProxyNode>,
): Record<string, number> {
  let changed = false;
  const next = { ...prev };
  for (const key of Object.keys(prev)) {
    if (
      key === groupName ||
      (GROUP_TYPES.has(proxies[key]?.type ?? '') && resolveProxyChain(key, proxies).includes(groupName))
    ) {
      delete next[key];
      changed = true;
    }
  }
  return changed ? next : prev;
}

export function mergeGroupDelayResults(
  prev: Record<string, number>,
  groupName: string,
  res: Record<string, number> | null | undefined,
  proxies: Record<string, ProxyNode>,
): Record<string, number> {
  const safeRes = res && typeof res === 'object' ? res : {};
  const members = proxies[groupName]?.all ?? [];
  const next = { ...prev, ...safeRes };
  for (const m of members) {
    if (NON_TESTABLE_BUILTINS.has(m) || hasOwn(safeRes, m)) continue;
    if (proxies[m]?.now) {
      const chain = resolveProxyChain(m, proxies);
      const leaf = chain[chain.length - 1];
      if (leaf && leaf !== m && (NON_TESTABLE_BUILTINS.has(leaf) || hasOwn(safeRes, leaf))) continue;
    }
    next[m] = 0;
  }
  return next;
}
