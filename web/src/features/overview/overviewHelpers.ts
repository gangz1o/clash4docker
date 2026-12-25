import type { Profile, SubscriptionUserInfo } from '@/types/glash';
import type { ProxyNode, ProxyProvider } from '@/types/mihomo';

export const GROUP_TYPES = new Set(['Selector', 'URLTest', 'Fallback', 'LoadBalance']);
export const PINNED_GROUP_KEY = 'glash-overview-pinned-group';

export function resolveQuota(
  profile?: Profile | null,
  providers: ProxyProvider[] = [],
): SubscriptionUserInfo | null {
  if (profile?.userInfo && profile.userInfo.total > 0) return profile.userInfo;
  for (const p of providers) {
    const s = p.subscriptionInfo;
    if (s && (s.Total ?? 0) > 0) {
      return {
        upload: s.Upload ?? 0,
        download: s.Download ?? 0,
        total: s.Total ?? 0,
        expire: s.Expire ?? 0,
      };
    }
  }
  return null;
}

export function extractHost(url?: string): string {
  if (!url) return '127.0.0.1';
  try {
    return new URL(url).hostname || '127.0.0.1';
  } catch {
    return '127.0.0.1';
  }
}

export interface PortCopyItem {
  key: string;
  label: string;
  display: string;
  copy: string;
}

export function buildPortItems(
  host: string,
  mixed: number,
  http: number,
  socks: number,
): PortCopyItem[] {
  const out: PortCopyItem[] = [];
  if (mixed > 0) out.push({ key: 'mixed', label: 'Mixed', display: `${host}:${mixed}`, copy: `${host}:${mixed}` });
  if (http > 0) out.push({ key: 'http', label: 'HTTP', display: `:${http}`, copy: `http://${host}:${http}` });
  if (socks > 0) out.push({ key: 'socks', label: 'SOCKS5', display: `:${socks}`, copy: `socks5://${host}:${socks}` });
  const shellPort = mixed || http;
  if (shellPort > 0) {
    out.push({
      key: 'shell',
      label: 'Shell',
      display: 'export proxy',
      copy: `export http_proxy=http://${host}:${shellPort} https_proxy=http://${host}:${shellPort}`,
    });
  }
  return out;
}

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
