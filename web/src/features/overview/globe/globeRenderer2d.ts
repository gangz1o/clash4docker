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
  computeMap2DRect,
  project2D,
  sampleQuadArc2D,
  type Map2DRect,
} from '@/features/overview/globe/globeProjection';
import { rgba, type GlobePalette } from '@/features/overview/globe/globeTheme';
import type { HoverTarget, RouteRadarModel } from '@/features/overview/globe/routeTypes';
import { getFlatLandDots } from '@/features/overview/globe/worldLandMask';

export interface Render2DInput {
  ctx: CanvasRenderingContext2D;
  width: number;
  height: number;
  timeSec: number;
  reducedMotion: boolean;
  palette: GlobePalette;
  model: RouteRadarModel;
  activeRouteId: string | null;
  pointer: { x: number; y: number } | null;
}

function drawGrid2D(ctx: CanvasRenderingContext2D, rect: Map2DRect, p: GlobePalette) {
  ctx.save();
  ctx.strokeStyle = rgba(p.gridLine, p.isDark ? 0.16 : 0.34);
  ctx.lineWidth = 0.75;
  ctx.setLineDash([2, 4]);
  for (const lat of [-30, 0, 30, 60]) {
    const pt = project2D(lat, 0, rect);
    ctx.beginPath();
    ctx.moveTo(rect.x, pt.y);
    ctx.lineTo(rect.x + rect.w, pt.y);
    ctx.stroke();
  }
  for (const lon of [0, 60, 120, 180, -120, -60]) {
    const pt = project2D(0, lon, rect);
    ctx.beginPath();
    ctx.moveTo(pt.x, rect.y);
    ctx.lineTo(pt.x, rect.y + rect.h);
    ctx.stroke();
  }
  ctx.setLineDash([]);
  ctx.font = '500 9.5px "Geist Mono", ui-monospace, monospace';
  ctx.fillStyle = rgba(p.quiet, p.isDark ? 0.55 : 0.7);
  ctx.textBaseline = 'middle';
  ctx.textAlign = 'left';
  const tickX = Math.max(8, rect.x - 26);
  for (const lat of [60, 30, 0, -30]) {
    const pt = project2D(lat, 0, rect);
    ctx.fillText(lat === 0 ? '0°' : lat > 0 ? `${lat}°N` : `${-lat}°S`, tickX, pt.y);
  }
  for (const lon of [0, 120, -120]) {
    const pt = project2D(-56, lon, rect);
    ctx.fillText(lon === 0 ? '0°' : lon > 0 ? `${lon}°E` : `${-lon}°W`, pt.x + 3, rect.y + rect.h - 2);
  }
  ctx.restore();
}

export function renderMap2D(input: Render2DInput): HoverTarget | null {
  const { ctx, width, height, timeSec, reducedMotion, palette: p, model, activeRouteId, pointer } = input;
  const rect = computeMap2DRect(width, height);
  drawGrid2D(ctx, rect, p);

  const activePoints = model.beacons.slice(0, 10).map((b) => project2D(b.lat, b.lon, rect));
  const landDots = getFlatLandDots();
  const dotR = Math.max(1.15, Math.min(2.1, rect.w / 320));

  for (let i = 0; i < landDots.length; i++) {
    const d = landDots[i];
    const pt = project2D(d.lat, d.lon, rect);
    let near = false;
    for (let j = 0; j < activePoints.length; j++) {
      if (Math.hypot(pt.x - activePoints[j].x, pt.y - activePoints[j].y) < 18) {
        near = true;
        break;
      }
    }
    const col = near ? p.brand : d.coastal ? p.dotCoast : p.dotFront;
    const alpha = near ? (p.isDark ? 0.72 : 0.62) : d.coastal ? (p.isDark ? 0.55 : 0.52) : 0.28;
    ctx.fillStyle = rgba(col, alpha);
    ctx.beginPath();
    ctx.arc(pt.x, pt.y, dotR * (d.coastal ? 1.05 : 0.92), 0, Math.PI * 2);
    ctx.fill();
  }

  const hits: HitEntry[] = [];
  const steps = 40;

  for (let ai = 0; ai < model.arcs.length; ai++) {
    const arc = model.arcs[ai];
    const isFocus = activeRouteId !== null && arc.routeId === activeRouteId;
    const dimmed = activeRouteId !== null && !isFocus;
    const col = arcColor(arc.kind, p);
    const pts = sampleQuadArc2D(
      project2D(arc.from.lat, arc.from.lon, rect),
      project2D(arc.to.lat, arc.to.lon, rect),
      steps,
      isFocus ? 0.26 : 0.21,
    );
    const alpha = dimmed ? 0.12 : arc.standby ? 0.36 : isFocus ? 0.92 : 0.42 + arc.weight * 0.44;
    const lw = isFocus ? 2.2 : arc.standby ? 1.1 : 1.15 + arc.weight * 1.1;

    ctx.lineCap = 'round';
    ctx.strokeStyle = rgba(col, alpha * 0.25);
    ctx.lineWidth = lw + 3.2;
    ctx.beginPath();
    pts.forEach((pt, idx) => (idx === 0 ? ctx.moveTo(pt.x, pt.y) : ctx.lineTo(pt.x, pt.y)));
    ctx.stroke();

    ctx.strokeStyle = rgba(col, alpha);
    ctx.lineWidth = lw;
    ctx.beginPath();
    pts.forEach((pt, idx) => (idx === 0 ? ctx.moveTo(pt.x, pt.y) : ctx.lineTo(pt.x, pt.y)));
    ctx.stroke();

    if (!reducedMotion && !dimmed) {
      const speed = arc.standby ? 0.24 : 0.32 + Math.min(0.65, Math.log10(1 + arc.downSpeed + arc.upSpeed) * 0.085);
      const count = isFocus || arc.weight > 0.65 ? 2 : 1;
      for (let pk = 0; pk < count; pk++) {
        const phase = (timeSec * speed + ai * 0.31 + pk * 0.5) % 1;
        const headIdx = phase * steps;
        for (let t = 6; t >= 0; t--) {
          const idxF = headIdx - t * 0.7;
          if (idxF < 0 || idxF >= steps) continue;
          const i0 = Math.floor(idxF);
          const frac = idxF - i0;
          const q0 = pts[i0];
          const q1 = pts[Math.min(steps, i0 + 1)];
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

    const mid = pts[Math.floor(steps / 2)];
    hits.push(makeArcHit(mid.x, mid.y, arc));
  }

  for (const b of model.beacons) {
    const pt = project2D(b.lat, b.lon, rect);
    drawBeaconCore(ctx, pt.x, pt.y, b, timeSec, reducedMotion, model.rejectCount, p);

    if (b.role === 'origin') {
      drawLabelPill(ctx, pt.x, pt.y - 13, `本机 · ${b.label}`, p.ink, p, false);
    } else if (model.primaryProxy && b.id === model.primaryProxy.id) {
      drawLabelPill(ctx, pt.x, pt.y + 13, `出口 · ${b.label}`, p.brand, p, true);
    }
    hits.push(makeBeaconHit(pt.x, pt.y, b));
  }

  return pickBestHit(hits, pointer);
}
