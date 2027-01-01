import type { SelectOptionItem } from '@/components/ui/Select';
import type {
  ChainHop,
  ChainHopMode,
  ProfileNodeCatalogEntry,
  ProxyChain,
  ResidentialProxySpec,
} from '@/types/chains';
import type { GroupItemSummary, ProxyItemSummary } from '@/types/glash';

const AUTO_ENTRY_GROUP_TYPES = new Set(['url-test', 'fallback', 'smart', 'load-balance']);

export function cloneChainDraft(chain: ProxyChain): ProxyChain {
  return {
    ...chain,
    entry: { ...chain.entry },
    relay: { ...chain.relay },
    exit: { ...chain.exit },
    addToGroups: [...(chain.addToGroups ?? [])],
  };
}

export function pickDefaultChainTargets(
  entryGroups: GroupItemSummary[],
  nodes: ProxyItemSummary[],
): { group: string; entry: string } {
  const defaultAddGroup = entryGroups[0]?.name ?? '';
  const preferredAutoEntry = entryGroups.find(
    (g) => g.name !== defaultAddGroup && AUTO_ENTRY_GROUP_TYPES.has(g.type.toLowerCase()),
  );
  const alternateGroupEntry = entryGroups.find((g) => g.name !== defaultAddGroup);
  return {
    group: defaultAddGroup,
    entry: preferredAutoEntry?.name || alternateGroupEntry?.name || defaultAddGroup || nodes[0]?.name || '',
  };
}

export function buildProfileCatalogOptions(catalog: ProfileNodeCatalogEntry[]): SelectOptionItem[] {
  return catalog.map((c) => ({
    value: c.profileId,
    label: `${c.profileName} (${c.nodes.length} 节点)`,
    group: c.sourceFormat === 'nodes' || c.type === 'local' ? '自建 / 本地订阅' : '其他订阅',
  }));
}

export function defaultResidentialSpec(): ResidentialProxySpec {
  return {
    protocol: 'socks5',
    server: '',
    port: 1080,
    username: '',
    password: '',
    tls: false,
    skipCertVerify: false,
    udp: true,
  };
}

export function emptyChainDraft(defaultGroup?: string, defaultEntry?: string): ProxyChain {
  return {
    id: '',
    name: '',
    enabled: true,
    entry: { mode: 'existing', target: defaultEntry ?? defaultGroup ?? '' },
    relay: { mode: 'none' },
    exit: { mode: 'residential', residential: defaultResidentialSpec() },
    addToGroups: defaultGroup ? [defaultGroup] : [],
    note: '',
  };
}

export function hopModeLabel(mode: ChainHopMode): string {
  switch (mode) {
    case 'none':
      return '跳过';
    case 'existing':
      return '现有节点';
    case 'profile':
      return '自建订阅';
    case 'residential':
      return '住宅代理';
    case 'uri':
      return '自定义链接';
    default:
      return '未设置';
  }
}

export function hopSummaryText(
  hop: ChainHop,
  resolved?: string,
  catalog: ProfileNodeCatalogEntry[] = [],
): string {
  if (resolved) return resolved;
  switch (hop.mode) {
    case 'none':
      return '直连下一跳';
    case 'existing':
      return hop.target || '未选择';
    case 'profile': {
      const prof = catalog.find((c) => c.profileId === hop.profileId);
      if (prof && hop.nodeName) return `${prof.profileName} / ${hop.nodeName}`;
      return hop.nodeName || '未选择自建节点';
    }
    case 'residential': {
      const r = hop.residential;
      if (!r?.server) return '未填写服务器';
      return `${(r.protocol || 'socks5').toUpperCase()} · ${r.server}:${r.port || 0}`;
    }
    case 'uri': {
      const raw = (hop.rawUri ?? '').trim();
      if (!raw) return '未粘贴链接';
      const hash = raw.indexOf('#');
      if (hash >= 0 && raw.slice(hash + 1).trim()) {
        try {
          return decodeURIComponent(raw.slice(hash + 1).trim());
        } catch {
          return raw.slice(hash + 1).trim();
        }
      }
      if (raw.toLowerCase().includes('[interface]')) return 'WireGuard 配置';
      const scheme = raw.split('://')[0];
      return scheme ? `${scheme.toUpperCase()} 自定义节点` : '自定义节点';
    }
    default:
      return '未设置';
  }
}

/**
 * Parses common residential proxy strings pasted by users:
 * - socks5://user:pass@host:port
 * - http://user:pass@host:port
 * - https://user:pass@host:port
 * - host:port:user:pass
 * - socks5:host:port:user:pass / http:host:port:user:pass
 */
export function parseResidentialPaste(raw: string): ResidentialProxySpec | null {
  const cleaned = raw.trim().split('#')[0].trim();
  if (!cleaned) return null;

  if (cleaned.includes('://')) {
    try {
      const u = new URL(cleaned);
      const scheme = u.protocol.replace(':', '').toLowerCase();
      const protocol: 'socks5' | 'http' =
        scheme === 'http' || scheme === 'https' ? 'http' : 'socks5';
      const port = Number(u.port) || (scheme === 'https' ? 443 : protocol === 'http' ? 8080 : 1080);
      if (!u.hostname || port <= 0 || port > 65535) return null;
      return {
        protocol,
        server: u.hostname.replace(/^\[|\]$/g, ''),
        port,
        username: decodeURIComponent(u.username || ''),
        password: decodeURIComponent(u.password || ''),
        tls: scheme === 'https',
        skipCertVerify: false,
        udp: protocol === 'socks5',
      };
    } catch {
      return null;
    }
  }

  let body = cleaned;
  let protocol: 'socks5' | 'http' = 'socks5';
  let tls = false;
  const lower = body.toLowerCase();
  if (lower.startsWith('socks5:')) {
    body = body.slice(7);
  } else if (lower.startsWith('http:')) {
    protocol = 'http';
    body = body.slice(5);
  } else if (lower.startsWith('https:')) {
    protocol = 'http';
    tls = true;
    body = body.slice(6);
  }

  const parts = body.split(':');
  if (parts.length < 2) return null;
  const server = parts[0].trim();
  const port = Number(parts[1].trim());
  if (!server || !Number.isInteger(port) || port <= 0 || port > 65535) return null;
  const username = parts.length >= 3 ? parts[2] : '';
  const password = parts.length >= 4 ? parts.slice(3).join(':') : '';

  return {
    protocol,
    server,
    port,
    username,
    password,
    tls,
    skipCertVerify: false,
    udp: protocol === 'socks5',
  };
}
