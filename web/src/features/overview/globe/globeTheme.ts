export type RGB = [number, number, number];

export interface GlobePalette {
  isDark: boolean;
  canvasBg: RGB;
  globeTint: RGB;
  dotFront: RGB;
  dotCoast: RGB;
  dotBack: RGB;
  gridLine: RGB;
  ring: RGB;
  brand: RGB;
  brandInk: RGB;
  direct: RGB;
  relay: RGB;
  reject: RGB;
  warn: RGB;
  ink: RGB;
  ink2: RGB;
  quiet: RGB;
}

function parseColor(raw: string, fallback: RGB): RGB {
  const s = raw.trim();
  if (!s) return fallback;
  if (s.startsWith('#')) {
    const hex = s.slice(1);
    if (hex.length === 3) {
      return [
        parseInt(hex[0] + hex[0], 16),
        parseInt(hex[1] + hex[1], 16),
        parseInt(hex[2] + hex[2], 16),
      ];
    }
    if (hex.length >= 6) {
      return [
        parseInt(hex.slice(0, 2), 16),
        parseInt(hex.slice(2, 4), 16),
        parseInt(hex.slice(4, 6), 16),
      ];
    }
  }
  const m = s.match(/(\d+)\s*[, ]\s*(\d+)\s*[, ]\s*(\d+)/);
  if (m) return [Number(m[1]), Number(m[2]), Number(m[3])];
  return fallback;
}

export function rgba(c: RGB, a: number): string {
  return `rgba(${c[0]},${c[1]},${c[2]},${Math.max(0, Math.min(1, a)).toFixed(3)})`;
}

export function readGlobePalette(): GlobePalette {
  const root = document.documentElement;
  const isDark = root.getAttribute('data-theme') === 'dark';
  const cs = getComputedStyle(root);
  const get = (name: string, fb: RGB) => parseColor(cs.getPropertyValue(name), fb);

  const ink = get('--ink', isDark ? [250, 250, 250] : [9, 9, 11]);
  const ink2 = get('--ink-2', isDark ? [161, 161, 170] : [82, 82, 91]);
  const quiet = get('--quiet', [113, 113, 122]);
  const faint = get('--faint', isDark ? [63, 63, 70] : [212, 212, 216]);
  const card = get('--card', isDark ? [17, 17, 20] : [255, 255, 255]);
  const well = get('--well', isDark ? [24, 24, 27] : [244, 244, 245]);

  return {
    isDark,
    canvasBg: card,
    globeTint: well,
    dotFront: isDark ? ink2 : quiet,
    dotCoast: isDark ? ink : ink2,
    dotBack: faint,
    gridLine: faint,
    ring: faint,
    brand: get('--brand', isDark ? [52, 211, 153] : [16, 124, 78]),
    brandInk: get('--brand-ink', isDark ? [110, 231, 183] : [4, 120, 87]),
    direct: get('--st-info-dot', isDark ? [96, 165, 250] : [59, 130, 246]),
    relay: get('--st-ai-dot', isDark ? [167, 139, 250] : [139, 92, 246]),
    reject: get('--st-err-dot', isDark ? [248, 113, 113] : [239, 68, 68]),
    warn: get('--st-warn-dot', isDark ? [251, 191, 36] : [245, 158, 11]),
    ink,
    ink2,
    quiet,
  };
}
