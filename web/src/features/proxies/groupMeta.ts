import { CHAIN_INTERNAL_PREFIX, HIDDEN_INTERNAL_GROUPS } from '@/features/proxies/proxyTestOpts';
import type { GroupItemSummary } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';

export interface GroupTypeOption {
  value: string;
  label: string;
  hint: string;
  requiresSmartCore?: boolean;
}

export interface StrategyOption {
  value: string;
  label: string;
  hint: string;
}

export const GROUP_TYPE_OPTIONS: GroupTypeOption[] = [
  {
    value: 'select',
    label: 'select · 手动',
    hint: '手动点选节点，适合主力分组或需要固定出口 IP 的场景',
  },
  {
    value: 'url-test',
    label: 'url-test · 测速',
    hint: '定时测速并自动切换到最低延迟节点，容差范围内不频繁跳变',
  },
  {
    value: 'fallback',
    label: 'fallback · 故障转移',
    hint: '按成员顺序优先使用第 1 个节点，不可用时自动切到下一个备用节点',
  },
  {
    value: 'load-balance',
    label: 'load-balance · 负载均衡',
    hint: '将并发连接分散到多个可用节点，适合多线程下载或并发请求',
  },
  {
    value: 'smart',
    label: 'smart · 智能',
    hint: 'Smart 内核专属，结合历史连接表现与 LightGBM 模型自动选路',
    requiresSmartCore: true,
  },
];

export const LOAD_BALANCE_STRATEGIES: StrategyOption[] = [
  {
    value: 'consistent-hashing',
    label: 'consistent-hashing · 同域名固定节点',
    hint: '同一目标域名固定走同一节点，网站登录更稳（推荐）',
  },
  {
    value: 'sticky-sessions',
    label: 'sticky-sessions · 粘性会话',
    hint: '同一来源与目标在会话期内固定走同一节点',
  },
  {
    value: 'round-robin',
    label: 'round-robin · 轮询',
    hint: '按请求依次轮换节点，并发均摊但出口 IP 会频繁变化',
  },
];

export const SMART_STRATEGIES: StrategyOption[] = [
  {
    value: 'sticky-sessions',
    label: 'sticky-sessions · 粘性会话',
    hint: '同一会话尽量保持节点稳定，减少频繁切换（推荐）',
  },
  {
    value: 'round-robin',
    label: 'round-robin · 轮询',
    hint: '在高分候选节点之间轮询分发连接',
  },
];

export const STANDARD_GROUP_TYPES = new Set(GROUP_TYPE_OPTIONS.map((o) => o.value));

export function groupUsesHealthCheck(type: string): boolean {
  return type === 'url-test' || type === 'fallback' || type === 'load-balance' || type === 'smart';
}

export function groupUsesTolerance(type: string): boolean {
  return type === 'url-test';
}

export function getStrategyOptions(type: string): StrategyOption[] | null {
  if (type === 'load-balance') return LOAD_BALANCE_STRATEGIES;
  if (type === 'smart') return SMART_STRATEGIES;
  return null;
}

export function defaultStrategyForType(type: string): string {
  if (type === 'load-balance') return 'consistent-hashing';
  if (type === 'smart') return 'sticky-sessions';
  return '';
}

export function normalizeStrategyForType(type: string, current: string): string {
  const opts = getStrategyOptions(type);
  if (!opts) return '';
  if (opts.some((o) => o.value === current)) return current;
  return defaultStrategyForType(type);
}

export function getGroupTypeHint(type: string, isSmartCore: boolean): { text: string; warn?: boolean } {
  if (type === 'smart' && !isSmartCore) {
    return {
      text: '当前为官方 Mihomo 内核，不支持 smart 类型；请改选其他类型或切换至 Smart 内核',
      warn: true,
    };
  }
  const found = GROUP_TYPE_OPTIONS.find((o) => o.value === type);
  if (found) return { text: found.hint };
  if (type === 'relay') {
    return {
      text: '旧版链式代理组（官方已废弃），建议改用独立的「链式代理」功能',
      warn: true,
    };
  }
  return { text: '自定义策略组类型，可在 YAML 模式编辑完整参数' };
}

export function getStrategyHint(type: string, strategy: string): string | undefined {
  return getStrategyOptions(type)?.find((o) => o.value === strategy)?.hint;
}

const MIHOMO_GROUP_TYPE_MAP: Record<string, string> = {
  Selector: 'select',
  URLTest: 'url-test',
  Fallback: 'fallback',
  LoadBalance: 'load-balance',
  Smart: 'smart',
};

export function buildBuiltinGlobalSummary(group: ProxyNode): GroupItemSummary {
  const type = MIHOMO_GROUP_TYPE_MAP[group.type] ?? 'select';
  const filtered = (group.all ?? []).filter(
    (name) =>
      name !== 'GLOBAL' &&
      !HIDDEN_INTERNAL_GROUPS.has(name) &&
      !name.startsWith(CHAIN_INTERNAL_PREFIX),
  );
  const proxies = filtered.length > 0 ? filtered : ['DIRECT'];
  const yaml = [
    'name: "GLOBAL"',
    `type: ${type}`,
    'proxies:',
    ...proxies.map((m) => `  - ${JSON.stringify(m)}`),
  ].join('\n');
  return {
    name: 'GLOBAL',
    type,
    proxies,
    use: [],
    yaml,
    customized: false,
  };
}
