const CERT_VERIFY_PROTOCOLS = new Set([
  'hysteria2', 'hy2', 'hysteria', 'trojan', 'tuic', 'vless', 'vmess', 'anytls', 'http', 'socks5',
]);

export function supportsSkipCertVerify(type: string): boolean {
  return CERT_VERIFY_PROTOCOLS.has(type.trim().toLowerCase());
}

export function unquoteYamlScalar(raw: string): string {
  const s = raw.trim();
  if (!s) return '';
  if (s.startsWith('"') || s.startsWith("'")) {
    const q = s[0];
    let out = '';
    for (let i = 1; i < s.length; i += 1) {
      if (q === '"' && s[i] === '\\' && i + 1 < s.length) { out += s[++i]; continue; }
      if (q === "'" && s[i] === "'" && s[i + 1] === "'") { out += "'"; i += 1; continue; }
      if (s[i] === q) return out;
      out += s[i];
    }
    return out;
  }
  return s.replace(/\s+#.*$/, '').trim();
}

export function parseYamlBool(raw: string): boolean {
  return unquoteYamlScalar(raw).toLowerCase() === 'true';
}

function readFlowField(body: string, key: string): string | null {
  const escaped = key.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const re = new RegExp(`(?:^|[{,\\s])${escaped}\\s*:\\s*("(?:[^"\\\\]|\\\\.)*"|'(?:[^'\\\\]|\\\\.)*'|[^,}\\s]+)`);
  const m = body.match(re);
  return m ? unquoteYamlScalar(m[1]) : null;
}

function patchFlowSkipCertVerify(flowLine: string, enabled: boolean): string {
  const braceStart = flowLine.indexOf('{');
  const braceEnd = flowLine.lastIndexOf('}');
  if (braceStart < 0 || braceEnd <= braceStart) return flowLine;

  const prefix = flowLine.slice(0, braceStart + 1);
  const inner = flowLine.slice(braceStart + 1, braceEnd);
  const suffix = flowLine.slice(braceEnd);
  const keyRe = /(^|,\s*)skip-cert-verify\s*:\s*[^,}]*/i;

  if (keyRe.test(inner)) {
    if (enabled) {
      return `${prefix}${inner.replace(keyRe, '$1skip-cert-verify: true')}${suffix}`;
    }
    const stripped = inner
      .replace(/,\s*skip-cert-verify\s*:\s*[^,}]*/i, '')
      .replace(/^\s*skip-cert-verify\s*:\s*[^,}]*\s*,?\s*/i, '');
    return `${prefix}${stripped}${suffix}`;
  }
  if (!enabled) return flowLine;
  const trimmedInner = inner.trimEnd();
  const sep = trimmedInner.trim().length > 0 ? ', ' : ' ';
  const padEnd = inner.endsWith(' ') ? ' ' : '';
  return `${prefix}${trimmedInner}${sep}skip-cert-verify: true${padEnd}${suffix}`;
}

export interface SingleNodeCertInfo {
  type: string;
  skipCertVerify: boolean;
  canToggle: boolean;
}

export function inspectSingleNodeCert(yamlText: string): SingleNodeCertInfo {
  const trimmed = yamlText.trim();
  if (!trimmed) return { type: '', skipCertVerify: false, canToggle: false };

  if (trimmed.startsWith('{') && trimmed.endsWith('}')) {
    const type = readFlowField(trimmed, 'type') ?? '';
    const rawSkip = readFlowField(trimmed, 'skip-cert-verify');
    const skipCertVerify = rawSkip !== null && rawSkip.toLowerCase() === 'true';
    return { type, skipCertVerify, canToggle: supportsSkipCertVerify(type) || skipCertVerify };
  }

  let type = '';
  let skipCertVerify = false;
  for (const line of yamlText.replace(/\r\n/g, '\n').split('\n')) {
    const m = line.match(/^([A-Za-z0-9_-]+)\s*:\s*(.*)$/);
    if (!m) continue;
    if (m[1] === 'type') type = unquoteYamlScalar(m[2]);
    else if (m[1] === 'skip-cert-verify') skipCertVerify = parseYamlBool(m[2]);
  }
  return { type, skipCertVerify, canToggle: supportsSkipCertVerify(type) || skipCertVerify };
}

export function setSingleNodeSkipCertVerify(yamlText: string, enabled: boolean): string {
  const normalized = yamlText.replace(/\r\n/g, '\n');
  const trimmed = normalized.trim();
  if (trimmed.startsWith('{') && trimmed.endsWith('}')) {
    return patchFlowSkipCertVerify(normalized, enabled);
  }

  const lines = normalized.split('\n');
  const out: string[] = [];
  let updated = false;

  for (const line of lines) {
    if (/^skip-cert-verify\s*:/.test(line)) {
      if (enabled && !updated) {
        out.push('skip-cert-verify: true');
        updated = true;
      }
      continue;
    }
    out.push(line);
  }

  if (enabled && !updated) {
    let insertAt = out.length;
    while (insertAt > 0 && out[insertAt - 1].trim() === '') insertAt -= 1;
    out.splice(insertAt, 0, 'skip-cert-verify: true');
  }
  return out.join('\n');
}

export interface ProxyBlockMeta {
  name: string;
  type: string;
  server: string;
  port: number;
  skipCertVerify: boolean;
}

export function readProxyBlockMeta(lines: string[]): ProxyBlockMeta {
  let name = '';
  let type = '';
  let server = '';
  let port = 0;
  let skipCertVerify = false;

  if (lines.length === 0) {
    return { name: 'node', type, server, port, skipCertVerify };
  }

  const firstMatch = lines[0].match(/^(\s*-\s+)(.*)$/);
  const firstBody = firstMatch ? firstMatch[2].trim() : lines[0].trim();

  if (lines.length === 1 && firstBody.startsWith('{') && firstBody.endsWith('}')) {
    name = readFlowField(firstBody, 'name') ?? '';
    type = readFlowField(firstBody, 'type') ?? '';
    server = readFlowField(firstBody, 'server') ?? '';
    port = Number(readFlowField(firstBody, 'port') ?? 0) || 0;
    const rawSkip = readFlowField(firstBody, 'skip-cert-verify');
    skipCertVerify = rawSkip !== null && rawSkip.toLowerCase() === 'true';
    return { name: name || `${type || 'node'}-${server}`, type, server, port, skipCertVerify };
  }

  const propIndent = firstMatch ? firstMatch[1].length : 2;
  const parseKV = (entry: string) => {
    const m = entry.match(/^([A-Za-z0-9_-]+)\s*:\s*(.*)$/);
    if (!m) return;
    const key = m[1];
    const rawVal = m[2];
    if (key === 'name') name = unquoteYamlScalar(rawVal);
    else if (key === 'type') type = unquoteYamlScalar(rawVal);
    else if (key === 'server') server = unquoteYamlScalar(rawVal);
    else if (key === 'port') port = Number(unquoteYamlScalar(rawVal)) || 0;
    else if (key === 'skip-cert-verify') skipCertVerify = parseYamlBool(rawVal);
  };

  if (firstMatch) parseKV(firstMatch[2].trim());
  for (let i = 1; i < lines.length; i += 1) {
    const raw = lines[i];
    if (!raw.trim() || raw.trim().startsWith('#')) continue;
    const leading = (raw.match(/^(\s*)/)?.[1] ?? '').length;
    if (leading !== propIndent) continue;
    parseKV(raw.slice(propIndent));
  }

  return { name: name || `${type || 'node'}-${server}`, type, server, port, skipCertVerify };
}

export function setProxyBlockLinesSkipCertVerify(lines: string[], enabled: boolean): string[] {
  if (lines.length === 0) return lines;
  const firstMatch = lines[0].match(/^(\s*)(-\s+)(.*)$/);
  if (!firstMatch) return lines;

  const itemIndentStr = firstMatch[1];
  const dashPrefix = firstMatch[2];
  const firstRest = firstMatch[3];
  if (lines.length === 1 && firstRest.trim().startsWith('{') && firstRest.trim().endsWith('}')) {
    return [patchFlowSkipCertVerify(lines[0], enabled)];
  }

  const propIndent = itemIndentStr.length + dashPrefix.length;
  const propPad = ' '.repeat(propIndent);
  const isPropSkipLine = (line: string) => {
    const leading = (line.match(/^(\s*)/)?.[1] ?? '').length;
    return leading === propIndent && /^skip-cert-verify\s*:/.test(line.slice(propIndent));
  };

  const firstIsSkip = /^skip-cert-verify\s*:/.test(firstRest.trim());
  const out: string[] = [];
  let updated = false;

  if (firstIsSkip) {
    if (enabled) {
      out.push(`${itemIndentStr}${dashPrefix}skip-cert-verify: true`);
      updated = true;
    }
  } else {
    out.push(lines[0]);
  }

  for (let i = 1; i < lines.length; i += 1) {
    const line = lines[i];
    if (isPropSkipLine(line)) {
      if (enabled && !updated) {
        out.push(`${propPad}skip-cert-verify: true`);
        updated = true;
      }
      continue;
    }
    out.push(line);
  }

  if (firstIsSkip && !enabled) {
    const nextPropIdx = out.findIndex((line) => {
      if (!line.trim() || line.trim().startsWith('#')) return false;
      const leading = (line.match(/^(\s*)/)?.[1] ?? '').length;
      return leading === propIndent;
    });
    if (nextPropIdx >= 0) {
      out[nextPropIdx] = `${itemIndentStr}${dashPrefix}${out[nextPropIdx].slice(propIndent)}`;
    } else {
      out.unshift(`${itemIndentStr}${dashPrefix}skip-cert-verify: false`);
    }
  }

  if (enabled && !updated) {
    out.push(`${propPad}skip-cert-verify: true`);
  }
  return out;
}
