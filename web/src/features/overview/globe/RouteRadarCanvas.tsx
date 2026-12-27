import { useCallback, useEffect, useRef, useState } from 'react';
import { subscribeFlagLoaded } from '@/features/overview/globe/globeFlagCache';
import { renderMap2D } from '@/features/overview/globe/globeRenderer2d';
import { renderGlobe3D } from '@/features/overview/globe/globeRenderer3d';
import { readGlobePalette, type GlobePalette } from '@/features/overview/globe/globeTheme';
import { RouteRadarTooltip } from '@/features/overview/globe/RouteRadarTooltip';
import type { HoverTarget, RadarViewMode, RouteRadarModel } from '@/features/overview/globe/routeTypes';
import { stepCamera3D, useRadarCamera } from '@/features/overview/globe/useRadarCamera';

interface RouteRadarCanvasProps {
  mode: RadarViewMode;
  model: RouteRadarModel;
  activeRouteId: string | null;
  focusTarget: { lat: number; lon: number; seq: number } | null;
  onHoverRouteId: (routeId: string | null) => void;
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
  const pointerRef = useRef<{ x: number; y: number } | null>(null);
  const drawNowRef = useRef<() => void>(() => {});
  const triggerDraw = useCallback(() => drawNowRef.current(), []);

  const { camRef, draggingUI, flyTo, onPointerDown, onPointerMove, endDrag, onDoubleClick } =
    useRadarCamera(mode, model, pointerRef, triggerDraw);

  const lastHoverKeyRef = useRef('');
  const [hover, setHover] = useState<HoverTarget | null>(null);

  useEffect(() => {
    if (focusTarget) flyTo(focusTarget.lat, focusTarget.lon);
  }, [focusTarget, flyTo]);

  useEffect(() => {
    drawNowRef.current();
  }, [model, mode, activeRouteId]);

  useEffect(() => {
    const syncPalette = () => { paletteRef.current = readGlobePalette(); drawNowRef.current(); };
    syncPalette();
    const obs = new MutationObserver(syncPalette);
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    const unsubFlag = subscribeFlagLoaded(() => drawNowRef.current());
    return () => { obs.disconnect(); unsubFlag(); };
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
      drawNowRef.current();
    };
    resize();
    const ro = new ResizeObserver(resize);
    ro.observe(wrap);
    return () => ro.disconnect();
  }, []);

  // Smart rAF loop: stops completely when tab hidden, scrolled out of view, or reducedMotion is active.
  useEffect(() => {
    const canvas = canvasRef.current;
    const wrap = wrapRef.current;
    if (!canvas || !wrap) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const mql = window.matchMedia('(prefers-reduced-motion: reduce)');
    let reduced = mql.matches;
    let inView = true;
    let rafId = 0;
    const startTs = performance.now();

    const drawFrame = (now: number) => {
      const { w, h, dpr } = sizeRef.current;
      const palette = paletteRef.current ?? readGlobePalette();
      const cam = camRef.current;
      const curMode = modeRef.current;
      if (curMode === '3d') {
        stepCamera3D(cam, now, reduced, Boolean(pointerRef.current), Boolean(activeRouteRef.current));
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
          : renderMap2D({ ...common, dpr });

      const nextKey = hit ? `${hit.kind}:${hit.id}:${Math.round(hit.x / 4)}:${Math.round(hit.y / 4)}` : '';
      if (nextKey !== lastHoverKeyRef.current) {
        lastHoverKeyRef.current = nextKey;
        setHover(hit);
        onHoverRouteId(hit?.routeId ?? null);
      }
    };

    const stopLoop = () => {
      if (rafId) { window.cancelAnimationFrame(rafId); rafId = 0; }
    };

    const tick = (now: number) => {
      rafId = 0;
      if (document.hidden || !inView) return;
      drawFrame(now);
      if (!reduced) rafId = window.requestAnimationFrame(tick);
    };

    const syncLoop = () => {
      if (document.hidden || !inView) { stopLoop(); return; }
      if (reduced) { stopLoop(); drawFrame(performance.now()); }
      else if (!rafId) rafId = window.requestAnimationFrame(tick);
    };

    drawNowRef.current = () => {
      if (document.hidden || !inView) return;
      if (reduced) drawFrame(performance.now());
      else if (!rafId) rafId = window.requestAnimationFrame(tick);
    };

    const io = new IntersectionObserver(
      (entries) => { inView = entries.some((e) => e.isIntersecting); syncLoop(); },
      { threshold: 0.01 },
    );
    io.observe(wrap);

    const onMotion = (e: MediaQueryListEvent) => { reduced = e.matches; syncLoop(); };
    mql.addEventListener('change', onMotion);
    document.addEventListener('visibilitychange', syncLoop);
    syncLoop();

    return () => {
      stopLoop();
      io.disconnect();
      mql.removeEventListener('change', onMotion);
      document.removeEventListener('visibilitychange', syncLoop);
      drawNowRef.current = () => {};
    };
  }, [camRef, onHoverRouteId]);

  return (
    <div
      ref={wrapRef}
      className="relative w-full h-[270px] sm:h-[330px] lg:h-[352px] radar-stage-bg select-none overflow-hidden"
    >
      <canvas
        ref={canvasRef}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={endDrag}
        onPointerCancel={endDrag}
        onPointerLeave={() => { pointerRef.current = null; endDrag(); triggerDraw(); }}
        onDoubleClick={onDoubleClick}
        className={`w-full h-full block touch-pan-y ${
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
