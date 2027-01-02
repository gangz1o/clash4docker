import {
  readProxyBlockMeta,
  setProxyBlockLinesSkipCertVerify,
  supportsSkipCertVerify,
} from '@/lib/proxyYaml';

export interface YamlProxyBlock {
  name: string;
  type: string;
  server: string;
  port: number;
  skipCertVerify: boolean;
  lines: string[];
}

/**
 * Extracts top-level `proxies:` sequence blocks from a Clash YAML document
 * so self-built node profiles can list/delete/append/edit individual nodes cleanly.
 */
export function parseProxyBlocksFromYaml(yamlText: string): {
  blocks: YamlProxyBlock[];
  hasOtherTopLevelKeys: boolean;
} {
  // O(1) fast-path: skip line-splitting entirely when input contains no top-level `proxies:` key
  // (e.g., plain share-link lines pasted in creation mode).
  if (!/(?:^|\r?\n)proxies\s*:/.test(yamlText)) {
    return { blocks: [], hasOtherTopLevelKeys: false };
  }
  const lines = yamlText.replace(/\r\n/g, '\n').split('\n');
  let proxiesIdx = -1;
  let hasOtherTopLevelKeys = false;

  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i];
    if (!line.trim() || line.trim().startsWith('#')) continue;
    if (/^\S/.test(line) && !/^-\s+/.test(line)) {
      if (/^proxies\s*:/.test(line)) {
        proxiesIdx = i;
      } else {
        hasOtherTopLevelKeys = true;
      }
    }
  }
  if (proxiesIdx === -1) return { blocks: [], hasOtherTopLevelKeys };

  const blocks: YamlProxyBlock[] = [];
  let current: string[] | null = null;
  let itemIndent = -1;

  for (let i = proxiesIdx + 1; i < lines.length; i += 1) {
    const line = lines[i];
    if (!line.trim()) continue;
    if (/^\S/.test(line) && !line.trim().startsWith('#') && !/^-\s+/.test(line)) break;
    const match = line.match(/^(\s*)-\s+(.*)$/);
    if (match && (itemIndent === -1 || match[1].length <= itemIndent)) {
      if (current) blocks.push(summarizeBlock(current));
      itemIndent = match[1].length;
      current = [line];
    } else if (current) {
      current.push(line);
    }
  }
  if (current) blocks.push(summarizeBlock(current));
  return { blocks, hasOtherTopLevelKeys };
}

function summarizeBlock(lines: string[]): YamlProxyBlock {
  const meta = readProxyBlockMeta(lines);
  return { ...meta, lines };
}

export function buildYamlFromProxyBlocks(blocks: YamlProxyBlock[]): string {
  if (blocks.length === 0) return '';
  const body = blocks.map((b) => b.lines.join('\n')).join('\n');
  return `proxies:\n${body}\n`;
}

export function setProxyBlockSkipCertVerify(
  blocks: YamlProxyBlock[],
  idx: number,
  enabled: boolean,
): string {
  const next = blocks.map((block, i) =>
    i === idx
      ? {
          ...block,
          skipCertVerify: enabled,
          lines: setProxyBlockLinesSkipCertVerify(block.lines, enabled),
        }
      : block,
  );
  return buildYamlFromProxyBlocks(next);
}

export function applySkipCertVerifyToYaml(yamlText: string, enabled: boolean): string {
  const parsed = parseProxyBlocksFromYaml(yamlText);
  if (parsed.blocks.length === 0 || parsed.hasOtherTopLevelKeys) return yamlText;
  const next = parsed.blocks.map((block) => {
    if (!supportsSkipCertVerify(block.type) && !block.skipCertVerify) return block;
    return {
      ...block,
      skipCertVerify: enabled,
      lines: setProxyBlockLinesSkipCertVerify(block.lines, enabled),
    };
  });
  return buildYamlFromProxyBlocks(next);
}

export function mergeProxyYamlLists(existingYaml: string, appendedYaml: string): string {
  const existing = parseProxyBlocksFromYaml(existingYaml).blocks;
  const incoming = parseProxyBlocksFromYaml(appendedYaml).blocks;
  if (existing.length === 0) return appendedYaml.trim();
  if (incoming.length === 0) return existingYaml.trim();

  const used = new Set(existing.map((b) => b.name));
  const merged = [...existing];
  for (const item of incoming) {
    let nextName = item.name;
    if (used.has(nextName)) {
      let seq = 2;
      while (used.has(`${item.name} #${seq}`)) seq += 1;
      nextName = `${item.name} #${seq}`;
      const renamedLines = item.lines.map((line) =>
        line.replace(/^(\s*(?:-\s+)?name\s*:\s*).*$/, `$1${JSON.stringify(nextName)}`),
      );
      merged.push({ ...item, name: nextName, lines: renamedLines });
    } else {
      merged.push(item);
    }
    used.add(nextName);
  }
  return buildYamlFromProxyBlocks(merged);
}

export function buildResidentialShareLine(spec: {
  protocol: 'socks5' | 'http';
  server: string;
  port: string;
  username: string;
  password: string;
  name: string;
}): string {
  const host = spec.server.trim();
  const port = spec.port.trim();
  if (!host || !port) return '';
  const auth = spec.username.trim()
    ? `${encodeURIComponent(spec.username.trim())}:${encodeURIComponent(spec.password)}@`
    : '';
  const formattedHost = host.includes(':') && !host.startsWith('[') ? `[${host}]` : host;
  const remark = spec.name.trim() ? `#${encodeURIComponent(spec.name.trim())}` : '';
  return `${spec.protocol}://${auth}${formattedHost}:${port}${remark}`;
}
