import type { ProxyNode } from '@/types/mihomo';

export const GROUP_TYPES = new Set(['Selector', 'URLTest', 'Fallback', 'LoadBalance']);
export const PINNED_GROUP_KEY = 'glash-overview-pinned-group';

export function readPinnedGroup(): string {
  try {
    return localStorage.getItem(PINNED_GROUP_KEY) ?? '';
  } catch {
    return '';
  }
}

export function resolveExitChain(
  proxies: Record<string, ProxyNode>,
  startGroup: string,
): ProxyNode[] {
  const chain: ProxyNode[] = [];
  const visited = new Set<string>();
  let cur = startGroup;
  while (cur && !visited.has(cur) && chain.length < 8) {
    visited.add(cur);
    const node = proxies[cur];
    if (!node) break;
    chain.push(node);
    if (!node.now) break;
    cur = node.now;
  }
  return chain;
}

export function latestNodeDelay(node?: ProxyNode, localDelay?: number): number | undefined {
  if (localDelay !== undefined) return localDelay;
  if (!node?.history || node.history.length === 0) return undefined;
  return node.history[node.history.length - 1]?.delay;
}

export function pickDefaultGroup(groups: ProxyNode[], mode?: string): string {
  if (groups.length === 0) return '';
  if ((mode || '').toLowerCase() === 'global') {
    const g = groups.find((item) => item.name === 'GLOBAL');
    if (g) return g.name;
  }
  const selectors = groups.filter((g) => g.type === 'Selector' && g.name !== 'GLOBAL');
  const preferred = selectors.find((g) =>
    /proxy|select|节点|代理|选择|默认|manual|main/i.test(g.name),
  );
  if (preferred) return preferred.name;
  if (selectors.length > 0) return selectors[0].name;
  return groups[0].name;
}

export function countLeafNodes(proxies: Record<string, ProxyNode>): number {
  return Object.values(proxies).filter(
    (p) =>
      !GROUP_TYPES.has(p.type) &&
      p.type !== 'Direct' &&
      p.type !== 'Reject' &&
      p.type !== 'RejectDrop' &&
      p.type !== 'Pass' &&
      p.type !== 'Compatible',
  ).length;
}
