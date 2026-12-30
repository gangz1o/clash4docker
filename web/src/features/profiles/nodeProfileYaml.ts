export interface YamlProxyBlock {
  name: string;
  type: string;
  server: string;
  port: number;
  lines: string[];
}

function unquoteScalar(raw: string): string {
  const s = raw.trim();
  if ((s.startsWith('"') && s.endsWith('"')) || (s.startsWith("'") && s.endsWith("'"))) {
    return s.slice(1, -1);
  }
  return s;
}

/**
 * Extracts top-level `proxies:` sequence blocks from a Clash YAML document
 * so self-built node profiles can list/delete/append individual nodes cleanly.
 */
export function parseProxyBlocksFromYaml(yamlText: string): {
  blocks: YamlProxyBlock[];
  hasOtherTopLevelKeys: boolean;
} {
  const lines = yamlText.replace(/\r\n/g, '\n').split('\n');
  let proxiesIdx = -1;
  let hasOtherTopLevelKeys = false;

  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i];
    if (!line.trim() || line.trim().startsWith('#')) continue;
    if (/^\S/.test(line)) {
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
    if (/^\S/.test(line) && !line.trim().startsWith('#')) break;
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
  let name = '';
  let type = '';
  let server = '';
  let port = 0;
  for (const raw of lines) {
    const cleaned = raw.replace(/^\s*-\s+/, '').trim();
    const m = cleaned.match(/^([A-Za-z0-9_-]+)\s*:\s*(.*)$/);
    if (!m) continue;
    const key = m[1];
    const val = unquoteScalar(m[2]);
    if (key === 'name') name = val;
    else if (key === 'type') type = val;
    else if (key === 'server') server = val;
    else if (key === 'port') port = Number(val) || 0;
  }
  return { name: name || `${type || 'node'}-${server}`, type, server, port, lines };
}

export function buildYamlFromProxyBlocks(blocks: YamlProxyBlock[]): string {
  if (blocks.length === 0) return '';
  const body = blocks.map((b) => b.lines.join('\n')).join('\n');
  return `proxies:\n${body}\n`;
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
