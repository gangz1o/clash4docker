import { useCallback, useEffect, useRef, useState } from 'react';
import { releaseGlobe3DBackdropCache } from '@/features/overview/globe/globeBackdrop3d';
import { subscribeFlagLoaded } from '@/features/overview/globe/globeFlagCache';
import { releaseGlobe2DCache } from '@/features/overview/globe/globeRenderer2d';
import { readGlobePalette, type GlobePalette } from '@/features/overview/globe/globeTheme';
import { RouteRadarTooltip } from '@/features/overview/globe/RouteRadarTooltip';
import type { HoverTarget, RadarViewMode, RouteRadarModel } from '@/features/overview/globe/routeTypes';
import { useRadarCamera } from '@/features/overview/globe/useRadarCamera';
import { useRadarRenderLoop } from '@/features/overview/globe/useRadarRenderLoop';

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
  const touchTapPendingRef = useRef(false);
  const drawNowRef = useRef<() => void>(() => {});
  const triggerDraw = useCallback(() => drawNowRef.current(), []);

  const { camRef, draggingUI, flyTo, onPointerDown, onPointerMove, endDrag, onDoubleClick } =
    useRadarCamera(mode, model, pointerRef, touchTapPendingRef, triggerDraw);

  const lastHoverKeyRef = useRef('');
  const [hover, setHover] = useState<HoverTarget | null>(null);

  const handleHitChange = useCallback(
    (hit: HoverTarget | null) => {
      const nextKey = hit
        ? `${hit.kind}:${hit.id}:${Math.round(hit.x / 4)}:${Math.round(hit.y / 4)}`
        : '';
      if (nextKey !== lastHoverKeyRef.current) {
        lastHoverKeyRef.current = nextKey;
        setHover(hit);
        onHoverRouteId(hit?.routeId ?? null);
      }
    },
    [onHoverRouteId],
  );

  useEffect(() => {
    if (focusTarget) flyTo(focusTarget.lat, focusTarget.lon);
  }, [focusTarget, flyTo]);

  useEffect(() => {
    if (mode === '2d') releaseGlobe3DBackdropCache();
    else releaseGlobe2DCache();
  }, [mode]);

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
      // Release only multi-MB offscreen <canvas> GPU textures; keep lightweight geometry/flag caches
      // across tab switches so returning to Overview has zero main-thread stutter.
      ro.disconnect();
      canvas.width = 0;
      canvas.height = 0;
      releaseGlobe2DCache();
      releaseGlobe3DBackdropCache();
    };
  }, []);

  useRadarRenderLoop({
    canvasRef,
    wrapRef,
    sizeRef,
    paletteRef,
    modelRef,
    modeRef,
    activeRouteRef,
    pointerRef,
    touchTapPendingRef,
    camRef,
    drawNowRef,
    onHitChange: handleHitChange,
  });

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
        onPointerLeave={(e) => {
          if (e.pointerType === 'touch') return;
          pointerRef.current = null;
          endDrag(e);
          triggerDraw();
        }}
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
