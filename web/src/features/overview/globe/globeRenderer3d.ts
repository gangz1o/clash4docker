import {
  arcColor,
  drawBeaconCore,
  drawLabelPill,
  makeArcHit,
  makeBeaconHit,
  pickBestHit,
  type HitEntry,
} from '@/features/overview/globe/globeDrawUtils';
import {
  latLonToVec3,
  project3D,
  rotateVec3,
  sampleGreatCircle3D,
  type Projected3D,
  type Vec3,
} from '@/features/overview/globe/globeProjection';
import { rgba, type GlobePalette } from '@/features/overview/globe/globeTheme';
import type { HoverTarget, RouteRadarModel } from '@/features/overview/globe/routeTypes';
import { getSphereLandDots } from '@/features/overview/globe/worldLandMask';

export interface Render3DInput {
  ctx: CanvasRenderingContext2D;
  width: number;
  height: number;
  yaw: number;
  pitch: number;
  timeSec: number;
  reducedMotion: boolean;
  palette: GlobePalette;
  model: RouteRadarModel;
  activeRouteId: string | null;
  pointer: { x: number; y: number } | null;
}

function drawGraticule(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  radius: number,
  yaw: number,
  pitch: number,
  p: GlobePalette,
) {
  ctx.lineWidth = 0.75;
  ctx.strokeStyle = rgba(p.gridLine, p.isDark ? 0.14 : 0.24);
  for (const lat of [-30, 0, 30, 60]) {
    ctx.beginPath();
    let started = false;
    for (let lon = -180; lon <= 180; lon += 6) {
      const rv = rotateVec3(latLonToVec3(lat, lon), yaw, pitch);
      if (rv.z < -0.02) {
        started = false;
        continue;
      }
      const pt = project3D(rv, cx, cy, radius);
      if (!started) {
        ctx.moveTo(pt.x, pt.y);
        started = true;
      } else {
        ctx.lineTo(pt.x, pt.y);
      }
    }
    ctx.stroke();
  }
  for (let lon = -180; lon < 180; lon += 45) {
    ctx.beginPath();
    let started = false;
    for (let lat = -75; lat <= 75; lat += 6) {
      const rv = rotateVec3(latLonToVec3(lat, lon), yaw, pitch);
      if (rv.z < -0.02) {
        started = false;
        continue;
      }
      const pt = project3D(rv, cx, cy, radius);
      if (!started) {
        ctx.moveTo(pt.x, pt.y);
        started = true;
      } else {
        ctx.lineTo(pt.x, pt.y);
      }
    }
    ctx.stroke();
  }
}

export function renderGlobe3D(input: Render3DInput): HoverTarget | null {
  const { ctx, width, height, yaw, pitch, timeSec, reducedMotion, palette: p, model, activeRouteId, pointer } = input;
  const cx = width * 0.5;
  const cy = height * 0.53;
  const radius = Math.min(width * 0.32, height * 0.388);
  if (radius < 30) return null;

  const hits: HitEntry[] = [];

  // 1. Atmospheric halo + subtle ocean silhouette + horizon rim.
  const halo = ctx.createRadialGradient(cx, cy, radius * 0.72, cx, cy, radius * 1.48);
  halo.addColorStop(0, rgba(p.brand, p.isDark ? 0.095 : 0.055));
  halo.addColorStop(0.65, rgba(p.brand, p.isDark ? 0.03 : 0.015));
  halo.addColorStop(1, rgba(p.brand, 0));
  ctx.fillStyle = halo;
  ctx.beginPath();
  ctx.arc(cx, cy, radius * 1.48, 0, Math.PI * 2);
  ctx.fill();

  const sphereGrad = ctx.createRadialGradient(cx - radius * 0.28, cy - radius * 0.28, radius * 0.1, cx, cy, radius * 1.06);
  sphereGrad.addColorStop(0, rgba(p.globeTint, p.isDark ? 0.92 : 0.72));
  sphereGrad.addColorStop(1, rgba(p.canvasBg, p.isDark ? 0.98 : 0.95));
  ctx.fillStyle = sphereGrad;
  ctx.beginPath();
  ctx.arc(cx, cy, radius * 1.015, 0, Math.PI * 2);
  ctx.fill();

  ctx.strokeStyle = rgba(p.brand, p.isDark ? 0.24 : 0.18);
  ctx.lineWidth = 1.1;
  ctx.beginPath();
  ctx.arc(cx, cy, radius * 1.018, 0, Math.PI * 2);
  ctx.stroke();

  drawGraticule(ctx, cx, cy, radius, yaw, pitch, p);

  // 2. Pixel-dot continents on uniform Fibonacci sphere.
  const dots = getSphereLandDots();
  const active3D: Vec3[] = model.beacons.slice(0, 10).map((b) => latLonToVec3(b.lat, b.lon));

  for (let i = 0; i < dots.length; i++) {
    const d = dots[i];
    const rv = rotateVec3(d, yaw, pitch);
    const pt = project3D(rv, cx, cy, radius);
    if (rv.z < -0.05) {
      ctx.fillStyle = rgba(p.dotBack, p.isDark ? 0.09 : 0.11);
      const sz = 1.05 * pt.scale;
      ctx.fillRect(pt.x - sz * 0.5, pt.y - sz * 0.5, sz, sz);
      continue;
    }
    const depth = Math.max(0, Math.min(1, (rv.z + 0.08) / 1.08));
    let nearActive = false;
    for (let j = 0; j < active3D.length; j++) {
      const b = active3D[j];
      if (d.x * b.x + d.y * b.y + d.z * b.z > 0.992) {
        nearActive = true;
        break;
      }
    }
    const sz = (d.coastal ? 1.85 : 1.55) * (0.76 + depth * 0.36) * pt.scale;
    const baseRgb = nearActive ? p.brand : d.coastal ? p.dotCoast : p.dotFront;
    const alpha = nearActive
      ? 0.54 + depth * 0.44
      : (d.coastal ? 0.34 : 0.22) + depth * (p.isDark ? 0.56 : 0.5);
    ctx.fillStyle = rgba(baseRgb, alpha);
    ctx.beginPath();
    ctx.arc(pt.x, pt.y, sz * 0.52, 0, Math.PI * 2);
    ctx.fill();
  }

  // 3. Elevated 3D great-circle arcs + traveling light-packets.
  const arcSteps = 44;
  for (let ai = 0; ai < model.arcs.length; ai++) {
    const arc = model.arcs[ai];
    const isFocus = activeRouteId !== null && arc.routeId === activeRouteId;
    const dimmed = activeRouteId !== null && !isFocus;
    const color = arcColor(arc.kind, p);
    const pts3 = sampleGreatCircle3D(
      latLonToVec3(arc.from.lat, arc.from.lon),
      latLonToVec3(arc.to.lat, arc.to.lon),
      arcSteps,
      isFocus ? 0.04 : 0,
    );
    const proj: Projected3D[] = pts3.map((v) => project3D(rotateVec3(v, yaw, pitch), cx, cy, radius));
    const baseAlpha = dimmed ? 0.1 : arc.standby ? 0.36 : isFocus ? 0.92 : 0.42 + arc.weight * 0.44;
    const lineW = isFocus ? 2.2 : arc.standby ? 1.1 : 1.15 + arc.weight * 1.15;

    ctx.lineCap = 'round';
    for (let i = 0; i < proj.length - 1; i++) {
      const p0 = proj[i];
      const p1 = proj[i + 1];
      const mz = (p0.z + p1.z) * 0.5;
      const vis = mz < -0.1 ? 0.14 : Math.min(1, 0.25 + (mz + 0.1) * 0.85);
      ctx.strokeStyle = rgba(color, baseAlpha * vis);
      ctx.lineWidth = lineW * (mz < 0 ? 0.75 : 1);
      ctx.beginPath();
      ctx.moveTo(p0.x, p0.y);
      ctx.lineTo(p1.x, p1.y);
      ctx.stroke();
    }

    if (!reducedMotion && !dimmed) {
      const speed = arc.standby ? 0.24 : 0.3 + Math.min(0.65, Math.log10(1 + arc.downSpeed + arc.upSpeed) * 0.085);
      const packets = isFocus || arc.weight > 0.65 ? 2 : 1;
      for (let pk = 0; pk < packets; pk++) {
        const phase = (timeSec * speed + ai * 0.29 + pk * 0.5) % 1;
        const headIdx = phase * arcSteps;
        for (let t = 6; t >= 0; t--) {
          const idxF = headIdx - t * 0.7;
          if (idxF < 0 || idxF >= arcSteps) continue;
          const i0 = Math.floor(idxF);
          const frac = idxF - i0;
          const q0 = proj[i0];
          const q1 = proj[Math.min(arcSteps, i0 + 1)];
          if (q0.z + (q1.z - q0.z) * frac < -0.05) continue;
          const px = q0.x + (q1.x - q0.x) * frac;
          const py = q0.y + (q1.y - q0.y) * frac;
          const ratio = 1 - t / 7;
          ctx.fillStyle = t === 0 ? rgba(p.isDark ? p.ink : color, 0.98) : rgba(color, ratio * 0.82);
          ctx.beginPath();
          ctx.arc(px, py, (t === 0 ? 2.8 : 1.1 + ratio * 1.4) * (isFocus ? 1.2 : 1), 0, Math.PI * 2);
          ctx.fill();
        }
      }
    }

    const mid = proj[Math.floor(arcSteps / 2)];
    if (mid.z > -0.05) hits.push(makeArcHit(mid.x, mid.y, arc));
  }

  // 4. Glowing beacons & origin/exit floating badges.
  for (const b of model.beacons) {
    const rv = rotateVec3(latLonToVec3(b.lat, b.lon), yaw, pitch);
    if (rv.z < -0.08) continue;
    const pt = project3D(rv, cx, cy, radius);
    drawBeaconCore(ctx, pt.x, pt.y, b, timeSec, reducedMotion, model.rejectCount, p);

    if (b.role === 'origin') {
      drawLabelPill(ctx, pt.x, pt.y - 12, `本机 · ${b.label}`, p.ink, p, pt.x < cx);
    } else if (model.primaryProxy && b.id === model.primaryProxy.id) {
      drawLabelPill(ctx, pt.x, pt.y + 12, `出口 · ${b.label}`, p.brand, p, pt.x >= cx);
    }
    hits.push(makeBeaconHit(pt.x, pt.y, b));
  }

  return pickBestHit(hits, pointer);
}
