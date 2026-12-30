import type { BadgeTone } from '@/components/ui/Badge';
import { hasValidTimestamp } from '@/lib/format';
import type { PluginCapability, PluginTrust } from '@/types/plugins';

export { hasValidTimestamp };

export interface PermissionMeta {
  label: string;
  description: string;
  highRisk?: boolean;
}

export const PERMISSION_META: Record<string, PermissionMeta> = {
  storage: {
    label: '本地存储',
    description: '读写插件隔离 KV（上限 256KB）',
  },
  notify: {
    label: '发送通知',
    description: '通过已配置通知通道推送消息',
  },
  'mihomo:read': {
    label: '读取代理与延迟',
    description: '读取节点、策略组及延迟（不含密钥）',
  },
  http: {
    label: '公网 HTTP',
    description: '访问公网接口（屏蔽内网地址）',
  },
  proxy_http: {
    label: '节点探测',
    description: '经指定节点发起隔离网络探测',
  },
  'http:lan': {
    label: '局域网 HTTP',
    description: '访问局域网或本机内网服务',
    highRisk: true,
  },
  'mihomo:select': {
    label: '切换策略组节点',
    description: '自动修改策略组选中节点',
    highRisk: true,
  },
  'config:add_proxies': {
    label: '注入代理节点',
    description: '编译配置时新增节点或 provider',
    highRisk: true,
  },
};

export const CAPABILITY_META: Record<PluginCapability, { label: string; tone: BadgeTone }> = {
  compile: { label: '配置编译', tone: 'brand' },
  cron: { label: '定时任务', tone: 'info' },
  action: { label: '快捷操作', tone: 'ok' },
  notify: { label: '通知渠道', tone: 'ai' },
  view: { label: '状态面板', tone: 'mute' },
};

export const TRUST_META: Record<PluginTrust, { label: string; tone: BadgeTone }> = {
  official: { label: '官方', tone: 'brand' },
  alliance: { label: '联盟', tone: 'ok' },
  custom: { label: '第三方', tone: 'warn' },
};

export function formatDownloads(count: number): string {
  if (!Number.isFinite(count) || count <= 0) return '0';
  if (count >= 10000) return `${(count / 10000).toFixed(1).replace(/\.0$/, '')}w`;
  if (count >= 1000) return `${(count / 1000).toFixed(1).replace(/\.0$/, '')}k`;
  return String(count);
}

export function formatShortDate(iso?: string): string {
  if (!hasValidTimestamp(iso)) return '—';
  const d = new Date(iso!);
  return d.toLocaleDateString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' });
}

export function formatDateTime(iso?: string): string {
  if (!hasValidTimestamp(iso)) return '—';
  const d = new Date(iso!);
  return d.toLocaleString('zh-CN', { hour12: false });
}

export function isHighRiskPermission(perm: string): boolean {
  return Boolean(PERMISSION_META[perm]?.highRisk);
}

export interface MarkdownBlock {
  type: 'h1' | 'h2' | 'h3' | 'p' | 'ul' | 'code';
  text?: string;
  items?: string[];
}

export function parseSimpleMarkdown(src: string): MarkdownBlock[] {
  const lines = src.replace(/\r\n/g, '\n').split('\n');
  const blocks: MarkdownBlock[] = [];
  let inCode = false;
  let codeBuf: string[] = [];
  let listBuf: string[] = [];
  let paraBuf: string[] = [];

  const flushPara = () => {
    if (paraBuf.length > 0) {
      blocks.push({ type: 'p', text: paraBuf.join(' ').trim() });
      paraBuf = [];
    }
  };
  const flushList = () => {
    if (listBuf.length > 0) {
      blocks.push({ type: 'ul', items: [...listBuf] });
      listBuf = [];
    }
  };

  for (const line of lines) {
    if (line.trimStart().startsWith('```')) {
      flushPara();
      flushList();
      if (inCode) {
        blocks.push({ type: 'code', text: codeBuf.join('\n') });
        codeBuf = [];
        inCode = false;
      } else {
        inCode = true;
      }
      continue;
    }
    if (inCode) {
      codeBuf.push(line);
      continue;
    }
    const trimmed = line.trim();
    if (!trimmed) {
      flushPara();
      flushList();
      continue;
    }
    if (trimmed.startsWith('### ')) {
      flushPara();
      flushList();
      blocks.push({ type: 'h3', text: trimmed.slice(4) });
    } else if (trimmed.startsWith('## ')) {
      flushPara();
      flushList();
      blocks.push({ type: 'h2', text: trimmed.slice(3) });
    } else if (trimmed.startsWith('# ')) {
      flushPara();
      flushList();
      blocks.push({ type: 'h1', text: trimmed.slice(2) });
    } else if (/^[-*+]\s+/.test(trimmed)) {
      flushPara();
      listBuf.push(trimmed.replace(/^[-*+]\s+/, ''));
    } else {
      flushList();
      paraBuf.push(trimmed);
    }
  }
  flushPara();
  flushList();
  if (inCode && codeBuf.length > 0) {
    blocks.push({ type: 'code', text: codeBuf.join('\n') });
  }
  return blocks;
}
