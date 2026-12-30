import type { Settings } from '@/types/glash';

export type SettingsTab =
  | 'general'
  | 'dns'
  | 'tun'
  | 'home'
  | 'sniffer'
  | 'notify'
  | 'mcp'
  | 'security'
  | 'webdav'
  | 'maintenance';

export const SETTINGS_TABS: { value: SettingsTab; label: string }[] = [
  { value: 'general', label: '基础与端口' },
  { value: 'dns', label: 'DNS' },
  { value: 'tun', label: 'TUN 旁路由' },
  { value: 'home', label: '回家网关' },
  { value: 'sniffer', label: '嗅探与 Smart' },
  { value: 'notify', label: '通知告警' },
  { value: 'mcp', label: 'AI / MCP' },
  { value: 'security', label: '安全与远端' },
  { value: 'webdav', label: '云端同步' },
  { value: 'maintenance', label: '系统维护' },
];

const CRON_FIELD_RE = /^[\d*/,\-]+$/;
const CRON_MACRO_RE = /^@(?:yearly|annually|monthly|weekly|daily|midnight|hourly)$/;

export function isValidCron(expr: string): boolean {
  const trimmed = expr.trim();
  if (!trimmed) return true;
  if (CRON_MACRO_RE.test(trimmed)) return true;
  const parts = trimmed.split(/\s+/);
  if (parts.length !== 5) return false;
  return parts.every((p) => CRON_FIELD_RE.test(p));
}

export function isValidHttpUrl(raw: string): boolean {
  try {
    const u = new URL(raw.trim());
    return u.protocol === 'http:' || u.protocol === 'https:';
  } catch {
    return false;
  }
}

export function validateSettings(settings: Settings): string[] {
  const errors: string[] = [];

  const portEntries: [string, number][] = [
    ['HTTP 端口', settings.ports.httpPort || 0],
    ['SOCKS5 端口', settings.ports.socksPort || 0],
    ['Mixed 端口', settings.ports.mixedPort || 0],
    ['Redir 端口', settings.ports.redirPort || 0],
    ['TProxy 端口', settings.ports.tproxyPort || 0],
  ];

  const usedPorts = new Map<number, string>();
  for (const [label, port] of portEntries) {
    if (port === 0) continue;
    if (!Number.isInteger(port) || port < 1 || port > 65535) {
      errors.push(`${label} 需在 1 ~ 65535 之间`);
      continue;
    }
    const conflict = usedPorts.get(port);
    if (conflict) {
      errors.push(`${label} 与 ${conflict} 冲突（${port}）`);
    } else {
      usedPorts.set(port, label);
    }
  }

  for (const entry of settings.authentication ?? []) {
    const idx = entry.indexOf(':');
    if (idx <= 0 || idx === entry.length - 1) {
      errors.push(`端口认证格式无效（${entry}）`);
      break;
    }
  }

  const mtu = settings.tun.mtu || 0;
  if (mtu !== 0 && (!Number.isInteger(mtu) || mtu < 576 || mtu > 65535)) {
    errors.push('TUN MTU 需为 0 或 576 ~ 65535');
  }

  if (settings.geodata.autoUpdateCron && !isValidCron(settings.geodata.autoUpdateCron)) {
    errors.push('GeoData Cron 格式无效（需 5 段，如 0 3 * * 0）');
  }

  if (settings.geodata.githubMirror?.trim() && !isValidHttpUrl(settings.geodata.githubMirror)) {
    errors.push('GitHub 镜像地址需以 http:// 或 https:// 开头');
  }

  if (settings.autoUpdate?.cron && !isValidCron(settings.autoUpdate.cron)) {
    errors.push('自动更新 Cron 格式无效（需 5 段，如 0 4 * * *）');
  }

  if (settings.autoUpdate?.watchtowerUrl?.trim() && !isValidHttpUrl(settings.autoUpdate.watchtowerUrl)) {
    errors.push('Watchtower 地址需以 http:// 或 https:// 开头');
  }

  for (const b of settings.remoteBackends ?? []) {
    if (!b.name.trim()) {
      errors.push('远端实例名称不能为空');
      break;
    }
    if (!isValidHttpUrl(b.url)) {
      errors.push(`远端实例「${b.name}」地址格式无效`);
      break;
    }
  }

  return errors;
}

export function buildSaveFeedback(
  prev: Settings | null,
  next: Settings,
  proxyRunning: boolean,
): string {
  if (!proxyRunning) {
    return '已保存，开启代理后生效';
  }
  const portsChanged =
    prev !== null &&
    (prev.ports.httpPort !== next.ports.httpPort ||
      prev.ports.socksPort !== next.ports.socksPort ||
      prev.ports.mixedPort !== next.ports.mixedPort ||
      (prev.ports.redirPort || 0) !== (next.ports.redirPort || 0) ||
      (prev.ports.tproxyPort || 0) !== (next.ports.tproxyPort || 0));

  if (portsChanged) {
    return '已保存并热重载（bridge 模式请同步宿主机端口映射）';
  }

  const tunChanged = prev !== null && JSON.stringify(prev.tun) !== JSON.stringify(next.tun);
  if (tunChanged) {
    return '已保存，TUN 与内核已热重载';
  }

  if (prev !== null) {
    const stripMcp = (s: Settings) => ({ ...s, mcp: undefined });
    if (
      JSON.stringify(prev.mcp) !== JSON.stringify(next.mcp) &&
      JSON.stringify(stripMcp(prev)) === JSON.stringify(stripMcp(next))
    ) {
      return 'MCP 设置已即时生效';
    }
  }

  return '已保存并热重载生效';
}
