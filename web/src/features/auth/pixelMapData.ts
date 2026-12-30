export type RGB = [number, number, number];

export interface HubCity {
  code: string;
  lat: number;
  lon: number;
  tone: 'brand' | 'info' | 'ai';
}

export interface RouteLink {
  from: number;
  to: number;
  curve: number;
  speed: number;
  phase: number;
  tone: 'brand' | 'info' | 'ai';
}

export interface MapPalette {
  isDark: boolean;
  ocean: RGB;
  land: RGB;
  coast: RGB;
  grid: RGB;
  label: RGB;
  brand: RGB;
  info: RGB;
  ai: RGB;
}

export const HUB_CITIES: HubCity[] = [
  { code: 'SJC', lat: 37.3, lon: -121.9, tone: 'info' },
  { code: 'NYC', lat: 40.7, lon: -74.0, tone: 'brand' },
  { code: 'SAO', lat: -23.5, lon: -46.6, tone: 'ai' },
  { code: 'LHR', lat: 51.5, lon: -0.1, tone: 'info' },
  { code: 'FRA', lat: 50.1, lon: 8.7, tone: 'brand' },
  { code: 'DXB', lat: 25.2, lon: 55.3, tone: 'ai' },
  { code: 'SGP', lat: 1.3, lon: 103.8, tone: 'brand' },
  { code: 'HKG', lat: 22.3, lon: 114.2, tone: 'brand' },
  { code: 'TYO', lat: 35.7, lon: 139.7, tone: 'info' },
  { code: 'SYD', lat: -33.9, lon: 151.2, tone: 'ai' },
];

export const ROUTE_LINKS: RouteLink[] = [
  { from: 0, to: 1, curve: -0.22, speed: 0.19, phase: 0.05, tone: 'info' },   // SJC -> NYC
  { from: 1, to: 3, curve: -0.26, speed: 0.16, phase: 0.42, tone: 'brand' },  // NYC -> LHR
  { from: 0, to: 3, curve: -0.34, speed: 0.12, phase: 0.78, tone: 'ai' },     // SJC -> LHR (high arc)
  { from: 3, to: 7, curve: -0.28, speed: 0.13, phase: 0.18, tone: 'brand' },  // LHR -> HKG (northern arc)
  { from: 4, to: 5, curve: 0.18, speed: 0.21, phase: 0.62, tone: 'info' },    // FRA -> DXB
  { from: 5, to: 6, curve: 0.22, speed: 0.18, phase: 0.31, tone: 'brand' },   // DXB -> SGP
  { from: 6, to: 7, curve: -0.18, speed: 0.26, phase: 0.85, tone: 'brand' },  // SGP -> HKG
  { from: 7, to: 8, curve: -0.2, speed: 0.24, phase: 0.52, tone: 'info' },    // HKG -> TYO
  { from: 8, to: 9, curve: 0.22, speed: 0.16, phase: 0.12, tone: 'ai' },      // TYO -> SYD
  { from: 2, to: 5, curve: 0.26, speed: 0.12, phase: 0.67, tone: 'ai' },      // SAO -> DXB (southern arc)
  { from: 1, to: 2, curve: 0.18, speed: 0.17, phase: 0.28, tone: 'info' },    // NYC -> SAO
];

export const MAP_LON_MIN = -162;
export const MAP_LON_MAX = 186;
export const MAP_LAT_MIN = -54;
export const MAP_LAT_MAX = 75;

export function projectPoint(
  lat: number,
  lon: number,
  x0: number,
  y0: number,
  w: number,
  h: number,
): [number, number] {
  const u = (lon - MAP_LON_MIN) / (MAP_LON_MAX - MAP_LON_MIN);
  const v = (MAP_LAT_MAX - lat) / (MAP_LAT_MAX - MAP_LAT_MIN);
  return [x0 + u * w, y0 + v * h];
}

export function quadPoint(
  ax: number,
  ay: number,
  cx: number,
  cy: number,
  bx: number,
  by: number,
  t: number,
): [number, number] {
  const inv = 1 - t;
  return [
    inv * inv * ax + 2 * inv * t * cx + t * t * bx,
    inv * inv * ay + 2 * inv * t * cy + t * t * by,
  ];
}

export function controlPoint(
  ax: number,
  ay: number,
  bx: number,
  by: number,
  curve: number,
): [number, number] {
  const mx = (ax + bx) * 0.5;
  const my = (ay + by) * 0.5;
  const dx = bx - ax;
  const dy = by - ay;
  const dist = Math.hypot(dx, dy);
  const lift = Math.min(dist * Math.abs(curve), 170) * (curve < 0 ? -1 : 1);
  return [mx, my + lift];
}

function toRgb(r: number, g: number, b: number, fallback: RGB): RGB {
  return Number.isFinite(r) && Number.isFinite(g) && Number.isFinite(b) ? [r, g, b] : fallback;
}

function parseCssColor(raw: string, fallback: RGB): RGB {
  const s = raw.trim();
  if (!s) return fallback;
  if (s.charCodeAt(0) === 35) {
    const hex = s.slice(1);
    if (hex.length === 3) {
      return toRgb(
        parseInt(hex[0] + hex[0], 16),
        parseInt(hex[1] + hex[1], 16),
        parseInt(hex[2] + hex[2], 16),
        fallback,
      );
    }
    if (hex.length >= 6) {
      return toRgb(
        parseInt(hex.slice(0, 2), 16),
        parseInt(hex.slice(2, 4), 16),
        parseInt(hex.slice(4, 6), 16),
        fallback,
      );
    }
  }
  const m = s.match(/(\d+)\s*[, ]\s*(\d+)\s*[, ]\s*(\d+)/);
  if (m) return toRgb(Number(m[1]), Number(m[2]), Number(m[3]), fallback);
  return fallback;
}

export function rgba(c: RGB, a: number): string {
  return `rgba(${c[0]},${c[1]},${c[2]},${Math.max(0, Math.min(1, a)).toFixed(3)})`;
}

export function readMapPalette(): MapPalette {
  const root = document.documentElement;
  const isDark = root.getAttribute('data-theme') === 'dark';
  const cs = getComputedStyle(root);
  const get = (name: string, fb: RGB) => parseCssColor(cs.getPropertyValue(name), fb);

  return {
    isDark,
    ocean: get('--map-ocean', isDark ? [13, 17, 26] : [235, 240, 247]),
    land: get('--map-land', isDark ? [35, 44, 63] : [197, 209, 224]),
    coast: get('--map-coast', isDark ? [67, 83, 116] : [124, 143, 166]),
    grid: get('--faint', isDark ? [51, 65, 85] : [203, 213, 225]),
    label: get('--quiet', isDark ? [122, 134, 154] : [100, 116, 139]),
    brand: get('--brand', isDark ? [52, 211, 153] : [14, 138, 88]),
    info: get('--st-info-dot', isDark ? [96, 165, 250] : [59, 130, 246]),
    ai: get('--st-ai-dot', isDark ? [167, 139, 250] : [139, 92, 246]),
  };
}
