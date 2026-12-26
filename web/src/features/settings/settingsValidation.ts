import type { Settings } from '@/types/glash';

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
      errors.push(`${label} 必须在 1 ~ 65535 之间（0 表示保留原配置）`);
      continue;
    }
    const conflict = usedPorts.get(port);
    if (conflict) {
      errors.push(`${label} 与 ${conflict} 冲突（同为 ${port}）`);
    } else {
      usedPorts.set(port, label);
    }
  }

  for (const entry of settings.authentication ?? []) {
    const idx = entry.indexOf(':');
    if (idx <= 0 || idx === entry.length - 1) {
      errors.push(`代理认证账号格式无效（${entry}）`);
      break;
    }
  }

  const mtu = settings.tun.mtu || 0;
  if (mtu !== 0 && (!Number.isInteger(mtu) || mtu < 576 || mtu > 65535)) {
    errors.push('TUN MTU 必须为 0（默认）或 576 ~ 65535 之间的整数');
  }

  if (settings.geodata.autoUpdateCron && !isValidCron(settings.geodata.autoUpdateCron)) {
    errors.push('GeoData 自动更新 Cron 格式无效，请输入标准 5 段 Cron（如 0 3 * * 0）');
  }

  if (settings.geodata.githubMirror?.trim() && !isValidHttpUrl(settings.geodata.githubMirror)) {
    errors.push('GitHub 加速镜像前缀必须以 http:// 或 https:// 开头');
  }

  if (settings.autoUpdate?.cron && !isValidCron(settings.autoUpdate.cron)) {
    errors.push('自动更新 Cron 格式无效，请输入标准 5 段 Cron（如 0 4 * * *）');
  }

  if (settings.autoUpdate?.watchtowerUrl?.trim() && !isValidHttpUrl(settings.autoUpdate.watchtowerUrl)) {
    errors.push('Watchtower HTTP API 地址必须以 http:// 或 https:// 开头');
  }

  for (const b of settings.remoteBackends ?? []) {
    if (!b.name.trim()) {
      errors.push('远端实例名称不能为空');
      break;
    }
    if (!isValidHttpUrl(b.url)) {
      errors.push(`远端实例「${b.name}」的地址必须是有效的 http:// 或 https:// URL`);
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
    return '设置已持久化保存，开启本机代理服务后生效';
  }
  const portsChanged =
    prev !== null &&
    (prev.ports.httpPort !== next.ports.httpPort ||
      prev.ports.socksPort !== next.ports.socksPort ||
      prev.ports.mixedPort !== next.ports.mixedPort ||
      (prev.ports.redirPort || 0) !== (next.ports.redirPort || 0) ||
      (prev.ports.tproxyPort || 0) !== (next.ports.tproxyPort || 0));

  if (portsChanged) {
    return '设置已保存并热重载；若容器使用 Docker bridge 模式，请同步宿主机端口映射';
  }

  const tunChanged = prev !== null && JSON.stringify(prev.tun) !== JSON.stringify(next.tun);
  if (tunChanged) {
    return '设置已持久化保存，TUN 与内核配置已热重载生效';
  }

  return '设置已持久化保存并热重载生效';
}
