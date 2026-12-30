import { hasValidTimestamp } from '@/lib/format';

export type SetupSourceMode = 'subscription' | 'local' | 'backup' | 'webdav';
export type SetupStep = 'welcome' | 'source' | 'finish';

export interface ParsedBackup {
  fileName: string;
  bundle: Record<string, unknown>;
  profileCount: number;
  hasSecret: boolean;
  exportedAt: string;
}

export const CRON_OPTIONS: { value: string; label: string; short: string }[] = [
  { value: '', label: '不自动更新', short: '手动更新' },
  { value: '*/30 * * * *', label: '每 30 分钟', short: '每 30 分钟' },
  { value: '0 */6 * * *', label: '每 6 小时（推荐）', short: '每 6 小时' },
  { value: '0 */12 * * *', label: '每 12 小时', short: '每 12 小时' },
  { value: '0 4 * * *', label: '每天 04:00', short: '每天 04:00' },
];

export function formatCronShort(cron: string): string {
  return CRON_OPTIONS.find((o) => o.value === cron)?.short ?? (cron || '手动更新');
}

export function validateSubUrl(raw: string): { url: string; error: string | null } {
  const trimmed = raw.trim();
  if (!trimmed) return { url: '', error: '请输入订阅链接' };
  try {
    const parsed = new URL(trimmed);
    if ((parsed.protocol !== 'http:' && parsed.protocol !== 'https:') || !parsed.hostname) {
      return { url: trimmed, error: '订阅链接需以 http:// 或 https:// 开头' };
    }
    return { url: trimmed, error: null };
  } catch {
    return { url: trimmed, error: '订阅链接格式不正确，请检查是否完整' };
  }
}

export function parseOptionalPort(raw: string, name: string): { port: number; error: string | null } {
  const trimmed = raw.trim();
  if (!trimmed) return { port: 0, error: null };
  if (!/^\d+$/.test(trimmed)) return { port: 0, error: `${name} 端口必须为整数` };
  const n = Number(trimmed);
  if (!Number.isInteger(n) || n < 1 || n > 65535) {
    return { port: 0, error: `${name} 端口需在 1 ~ 65535 之间` };
  }
  return { port: n, error: null };
}

export function validateOptionalPorts(
  httpRaw: string,
  socksRaw: string,
  mixedRaw: string,
): { httpPort: number; socksPort: number; mixedPort: number; error: string | null } {
  const entries = [
    { name: 'HTTP', raw: httpRaw },
    { name: 'SOCKS5', raw: socksRaw },
    { name: 'Mixed', raw: mixedRaw },
  ];
  const parsed: number[] = [];
  const seen = new Map<number, string>();
  for (const item of entries) {
    const res = parseOptionalPort(item.raw, item.name);
    if (res.error) return { httpPort: 0, socksPort: 0, mixedPort: 0, error: res.error };
    if (res.port > 0) {
      const prev = seen.get(res.port);
      if (prev) {
        return {
          httpPort: 0,
          socksPort: 0,
          mixedPort: 0,
          error: `${item.name} 端口与 ${prev} 端口冲突（${res.port}）`,
        };
      }
      seen.set(res.port, item.name);
    }
    parsed.push(res.port);
  }
  return { httpPort: parsed[0], socksPort: parsed[1], mixedPort: parsed[2], error: null };
}

const SECRET_ALPHABET = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789';

export function generateSecret(length = 20): string {
  const buf = new Uint8Array(length);
  if (typeof crypto !== 'undefined' && crypto.getRandomValues) {
    crypto.getRandomValues(buf);
  } else {
    for (let i = 0; i < length; i += 1) buf[i] = Math.floor(Math.random() * 256);
  }
  let out = '';
  for (let i = 0; i < length; i += 1) {
    out += SECRET_ALPHABET[buf[i] % SECRET_ALPHABET.length];
  }
  return out;
}

export const MAX_SETUP_FILE_BYTES = 16 * 1024 * 1024;

export async function parseBackupFile(file: File): Promise<ParsedBackup> {
  if (file.size > MAX_SETUP_FILE_BYTES) {
    throw new Error('备份文件过大，请上传不超过 16 MB 的文件');
  }
  const text = await file.text();
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    throw new Error('无法解析 JSON，请确认选择的是 glash 备份文件');
  }
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
    throw new Error('备份文件格式不正确');
  }
  const obj = raw as Record<string, unknown>;
  if (!('settings' in obj) && !('profiles' in obj)) {
    throw new Error('缺少配置字段，请确认选择的是 glash 导出的备份文件');
  }
  const profiles = obj.profiles as { items?: unknown[] } | undefined;
  const settings = obj.settings as { secret?: string } | undefined;
  const exportedRaw = typeof obj.exportedAt === 'string' ? obj.exportedAt : '';
  let exportedAt = '';
  if (hasValidTimestamp(exportedRaw)) {
    exportedAt = new Date(exportedRaw).toLocaleString('zh-CN', { hour12: false });
  }
  return {
    fileName: file.name,
    bundle: obj,
    profileCount: Array.isArray(profiles?.items) ? profiles.items.length : 0,
    hasSecret: Boolean(settings?.secret && String(settings.secret).trim()),
    exportedAt,
  };
}
