import { useCallback, useEffect, useRef, useState } from 'react';
import { normalizeYaw, shortestAngleDelta } from '@/features/overview/globe/globeProjection';
import { renderMap2D } from '@/features/overview/globe/globeRenderer2d';
import { renderGlobe3D } from '@/features/overview/globe/globeRenderer3d';
import { readGlobePalette, type GlobePalette } from '@/features/overview/globe/globeTheme';
import { RouteRadarTooltip } from '@/features/overview/globe/RouteRadarTooltip';
import type { HoverTarget, RadarViewMode, RouteRadarModel } from '@/features/overview/globe/routeTypes';

interface RouteRadarCanvasProps {
  mode: RadarViewMode;
  model: RouteRadarModel;
  activeRouteId: string | null;
  focusTarget: { lat: number; lon: number; seq: number } | null;
  onHoverRouteId: (routeId: string | null) => void;
}

const DEG = Math.PI / 180;
const clampPitch = (p: number) => Math.max(-1.02, Math.min(1.02, p));

function defaultCameraFor(model: RouteRadarModel): { yaw: number; pitch: number } {
  const o = model.origin;
  const p = model.primaryProxy;
  const lon = p ? (o.lon + p.lon) * 0.5 : o.lon;
  const lat = p ? (o.lat + p.lat) * 0.5 : o.lat;
  return { yaw: normalizeYaw(lon * DEG), pitch: clampPitch((lat + 6) * DEG) };
}

export function RouteRadarCanvas({
  mode,
  model,
  activeRouteId,
  focusTarget,
  onHoverRouteId,
}: RouteRadarCanvasProps) {
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const sizeRef = useRef({ w: 640, h: 330, dpr: 1 });
  const paletteRef = useRef<GlobePalette | null>(null);
  const modelRef = useRef(model);
  modelRef.current = model;
  const modeRef = useRef(mode);
  modeRef.current = mode;
  const activeRouteRef = useRef(activeRouteId);
  activeRouteRef.current = activeRouteId;

  const initCam = defaultCameraFor(model);
  const camRef = useRef({
    yaw: initCam.yaw, pitch: initCam.pitch, vy: 0, vp: 0,
    targetYaw: null as number | null, targetPitch: null as number | null,
    dragging: false, lastX: 0, lastY: 0, idleUntil: 0,
  });

  const pointerRef = useRef<{ x: number; y: number } | null>(null);
  const lastHoverKeyRef = useRef('');
  const [hover, setHover] = useState<HoverTarget | null>(null);
  const [draggingUI, setDraggingUI] = useState(false);

  const flyTo = useCallback((lat: number, lon: number) => {
    camRef.current.targetYaw = normalizeYaw(lon * DEG);
    camRef.current.targetPitch = clampPitch(lat * DEG);
    camRef.current.vy = 0;
    camRef.current.vp = 0;
    camRef.current.idleUntil = performance.now() + 5000;
  }, []);

  useEffect(() => {
    if (focusTarget) flyTo(focusTarget.lat, focusTarget.lon);
  }, [focusTarget, flyTo]);

  useEffect(() => {
    const syncPalette = () => { paletteRef.current = readGlobePalette(); };
    syncPalette();
    const obs = new MutationObserver(syncPalette);
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    return () => obs.disconnect();
  }, []);

  useEffect(() => {
    const wrap = wrapRef.current;
    const canvas = canvasRef.current;
    if (!wrap || !canvas) return;
    const resize = () => {
      const rect = wrap.getBoundingClientRect();
      const w = Math.max(240, Math.floor(rect.width));
      const h = Math.max(220, Math.floor(rect.height));
      const dpr = Math.min(2, window.devicePixelRatio || 1);
      sizeRef.current = { w, h, dpr };
      canvas.width = Math.floor(w * dpr);
      canvas.height = Math.floor(h * dpr);
    };
    resize();
    const ro = new ResizeObserver(resize);
    ro.observe(wrap);
    return () => ro.disconnect();
  }, []);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const mql = window.matchMedia('(prefers-reduced-motion: reduce)');
    let reduced = mql.matches;
    const onMotion = (e: MediaQueryListEvent) => { reduced = e.matches; };
    mql.addEventListener('change', onMotion);

    let rafId = 0;
    const startTs = performance.now();

    const frame = (now: number) => {
      rafId = window.requestAnimationFrame(frame);
      if (document.hidden) return;
      const { w, h, dpr } = sizeRef.current;
      const palette = paletteRef.current ?? readGlobePalette();
      const cam = camRef.current;
      const curMode = modeRef.current;

      if (curMode === '3d') {
        if (cam.targetYaw !== null && cam.targetPitch !== null) {
          const dy = shortestAngleDelta(cam.yaw, cam.targetYaw);
          const dp = cam.targetPitch - cam.pitch;
          cam.yaw = normalizeYaw(cam.yaw + dy * 0.11);
          cam.pitch = clampPitch(cam.pitch + dp * 0.11);
          if (Math.abs(dy) < 0.002 && Math.abs(dp) < 0.002) {
            cam.targetYaw = null;
            cam.targetPitch = null;
          }
        } else if (!cam.dragging) {
          cam.yaw = normalizeYaw(cam.yaw + cam.vy);
          cam.pitch = clampPitch(cam.pitch + cam.vp);
          cam.vy *= 0.92;
          cam.vp *= 0.9;
          if (!reduced && now > cam.idleUntil && !pointerRef.current && !activeRouteRef.current) {
            cam.yaw = normalizeYaw(cam.yaw + 0.0017);
          }
        }
      }

      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);

      const common = {
        ctx, width: w, height: h, timeSec: (now - startTs) / 1000, reducedMotion: reduced,
        palette, model: modelRef.current, activeRouteId: activeRouteRef.current,
        pointer: cam.dragging ? null : pointerRef.current,
      };
      const hit =
        curMode === '3d'
          ? renderGlobe3D({ ...common, yaw: cam.yaw, pitch: cam.pitch })
          : renderMap2D(common);

      const nextKey = hit ? `${hit.kind}:${hit.id}:${Math.round(hit.x / 4)}:${Math.round(hit.y / 4)}` : '';
      if (nextKey !== lastHoverKeyRef.current) {
        lastHoverKeyRef.current = nextKey;
        setHover(hit);
        onHoverRouteId(hit?.routeId ?? null);
      }
    };

    rafId = window.requestAnimationFrame(frame);
    return () => {
      window.cancelAnimationFrame(rafId);
      mql.removeEventListener('change', onMotion);
    };
  }, [onHoverRouteId]);

  const handlePointerDown = (e: React.PointerEvent<HTMLCanvasElement>) => {
    if (mode !== '3d') return;
    e.currentTarget.setPointerCapture(e.pointerId);
    const cam = camRef.current;
    cam.dragging = true;
    cam.targetYaw = null;
    cam.targetPitch = null;
    cam.vy = 0;
    cam.vp = 0;
    cam.lastX = e.clientX;
    cam.lastY = e.clientY;
    setDraggingUI(true);
  };

  const handlePointerMove = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    pointerRef.current = { x: e.clientX - rect.left, y: e.clientY - rect.top };
    const cam = camRef.current;
    if (!cam.dragging || mode !== '3d') return;
    const dx = e.clientX - cam.lastX;
    const dy = e.clientY - cam.lastY;
    cam.lastX = e.clientX;
    cam.lastY = e.clientY;
    const stepYaw = -dx * 0.0068;
    const stepPitch = dy * 0.0056;
    cam.yaw = normalizeYaw(cam.yaw + stepYaw);
    cam.pitch = clampPitch(cam.pitch + stepPitch);
    cam.vy = stepYaw * 0.45;
    cam.vp = stepPitch * 0.35;
    cam.idleUntil = performance.now() + 4500;
  };

  const endDrag = () => {
    if (!camRef.current.dragging) return;
    camRef.current.dragging = false;
    setDraggingUI(false);
  };

  const handleDoubleClick = () => {
    if (mode !== '3d') return;
    const def = defaultCameraFor(model);
    camRef.current.targetYaw = def.yaw;
    camRef.current.targetPitch = def.pitch;
    camRef.current.idleUntil = performance.now() + 3500;
  };

  return (
    <div
      ref={wrapRef}
      className="relative w-full h-[270px] sm:h-[330px] lg:h-[352px] radar-stage-bg select-none overflow-hidden"
    >
      <canvas
        ref={canvasRef}
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={endDrag}
        onPointerCancel={endDrag}
        onPointerLeave={() => { pointerRef.current = null; endDrag(); }}
        onDoubleClick={handleDoubleClick}
        className={`w-full h-full block touch-none ${
          mode === '3d' ? (draggingUI ? 'cursor-grabbing' : 'cursor-grab') : 'cursor-default'
        }`}
        aria-label={mode === '3d' ? '全球实时路由 3D 像素地球' : '全球实时路由 2D 点阵地图'}
      />

      {hover ? (
        <RouteRadarTooltip
          hover={hover}
          canvasWidth={sizeRef.current.w}
          canvasHeight={sizeRef.current.h}
        />
      ) : null}

      <div className="pointer-events-none absolute bottom-2.5 left-3 flex items-center gap-2 text-2xs text-quiet">
        <span className="px-2 py-0.5 rounded-pill bg-card/85 border border-line">
          {mode === '3d' ? '拖拽旋转 · 双击归位' : '太平洋居中视角 · 悬停检视链路'}
        </span>
      </div>
    </div>
  );
}
