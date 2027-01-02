import { GROUP_TYPES, NON_TESTABLE_BUILTINS } from '@/features/proxies/proxyTestOpts';
import { delayBadgeTone, type DelayBadgeTone } from '@/lib/delayTone';
import { isNodeReportedAlive, isValidDelay, latestNodeHistoryDelay } from '@/lib/proxyHistory';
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

export interface MergeGroupDelayOptions {
  /** Leaf keys already verified positive within the same multi-group sweep. */
  protectedPositiveKeys?: ReadonlySet<string>;
}

function hasOwn(obj: Record<string, number>, key: string): boolean {
  return Object.prototype.hasOwnProperty.call(obj, key);
}

export function isStrategyGroupNode(node?: ProxyNode): boolean {
  return Boolean(node && (GROUP_TYPES.has(node.type) || node.now));
}

function resolveActiveLeaf(name: string, proxies: Record<string, ProxyNode>): string | undefined {
  const chain = resolveProxyChain(name, proxies);
  if (chain.length <= 1) return undefined;
  return chain[chain.length - 1];
}

function deleteAffectedGroupKeys(
  next: Record<string, number>,
  touchedNames: ReadonlySet<string>,
  proxies: Record<string, ProxyNode>,
  keepKeys?: ReadonlySet<string>,
): boolean {
  let changed = false;
  for (const key of Object.keys(next)) {
    if (keepKeys?.has(key) || !isStrategyGroupNode(proxies[key])) continue;
    if (touchedNames.has(key) || resolveProxyChain(key, proxies).some((hop) => touchedNames.has(hop))) {
      delete next[key];
      changed = true;
    }
  }
  return changed;
}

/**
 * Resolve the effective latency for a proxy chain `[group, hop1, ..., leaf]`.
 * Prefers fresh in-session `delays` (leaf-first), then Mihomo `history`/`extra` (leaf-first).
 */
export function resolveChainDelay(
  chain: string[],
  allProxies: Record<string, ProxyNode>,
  delays: Record<string, number>,
  preferredUrl?: string,
): number | undefined {
  for (let i = chain.length - 1; i >= 1; i -= 1) {
    const key = chain[i];
    if (hasOwn(delays, key) && isValidDelay(delays[key])) return delays[key];
  }
  for (let i = chain.length - 1; i >= 1; i -= 1) {
    const d = latestNodeHistoryDelay(allProxies[chain[i]], preferredUrl);
    if (d !== undefined) return d;
  }
  return undefined;
}

/**
 * Resolve the display delay for a member tile (either a leaf node or a nested strategy group).
 * For nested groups, always prefers the resolved leaf chain so a stale `0` on the group name
 * cannot shadow fresh leaf measurements.
 */
export function resolveTileDelay(
  name: string,
  allProxies: Record<string, ProxyNode>,
  delays: Record<string, number>,
  preferredUrl?: string,
): number | undefined {
  const node = allProxies[name];
  if (node?.now) {
    const chain = resolveProxyChain(name, allProxies);
    if (chain.length > 1) {
      const leaf = chain[chain.length - 1];
      if (NON_TESTABLE_BUILTINS.has(leaf)) return undefined;
      const chainDelay = resolveChainDelay(chain, allProxies, delays, preferredUrl);
      if (chainDelay !== undefined) return chainDelay;
    }
  }
  if (hasOwn(delays, name) && isValidDelay(delays[name])) return delays[name];
  return latestNodeHistoryDelay(node, preferredUrl);
}

export function resolveSelectedChainStatus(
  chain: string[],
  allProxies: Record<string, ProxyNode>,
  delays: Record<string, number>,
  preferredUrl?: string,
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

  const delay = resolveChainDelay(chain, allProxies, delays, preferredUrl);
  if (delay === 0 || (delay === undefined && isNodeReportedAlive(leafNode, preferredUrl) === false)) {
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
  const next = { ...prev };
  const changed = deleteAffectedGroupKeys(next, new Set([groupName]), proxies);
  if (!changed && hasOwn(next, groupName)) {
    delete next[groupName];
    return next;
  }
  return changed ? next : prev;
}

/**
 * Record a single-node (or group-pill) delay test result onto the effective exit node
 * and invalidate any stale cached group entries pointing to it.
 */
export function recordNodeDelay(
  prev: Record<string, number>,
  nodeName: string,
  delay: number,
  proxies: Record<string, ProxyNode>,
): Record<string, number> {
  if (!isValidDelay(delay) || NON_TESTABLE_BUILTINS.has(nodeName)) return prev;
  const leaf = resolveActiveLeaf(nodeName, proxies);
  if (leaf && NON_TESTABLE_BUILTINS.has(leaf)) return prev;
  const target = leaf && !isStrategyGroupNode(proxies[leaf]) ? leaf : nodeName;
  const next = { ...prev, [target]: delay };
  deleteAffectedGroupKeys(next, new Set([nodeName, target]), proxies, new Set([target]));
  return next;
}

/** Collect concrete target keys that received a positive (>0) delay in a group test response. */
export function collectPositiveDelayKeys(
  res: Record<string, number> | null | undefined,
  proxies: Record<string, ProxyNode>,
): string[] {
  if (!res || typeof res !== 'object') return [];
  const out: string[] = [];
  for (const [key, val] of Object.entries(res)) {
    if (NON_TESTABLE_BUILTINS.has(key) || !isValidDelay(val) || val <= 0) continue;
    if (isStrategyGroupNode(proxies[key])) {
      const leaf = resolveActiveLeaf(key, proxies);
      if (leaf && NON_TESTABLE_BUILTINS.has(leaf)) continue;
      out.push(leaf && !isStrategyGroupNode(proxies[leaf]) ? leaf : key);
    } else {
      out.push(key);
    }
  }
  return out;
}

export function mergeGroupDelayResults(
  prev: Record<string, number>,
  groupName: string,
  res: Record<string, number> | null | undefined,
  proxies: Record<string, ProxyNode>,
  options?: MergeGroupDelayOptions,
): Record<string, number> {
  const safeRes = res && typeof res === 'object' ? res : {};
  const protectedKeys = options?.protectedPositiveKeys;
  const next = { ...prev };
  const touched = new Set<string>([groupName]);
  const keepGroupKeys = new Set<string>();

  for (const [key, val] of Object.entries(safeRes)) {
    if (NON_TESTABLE_BUILTINS.has(key) || !isValidDelay(val)) continue;
    let targetKey = key;
    if (isStrategyGroupNode(proxies[key])) {
      touched.add(key);
      const leaf = resolveActiveLeaf(key, proxies);
      if (leaf && NON_TESTABLE_BUILTINS.has(leaf)) continue;
      if (leaf && !isStrategyGroupNode(proxies[leaf])) {
        targetKey = leaf;
      } else {
        keepGroupKeys.add(key);
      }
    }
    if (val === 0 && protectedKeys?.has(targetKey) && next[targetKey] > 0) continue;
    if (targetKey !== key && hasOwn(safeRes, targetKey) && isValidDelay(safeRes[targetKey])) continue;
    next[targetKey] = val;
    touched.add(targetKey);
  }

  for (const m of proxies[groupName]?.all ?? []) {
    if (NON_TESTABLE_BUILTINS.has(m)) continue;
    if (isStrategyGroupNode(proxies[m])) {
      touched.add(m);
      if (hasOwn(safeRes, m) && isValidDelay(safeRes[m])) continue;
      const leaf = resolveActiveLeaf(m, proxies);
      if (!leaf || NON_TESTABLE_BUILTINS.has(leaf) || isStrategyGroupNode(proxies[leaf])) continue;
      if (hasOwn(safeRes, leaf) && isValidDelay(safeRes[leaf])) continue;
      if (protectedKeys?.has(leaf) && next[leaf] > 0) continue;
      next[leaf] = 0;
      touched.add(leaf);
      continue;
    }
    if (hasOwn(safeRes, m) && isValidDelay(safeRes[m])) continue;
    if (protectedKeys?.has(m) && next[m] > 0) continue;
    next[m] = 0;
    touched.add(m);
  }

  deleteAffectedGroupKeys(next, touched, proxies, keepGroupKeys);
  return next;
}
