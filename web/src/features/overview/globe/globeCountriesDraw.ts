import {
  project2D,
  type Map2DRect,
  type Trig3D,
} from '@/features/overview/globe/globeProjection';
import { rgba, type GlobePalette } from '@/features/overview/globe/globeTheme';
import type { RouteRadarModel } from '@/features/overview/globe/routeTypes';
import { getCountryRings, type CountryRing } from '@/features/overview/globe/worldCountries';

const CAM_DIST = 3.1;

function traceRing2D(target: CanvasRenderingContext2D | Path2D, ring: CountryRing, rect: Map2DRect) {
  const coords = ring.coords;
  const n = coords.length >> 1;
  if (n < 3) return;
  let prevX = 0;
  let started = false;
  for (let i = 0; i < n; i++) {
    const pt = project2D(coords[i * 2 + 1], coords[i * 2], rect);
    if (!started || Math.abs(pt.x - prevX) > rect.w * 0.45) {
      target.moveTo(pt.x, pt.y);
      started = true;
    } else {
      target.lineTo(pt.x, pt.y);
    }
    prevX = pt.x;
  }
}

/**
 * Draw crisp architectural country fills + international borders onto the static 2D offscreen cache.
 */
export function drawCountryBase2D(
  ctx: CanvasRenderingContext2D,
  rect: Map2DRect,
  p: GlobePalette,
) {
  const rings = getCountryRings();

  ctx.fillStyle = rgba(p.land, p.isDark ? 0.86 : 0.78);
  ctx.beginPath();
  for (let i = 0; i < rings.length; i++) {
    if (rings[i].crossesSeam2D) continue;
    traceRing2D(ctx, rings[i], rect);
    ctx.closePath();
  }
  ctx.fill();

  ctx.strokeStyle = rgba(p.coast, p.isDark ? 0.58 : 0.48);
  ctx.lineWidth = 0.75;
  ctx.lineJoin = 'round';
  ctx.beginPath();
  for (let i = 0; i < rings.length; i++) {
    traceRing2D(ctx, rings[i], rect);
  }
  ctx.stroke();
}

interface ActivePaths2D {
  key: string;
  origin: Path2D | null;
  direct: Path2D | null;
  proxy: Path2D | null;
}

let active2DCache: ActivePaths2D | null = null;

function buildPath2D(rings: CountryRing[], rect: Map2DRect, match: (code: string) => boolean): Path2D | null {
  const path = new Path2D();
  let any = false;
  for (let i = 0; i < rings.length; i++) {
    const r = rings[i];
    if (r.crossesSeam2D || !match(r.code)) continue;
    traceRing2D(path, r, rect);
    path.closePath();
    any = true;
  }
  return any ? path : null;
}

function getActivePaths2D(model: RouteRadarModel, rect: Map2DRect): ActivePaths2D {
  const sizeKey = `${Math.round(rect.x)},${Math.round(rect.y)},${Math.round(rect.w)},${Math.round(rect.h)}`;
  const originCode = (model.origin.code || '').toLowerCase();
  const proxyCodes = new Set<string>();
  const directCodes = new Set<string>();
  for (const b of model.beacons) {
    const cc = (b.code || '').toLowerCase();
    if (!cc || cc === originCode) continue;
    if (b.role === 'proxy' || b.role === 'relay') proxyCodes.add(cc);
    else if (b.role === 'dest') directCodes.add(cc);
  }
  for (const a of model.arcs) {
    const cc = (a.to.code || '').toLowerCase();
    if (!cc || cc === originCode) continue;
    if (a.kind === 'direct') directCodes.add(cc);
    else proxyCodes.add(cc);
  }

  const key = `${sizeKey}|${originCode}|${Array.from(proxyCodes).sort().join(',')}|${Array.from(directCodes).sort().join(',')}`;
  if (active2DCache && active2DCache.key === key) return active2DCache;

  const rings = getCountryRings();
  active2DCache = {
    key,
    origin: originCode ? buildPath2D(rings, rect, (c) => c === originCode) : null,
    direct: directCodes.size > 0 ? buildPath2D(rings, rect, (c) => directCodes.has(c) && !proxyCodes.has(c)) : null,
    proxy: proxyCodes.size > 0 ? buildPath2D(rings, rect, (c) => proxyCodes.has(c)) : null,
  };
  return active2DCache;
}

/**
 * Gently illuminate active countries (Origin + Proxy/Destination) using cached Path2D (zero per-frame projection).
 */
export function drawActiveCountries2D(
  ctx: CanvasRenderingContext2D,
  rect: Map2DRect,
  model: RouteRadarModel,
  p: GlobePalette,
) {
  if (typeof Path2D === 'undefined') return;
  const paths = getActivePaths2D(model, rect);
  const paint = (path: Path2D | null, fill: string, stroke: string, lw: number) => {
    if (!path) return;
    ctx.fillStyle = fill;
    ctx.fill(path);
    ctx.strokeStyle = stroke;
    ctx.lineWidth = lw;
    ctx.stroke(path);
  };
  paint(paths.origin, rgba(p.ink, p.isDark ? 0.08 : 0.06), rgba(p.ink2, p.isDark ? 0.48 : 0.5), 0.95);
  paint(paths.direct, rgba(p.direct, p.isDark ? 0.14 : 0.12), rgba(p.direct, p.isDark ? 0.52 : 0.48), 0.95);
  paint(paths.proxy, rgba(p.brand, p.isDark ? 0.16 : 0.13), rgba(p.brand, p.isDark ? 0.6 : 0.52), 1.05);
}

/**
 * Zero-allocation inline scalar 3D ring tracer (uses precomputed frame trig).
 */
function traceRing3D(
  ctx: CanvasRenderingContext2D,
  ring: CountryRing,
  cx: number,
  cy: number,
  radius: number,
  t: Trig3D,
) {
  const vecs = ring.vec3;
  const { cy: cosY, sy: sinY, cp: cosP, sp: sinP } = t;
  let started = false;
  for (let i = 0; i < vecs.length; i++) {
    const v = vecs[i];
    const x1 = v.x * cosY - v.z * sinY;
    const z1 = v.x * sinY + v.z * cosY;
    const z2 = v.y * sinP + z1 * cosP;
    if (z2 < 0.02) {
      started = false;
      continue;
    }
    const y2 = v.y * cosP - z1 * sinP;
    const persp = (CAM_DIST / (CAM_DIST - z2)) * radius;
    const sx = cx + x1 * persp;
    const sy = cy - y2 * persp;
    if (!started) {
      ctx.moveTo(sx, sy);
      started = true;
    } else {
      ctx.lineTo(sx, sy);
    }
  }
}

/**
 * Draw crisp spherical country borders + active-country outlines on the 3D globe (3 batched strokes, zero heap allocs).
 */
export function drawCountryBorders3D(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  radius: number,
  trig: Trig3D,
  model: RouteRadarModel,
  p: GlobePalette,
) {
  const rings = getCountryRings();
  const originCode = (model.origin.code || '').toLowerCase();
  const activeCodes = new Set<string>();
  for (const b of model.beacons) {
    const cc = (b.code || '').toLowerCase();
    if (cc && cc !== originCode) activeCodes.add(cc);
  }

  ctx.lineJoin = 'round';
  ctx.lineCap = 'round';

  ctx.strokeStyle = rgba(p.coast, p.isDark ? 0.36 : 0.44);
  ctx.lineWidth = 0.72;
  ctx.beginPath();
  for (let i = 0; i < rings.length; i++) {
    traceRing3D(ctx, rings[i], cx, cy, radius, trig);
  }
  ctx.stroke();

  if (originCode) {
    ctx.strokeStyle = rgba(p.ink, p.isDark ? 0.5 : 0.46);
    ctx.lineWidth = 1.05;
    ctx.beginPath();
    for (let i = 0; i < rings.length; i++) {
      if (rings[i].code === originCode) traceRing3D(ctx, rings[i], cx, cy, radius, trig);
    }
    ctx.stroke();
  }

  if (activeCodes.size > 0) {
    ctx.strokeStyle = rgba(p.brand, p.isDark ? 0.62 : 0.55);
    ctx.lineWidth = 1.1;
    ctx.beginPath();
    for (let i = 0; i < rings.length; i++) {
      if (activeCodes.has(rings[i].code)) traceRing3D(ctx, rings[i], cx, cy, radius, trig);
    }
    ctx.stroke();
  }
}
