import { getFlagImage } from '@/features/overview/globe/globeFlagCache';
import { rgba, type GlobePalette, type RGB } from '@/features/overview/globe/globeTheme';
import { shortPlaceName } from '@/features/overview/globe/placeFormat';
import type { RadarBeacon, RouteRadarModel } from '@/features/overview/globe/routeTypes';

export interface LabelRect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export interface FlagPillOptions {
  x: number;
  y: number;
  text: string;
  tag?: string;
  flagCode?: string;
  accent: RGB;
  palette: GlobePalette;
  placeRight: boolean;
  compact?: boolean;
  bounds: { w: number; h: number };
  placed: LabelRect[];
  force?: boolean;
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

function rectsOverlap(a: LabelRect, b: LabelRect, pad = 4): boolean {
  return !(
    a.x + a.w + pad <= b.x ||
    b.x + b.w + pad <= a.x ||
    a.y + a.h + pad <= b.y ||
    b.y + b.h + pad <= a.y
  );
}

export function drawFlagPill(ctx: CanvasRenderingContext2D, opts: FlagPillOptions): boolean {
  const { x, y, tag, flagCode, accent, palette: p, placeRight, compact, bounds, placed, force } = opts;
  const label = shortPlaceName(opts.text, flagCode);
  const flagImg = getFlagImage(flagCode);
  const h = compact ? 18 : 22;
  const flagW = compact ? 13 : 15;
  const flagH = compact ? 9.5 : 11;
  const padL = compact ? 4.5 : 5.5;
  const padR = compact ? 7 : 8;
  const gap = compact ? 4.5 : 5.5;

  ctx.textAlign = 'left';
  ctx.textBaseline = 'middle';
  let tagW = 0;
  if (tag) {
    ctx.font = '500 9.5px "Geist", "Inter", "PingFang SC", sans-serif';
    tagW = ctx.measureText(tag).width + 6;
  }
  ctx.font = compact
    ? '500 10px "Geist", "Inter", "PingFang SC", sans-serif'
    : '600 11px "Geist", "Inter", "PingFang SC", sans-serif';
  const textW = ctx.measureText(label).width;
  const iconW = flagImg ? flagW : 6;
  const w = Math.ceil(padL + iconW + gap + tagW + textW + padR);

  const tryPos = (right: boolean, dy: number): LabelRect => ({
    x: Math.max(12, Math.min(bounds.w - w - 12, right ? x + 10 : x - 10 - w)),
    y: Math.max(54, Math.min(bounds.h - h - 56, y + dy - h * 0.5)),
    w,
    h,
  });

  const candidates = [
    tryPos(placeRight, 0),
    tryPos(!placeRight, 0),
    tryPos(placeRight, -h - 4),
    tryPos(placeRight, h + 4),
  ];

  let chosen: LabelRect | null = null;
  for (const cand of candidates) {
    if (!placed.some((r) => rectsOverlap(cand, r))) {
      chosen = cand;
      break;
    }
  }
  if (!chosen) {
    if (!force) return false;
    chosen = candidates[0];
  }
  placed.push(chosen);

  const bx = chosen.x;
  const by = chosen.y;
  const cy = by + h * 0.5;

  ctx.fillStyle = rgba(p.canvasBg, compact ? (p.isDark ? 0.82 : 0.9) : p.isDark ? 0.91 : 0.96);
  ctx.strokeStyle = rgba(accent, compact ? (p.isDark ? 0.34 : 0.24) : p.isDark ? 0.52 : 0.38);
  ctx.lineWidth = 1;
  roundedRectPath(ctx, bx, by, w, h, 5);
  ctx.fill();
  ctx.stroke();

  let cursor = bx + padL;
  const canDrawFlag = Boolean(flagImg && flagImg.complete && flagImg.naturalWidth > 0);
  if (canDrawFlag && flagImg) {
    const fy = cy - flagH * 0.5;
    let drew = false;
    ctx.save();
    try {
      roundedRectPath(ctx, cursor, fy, flagW, flagH, 2);
      ctx.clip();
      ctx.drawImage(flagImg, cursor, fy, flagW, flagH);
      drew = true;
    } catch {
      drew = false;
    } finally {
      ctx.restore();
    }
    if (drew) {
      ctx.strokeStyle = rgba(p.ink, p.isDark ? 0.22 : 0.16);
      ctx.lineWidth = 0.75;
      roundedRectPath(ctx, cursor, fy, flagW, flagH, 2);
      ctx.stroke();
    } else {
      ctx.fillStyle = rgba(accent, 0.95);
      ctx.beginPath();
      ctx.arc(cursor + flagW * 0.5, cy, 2.4, 0, Math.PI * 2);
      ctx.fill();
    }
    cursor += flagW + gap;
  } else {
    ctx.fillStyle = rgba(accent, 0.95);
    ctx.beginPath();
    ctx.arc(cursor + 3, cy, 2.4, 0, Math.PI * 2);
    ctx.fill();
    cursor += 6 + gap;
  }

  if (tag) {
    ctx.font = '500 9.5px "Geist", "Inter", "PingFang SC", sans-serif';
    ctx.fillStyle = rgba(p.quiet, 0.92);
    ctx.fillText(tag, cursor, cy + 0.4);
    cursor += tagW - 2;
  }

  ctx.font = compact
    ? '500 10px "Geist", "Inter", "PingFang SC", sans-serif'
    : '600 11px "Geist", "Inter", "PingFang SC", sans-serif';
  ctx.fillStyle = rgba(p.ink, compact ? 0.88 : 0.96);
  ctx.fillText(label, cursor, cy + 0.5);
  return true;
}

export function drawSecondaryFlagPills(
  ctx: CanvasRenderingContext2D,
  items: { x: number; y: number; b: RadarBeacon }[],
  model: RouteRadarModel,
  midX: number,
  bounds: { w: number; h: number },
  placed: LabelRect[],
  palette: GlobePalette,
  accentFor: (role: RadarBeacon['role']) => RGB,
  maxCount = 3,
) {
  const shown = new Set<string>([
    shortPlaceName(model.origin.label, model.origin.code),
    ...(model.primaryProxy ? [shortPlaceName(model.primaryProxy.label, model.primaryProxy.code)] : []),
  ]);
  let drawn = 0;
  for (const item of items) {
    if (drawn >= maxCount) break;
    const key = shortPlaceName(item.b.label, item.b.code);
    if (!key || shown.has(key)) continue;
    const ok = drawFlagPill(ctx, {
      x: item.x,
      y: item.y,
      text: item.b.label,
      flagCode: item.b.code,
      accent: accentFor(item.b.role),
      palette,
      placeRight: item.x >= midX,
      compact: true,
      bounds,
      placed,
    });
    if (ok) {
      shown.add(key);
      drawn += 1;
    }
  }
}
