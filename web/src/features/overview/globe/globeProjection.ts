export interface Vec3 {
  x: number;
  y: number;
  z: number;
}

export interface Point2D {
  x: number;
  y: number;
}

export interface Projected3D {
  x: number;
  y: number;
  z: number;
  scale: number;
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

/**
 * Rotate unit vector so longitude `yaw` (rad) and latitude `pitch` (rad) face +Z.
 */
export function rotateVec3(v: Vec3, yaw: number, pitch: number): Vec3 {
  const cy = Math.cos(yaw);
  const sy = Math.sin(yaw);
  const x1 = v.x * cy - v.z * sy;
  const z1 = v.x * sy + v.z * cy;

  const cp = Math.cos(pitch);
  const sp = Math.sin(pitch);
  const y2 = v.y * cp - z1 * sp;
  const z2 = v.y * sp + z1 * cp;

  return { x: x1, y: y2, z: z2 };
}

export function project3D(
  v: Vec3,
  cx: number,
  cy: number,
  radius: number,
  cameraDist = 3.1,
): Projected3D {
  const persp = cameraDist / (cameraDist - v.z);
  return {
    x: cx + v.x * radius * persp,
    y: cy - v.y * radius * persp,
    z: v.z,
    scale: persp,
  };
}

export function angularDistance(a: Vec3, b: Vec3): number {
  const dot = Math.max(-1, Math.min(1, a.x * b.x + a.y * b.y + a.z * b.z));
  return Math.acos(dot);
}

/**
 * Sample an elevated great-circle 3D arc between two unit vectors.
 */
export function sampleGreatCircle3D(a: Vec3, b: Vec3, steps: number, liftBoost = 0): Vec3[] {
  const omega = angularDistance(a, b);
  const sinO = Math.sin(omega);
  const maxAlt = Math.min(0.28, 0.055 + (omega / Math.PI) * 0.21 + liftBoost);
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
  const padY = Math.max(16, height * 0.06);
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

export function sampleQuadArc2D(a: Point2D, b: Point2D, steps: number, arch = 0.22): Point2D[] {
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  const dist = Math.hypot(dx, dy);
  const lift = Math.min(115, Math.max(18, dist * arch));
  const cx = (a.x + b.x) / 2;
  const cy = (a.y + b.y) / 2 - lift;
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
