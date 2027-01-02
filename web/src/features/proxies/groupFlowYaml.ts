const FLOW_KEY_PATTERN = /^[A-Za-z0-9_-]+$/;

type FlowSequenceResult = string[] | 'raw' | null;

function skipQuoted(src: string, start: number): number {
  const quote = src[start];
  let i = start + 1;
  if (quote === "'") {
    while (i < src.length) {
      if (src[i] === "'") {
        if (src[i + 1] === "'") {
          i += 2;
          continue;
        }
        return i + 1;
      }
      i += 1;
    }
    return -1;
  }
  while (i < src.length) {
    if (src[i] === '\\') {
      i += 2;
      continue;
    }
    if (src[i] === '"') return i + 1;
    i += 1;
  }
  return -1;
}

function isCommentStart(src: string, index: number): boolean {
  return src[index] === '#' && index > 0 && /\s/.test(src[index - 1]);
}

function skipComment(src: string, start: number): number {
  let i = start;
  while (i < src.length && src[i] !== '\n') i += 1;
  return i;
}

function trimFlowEntry(src: string): string {
  let value = src.trim();
  while (value.startsWith('#')) {
    const newline = value.indexOf('\n');
    if (newline === -1) return '';
    value = value.slice(newline + 1).trim();
  }
  return value;
}

function splitFlowTopLevel(src: string): Array<[number, number]> | null {
  const spans: Array<[number, number]> = [];
  const stack: string[] = [];
  let start = 0;
  let i = 0;
  while (i < src.length) {
    const ch = src[i];
    if (ch === "'" || ch === '"') {
      const next = skipQuoted(src, i);
      if (next === -1) return null;
      i = next;
      continue;
    }
    if (isCommentStart(src, i)) {
      i = skipComment(src, i);
      continue;
    }
    if (ch === '[' || ch === '{') {
      stack.push(ch);
      i += 1;
      continue;
    }
    if (ch === ']' || ch === '}') {
      const expected = ch === ']' ? '[' : '{';
      if (stack.pop() !== expected) return null;
      i += 1;
      continue;
    }
    if (ch === ',' && stack.length === 0) {
      spans.push([start, i]);
      start = i + 1;
    }
    i += 1;
  }
  if (stack.length > 0) return null;
  spans.push([start, src.length]);
  return spans;
}

function findMatchingBracket(src: string, start: number): number {
  const opening = src[start];
  if (opening !== '[' && opening !== '{') return -1;
  const stack: string[] = [opening];
  let i = start + 1;
  while (i < src.length) {
    const ch = src[i];
    if (ch === "'" || ch === '"') {
      const next = skipQuoted(src, i);
      if (next === -1) return -1;
      i = next;
      continue;
    }
    if (isCommentStart(src, i)) {
      i = skipComment(src, i);
      continue;
    }
    if (ch === '[' || ch === '{') {
      stack.push(ch);
      i += 1;
      continue;
    }
    if (ch === ']' || ch === '}') {
      const expected = ch === ']' ? '[' : '{';
      if (stack.pop() !== expected) return -1;
      i += 1;
      if (stack.length === 0) return i - 1;
      continue;
    }
    i += 1;
  }
  return -1;
}

interface FlowEntry {
  key: string;
  value: string;
}

function parseFlowEntry(entry: string): FlowEntry | null {
  if (entry.startsWith("'") || entry.startsWith('"')) {
    const quote = entry[0];
    const next = skipQuoted(entry, 0);
    if (next === -1) return null;
    let key: string;
    if (quote === "'") {
      key = entry.slice(1, next - 1).replace(/''/g, "'");
    } else {
      try {
        const decoded: unknown = JSON.parse(entry.slice(0, next));
        if (typeof decoded !== 'string') return null;
        key = decoded;
      } catch {
        return null;
      }
    }
    let i = next;
    while (i < entry.length && /\s/.test(entry[i])) i += 1;
    if (entry[i] !== ':' || !FLOW_KEY_PATTERN.test(key)) return null;
    return { key, value: entry.slice(i + 1).trim() };
  }

  const match = entry.match(/^([A-Za-z0-9_-]+)\s*:/);
  if (!match) return null;
  const afterColon = entry[match[0].length];
  if (afterColon !== undefined && !/[\s,\[\]{}]/.test(afterColon)) return null;
  return { key: match[1], value: entry.slice(match[0].length).trim() };
}

function parseFlowSequence(value: string): FlowSequenceResult {
  const close = findMatchingBracket(value, 0);
  if (close === -1) return null;
  if (close !== value.length - 1) return 'raw';
  const inner = value.slice(1, -1);
  if (inner.trim() === '') return [];
  const spans = splitFlowTopLevel(inner);
  if (!spans) return null;
  const items: string[] = [];
  for (const [start, end] of spans) {
    const item = inner.slice(start, end).trim();
    if (!item || item.includes('\n')) return 'raw';
    items.push(item);
  }
  return items;
}

export function normalizeFlowStyleGroupYAML(raw: string): string {
  const src = raw.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n').trim();
  if (src.length < 2 || src[0] !== '{' || src[src.length - 1] !== '}') return raw;
  const inner = src.slice(1, -1);
  const spans = splitFlowTopLevel(inner);
  if (!spans) return raw;

  const lines: string[] = [];
  for (const [start, end] of spans) {
    const entry = trimFlowEntry(inner.slice(start, end));
    if (!entry) continue;
    const parsed = parseFlowEntry(entry);
    if (!parsed) return raw;
    const { key, value } = parsed;
    if (value === '') {
      lines.push(`${key}:`);
      continue;
    }
    if (value.startsWith('[')) {
      const items = parseFlowSequence(value);
      if (items === null) return raw;
      if (items === 'raw') {
        if (value.includes('\n')) return raw;
        lines.push(`${key}: ${value}`);
      } else if (items.length === 0) {
        lines.push(`${key}: []`);
      } else {
        lines.push(`${key}:`);
        for (const item of items) lines.push(`  - ${item}`);
      }
      continue;
    }
    if (value.includes('\n')) return raw;
    lines.push(`${key}: ${value}`);
  }
  return lines.join('\n');
}
