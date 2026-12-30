export type RGB = [number, number, number];

export interface GlobePalette {
  isDark: boolean;
  ocean: RGB;
  land: RGB;
  coast: RGB;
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
  let r = NaN;
  let g = NaN;
  let b = NaN;
  if (s.startsWith('#')) {
    const hex = s.slice(1);
    if (hex.length === 3) {
      r = parseInt(hex[0] + hex[0], 16);
      g = parseInt(hex[1] + hex[1], 16);
      b = parseInt(hex[2] + hex[2], 16);
    } else if (hex.length >= 6) {
      r = parseInt(hex.slice(0, 2), 16);
      g = parseInt(hex.slice(2, 4), 16);
      b = parseInt(hex.slice(4, 6), 16);
    }
  } else {
    const m = s.match(/(\d+)\s*[, ]\s*(\d+)\s*[, ]\s*(\d+)/);
    if (m) {
      r = Number(m[1]);
      g = Number(m[2]);
      b = Number(m[3]);
    }
  }
  return Number.isFinite(r) && Number.isFinite(g) && Number.isFinite(b) ? [r, g, b] : fallback;
}

export function mixRgb(a: RGB, b: RGB, t: number): RGB {
  const k = Math.max(0, Math.min(1, t));
  return [
    Math.round(a[0] + (b[0] - a[0]) * k),
    Math.round(a[1] + (b[1] - a[1]) * k),
    Math.round(a[2] + (b[2] - a[2]) * k),
  ];
}

export function rgba(c: RGB, a: number): string {
  return `rgba(${c[0]},${c[1]},${c[2]},${Math.max(0, Math.min(1, a)).toFixed(3)})`;
}

export function readGlobePalette(): GlobePalette {
  const root = document.documentElement;
  const isDark = root.getAttribute('data-theme') === 'dark';
  const cs = getComputedStyle(root);
  const get = (name: string, fb: RGB) => parseColor(cs.getPropertyValue(name), fb);

  const ink = get('--ink', isDark ? [241, 245, 249] : [15, 23, 42]);
  const ink2 = get('--ink-2', isDark ? [148, 163, 184] : [71, 85, 105]);
  const quiet = get('--quiet', isDark ? [122, 134, 154] : [100, 116, 139]);
  const card = get('--card', isDark ? [17, 21, 31] : [255, 255, 255]);
  const ocean = get('--map-ocean', isDark ? [13, 17, 26] : [235, 240, 247]);
  const land = get('--map-land', isDark ? [35, 44, 63] : [197, 209, 224]);
  const coast = get('--map-coast', isDark ? [67, 83, 116] : [124, 143, 166]);

  return {
    isDark,
    ocean,
    land,
    coast,
    canvasBg: card,
    globeTint: isDark ? mixRgb(land, ocean, 0.52) : mixRgb(card, ocean, 0.35),
    dotFront: isDark ? mixRgb(coast, ink2, 0.35) : coast,
    dotCoast: isDark ? ink2 : mixRgb(coast, ink2, 0.5),
    dotBack: land,
    gridLine: coast,
    ring: coast,
    brand: get('--brand', isDark ? [52, 211, 153] : [14, 138, 88]),
    brandInk: get('--brand-ink', isDark ? [110, 231, 183] : [11, 114, 73]),
    direct: get('--st-info-dot', isDark ? [96, 165, 250] : [59, 130, 246]),
    relay: get('--st-ai-dot', isDark ? [167, 139, 250] : [139, 92, 246]),
    reject: get('--st-err-dot', isDark ? [248, 113, 113] : [239, 68, 68]),
    warn: get('--st-warn-dot', isDark ? [251, 191, 36] : [245, 158, 11]),
    ink,
    ink2,
    quiet,
  };
}
