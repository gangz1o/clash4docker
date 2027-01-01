import { drawActiveCountries2D, drawCountryBase2D } from '@/features/overview/globe/globeCountriesDraw';
import { arcColor, beaconColor, drawBeaconCore, drawFlagPill, drawSecondaryFlagPills, makeArcHit, makeBeaconHit, pickBestHit, type HitEntry, type LabelRect } from '@/features/overview/globe/globeDrawUtils';
import { computeMap2DRect, project2D, sampleQuadArc2D, type Map2DRect, type Point2D } from '@/features/overview/globe/globeProjection';
import { rgba, type GlobePalette } from '@/features/overview/globe/globeTheme';
import type { HoverTarget, RouteRadarModel } from '@/features/overview/globe/routeTypes';
import { getFlatLandDots } from '@/features/overview/globe/worldLandMask';

export interface Render2DInput {
  ctx: CanvasRenderingContext2D;
  width: number;
  height: number;
  dpr: number;
  timeSec: number;
  reducedMotion: boolean;
  palette: GlobePalette;
  model: RouteRadarModel;
  arcPhases?: ReadonlyMap<string, number>;
  activeRouteId: string | null;
  pointer: { x: number; y: number } | null;
}

const STEPS_2D = 40;

interface BaseMapCache {
  key: string;
  canvas: HTMLCanvasElement;
  rect: Map2DRect;
}

let baseCache: BaseMapCache | null = null;
let arc2DSizeKey = '';
const arc2DCurves = new Map<string, Point2D[]>();

export function releaseGlobe2DCache(): void {
  arc2DCurves.clear();
  arc2DSizeKey = '';
  if (!baseCache) return;
  baseCache.canvas.width = 0;
  baseCache.canvas.height = 0;
  baseCache = null;
}

function getStaticBaseMap(width: number, height: number, dpr: number, p: GlobePalette): BaseMapCache {
  const key = `${width}x${height}x${dpr}:${p.isDark ? 1 : 0}:${p.ocean.join(',')}:${p.land.join(',')}:${p.coast.join(',')}`;
  if (baseCache && baseCache.key === key) return baseCache;

  const canvas = baseCache?.canvas ?? document.createElement('canvas');
  canvas.width = Math.max(1, Math.floor(width * dpr));
  canvas.height = Math.max(1, Math.floor(height * dpr));
  const c = canvas.getContext('2d');
  const rect = computeMap2DRect(width, height);

  if (c) {
    c.setTransform(dpr, 0, 0, dpr, 0, 0);
    c.fillStyle = rgba(p.ocean, 1);
    c.fillRect(0, 0, width, height);

    const wash = c.createRadialGradient(
      width * 0.5,
      height * 0.46,
      width * 0.06,
      width * 0.5,
      height * 0.5,
      width * 0.62,
    );
    wash.addColorStop(0, rgba(p.isDark ? p.brand : p.canvasBg, p.isDark ? 0.045 : 0.24));
    wash.addColorStop(1, rgba(p.ocean, 0));
    c.fillStyle = wash;
    c.fillRect(0, 0, width, height);

    // 1. Subtle dashed precision lat/lon grid.
    c.save();
    c.strokeStyle = rgba(p.gridLine, p.isDark ? 0.14 : 0.18);
    c.lineWidth = 0.7;
    c.setLineDash([2, 5]);
    c.beginPath();
    for (const lat of [-30, 0, 30, 60]) {
      const pt = project2D(lat, 0, rect);
      c.moveTo(rect.x, pt.y);
      c.lineTo(rect.x + rect.w, pt.y);
    }
    for (const lon of [0, 60, 120, 180, -120, -60]) {
      const pt = project2D(0, lon, rect);
      c.moveTo(pt.x, rect.y);
      c.lineTo(pt.x, rect.y + rect.h);
    }
    c.stroke();
    c.restore();

    // 2. Country silhouettes & borders underneath crisp pixel-dot continents.
    drawCountryBase2D(c, rect, p);

    const landDots = getFlatLandDots();
    const dotR = Math.max(0.95, Math.min(1.65, rect.w / 440));

    c.fillStyle = rgba(p.coast, p.isDark ? 0.32 : 0.24);
    c.beginPath();
    for (let i = 0; i < landDots.length; i++) {
      if (landDots[i].coastal) continue;
      const pt = project2D(landDots[i].lat, landDots[i].lon, rect);
      const r = dotR * 0.88;
      c.moveTo(pt.x + r, pt.y);
      c.arc(pt.x, pt.y, r, 0, Math.PI * 2);
    }
    c.fill();

    c.fillStyle = rgba(p.dotCoast, p.isDark ? 0.56 : 0.44);
    c.beginPath();
    for (let i = 0; i < landDots.length; i++) {
      if (!landDots[i].coastal) continue;
      const pt = project2D(landDots[i].lat, landDots[i].lon, rect);
      const r = dotR * 1.02;
      c.moveTo(pt.x + r, pt.y);
      c.arc(pt.x, pt.y, r, 0, Math.PI * 2);
    }
    c.fill();
  }

  baseCache = { key, canvas, rect };
  return baseCache;
}

function getCachedArcs2D(model: RouteRadarModel, rect: Map2DRect, height: number): Point2D[][] {
  const sizeKey = `${Math.round(rect.x)},${Math.round(rect.y)},${Math.round(rect.w)},${Math.round(rect.h)},${height}`;
  if (arc2DSizeKey !== sizeKey) {
    arc2DCurves.clear();
    arc2DSizeKey = sizeKey;
  } else if (arc2DCurves.size > 128) {
    arc2DCurves.clear();
  }
  return model.arcs.map((a) => {
    const k = `${a.from.lat.toFixed(2)},${a.from.lon.toFixed(2)}>${a.to.lat.toFixed(2)},${a.to.lon.toFixed(2)}`;
    let pts = arc2DCurves.get(k);
    if (!pts) {
      pts = sampleQuadArc2D(project2D(a.from.lat, a.from.lon, rect), project2D(a.to.lat, a.to.lon, rect), STEPS_2D, 0.22, 34, height - 24);
      arc2DCurves.set(k, pts);
    }
    return pts;
  });
}

export function renderMap2D(input: Render2DInput): HoverTarget | null {
  const { ctx, width, height, dpr, timeSec, reducedMotion, palette: p, model, arcPhases, activeRouteId, pointer } = input;
  const { canvas: baseCanvas, rect } = getStaticBaseMap(width, height, dpr, p);
  ctx.drawImage(baseCanvas, 0, 0, width, height);
  drawActiveCountries2D(ctx, rect, model, p);

  const cachedArcs = getCachedArcs2D(model, rect, height);
  const collectHits = pointer !== null;
  const hits: HitEntry[] = [];

  for (let ai = 0; ai < model.arcs.length; ai++) {
    const arc = model.arcs[ai];
    const pts = cachedArcs[ai];
    const isFocus = activeRouteId !== null && arc.routeId === activeRouteId;
    const dimmed = activeRouteId !== null && !isFocus;
    const col = arcColor(arc.kind, p);
    const alpha = dimmed ? 0.12 : arc.standby ? 0.42 : isFocus ? 0.94 : 0.46 + arc.weight * 0.44;
    const lw = isFocus ? 2.2 : arc.standby ? 1.15 : 1.2 + arc.weight * 1.1;

    ctx.lineCap = 'round';
    ctx.beginPath();
    for (let i = 0; i < pts.length; i++) {
      if (i === 0) ctx.moveTo(pts[i].x, pts[i].y);
      else ctx.lineTo(pts[i].x, pts[i].y);
    }
    ctx.strokeStyle = rgba(col, alpha * 0.24);
    ctx.lineWidth = lw + 3.2;
    ctx.stroke();

    ctx.strokeStyle = rgba(col, alpha);
    ctx.lineWidth = lw;
    ctx.stroke();

    if (!reducedMotion && !dimmed) {
      const basePhase = arcPhases?.get(arc.id) ?? ((timeSec * 0.3 + ai * 0.31) % 1);
      const count = isFocus || arc.weight > 0.65 ? 2 : 1;
      for (let pk = 0; pk < count; pk++) {
        const phase = (basePhase + pk * 0.5) % 1;
        const headIdx = phase * STEPS_2D;
        for (let t = 6; t >= 0; t--) {
          const idxF = headIdx - t * 0.7;
          if (idxF < 0 || idxF >= STEPS_2D) continue;
          const i0 = Math.floor(idxF);
          const frac = idxF - i0;
          const q0 = pts[i0];
          const q1 = pts[Math.min(STEPS_2D, i0 + 1)];
          const px = q0.x + (q1.x - q0.x) * frac;
          const py = q0.y + (q1.y - q0.y) * frac;
          const ratio = 1 - t / 7;
          ctx.fillStyle = t === 0 ? rgba(p.isDark ? p.ink : col, 0.98) : rgba(col, ratio * 0.85);
          ctx.beginPath();
          ctx.arc(px, py, t === 0 ? 2.8 : 1 + ratio * 1.4, 0, Math.PI * 2);
          ctx.fill();
        }
      }
    }

    if (collectHits) {
      const mid = pts[STEPS_2D >> 1];
      hits.push(makeArcHit(mid.x, mid.y, arc));
    }
  }

  const bounds = { w: width, h: height };
  const placed: LabelRect[] = [];
  const primaryLabels: { x: number; y: number; b: RouteRadarModel['beacons'][number]; isOrigin: boolean }[] = [];
  const secondaryLabels: { x: number; y: number; b: RouteRadarModel['beacons'][number] }[] = [];

  for (const b of model.beacons) {
    const pt = project2D(b.lat, b.lon, rect);
    if (b.role === 'proxy' || b.count > 0) {
      const halo = ctx.createRadialGradient(pt.x, pt.y, 1, pt.x, pt.y, 16);
      halo.addColorStop(0, rgba(p.brand, p.isDark ? 0.24 : 0.16));
      halo.addColorStop(1, rgba(p.brand, 0));
      ctx.fillStyle = halo;
      ctx.beginPath();
      ctx.arc(pt.x, pt.y, 16, 0, Math.PI * 2);
      ctx.fill();
    }
    drawBeaconCore(ctx, pt.x, pt.y, b, timeSec, reducedMotion, model.rejectCount, p);
    if (b.role === 'origin') {
      primaryLabels.push({ x: pt.x, y: pt.y - 13, b, isOrigin: true });
    } else if (model.primaryProxy && b.id === model.primaryProxy.id) {
      primaryLabels.push({ x: pt.x, y: pt.y + 13, b, isOrigin: false });
    } else {
      secondaryLabels.push({ x: pt.x, y: pt.y, b });
    }
    if (collectHits) hits.push(makeBeaconHit(pt.x, pt.y, b));
  }

  for (const item of primaryLabels) {
    drawFlagPill(ctx, {
      x: item.x, y: item.y, tag: item.isOrigin ? '本机' : '出口',
      text: item.b.label, flagCode: item.b.code,
      accent: item.isOrigin ? p.ink : p.brand, palette: p,
      placeRight: !item.isOrigin, bounds, placed, force: true,
    });
  }
  drawSecondaryFlagPills(ctx, secondaryLabels, model, width * 0.5, bounds, placed, p, (r) => beaconColor(r, p));

  return collectHits ? pickBestHit(hits, pointer) : null;
}
