import { normalizeFlowStyleGroupYAML } from '@/features/proxies/groupFlowYaml';

export interface VisualGroupFields {
  name: string;
  type: string;
  members: string[];
  url: string;
  interval: number;
  tolerance: number;
  strategy?: string;
  useProviders: string[];
}

const BASIC_MANAGED_KEYS = new Set([
  'name',
  'type',
  'proxies',
  'url',
  'interval',
  'tolerance',
  'strategy',
]);

interface YamlBlock {
  key: string;
  lines: string[];
}

function splitTopLevelBlocks(raw: string): { preamble: string[]; blocks: YamlBlock[] } {
  const lines = normalizeFlowStyleGroupYAML(raw).replace(/\r\n/g, '\n').split('\n');
  const preamble: string[] = [];
  const blocks: YamlBlock[] = [];
  let current: YamlBlock | null = null;

  for (const line of lines) {
    const m = line.match(/^([A-Za-z0-9_-]+)\s*:(.*)$/);
    if (m) {
      if (current) blocks.push(current);
      current = { key: m[1], lines: [line] };
    } else if (current) {
      current.lines.push(line);
    } else if (line.trim() !== '') {
      preamble.push(line);
    }
  }
  if (current) blocks.push(current);
  return { preamble, blocks };
}

function trimTrailingEmpty(lines: string[]): string[] {
  const out = [...lines];
  while (out.length > 0 && out[out.length - 1].trim() === '') out.pop();
  return out;
}

export function extractGroupStrategy(yaml: string): string {
  if (!yaml.trim()) return '';
  const { blocks } = splitTopLevelBlocks(yaml);
  const block = blocks.find((b) => b.key === 'strategy');
  if (!block || block.lines.length === 0) return '';
  const m = block.lines[0].match(/^strategy\s*:\s*(.*)$/);
  if (!m) return '';
  const raw = m[1].trim();
  if (!raw) return '';
  if ((raw.startsWith('"') && raw.includes('"', 1)) || (raw.startsWith("'") && raw.includes("'", 1))) {
    const q = raw[0];
    const end = raw.indexOf(q, 1);
    return raw.slice(1, end).trim();
  }
  return raw.replace(/\s+#.*$/, '').trim();
}

export function detectAdvancedGroupFields(yaml: string): string[] {
  if (!yaml.trim()) return [];
  const { blocks } = splitTopLevelBlocks(yaml);
  return blocks
    .map((b) => b.key)
    .filter((k) => !BASIC_MANAGED_KEYS.has(k));
}

export function patchGroupYAML(baseYaml: string, fields: VisualGroupFields): string {
  const { preamble, blocks } = baseYaml.trim()
    ? splitTopLevelBlocks(baseYaml)
    : { preamble: [], blocks: [] };

  const existingKeys = new Set(blocks.map((b) => b.key));
  const managed = new Map<string, string[] | null>();

  managed.set('name', [`name: ${JSON.stringify(fields.name)}`]);
  managed.set('type', [`type: ${fields.type}`]);

  const usesHealthCheck =
    fields.type === 'url-test' ||
    fields.type === 'fallback' ||
    fields.type === 'load-balance' ||
    fields.type === 'smart';

  if (usesHealthCheck) {
    managed.set('url', [
      `url: ${JSON.stringify(fields.url || 'https://www.gstatic.com/generate_204')}`,
    ]);
    managed.set('interval', [`interval: ${fields.interval || 300}`]);
    if (fields.type === 'url-test' && fields.tolerance > 0) {
      managed.set('tolerance', [`tolerance: ${fields.tolerance}`]);
    } else {
      managed.set('tolerance', null);
    }
    if (fields.type === 'load-balance' || fields.type === 'smart') {
      if (fields.strategy !== undefined) {
        const s = fields.strategy.trim();
        managed.set('strategy', s ? [`strategy: ${s}`] : null);
      }
    } else {
      managed.set('strategy', null);
    }
    if (fields.type === 'smart') {
      if (!existingKeys.has('uselightgbm')) {
        managed.set('uselightgbm', ['uselightgbm: true']);
      }
    } else {
      managed.set('uselightgbm', null);
    }
  } else {
    managed.set('url', null);
    managed.set('interval', null);
    managed.set('tolerance', null);
    managed.set('strategy', null);
    managed.set('uselightgbm', null);
  }

  if (fields.useProviders.length > 0) {
    managed.set('use', ['use:', ...fields.useProviders.map((u) => `  - ${JSON.stringify(u)}`)]);
  } else {
    managed.set('use', null);
  }

  if (fields.members.length > 0) {
    managed.set('proxies', [
      'proxies:',
      ...fields.members.map((m) => `  - ${JSON.stringify(m)}`),
    ]);
  } else {
    managed.set('proxies', null);
  }

  const out: string[] = [...preamble];
  const emitted = new Set<string>();

  for (const block of blocks) {
    if (managed.has(block.key)) {
      const replacement = managed.get(block.key);
      emitted.add(block.key);
      if (replacement) out.push(...replacement);
    } else {
      out.push(...trimTrailingEmpty(block.lines));
    }
  }

  const order = ['name', 'type', 'strategy', 'url', 'interval', 'tolerance', 'uselightgbm', 'use', 'proxies'];
  for (const key of order) {
    if (emitted.has(key)) continue;
    const replacement = managed.get(key);
    if (replacement) out.push(...replacement);
  }

  return out.join('\n');
}

export function extractFirstProxyItemYAML(clashYaml: string): string {
  const lines = clashYaml.replace(/\r\n/g, '\n').split('\n');
  const proxiesIdx = lines.findIndex((l) => /^proxies\s*:/.test(l));
  if (proxiesIdx === -1) return clashYaml.trim();

  let itemStart = -1;
  let itemIndent = 0;
  for (let i = proxiesIdx + 1; i < lines.length; i += 1) {
    const line = lines[i];
    if (!line.trim() || line.trim().startsWith('#')) continue;
    if (/^\S/.test(line)) break;
    const m = line.match(/^(\s*)-\s+(.*)$/);
    if (m) {
      itemStart = i;
      itemIndent = m[1].length;
      break;
    }
  }
  if (itemStart === -1) return clashYaml.trim();

  const itemLines: string[] = [];
  const firstMatch = lines[itemStart].match(/^(\s*)-\s+(.*)$/);
  if (firstMatch && firstMatch[2].trim()) {
    itemLines.push(firstMatch[2]);
  }
  const contentIndent = itemIndent + 2;

  for (let i = itemStart + 1; i < lines.length; i += 1) {
    const line = lines[i];
    if (!line.trim()) continue;
    const leadingSpaces = (line.match(/^(\s*)/)?.[1] ?? '').length;
    if (leadingSpaces <= itemIndent && /^\s*-\s/.test(line)) break;
    if (leadingSpaces === 0) break;
    itemLines.push(line.slice(Math.min(contentIndent, leadingSpaces)));
  }

  return itemLines.join('\n').trim();
}

export const NODE_PROTOCOL_TEMPLATES: Record<string, string> = {
  vless: `name: 新节点-VLESS\ntype: vless\nserver: example.com\nport: 443\nuuid: 00000000-0000-0000-0000-000000000000\nudp: true\ntls: true\nnetwork: tcp\nservername: example.com`,
  vmess: `name: 新节点-VMess\ntype: vmess\nserver: example.com\nport: 443\nuuid: 00000000-0000-0000-0000-000000000000\nalterId: 0\ncipher: auto\nudp: true\ntls: true`,
  hysteria2: `name: 新节点-HY2\ntype: hysteria2\nserver: example.com\nport: 443\npassword: your-password\nsni: example.com\nskip-cert-verify: false`,
  tuic: `name: 新节点-TUIC\ntype: tuic\nserver: example.com\nport: 443\nuuid: 00000000-0000-0000-0000-000000000000\npassword: your-password\ncongestion-controller: bbr\nudp-relay-mode: native\nsni: example.com`,
  ss: `name: 新节点-SS\ntype: ss\nserver: example.com\nport: 8388\ncipher: aes-256-gcm\npassword: your-password\nudp: true`,
  trojan: `name: 新节点-Trojan\ntype: trojan\nserver: example.com\nport: 443\npassword: your-password\nsni: example.com\nudp: true`,
  wireguard: `name: 新节点-WG\ntype: wireguard\nserver: example.com\nport: 51820\nip: 172.16.0.2/32\nprivate-key: your-private-key\npublic-key: peer-public-key\nudp: true`,
  socks5: `name: 新节点-SOCKS5\ntype: socks5\nserver: 127.0.0.1\nport: 1080\nudp: true`,
};
