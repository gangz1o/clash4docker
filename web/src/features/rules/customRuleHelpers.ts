import type { CustomRule } from '@/types/glash';

export const RULE_TYPES = [
  'DOMAIN-SUFFIX',
  'DOMAIN',
  'DOMAIN-KEYWORD',
  'DOMAIN-REGEX',
  'IP-CIDR',
  'IP-CIDR6',
  'IP-ASN',
  'SRC-IP-CIDR',
  'DST-PORT',
  'SRC-PORT',
  'PROCESS-NAME',
  'GEOIP',
  'GEOSITE',
];

export const NO_RESOLVE_TYPES = new Set([
  'IP-CIDR',
  'IP-CIDR6',
  'IP-ASN',
  'GEOIP',
  'SRC-IP-CIDR',
]);

export function ruleDedupKey(type: string, payload: string): string {
  return `${type.trim().toUpperCase()}|${payload.trim().toLowerCase()}`;
}

export function formatRuleExpression(r: CustomRule): string {
  const base = `${r.type},${r.payload},${r.target}`;
  return r.noResolve && NO_RESOLVE_TYPES.has(r.type.toUpperCase())
    ? `${base},no-resolve`
    : base;
}

export function parseBatchRules(
  raw: string,
  existing: CustomRule[],
): { added: CustomRule[]; skipped: number } {
  const seen = new Set(existing.map((r) => ruleDedupKey(r.type, r.payload)));
  const added: CustomRule[] = [];
  let skipped = 0;
  const now = Date.now();

  for (const rawLine of raw.split(/\r?\n/)) {
    const cleaned = rawLine.trim().replace(/^-\s*/, '').replace(/^['"]|['"]$/g, '');
    if (!cleaned || cleaned.startsWith('#')) continue;
    const parts = cleaned.split(',').map((s) => s.trim());
    if (parts.length < 3) {
      skipped += 1;
      continue;
    }
    const [rawType, payload, target, opt] = parts;
    const type = rawType.toUpperCase();
    if (!type || !payload || !target) {
      skipped += 1;
      continue;
    }
    const key = ruleDedupKey(type, payload);
    if (seen.has(key)) {
      skipped += 1;
      continue;
    }
    seen.add(key);
    added.push({
      id: `rule-${now}-${added.length}-${Math.random().toString(36).slice(2, 6)}`,
      enabled: true,
      type,
      payload,
      target,
      noResolve: (opt ?? '').toLowerCase() === 'no-resolve',
      comment: '批量导入',
    });
  }

  return { added, skipped };
}

export interface YamlSnippet {
  id: string;
  label: string;
  content: string;
}

export const YAML_SNIPPETS: YamlSnippet[] = [
  {
    id: 'sniffer',
    label: '+ Sniffer 域名嗅探',
    content: `sniffer:\n  enable: true\n  parse-pure-ip: true\n  sniff:\n    HTTP:\n      ports: [80, 8080-8880]\n    TLS:\n      ports: [443, 8443]`,
  },
  {
    id: 'dns',
    label: '+ 自定义 DNS 分流',
    content: `dns:\n  nameserver-policy:\n    "+.internal.lan": 192.168.1.1\n    "geosite:cn": https://dns.alidns.com/dns-query`,
  },
  {
    id: 'hosts',
    label: '+ 内网 Hosts 映射',
    content: `hosts:\n  nas.local: 192.168.1.10\n  router.local: 192.168.1.1`,
  },
  {
    id: 'rule-provider',
    label: '+ Rule-Provider 示例',
    content: `rule-providers:\n  custom_direct:\n    type: http\n    behavior: domain\n    format: mrs\n    url: "https://example.com/rules.mrs"\n    interval: 86400`,
  },
];

export function validateYamlOverride(yaml: string): string[] {
  const warnings: string[] = [];
  if (!yaml.trim()) return warnings;
  const lines = yaml.split(/\r?\n/);

  lines.forEach((raw, idx) => {
    const lineNo = idx + 1;
    if (/^\t/.test(raw)) {
      warnings.push(`第 ${lineNo} 行：检测到 Tab 缩进，YAML 要求使用空格缩进`);
    }
    const trimmed = raw.trim();
    if (!trimmed || trimmed.startsWith('#')) return;

    const indent = (raw.match(/^ */)?.[0] ?? '').length;
    if (indent % 2 !== 0) {
      warnings.push(`第 ${lineNo} 行：缩进为奇数（${indent} 空格），建议使用 2 空格对齐`);
    }

    if (!trimmed.startsWith('-') && !trimmed.includes(':') && !/^[\[\]{}]/.test(trimmed)) {
      warnings.push(`第 ${lineNo} 行：缺少键值对冒号「:」或列表项前缀「-」`);
    }

    const singleQuotes = (trimmed.match(/(?<!\\)'/g) ?? []).length;
    const doubleQuotes = (trimmed.match(/(?<!\\)"/g) ?? []).length;
    if (singleQuotes % 2 !== 0 || doubleQuotes % 2 !== 0) {
      warnings.push(`第 ${lineNo} 行：存在未闭合的引号`);
    }
  });

  return warnings.slice(0, 6);
}

export function inferRuleSetFromUrl(rawUrl: string): { format?: string; name?: string } {
  const trimmed = rawUrl.trim();
  if (!trimmed) return {};
  try {
    const u = new URL(trimmed);
    const file = u.pathname.split('/').filter(Boolean).pop() ?? '';
    const lower = file.toLowerCase();
    let format: string | undefined;
    if (lower.endsWith('.mrs')) format = 'mrs';
    else if (lower.endsWith('.yaml') || lower.endsWith('.yml')) format = 'yaml';
    else if (lower.endsWith('.txt') || lower.endsWith('.list')) format = 'text';

    const stem = file
      .replace(/\.(mrs|ya?ml|txt|list)$/i, '')
      .replace(/[^A-Za-z0-9_-]+/g, '_')
      .replace(/^_+|_+$/g, '');
    return { format, name: stem || undefined };
  } catch {
    return {};
  }
}
