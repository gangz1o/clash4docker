import {
  GLOBE_CAM_DIST,
  GLOBE_HORIZON_SCALE,
  latLonToVec3,
  type Trig3D,
  type Vec3,
} from '@/features/overview/globe/globeProjection';
import { mixRgb, rgba, type GlobePalette } from '@/features/overview/globe/globeTheme';

const CAM_DIST = GLOBE_CAM_DIST;
let cachedGraticule: Vec3[][] | null = null;

interface Backdrop3DCache {
  key: string;
  canvas: HTMLCanvasElement;
  side: number;
  half: number;
}

let backdropCache: Backdrop3DCache | null = null;

export function releaseGlobe3DBackdropCache(): void {
  if (!backdropCache) return;
  backdropCache.canvas.width = 0;
  backdropCache.canvas.height = 0;
  backdropCache = null;
}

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

function getBackdropSprite(radius: number, dpr: number, p: GlobePalette): Backdrop3DCache {
  const key = `${Math.round(radius * 10)}:${dpr}:${p.isDark ? 1 : 0}:${p.ocean.join(',')}:${p.land.join(',')}:${p.coast.join(',')}:${p.brand.join(',')}`;
  if (backdropCache && backdropCache.key === key) return backdropCache;

  const sphereR = radius * GLOBE_HORIZON_SCALE;
  const haloR = radius * 1.38;
  const half = Math.ceil(haloR + 4);
  const side = half * 2;
  const canvas = backdropCache?.canvas ?? document.createElement('canvas');
  canvas.width = Math.max(2, Math.ceil(side * dpr));
  canvas.height = Math.max(2, Math.ceil(side * dpr));
  const c = canvas.getContext('2d');

  if (c) {
    c.setTransform(dpr, 0, 0, dpr, 0, 0);
    c.clearRect(0, 0, side, side);

    const halo = c.createRadialGradient(half, half, sphereR * 0.72, half, half, haloR);
    if (p.isDark) {
      halo.addColorStop(0, rgba(p.brand, 0.11));
      halo.addColorStop(0.58, rgba(p.coast, 0.06));
      halo.addColorStop(1, rgba(p.ocean, 0));
    } else {
      halo.addColorStop(0, rgba(p.coast, 0.18));
      halo.addColorStop(0.6, rgba(p.land, 0.1));
      halo.addColorStop(1, rgba(p.ocean, 0));
    }
    c.fillStyle = halo;
    c.beginPath();
    c.arc(half, half, haloR, 0, Math.PI * 2);
    c.fill();

    const sphereGrad = c.createRadialGradient(
      half - sphereR * 0.28,
      half - sphereR * 0.28,
      sphereR * 0.08,
      half,
      half,
      sphereR * 1.04,
    );
    if (p.isDark) {
      sphereGrad.addColorStop(0, rgba(mixRgb(p.land, p.ocean, 0.42), 0.96));
      sphereGrad.addColorStop(0.62, rgba(p.ocean, 0.98));
      sphereGrad.addColorStop(1, rgba(mixRgb(p.ocean, [4, 6, 12], 0.55), 1));
    } else {
      sphereGrad.addColorStop(0, rgba(mixRgb(p.canvasBg, p.ocean, 0.28), 0.98));
      sphereGrad.addColorStop(0.58, rgba(mixRgb(p.ocean, p.land, 0.16), 0.98));
      sphereGrad.addColorStop(1, rgba(mixRgb(p.ocean, p.land, 0.55), 1));
    }
    c.fillStyle = sphereGrad;
    c.beginPath();
    c.arc(half, half, sphereR, 0, Math.PI * 2);
    c.fill();

    c.strokeStyle = p.isDark ? rgba(p.brand, 0.24) : rgba(p.coast, 0.42);
    c.lineWidth = 1.1;
    c.beginPath();
    c.arc(half, half, sphereR + 0.4, 0, Math.PI * 2);
    c.stroke();
  }

  backdropCache = { key, canvas, side, half };
  return backdropCache;
}

export function drawGlobeBackdrop3D(
  ctx: CanvasRenderingContext2D,
  cx: number,
  cy: number,
  radius: number,
  dpr: number,
  trig: Trig3D,
  p: GlobePalette,
) {
  const sprite = getBackdropSprite(radius, dpr, p);
  ctx.drawImage(sprite.canvas, cx - sprite.half, cy - sprite.half, sprite.side, sprite.side);

  const { cy: cosY, sy: sinY, cp: cosP, sp: sinP } = trig;
  ctx.lineWidth = 0.7;
  ctx.strokeStyle = rgba(p.gridLine, p.isDark ? 0.16 : 0.22);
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
