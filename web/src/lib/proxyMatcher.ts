import {
  AIRPORT_CODE_MAP,
  CATEGORY_RULES,
  FLAG_CODE_ALIASES,
  ISO_CODE_RE,
  type ProxyCategory,
  REGION_RULES,
} from '@/lib/flagRules';

export type ProxyVisual =
  | { kind: 'flag'; code: string; label: string }
  | { kind: 'category'; category: ProxyCategory; label: string };

export type ProtocolToneKey =
  | 'vless'
  | 'hysteria'
  | 'trojan'
  | 'ss'
  | 'vmess'
  | 'tuic'
  | 'wg'
  | 'urltest'
  | 'selector'
  | 'fallback'
  | 'balance'
  | 'direct'
  | 'reject'
  | 'default';

const FLAG_EMOJI_RE = /([\u{1F1E6}-\u{1F1FF}])([\u{1F1E6}-\u{1F1FF}])/u;
const LEADING_DECOR_RE =
  /^(?:(?:[\u{1F1E6}-\u{1F1FF}]{2})|(?:[\u{2600}-\u{27BF}\u{1F300}-\u{1FAFF}][\u{FE0E}\u{FE0F}\u{200D}\u{2600}-\u{27BF}\u{1F300}-\u{1FAFF}]*))\s*/u;

export function extractFlagFromEmoji(text: string): string | null {
  const m = text.match(FLAG_EMOJI_RE);
  if (!m) return null;
  const a = m[1].codePointAt(0);
  const b = m[2].codePointAt(0);
  if (a === undefined || b === undefined) return null;
  const raw = String.fromCharCode(a - 0x1f1e6 + 97, b - 0x1f1e6 + 97);
  return FLAG_CODE_ALIASES[raw] ?? raw;
}

export function matchFlagCode(name: string): string | null {
  const fromEmoji = extractFlagFromEmoji(name);
  if (fromEmoji) return fromEmoji;

  for (const [code, re] of REGION_RULES) {
    if (re.test(name)) return code;
  }

  const codeMatch = name.match(ISO_CODE_RE);
  if (codeMatch) {
    const token = codeMatch[1].toUpperCase();
    if (AIRPORT_CODE_MAP[token]) return AIRPORT_CODE_MAP[token];
    const lower = token.toLowerCase();
    return FLAG_CODE_ALIASES[lower] ?? lower;
  }

  return null;
}

export function stripLeadingDecorEmoji(name: string): string {
  let current = name;
  for (let i = 0; i < 6; i += 1) {
    const next = current.replace(LEADING_DECOR_RE, '').trim();
    if (!next || next === current) break;
    current = next;
  }
  return current || name;
}

function categoryFromType(nodeType?: string): ProxyCategory {
  const t = (nodeType ?? '').toLowerCase();
  if (t === 'urltest' || t === 'smart') return 'auto';
  if (t === 'selector') return 'select';
  if (t === 'fallback') return 'fallback';
  if (t === 'loadbalance') return 'balance';
  if (t === 'direct') return 'direct';
  if (t === 'reject' || t === 'rejectdrop') return 'reject';
  return 'server';
}

export function resolveProxyVisual(name: string, nodeType?: string): ProxyVisual {
  const label = stripLeadingDecorEmoji(name);
  const flag = matchFlagCode(name);
  if (flag) {
    return { kind: 'flag', code: flag, label };
  }

  for (const [category, re] of CATEGORY_RULES) {
    if (re.test(name)) {
      return { kind: 'category', category, label };
    }
  }

  return { kind: 'category', category: categoryFromType(nodeType), label };
}

export function protocolTone(type?: string): ProtocolToneKey {
  const t = (type ?? '').toLowerCase();
  if (t.includes('vless')) return 'vless';
  if (t.includes('hysteria') || t === 'hy2') return 'hysteria';
  if (t.includes('trojan')) return 'trojan';
  if (t.includes('shadowsocks') || t === 'ss' || t === 'ssr') return 'ss';
  if (t.includes('vmess')) return 'vmess';
  if (t.includes('tuic') || t.includes('anytls')) return 'tuic';
  if (t.includes('wireguard') || t === 'wg') return 'wg';
  if (t === 'urltest' || t === 'smart') return 'urltest';
  if (t === 'selector') return 'selector';
  if (t === 'fallback') return 'fallback';
  if (t === 'loadbalance') return 'balance';
  if (t === 'direct') return 'direct';
  if (t === 'reject' || t === 'rejectdrop') return 'reject';
  return 'default';
}

export function protocolLabel(type?: string): string {
  if (!type) return 'Node';
  const map: Record<string, string> = {
    Vless: 'VLESS',
    Vmess: 'VMess',
    Shadowsocks: 'SS',
    ShadowsocksR: 'SSR',
    Hysteria2: 'HY2',
    WireGuard: 'WG',
    URLTest: 'URLTest',
    Smart: 'Smart',
    LoadBalance: 'Balance',
  };
  return map[type] ?? type;
}

export function protocolBadgeTone(
  type?: string,
): 'ok' | 'warn' | 'err' | 'info' | 'ai' | 'mute' {
  switch (protocolTone(type)) {
    case 'vless':
    case 'tuic':
    case 'selector':
      return 'info';
    case 'hysteria':
    case 'wg':
    case 'balance':
      return 'ai';
    case 'trojan':
    case 'vmess':
    case 'fallback':
      return 'warn';
    case 'ss':
    case 'urltest':
    case 'direct':
      return 'ok';
    case 'reject':
      return 'err';
    default:
      return 'mute';
  }
}

export function resolveProxyChain(
  startName: string,
  allProxies: Record<string, { now?: string } | undefined>,
): string[] {
  const chain: string[] = [];
  const visited = new Set<string>();
  let current: string | undefined = startName;
  while (current && !visited.has(current) && chain.length < 12) {
    visited.add(current);
    chain.push(current);
    const next: string | undefined = allProxies[current]?.now;
    if (!next || next === current) break;
    current = next;
  }
  return chain;
}
