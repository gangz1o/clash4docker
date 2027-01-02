import { isStrategyGroupNode } from '@/features/proxies/proxyDelay';
import { NON_TESTABLE_BUILTINS } from '@/features/proxies/proxyTestOpts';
import type { ProxyNode } from '@/types/mihomo';

function collectDirectTestableLeaves(groupName: string, proxies: Record<string, ProxyNode>): Set<string> {
  const leaves = new Set<string>();
  for (const m of proxies[groupName]?.all ?? []) {
    if (NON_TESTABLE_BUILTINS.has(m)) continue;
    if (!isStrategyGroupNode(proxies[m])) leaves.add(m);
  }
  return leaves;
}

function collectReachableTestableLeaves(
  groupName: string,
  proxies: Record<string, ProxyNode>,
  visited = new Set<string>(),
): Set<string> {
  const leaves = new Set<string>();
  if (visited.has(groupName)) return leaves;
  visited.add(groupName);
  for (const m of proxies[groupName]?.all ?? []) {
    if (NON_TESTABLE_BUILTINS.has(m)) continue;
    if (isStrategyGroupNode(proxies[m])) {
      for (const leaf of collectReachableTestableLeaves(m, proxies, visited)) leaves.add(leaf);
    } else {
      leaves.add(m);
    }
  }
  return leaves;
}

/**
 * Pick a minimal deduplicated subset of groups whose `/group/:name/delay` calls
 * cover every testable concrete leaf node, avoiding hammering shared residential
 * or chained nodes concurrently across overlapping groups.
 */
export function selectGroupsForFullTest(
  groupNames: string[],
  proxies: Record<string, ProxyNode>,
): string[] {
  const directMap = new Map<string, Set<string>>();
  const uncovered = new Set<string>();
  for (const name of groupNames) {
    const leaves = collectDirectTestableLeaves(name, proxies);
    directMap.set(name, leaves);
    for (const leaf of leaves) uncovered.add(leaf);
  }

  const chosen: string[] = [];
  const chosenSet = new Set<string>();

  while (uncovered.size > 0) {
    let bestName = '';
    let bestGain = 0;
    let bestIsGlobal = true;
    for (const name of groupNames) {
      if (chosenSet.has(name)) continue;
      let gain = 0;
      for (const leaf of directMap.get(name) ?? []) {
        if (uncovered.has(leaf)) gain += 1;
      }
      const isGlobal = name === 'GLOBAL';
      if (gain > bestGain || (gain > 0 && gain === bestGain && bestIsGlobal && !isGlobal)) {
        bestName = name;
        bestGain = gain;
        bestIsGlobal = isGlobal;
      }
    }
    if (!bestName) break;
    chosen.push(bestName);
    chosenSet.add(bestName);
    for (const leaf of directMap.get(bestName) ?? []) uncovered.delete(leaf);
  }

  // Fallback for groups that only reference hidden/external nested groups not listed in `groupNames`.
  const coveredAll = new Set<string>();
  for (const name of chosen) {
    for (const leaf of collectDirectTestableLeaves(name, proxies)) coveredAll.add(leaf);
  }
  for (const name of groupNames) {
    if (chosenSet.has(name)) continue;
    const reachable = collectReachableTestableLeaves(name, proxies);
    let hasUncovered = false;
    for (const leaf of reachable) {
      if (!coveredAll.has(leaf)) {
        hasUncovered = true;
        break;
      }
    }
    if (hasUncovered) {
      chosen.push(name);
      chosenSet.add(name);
      for (const leaf of reachable) coveredAll.add(leaf);
    }
  }

  return chosen;
}
