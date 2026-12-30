import {
  controlPoint,
  HUB_CITIES,
  MAP_LAT_MAX,
  MAP_LAT_MIN,
  MAP_LON_MAX,
  MAP_LON_MIN,
  projectPoint,
  quadPoint,
  rgba,
  ROUTE_LINKS,
  type MapPalette,
  type RGB,
} from '@/features/auth/pixelMapData';
import { isLandLatLon } from '@/lib/worldLandMask';

export interface TwinkleCell {
  x: number;
  y: number;
  speed: number;
  phase: number;
  tone: 'brand' | 'info' | 'ai';
}

export interface ScreenArc {
  ax: number;
  ay: number;
  cx: number;
  cy: number;
  bx: number;
  by: number;
  toHub: number;
  speed: number;
  progress: number;
  tone: 'brand' | 'info' | 'ai';
}

export interface ScreenHub {
  x: number;
  y: number;
  code: string;
  tone: 'brand' | 'info' | 'ai';
  ping: number;
}

export interface PixelMapScene {
  pxSize: number;
  twinkles: TwinkleCell[];
  arcs: ScreenArc[];
  hubs: ScreenHub[];
}

function pickTone(p: MapPalette, tone: 'brand' | 'info' | 'ai'): RGB {
  return tone === 'brand' ? p.brand : tone === 'info' ? p.info : p.ai;
}

export function renderStaticPixelMap(
  sctx: CanvasRenderingContext2D,
  vw: number,
  vh: number,
  dpr: number,
  palette: MapPalette,
): PixelMapScene {
  sctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  sctx.fillStyle = rgba(palette.ocean, 1);
  sctx.fillRect(0, 0, vw, vh);
  sctx.imageSmoothingEnabled = false;

  const aspect = 2.08;
  let mapW = vw * 0.96;
  let mapH = mapW / aspect;
  if (mapH > vh * 0.92) {
    mapH = vh * 0.92;
    mapW = mapH * aspect;
  }
  if (mapW < 680) {
    mapW = 680;
    mapH = mapW / aspect;
  }
  const x0 = Math.round((vw - mapW) * 0.5);
  const y0 = Math.round((vh - mapH) * 0.52);

  const step = Math.max(7, Math.min(11, Math.round(mapW / 145)));
  const pxSize = step >= 10 ? 3 : 2;
  const cols = Math.floor(mapW / step);
  const rows = Math.floor(mapH / step);

  // 1. Subtle sparse radar crosshairs
  sctx.fillStyle = rgba(palette.grid, palette.isDark ? 0.34 : 0.45);
  const crossStep = step * 8;
  for (let gx = x0 % crossStep; gx < vw; gx += crossStep) {
    for (let gy = y0 % crossStep; gy < vh; gy += crossStep) {
      sctx.fillRect(Math.round(gx) - 2, Math.round(gy), 5, 1);
      sctx.fillRect(Math.round(gx), Math.round(gy) - 2, 1, 5);
    }
  }

  // 2. Crisp pixel-matrix continents
  const landFill = rgba(palette.land, palette.isDark ? 0.92 : 0.86);
  const coastFill = rgba(palette.coast, palette.isDark ? 0.78 : 0.62);
  const candidates: [number, number][] = [];

  for (let r = 0; r < rows; r += 1) {
    const lat = MAP_LAT_MAX - ((r + 0.5) / rows) * (MAP_LAT_MAX - MAP_LAT_MIN);
    const py = y0 + r * step;
    for (let c = 0; c < cols; c += 1) {
      const lon = MAP_LON_MIN + ((c + 0.5) / cols) * (MAP_LON_MAX - MAP_LON_MIN);
      if (!isLandLatLon(lat, lon)) continue;
      const px = x0 + c * step;
      const coastal =
        !isLandLatLon(lat + 1.8, lon) ||
        !isLandLatLon(lat - 1.8, lon) ||
        !isLandLatLon(lat, lon + 2.2) ||
        !isLandLatLon(lat, lon - 2.2);
      sctx.fillStyle = coastal ? coastFill : landFill;
      sctx.fillRect(px, py, pxSize, pxSize);
      if (((r * 31 + c * 17) & 63) === 0) candidates.push([px, py]);
    }
  }

  const tones: ('brand' | 'info' | 'ai')[] = ['brand', 'info', 'brand', 'ai'];
  const twinkles: TwinkleCell[] = [];
  const stride = Math.max(1, Math.floor(candidates.length / 46));
  for (let i = 0; i < candidates.length && twinkles.length < 46; i += stride) {
    const [x, y] = candidates[i];
    const idx = twinkles.length;
    twinkles.push({
      x,
      y,
      speed: 0.7 + ((idx * 29) % 10) * 0.14,
      phase: (idx * 1.37) % (Math.PI * 2),
      tone: tones[idx % tones.length],
    });
  }

  // 3. Global hubs & faint pixel-stepped route arcs
  const hubs: ScreenHub[] = HUB_CITIES.map((h) => {
    const [hx, hy] = projectPoint(h.lat, h.lon, x0, y0, mapW, mapH);
    return {
      x: Math.round(hx / step) * step,
      y: Math.round(hy / step) * step,
      code: h.code,
      tone: h.tone,
      ping: 0,
    };
  });

  const arcs: ScreenArc[] = ROUTE_LINKS.map((link) => {
    const a = hubs[link.from];
    const b = hubs[link.to];
    const [cx, cy] = controlPoint(a.x, a.y, b.x, b.y, link.curve);
    return {
      ax: a.x,
      ay: a.y,
      cx,
      cy,
      bx: b.x,
      by: b.y,
      toHub: link.to,
      speed: link.speed,
      progress: link.phase,
      tone: link.tone,
    };
  });

  for (const arc of arcs) {
    sctx.fillStyle = rgba(pickTone(palette, arc.tone), palette.isDark ? 0.18 : 0.14);
    const samples = 38;
    for (let i = 1; i < samples; i += 1) {
      const [qx, qy] = quadPoint(arc.ax, arc.ay, arc.cx, arc.cy, arc.bx, arc.by, i / samples);
      sctx.fillRect(Math.round(qx), Math.round(qy), 2, 2);
    }
  }

  const showLabels = vw >= 900;
  if (showLabels) {
    sctx.font = '500 10px ui-monospace, SFMono-Regular, Menlo, monospace';
    sctx.textBaseline = 'middle';
  }
  for (const hub of hubs) {
    const toneColor = pickTone(palette, hub.tone);
    sctx.strokeStyle = rgba(toneColor, palette.isDark ? 0.45 : 0.36);
    sctx.lineWidth = 1;
    sctx.strokeRect(hub.x - 3.5, hub.y - 3.5, pxSize + 7, pxSize + 7);
    sctx.fillStyle = rgba(toneColor, palette.isDark ? 0.92 : 0.84);
    sctx.fillRect(hub.x, hub.y, pxSize, pxSize);
    if (showLabels) {
      sctx.fillStyle = rgba(palette.label, palette.isDark ? 0.5 : 0.48);
      sctx.fillText(hub.code, hub.x + pxSize + 7, hub.y + pxSize * 0.5);
    }
  }

  return { pxSize, twinkles, arcs, hubs };
}

export function renderDynamicPixelFrame(
  ctx: CanvasRenderingContext2D,
  canvas: HTMLCanvasElement,
  staticCanvas: HTMLCanvasElement,
  dpr: number,
  palette: MapPalette,
  scene: PixelMapScene,
  now: number,
  dtSec: number,
): void {
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  ctx.drawImage(staticCanvas, 0, 0);

  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  const tSec = now * 0.001;
  const { pxSize, twinkles, arcs, hubs } = scene;

  for (const cell of twinkles) {
    const pulse = 0.5 + 0.5 * Math.sin(tSec * cell.speed + cell.phase);
    if (pulse < 0.25) continue;
    const alpha = (pulse - 0.25) * (palette.isDark ? 0.82 : 0.68);
    ctx.fillStyle = rgba(pickTone(palette, cell.tone), alpha);
    ctx.fillRect(cell.x, cell.y, pxSize, pxSize);
  }

  for (const arc of arcs) {
    arc.progress += arc.speed * dtSec;
    if (arc.progress >= 1) {
      arc.progress -= 1;
      hubs[arc.toHub].ping = 1;
    }
    const toneColor = pickTone(palette, arc.tone);
    const trailSteps = 5;
    for (let k = trailSteps; k >= 0; k -= 1) {
      const sampleT = arc.progress - k * 0.018;
      if (sampleT < 0 || sampleT > 1) continue;
      const [qx, qy] = quadPoint(arc.ax, arc.ay, arc.cx, arc.cy, arc.bx, arc.by, sampleT);
      const fade = 1 - k / (trailSteps + 1);
      const size = k === 0 ? pxSize + 1 : Math.max(2, pxSize - (k > 2 ? 1 : 0));
      ctx.fillStyle = rgba(toneColor, fade * (palette.isDark ? 0.92 : 0.8));
      ctx.fillRect(Math.round(qx) - (k === 0 ? 1 : 0), Math.round(qy) - (k === 0 ? 1 : 0), size, size);
    }
  }

  for (const hub of hubs) {
    if (hub.ping <= 0) continue;
    hub.ping = Math.max(0, hub.ping - dtSec * 1.15);
    const expand = (1 - hub.ping) * 14;
    const alpha = hub.ping * (palette.isDark ? 0.65 : 0.52);
    ctx.strokeStyle = rgba(pickTone(palette, hub.tone), alpha);
    ctx.lineWidth = 1;
    const half = 4 + expand;
    ctx.strokeRect(
      Math.round(hub.x - half) + 0.5,
      Math.round(hub.y - half) + 0.5,
      Math.round(pxSize + half * 2),
      Math.round(pxSize + half * 2),
    );
  }
}
