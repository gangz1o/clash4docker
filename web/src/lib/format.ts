export function formatBytes(bytes: number | undefined): string {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx += 1;
  }
  return `${val >= 100 || idx === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`;
}

export function formatSpeed(bytesPerSec: number | undefined): string {
  return `${formatBytes(bytesPerSec)}/s`;
}

const MIN_VALID_TIMESTAMP_MS = Date.UTC(1971, 0, 1);

function parseValidTimestamp(iso?: string): number | null {
  if (!iso) return null;
  const ts = Date.parse(iso);
  if (Number.isNaN(ts) || ts < MIN_VALID_TIMESTAMP_MS) return null;
  return ts;
}

export function hasValidTimestamp(iso?: string): boolean {
  return parseValidTimestamp(iso) !== null;
}

export function formatRelativeTime(iso?: string): string {
  if (!iso) return '从未';
  const ts = Date.parse(iso);
  if (Number.isNaN(ts)) return iso;
  if (ts < MIN_VALID_TIMESTAMP_MS) return '从未';
  const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diffSec < 60) return `${diffSec} 秒前`;
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)} 分钟前`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)} 小时前`;
  const date = new Date(ts);
  const sameYear = date.getFullYear() === new Date().getFullYear();
  return date.toLocaleString('zh-CN', {
    ...(sameYear ? {} : { year: 'numeric' }),
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  });
}

export function formatUnixDate(unixSec?: number): string {
  if (!unixSec || unixSec <= 0) return '无限期';
  return new Date(unixSec * 1000).toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  });
}

export function formatDuration(startIso: string): string {
  const ts = parseValidTimestamp(startIso);
  if (ts === null) return '-';
  const sec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (sec < 60) return `${sec}s`;
  if (sec < 3600) return `${Math.floor(sec / 60)}m ${sec % 60}s`;
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  return `${h}h ${m}m`;
}

export function formatUptime(startIso?: string): string {
  const ts = parseValidTimestamp(startIso);
  if (ts === null) return '未运行';
  const sec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d} 天 ${h} 小时`;
  if (h > 0) return `${h} 小时 ${m} 分`;
  if (m > 0) return `${m} 分 ${sec % 60} 秒`;
  return `${sec} 秒`;
}

export function formatRemainingDays(unixSec?: number): {
  label: string;
  tone: 'ok' | 'warn' | 'err' | 'mute';
} {
  if (!unixSec || unixSec <= 0) return { label: '无限期', tone: 'mute' };
  const diffDays = Math.ceil((unixSec * 1000 - Date.now()) / 86400000);
  if (diffDays < 0) return { label: `已过期 ${Math.abs(diffDays)} 天`, tone: 'err' };
  if (diffDays === 0) return { label: '今日到期', tone: 'err' };
  if (diffDays <= 7) return { label: `剩 ${diffDays} 天`, tone: 'warn' };
  return { label: `剩 ${diffDays} 天`, tone: 'ok' };
}

export function maskIP(ip: string): string {
  if (!ip) return '';
  if (ip.includes(':')) {
    const parts = ip.split(':');
    if (parts.length <= 2) return '****::****';
    return `${parts[0]}:****:****:${parts[parts.length - 1] || '****'}`;
  }
  const parts = ip.split('.');
  if (parts.length === 4) {
    return `${parts[0]}.*.*.${parts[3]}`;
  }
  return '***';
}

export function delayTone(delay?: number): 'ok' | 'warn' | 'err' | 'mute' {
  if (delay === undefined || delay <= 0) return 'mute';
  if (delay < 200) return 'ok';
  if (delay < 500) return 'warn';
  return 'err';
}
