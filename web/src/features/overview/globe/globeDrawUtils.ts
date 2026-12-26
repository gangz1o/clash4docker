import { rgba, type GlobePalette, type RGB } from '@/features/overview/globe/globeTheme';
import type { ArcKind, HoverTarget, RadarArc, RadarBeacon } from '@/features/overview/globe/routeTypes';

export interface HitEntry {
  x: number;
  y: number;
  r: number;
  target: HoverTarget;
}

export function arcColor(kind: ArcKind, p: GlobePalette): RGB {
  if (kind === 'direct') return p.direct;
  if (kind === 'relay-hop') return p.relay;
  if (kind === 'standby') return p.brandInk;
  return p.brand;
}

export function arcTone(kind: ArcKind): HoverTarget['tone'] {
  if (kind === 'direct') return 'info';
  if (kind === 'relay-hop') return 'relay';
  if (kind === 'standby') return 'mute';
  return 'brand';
}

export function beaconColor(role: RadarBeacon['role'], p: GlobePalette): RGB {
  if (role === 'origin') return p.ink;
  if (role === 'proxy') return p.brand;
  if (role === 'relay') return p.relay;
  return p.direct;
}

function roundedRectPath(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
) {
  const rad = Math.min(r, w * 0.5, h * 0.5);
  ctx.beginPath();
  ctx.moveTo(x + rad, y);
  ctx.lineTo(x + w - rad, y);
  ctx.quadraticCurveTo(x + w, y, x + w, y + rad);
  ctx.lineTo(x + w, y + h - rad);
  ctx.quadraticCurveTo(x + w, y + h, x + w - rad, y + h);
  ctx.lineTo(x + rad, y + h);
  ctx.quadraticCurveTo(x, y + h, x, y + h - rad);
  ctx.lineTo(x, y + rad);
  ctx.quadraticCurveTo(x, y, x + rad, y);
  ctx.closePath();
}

export function drawLabelPill(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  text: string,
  dotColor: RGB,
  p: GlobePalette,
  placeRight: boolean,
) {
  ctx.font = '500 11px "Geist", "Inter", "PingFang SC", sans-serif';
  ctx.textAlign = 'left';
  const tw = ctx.measureText(text).width;
  const w = tw + 22;
  const h = 20;
  const bx = placeRight ? x + 10 : x - 10 - w;
  const by = y - h / 2;

  ctx.fillStyle = rgba(p.canvasBg, p.isDark ? 0.88 : 0.94);
  ctx.strokeStyle = rgba(dotColor, p.isDark ? 0.48 : 0.36);
  ctx.lineWidth = 1;
  roundedRectPath(ctx, bx, by, w, h, 5);
  ctx.fill();
  ctx.stroke();

  ctx.fillStyle = rgba(dotColor, 0.96);
  ctx.beginPath();
  ctx.arc(bx + 8, y, 2.4, 0, Math.PI * 2);
  ctx.fill();

  ctx.fillStyle = rgba(p.ink, 0.95);
  ctx.textBaseline = 'middle';
  ctx.fillText(text, bx + 14.5, y + 0.5);
}

export function drawBeaconCore(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  b: RadarBeacon,
  timeSec: number,
  reducedMotion: boolean,
  rejectCount: number,
  p: GlobePalette,
) {
  const col = beaconColor(b.role, p);
  const isKey = b.role === 'origin' || b.role === 'proxy';

  if (!reducedMotion && (isKey || b.count > 0)) {
    const pulse = (timeSec * (isKey ? 0.65 : 0.45) + b.lat * 0.07) % 1;
    const ringR = (isKey ? 4.2 : 3) + pulse * (isKey ? 15 : 9);
    ctx.strokeStyle = rgba(col, (1 - pulse) * (isKey ? 0.58 : 0.34));
    ctx.lineWidth = isKey ? 1.25 : 1;
    ctx.beginPath();
    ctx.arc(x, y, ringR, 0, Math.PI * 2);
    ctx.stroke();
  }

  if (b.role === 'origin' && rejectCount > 0 && !reducedMotion) {
    const rp = (timeSec * 1.1) % 1;
    ctx.strokeStyle = rgba(p.reject, (1 - rp) * 0.72);
    ctx.lineWidth = 1.4;
    ctx.beginPath();
    ctx.arc(x, y, 5 + rp * 18, 0, Math.PI * 2);
    ctx.stroke();
  }

  const coreR = b.role === 'origin' ? 4.1 : b.role === 'proxy' ? 4.3 : b.role === 'relay' ? 3.3 : 2.8;
  ctx.fillStyle = rgba(col, 0.24);
  ctx.beginPath();
  ctx.arc(x, y, coreR * 2.1, 0, Math.PI * 2);
  ctx.fill();

  ctx.fillStyle = rgba(col, 0.98);
  ctx.beginPath();
  ctx.arc(x, y, coreR, 0, Math.PI * 2);
  ctx.fill();

  ctx.fillStyle = rgba(p.canvasBg, 0.95);
  ctx.beginPath();
  ctx.arc(x, y, coreR * 0.38, 0, Math.PI * 2);
  ctx.fill();
}

export function makeArcHit(x: number, y: number, arc: RadarArc): HitEntry {
  return {
    x,
    y,
    r: 14,
    target: {
      kind: 'arc',
      id: arc.id,
      routeId: arc.routeId,
      x,
      y,
      title: arc.chainLabel,
      subtitle: arc.standby ? '连通基线探测路径' : arc.kind === 'direct' ? '直连路由' : '加密代理隧道',
      count: arc.count,
      downSpeed: arc.downSpeed,
      upSpeed: arc.upSpeed,
      hosts: arc.hosts,
      tone: arcTone(arc.kind),
    },
  };
}

export function makeBeaconHit(x: number, y: number, b: RadarBeacon): HitEntry {
  const isKey = b.role === 'origin' || b.role === 'proxy';
  return {
    x,
    y,
    r: isKey ? 16 : 12,
    target: {
      kind: 'beacon',
      id: b.id,
      x,
      y,
      title: b.role === 'origin' ? `本机 · ${b.label}` : b.label,
      subtitle: b.sublabel || (b.role === 'proxy' ? '代理出口节点' : '目标服务区域'),
      detail: b.ip,
      count: b.count,
      downSpeed: b.downSpeed,
      upSpeed: b.upSpeed,
      hosts: b.hosts,
      tone: b.role === 'proxy' ? 'brand' : b.role === 'relay' ? 'relay' : b.role === 'dest' ? 'info' : 'mute',
    },
  };
}

export function pickBestHit(
  hits: HitEntry[],
  pointer: { x: number; y: number } | null,
): HoverTarget | null {
  if (!pointer) return null;
  let best: HoverTarget | null = null;
  let bestDist = Infinity;
  for (const h of hits) {
    const d = Math.hypot(pointer.x - h.x, pointer.y - h.y);
    if (d <= h.r && d < bestDist) {
      bestDist = d;
      best = h.target;
    }
  }
  return best;
}
