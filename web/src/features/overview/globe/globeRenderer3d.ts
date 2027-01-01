import { drawGlobeBackdrop3D } from '@/features/overview/globe/globeBackdrop3d';
import { drawCountryBorders3D } from '@/features/overview/globe/globeCountriesDraw';
import { arcColor, beaconColor, drawBeaconCore, drawFlagPill, drawSecondaryFlagPills, makeArcHit, makeBeaconHit, pickBestHit, type HitEntry, type LabelRect } from '@/features/overview/globe/globeDrawUtils';
import { GLOBE_CAM_DIST, latLonToVec3, makeTrig3D, MAX_ARC_PROJ_SCALE_3D, sampleGreatCircle3D, type Vec3 } from '@/features/overview/globe/globeProjection';
import { rgba, type GlobePalette } from '@/features/overview/globe/globeTheme';
import type { HoverTarget, RouteRadarModel } from '@/features/overview/globe/routeTypes';
import { getSphereLandDots } from '@/features/overview/globe/worldLandMask';

export interface Render3DInput {
  ctx: CanvasRenderingContext2D;
  width: number;
  height: number;
  dpr: number;
  yaw: number;
  pitch: number;
  timeSec: number;
  reducedMotion: boolean;
  palette: GlobePalette;
  model: RouteRadarModel;
  arcPhases?: ReadonlyMap<string, number>;
  activeRouteId: string | null;
  pointer: { x: number; y: number } | null;
}

const ARC_STEPS = 44;
const CAM_DIST = GLOBE_CAM_DIST;
const SAFE_TOP = 38;
const SAFE_BOTTOM = 28;
const SAFE_SIDE = 28;

interface Model3DCache {
  active3D: Vec3[];
  beacon3D: Vec3[];
  arcPts: Vec3[][];
}

const modelCache = new WeakMap<RouteRadarModel, Model3DCache>();
const dotBuckets: number[][] = Array.from({ length: 7 }, () => []);
const arcSegBuckets: [number[], number[], number[]] = [[], [], []];
const arcProjBuf = new Float32Array((ARC_STEPS + 1) * 3);

function getModel3DCache(model: RouteRadarModel): Model3DCache {
  const hit = modelCache.get(model);
  if (hit) return hit;
  const beacon3D = model.beacons.map((b) => latLonToVec3(b.lat, b.lon));
  const active3D = beacon3D.slice(0, 10);
  const arcPts = model.arcs.map((a) =>
    sampleGreatCircle3D(latLonToVec3(a.from.lat, a.from.lon), latLonToVec3(a.to.lat, a.to.lon), ARC_STEPS),
  );
  const entry = { active3D, beacon3D, arcPts };
  modelCache.set(model, entry);
  return entry;
}

function flushCircleBucket(ctx: CanvasRenderingContext2D, buf: number[], fillStyle: string) {
  if (buf.length === 0) return;
  ctx.fillStyle = fillStyle;
  ctx.beginPath();
  for (let i = 0; i < buf.length; i += 3) {
    ctx.moveTo(buf[i] + buf[i + 2], buf[i + 1]);
    ctx.arc(buf[i], buf[i + 1], buf[i + 2], 0, Math.PI * 2);
  }
  ctx.fill();
}

function flushArcBucket(
  ctx: CanvasRenderingContext2D,
  buf: number[],
  strokeStyle: string,
  lineWidth: number,
) {
  if (buf.length === 0) return;
  ctx.strokeStyle = strokeStyle;
  ctx.lineWidth = lineWidth;
  ctx.beginPath();
  for (let i = 0; i < buf.length; i += 4) {
    ctx.moveTo(buf[i], buf[i + 1]);
    ctx.lineTo(buf[i + 2], buf[i + 3]);
  }
  ctx.stroke();
}

export function renderGlobe3D(input: Render3DInput): HoverTarget | null {
  const { ctx, width, height, dpr, yaw, pitch, timeSec, reducedMotion, palette: p, model, arcPhases, activeRouteId, pointer } = input;
  const cx = width * 0.5;
  const cy = height * 0.515;
  const maxExtentY = Math.min(cy - SAFE_TOP, height - SAFE_BOTTOM - cy);
  const maxExtentX = width * 0.5 - SAFE_SIDE;
  const radius = Math.min(maxExtentX, maxExtentY) / MAX_ARC_PROJ_SCALE_3D;
  if (radius < 30) return null;

  const trig = makeTrig3D(yaw, pitch);
  const { cy: cosY, sy: sinY, cp: cosP, sp: sinP } = trig;
  const collectHits = pointer !== null;
  const hits: HitEntry[] = [];
  const cached = getModel3DCache(model);

  // 1. Atmospheric halo, ocean silhouette, horizon rim & precomputed graticule.
  drawGlobeBackdrop3D(ctx, cx, cy, radius, dpr, trig, p);

  // 2. Zero-alloc inline scalar pixel-dot continents (7 batched fill() calls).
  for (let b = 0; b < 7; b++) dotBuckets[b].length = 0;
  const dots = getSphereLandDots();
  const active3D = cached.active3D;

  for (let i = 0; i < dots.length; i++) {
    const d = dots[i];
    const x1 = d.x * cosY - d.z * sinY;
    const z1 = d.x * sinY + d.z * cosY;
    const y2 = d.y * cosP - z1 * sinP;
    const z2 = d.y * sinP + z1 * cosP;
    const scale = CAM_DIST / (CAM_DIST - z2);
    const sx = cx + x1 * radius * scale;
    const sy = cy - y2 * radius * scale;
    if (z2 < -0.05) {
      dotBuckets[0].push(sx, sy, 1.05 * scale);
      continue;
    }
    const depth = Math.max(0, Math.min(1, (z2 + 0.08) / 1.08));
    let near = false;
    for (let j = 0; j < active3D.length; j++) {
      const b = active3D[j];
      if (d.x * b.x + d.y * b.y + d.z * b.z > 0.992) { near = true; break; }
    }
    const r = (d.coastal ? 0.98 : 0.82) * (0.76 + depth * 0.36) * scale;
    const idx = near ? 6 : d.coastal ? (depth > 0.5 ? 5 : 4) : depth > 0.66 ? 3 : depth > 0.33 ? 2 : 1;
    dotBuckets[idx].push(sx, sy, r);
  }

  const backBuf = dotBuckets[0];
  if (backBuf.length > 0) {
    ctx.fillStyle = rgba(p.dotBack, p.isDark ? 0.24 : 0.3);
    ctx.beginPath();
    for (let i = 0; i < backBuf.length; i += 3) {
      const sz = backBuf[i + 2];
      ctx.rect(backBuf[i] - sz * 0.5, backBuf[i + 1] - sz * 0.5, sz, sz);
    }
    ctx.fill();
  }
  const dk = p.isDark;
  flushCircleBucket(ctx, dotBuckets[1], rgba(p.dotFront, dk ? 0.36 : 0.38));
  flushCircleBucket(ctx, dotBuckets[2], rgba(p.dotFront, dk ? 0.56 : 0.58));
  flushCircleBucket(ctx, dotBuckets[3], rgba(p.dotFront, dk ? 0.78 : 0.76));
  flushCircleBucket(ctx, dotBuckets[4], rgba(p.dotCoast, dk ? 0.58 : 0.58));
  flushCircleBucket(ctx, dotBuckets[5], rgba(p.dotCoast, dk ? 0.9 : 0.84));
  flushCircleBucket(ctx, dotBuckets[6], rgba(p.brand, dk ? 0.92 : 0.86));

  // 2.5 Crisp 3D country borders + active country outlines (zero alloc).
  drawCountryBorders3D(ctx, cx, cy, radius, trig, model, p);

  // 3. Cached elevated 3D great-circle arcs (flat typed buffer, zero heap allocs).
  for (let ai = 0; ai < model.arcs.length; ai++) {
    const arc = model.arcs[ai];
    const pts3 = cached.arcPts[ai];
    const isFocus = activeRouteId !== null && arc.routeId === activeRouteId;
    const dimmed = activeRouteId !== null && !isFocus;
    const color = arcColor(arc.kind, p);
    for (let i = 0; i <= ARC_STEPS; i++) {
      const v = pts3[i];
      const x1 = v.x * cosY - v.z * sinY;
      const z1 = v.x * sinY + v.z * cosY;
      const y2 = v.y * cosP - z1 * sinP;
      const z2 = v.y * sinP + z1 * cosP;
      const persp = (CAM_DIST / (CAM_DIST - z2)) * radius;
      const o = i * 3;
      arcProjBuf[o] = cx + x1 * persp;
      arcProjBuf[o + 1] = cy - y2 * persp;
      arcProjBuf[o + 2] = z2;
    }
    const baseAlpha = dimmed ? 0.1 : arc.standby ? 0.42 : isFocus ? 0.94 : 0.46 + arc.weight * 0.44;
    const lineW = isFocus ? 2.2 : arc.standby ? 1.15 : 1.2 + arc.weight * 1.15;

    ctx.lineCap = 'round';
    arcSegBuckets[0].length = 0;
    arcSegBuckets[1].length = 0;
    arcSegBuckets[2].length = 0;
    for (let i = 0; i < ARC_STEPS; i++) {
      const o0 = i * 3;
      const o1 = o0 + 3;
      const mz = (arcProjBuf[o0 + 2] + arcProjBuf[o1 + 2]) * 0.5;
      const bucket = mz < 0 ? arcSegBuckets[0] : mz < 0.45 ? arcSegBuckets[1] : arcSegBuckets[2];
      bucket.push(arcProjBuf[o0], arcProjBuf[o0 + 1], arcProjBuf[o1], arcProjBuf[o1 + 1]);
    }
    flushArcBucket(ctx, arcSegBuckets[0], rgba(color, baseAlpha * 0.18), lineW * 0.75);
    flushArcBucket(ctx, arcSegBuckets[1], rgba(color, baseAlpha * 0.55), lineW);
    flushArcBucket(ctx, arcSegBuckets[2], rgba(color, baseAlpha * 0.95), lineW);

    if (!reducedMotion && !dimmed) {
      const basePhase = arcPhases?.get(arc.id) ?? ((timeSec * 0.3 + ai * 0.29) % 1);
      const packets = isFocus || arc.weight > 0.65 ? 2 : 1;
      for (let pk = 0; pk < packets; pk++) {
        const phase = (basePhase + pk * 0.5) % 1;
        const headIdx = phase * ARC_STEPS;
        for (let t = 6; t >= 0; t--) {
          const idxF = headIdx - t * 0.7;
          if (idxF < 0 || idxF >= ARC_STEPS) continue;
          const i0 = Math.floor(idxF);
          const frac = idxF - i0;
          const o0 = i0 * 3;
          const o1 = Math.min(ARC_STEPS, i0 + 1) * 3;
          if (arcProjBuf[o0 + 2] + (arcProjBuf[o1 + 2] - arcProjBuf[o0 + 2]) * frac < -0.05) continue;
          const px = arcProjBuf[o0] + (arcProjBuf[o1] - arcProjBuf[o0]) * frac;
          const py = arcProjBuf[o0 + 1] + (arcProjBuf[o1 + 1] - arcProjBuf[o0 + 1]) * frac;
          const ratio = 1 - t / 7;
          ctx.fillStyle = t === 0 ? rgba(dk ? p.ink : color, 0.98) : rgba(color, ratio * 0.82);
          ctx.beginPath();
          ctx.arc(px, py, (t === 0 ? 2.8 : 1.1 + ratio * 1.4) * (isFocus ? 1.2 : 1), 0, Math.PI * 2);
          ctx.fill();
        }
      }
    }

    if (collectHits) {
      const mo = (ARC_STEPS >> 1) * 3;
      if (arcProjBuf[mo + 2] > -0.05) hits.push(makeArcHit(arcProjBuf[mo], arcProjBuf[mo + 1], arc));
    }
  }

  // 4. Pass 1: all glowing beacon cores; Pass 2: all flag pills on top so dots never cover text.
  const bounds = { w: width, h: height };
  const placed: LabelRect[] = [];
  const primaryLabels: { x: number; y: number; b: RouteRadarModel['beacons'][number]; isOrigin: boolean }[] = [];
  const secondaryLabels: { x: number; y: number; b: RouteRadarModel['beacons'][number] }[] = [];

  for (let i = 0; i < model.beacons.length; i++) {
    const b = model.beacons[i];
    const v = cached.beacon3D[i];
    const x1 = v.x * cosY - v.z * sinY;
    const z1 = v.x * sinY + v.z * cosY;
    const z2 = v.y * sinP + z1 * cosP;
    if (z2 < -0.08) continue;
    const y2 = v.y * cosP - z1 * sinP;
    const persp = (CAM_DIST / (CAM_DIST - z2)) * radius;
    const sx = cx + x1 * persp;
    const sy = cy - y2 * persp;
    drawBeaconCore(ctx, sx, sy, b, timeSec, reducedMotion, model.rejectCount, p);
    if (b.role === 'origin') primaryLabels.push({ x: sx, y: sy - 12, b, isOrigin: true });
    else if (model.primaryProxy && b.id === model.primaryProxy.id) primaryLabels.push({ x: sx, y: sy + 12, b, isOrigin: false });
    else if (z2 > 0.12) secondaryLabels.push({ x: sx, y: sy, b });
    if (collectHits) hits.push(makeBeaconHit(sx, sy, b));
  }

  for (const item of primaryLabels) {
    drawFlagPill(ctx, {
      x: item.x, y: item.y, tag: item.isOrigin ? '本机' : '出口', text: item.b.label, flagCode: item.b.code,
      accent: item.isOrigin ? p.ink : p.brand, palette: p,
      placeRight: item.isOrigin ? item.x < cx : item.x >= cx, bounds, placed, force: true,
    });
  }
  drawSecondaryFlagPills(ctx, secondaryLabels, model, cx, bounds, placed, p, (r) => beaconColor(r, p));

  return collectHits ? pickBestHit(hits, pointer) : null;
}
