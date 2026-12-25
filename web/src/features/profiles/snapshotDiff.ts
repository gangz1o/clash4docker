export interface DiffLine {
  kind: 'same' | 'add' | 'del';
  text: string;
}

export interface DiffResult {
  lines: DiffLine[];
  added: number;
  removed: number;
  truncated?: boolean;
}

const MAX_LCS_LINES = 800;

export function computeLineDiff(currentText: string, snapshotText: string): DiffResult {
  const a = currentText.split(/\r?\n/);
  const b = snapshotText.split(/\r?\n/);

  if (a.length > MAX_LCS_LINES || b.length > MAX_LCS_LINES) {
    return computeSimpleDiff(a, b);
  }

  const m = a.length;
  const n = b.length;
  const dp: Uint16Array[] = Array.from({ length: m + 1 }, () => new Uint16Array(n + 1));

  for (let i = m - 1; i >= 0; i -= 1) {
    for (let j = n - 1; j >= 0; j -= 1) {
      if (a[i] === b[j]) {
        dp[i][j] = dp[i + 1][j + 1] + 1;
      } else {
        dp[i][j] = dp[i + 1][j] >= dp[i][j + 1] ? dp[i + 1][j] : dp[i][j + 1];
      }
    }
  }

  const lines: DiffLine[] = [];
  let i = 0;
  let j = 0;
  let added = 0;
  let removed = 0;

  while (i < m && j < n) {
    if (a[i] === b[j]) {
      lines.push({ kind: 'same', text: a[i] });
      i += 1;
      j += 1;
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      lines.push({ kind: 'del', text: a[i] });
      removed += 1;
      i += 1;
    } else {
      lines.push({ kind: 'add', text: b[j] });
      added += 1;
      j += 1;
    }
  }
  while (i < m) {
    lines.push({ kind: 'del', text: a[i] });
    removed += 1;
    i += 1;
  }
  while (j < n) {
    lines.push({ kind: 'add', text: b[j] });
    added += 1;
    j += 1;
  }

  return { lines, added, removed };
}

function computeSimpleDiff(a: string[], b: string[]): DiffResult {
  const setA = new Set(a);
  const setB = new Set(b);
  const lines: DiffLine[] = [];
  let added = 0;
  let removed = 0;

  for (const line of a) {
    if (!setB.has(line)) {
      lines.push({ kind: 'del', text: line });
      removed += 1;
    }
  }
  for (const line of b) {
    if (!setA.has(line)) {
      lines.push({ kind: 'add', text: line });
      added += 1;
    }
  }
  return { lines: lines.slice(0, 600), added, removed, truncated: lines.length > 600 };
}
