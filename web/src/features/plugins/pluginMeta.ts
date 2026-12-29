import type { BadgeTone } from '@/components/ui/Badge';
import type { PluginCapability, PluginTrust } from '@/types/plugins';

export interface PermissionMeta {
  label: string;
  description: string;
  highRisk?: boolean;
}

export const PERMISSION_META: Record<string, PermissionMeta> = {
  storage: {
    label: '本地持久化存储',
    description: '在插件专属隔离空间内读写轻量 KV 数据（上限 256KB）',
  },
  notify: {
    label: '发送通知告警',
    description: '复用 Glash 已配置的通知通道推送消息',
  },
  'mihomo:read': {
    label: '读取代理与延迟',
    description: '读取节点、策略组列表及测速延迟（不含订阅链接与密钥）',
  },
  http: {
    label: '公网 HTTP 请求',
    description: '访问外部公网接口（自动屏蔽内网、回环及保留地址）',
  },
  proxy_http: {
    label: '节点隔离探测',
    description: '通过 Glash 隐藏隔离探测通道指定节点发起网络探测（如解锁检测）',
  },
  'http:lan': {
    label: '局域网 HTTP 请求',
    description: '允许访问局域网或本机内网服务（如内网 Webhook / HomeAssistant）',
    highRisk: true,
  },
  'mihomo:select': {
    label: '切换策略组节点',
    description: '允许自动修改 Mihomo 策略组当前选中的代理节点',
    highRisk: true,
  },
  'config:add_proxies': {
    label: '注入新代理节点',
    description: '允许在编译配置时新增外部代理节点或 proxy-provider',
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
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleDateString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit' });
}

export function formatDateTime(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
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
