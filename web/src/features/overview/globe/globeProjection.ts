export interface Vec3 {
  x: number;
  y: number;
  z: number;
}

export interface Point2D {
  x: number;
  y: number;
}

const DEG2RAD = Math.PI / 180;

/**
 * Right-handed geographic coordinates on unit sphere:
 * +Y = North, lon = 0° at +Z, increasing lon (East) moves toward +X (right).
 */
export function latLonToVec3(lat: number, lon: number): Vec3 {
  const phi = lat * DEG2RAD;
  const lam = lon * DEG2RAD;
  const cosPhi = Math.cos(phi);
  return {
    x: cosPhi * Math.sin(lam),
    y: Math.sin(phi),
    z: cosPhi * Math.cos(lam),
  };
}

export interface Trig3D {
  cy: number;
  sy: number;
  cp: number;
  sp: number;
}

export function makeTrig3D(yaw: number, pitch: number): Trig3D {
  return {
    cy: Math.cos(yaw),
    sy: Math.sin(yaw),
    cp: Math.cos(pitch),
    sp: Math.sin(pitch),
  };
}

export function angularDistance(a: Vec3, b: Vec3): number {
  const dot = Math.max(-1, Math.min(1, a.x * b.x + a.y * b.y + a.z * b.z));
  return Math.acos(dot);
}

export const GLOBE_CAM_DIST = 3.1;
export const MAX_ARC_ALT_3D = 0.16;
export const GLOBE_HORIZON_SCALE = 1 / Math.sqrt(1 - 1 / (GLOBE_CAM_DIST * GLOBE_CAM_DIST));
export const MAX_ARC_PROJ_SCALE_3D =
  (1 + MAX_ARC_ALT_3D) /
  Math.sqrt(1 - ((1 + MAX_ARC_ALT_3D) / GLOBE_CAM_DIST) ** 2);

/**
 * Sample an elevated great-circle 3D arc between two unit vectors.
 */
export function sampleGreatCircle3D(a: Vec3, b: Vec3, steps: number, liftBoost = 0): Vec3[] {
  const omega = angularDistance(a, b);
  const sinO = Math.sin(omega);
  const maxAlt = Math.min(MAX_ARC_ALT_3D, 0.036 + (omega / Math.PI) * 0.124 + liftBoost);
  const pts: Vec3[] = [];

  for (let i = 0; i <= steps; i++) {
    const t = i / steps;
    let x: number;
    let y: number;
    let z: number;
    if (sinO < 1e-4) {
      x = a.x + (b.x - a.x) * t;
      y = a.y + (b.y - a.y) * t;
      z = a.z + (b.z - a.z) * t;
    } else {
      const k0 = Math.sin((1 - t) * omega) / sinO;
      const k1 = Math.sin(t * omega) / sinO;
      x = a.x * k0 + b.x * k1;
      y = a.y * k0 + b.y * k1;
      z = a.z * k0 + b.z * k1;
    }
    const len = Math.hypot(x, y, z) || 1;
    const alt = 1 + Math.sin(Math.PI * t) * maxAlt;
    pts.push({ x: (x / len) * alt, y: (y / len) * alt, z: (z / len) * alt });
  }
  return pts;
}

/**
 * Pacific-centered 2D equirectangular projection (left edge = -30° mid-Atlantic)
 * so Europe/Africa, East Asia/Australia, and Americas stay intact with East Asia in center.
 */
export const MAP_LEFT_LON = -30;
export const MAP_MIN_LAT = -56;
export const MAP_MAX_LAT = 76;

export interface Map2DRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export function computeMap2DRect(width: number, height: number): Map2DRect {
  const padX = Math.max(34, width * 0.042);
  const padY = Math.max(30, height * 0.085);
  const availW = Math.max(100, width - padX * 2);
  const availH = Math.max(80, height - padY * 2);
  const aspect = 360 / (MAP_MAX_LAT - MAP_MIN_LAT); // ~2.727
  let w = availW;
  let h = w / aspect;
  if (h > availH) {
    h = availH;
    w = h * aspect;
  }
  return {
    x: (width - w) / 2,
    y: (height - h) / 2,
    w,
    h,
  };
}

export function project2D(lat: number, lon: number, rect: Map2DRect): Point2D {
  const shiftedLon = ((((lon - MAP_LEFT_LON) % 360) + 360) % 360);
  const u = shiftedLon / 360;
  const clampedLat = Math.max(MAP_MIN_LAT, Math.min(MAP_MAX_LAT, lat));
  const v = (MAP_MAX_LAT - clampedLat) / (MAP_MAX_LAT - MAP_MIN_LAT);
  return {
    x: rect.x + u * rect.w,
    y: rect.y + v * rect.h,
  };
}

export function sampleQuadArc2D(
  a: Point2D,
  b: Point2D,
  steps: number,
  arch = 0.22,
  minY = 18,
  maxY = Infinity,
): Point2D[] {
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  const dist = Math.hypot(dx, dy);
  const lift = Math.min(104, Math.max(16, dist * arch));
  const cx = (a.x + b.x) / 2;
  let cy = (a.y + b.y) / 2 - lift;
  if (a.y >= minY && b.y >= minY) {
    const minCy = minY - Math.sqrt((a.y - minY) * (b.y - minY));
    if (cy < minCy) cy = minCy;
  } else {
    cy = Math.max(cy, minY);
  }
  if (Number.isFinite(maxY) && a.y <= maxY && b.y <= maxY) {
    const maxCy = maxY + Math.sqrt((maxY - a.y) * (maxY - b.y));
    if (cy > maxCy) cy = maxCy;
  }
  const pts: Point2D[] = [];
  for (let i = 0; i <= steps; i++) {
    const t = i / steps;
    const inv = 1 - t;
    pts.push({
      x: inv * inv * a.x + 2 * inv * t * cx + t * t * b.x,
      y: inv * inv * a.y + 2 * inv * t * cy + t * t * b.y,
    });
  }
  return pts;
}

export function normalizeYaw(rad: number): number {
  let r = rad;
  while (r > Math.PI) r -= Math.PI * 2;
  while (r < -Math.PI) r += Math.PI * 2;
  return r;
}

export function shortestAngleDelta(from: number, to: number): number {
  return normalizeYaw(to - from);
}
