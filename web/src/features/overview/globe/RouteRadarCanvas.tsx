import { useCallback, useEffect, useRef, useState } from 'react';
import { releaseGlobe3DBackdropCache } from '@/features/overview/globe/globeBackdrop3d';
import { subscribeFlagLoaded } from '@/features/overview/globe/globeFlagCache';
import { releaseGlobe2DCache, renderMap2D } from '@/features/overview/globe/globeRenderer2d';
import { renderGlobe3D } from '@/features/overview/globe/globeRenderer3d';
import { readGlobePalette, rgba, type GlobePalette } from '@/features/overview/globe/globeTheme';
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
  const sizeRef = useRef({ w: 860, h: 384, dpr: 1 });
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
    const syncPalette = () => {
      paletteRef.current = readGlobePalette();
      drawNowRef.current();
    };
    syncPalette();
    const obs = new MutationObserver(syncPalette);
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    const unsubFlag = subscribeFlagLoaded(() => drawNowRef.current());
    return () => {
      obs.disconnect();
      unsubFlag();
    };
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
    return () => {
      ro.disconnect();
      canvas.width = 0;
      canvas.height = 0;
      releaseGlobe2DCache();
      releaseGlobe3DBackdropCache();
    };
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
    let lastDraw = 0;
    const startTs = performance.now();

    const drawFrame = (now: number) => {
      lastDraw = now;
      const { w, h, dpr } = sizeRef.current;
      const palette = paletteRef.current ?? readGlobePalette();
      const cam = camRef.current;
      const curMode = modeRef.current;
      if (curMode === '3d') {
        stepCamera3D(cam, now, reduced, Boolean(pointerRef.current), Boolean(activeRouteRef.current));
      }

      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.fillStyle = rgba(palette.ocean, 1);
      ctx.fillRect(0, 0, w, h);

      const common = {
        ctx, width: w, height: h, dpr, timeSec: (now - startTs) / 1000, reducedMotion: reduced,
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

    const stopLoop = () => {
      if (rafId) { window.cancelAnimationFrame(rafId); rafId = 0; }
    };

    const tick = (now: number) => {
      rafId = 0;
      if (document.hidden || !inView) return;
      const cam = camRef.current;
      const isInteractive = cam.dragging || cam.targetYaw !== null || Boolean(pointerRef.current);
      const isIdle = !isInteractive && (modelRef.current.isStandby || modelRef.current.arcs.length === 0);
      const minStep = isIdle ? 40 : 15;
      if (lastDraw === 0 || now - lastDraw >= minStep) {
        drawFrame(now);
      }
      if (!reduced) rafId = window.requestAnimationFrame(tick);
    };

    const syncLoop = () => {
      if (document.hidden || !inView) { stopLoop(); return; }
      lastDraw = 0;
      if (reduced) { stopLoop(); drawFrame(performance.now()); }
      else if (!rafId) rafId = window.requestAnimationFrame(tick);
    };

    drawNowRef.current = () => {
      if (document.hidden || !inView) return;
      lastDraw = 0;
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
      className="relative w-full h-[320px] sm:h-[384px] lg:h-[420px] bg-map-ocean select-none overflow-hidden"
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
        aria-label={mode === '3d' ? '全球路由 3D 地球' : '全球路由 2D 地图'}
      />

      {hover ? (
        <RouteRadarTooltip
          hover={hover}
          canvasWidth={sizeRef.current.w}
          canvasHeight={sizeRef.current.h}
        />
      ) : null}
    </div>
  );
}
