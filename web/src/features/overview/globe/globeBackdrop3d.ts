import { latLonToVec3, type Trig3D, type Vec3 } from '@/features/overview/globe/globeProjection';
import { rgba, type GlobePalette } from '@/features/overview/globe/globeTheme';

const CAM_DIST = 3.1;
let cachedGraticule: Vec3[][] | null = null;

function getGraticuleLines(): Vec3[][] {
  if (cachedGraticule) return cachedGraticule;
  const lines: Vec3[][] = [];
  for (const lat of [-30, 0, 30, 60]) {
    const line: Vec3[] = [];
    for (let lon = -180; lon <= 180; lon += 6) line.push(latLonToVec3(lat, lon));
    lines.push(line);
  }
  for (let lon = -180; lon < 180; lon += 45) {
    const line: Vec3[] = [];
    for (let lat = -75; lat <= 75; lat += 6) line.push(latLonToVec3(lat, lon));
    lines.push(line);
  }
  cachedGraticule = lines;
  return lines;
}

export function drawGlobeBackdrop3D(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  radius: number,
  trig: Trig3D,
  p: GlobePalette,
) {
  const halo = ctx.createRadialGradient(cx, cy, radius * 0.72, cx, cy, radius * 1.48);
  halo.addColorStop(0, rgba(p.brand, p.isDark ? 0.095 : 0.055));
  halo.addColorStop(0.65, rgba(p.brand, p.isDark ? 0.03 : 0.015));
  halo.addColorStop(1, rgba(p.brand, 0));
  ctx.fillStyle = halo;
  ctx.beginPath();
  ctx.arc(cx, cy, radius * 1.48, 0, Math.PI * 2);
  ctx.fill();

  const sphereGrad = ctx.createRadialGradient(
    cx - radius * 0.28,
    cy - radius * 0.28,
    radius * 0.1,
    cx,
    cy,
    radius * 1.06,
  );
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

  const { cy: cosY, sy: sinY, cp: cosP, sp: sinP } = trig;
  ctx.lineWidth = 0.75;
  ctx.strokeStyle = rgba(p.gridLine, p.isDark ? 0.14 : 0.24);
  ctx.beginPath();
  for (const line of getGraticuleLines()) {
    let started = false;
    for (let i = 0; i < line.length; i++) {
      const v = line[i];
      const x1 = v.x * cosY - v.z * sinY;
      const z1 = v.x * sinY + v.z * cosY;
      const z2 = v.y * sinP + z1 * cosP;
      if (z2 < -0.02) { started = false; continue; }
      const y2 = v.y * cosP - z1 * sinP;
      const persp = (CAM_DIST / (CAM_DIST - z2)) * radius;
      const sx = cx + x1 * persp;
      const sy = cy - y2 * persp;
      if (!started) { ctx.moveTo(sx, sy); started = true; } else ctx.lineTo(sx, sy);
    }
  }
  ctx.stroke();
}
