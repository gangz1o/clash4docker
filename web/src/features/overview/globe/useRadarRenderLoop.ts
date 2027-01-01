import { useEffect, type MutableRefObject, type RefObject } from 'react';
import { ArcMotionTracker } from '@/features/overview/globe/arcMotionState';
import { renderMap2D } from '@/features/overview/globe/globeRenderer2d';
import { renderGlobe3D } from '@/features/overview/globe/globeRenderer3d';
import { readGlobePalette, rgba, type GlobePalette } from '@/features/overview/globe/globeTheme';
import type { HoverTarget, RadarViewMode, RouteRadarModel } from '@/features/overview/globe/routeTypes';
import { isCameraMoving, stepCamera3D, type CameraState } from '@/features/overview/globe/useRadarCamera';
import { isAndroidApp } from '@/lib/androidBridge';
import { isAppVisible, subscribeAppVisibility } from '@/lib/appVisibility';

export interface RadarRenderLoopParams {
  canvasRef: RefObject<HTMLCanvasElement | null>;
  wrapRef: RefObject<HTMLDivElement | null>;
  sizeRef: MutableRefObject<{ w: number; h: number; dpr: number }>;
  paletteRef: MutableRefObject<GlobePalette | null>;
  modelRef: MutableRefObject<RouteRadarModel>;
  modeRef: MutableRefObject<RadarViewMode>;
  activeRouteRef: MutableRefObject<string | null>;
  pointerRef: MutableRefObject<{ x: number; y: number } | null>;
  touchTapPendingRef: MutableRefObject<boolean>;
  camRef: MutableRefObject<CameraState>;
  drawNowRef: MutableRefObject<() => void>;
  onHitChange: (hit: HoverTarget | null) => void;
}

export function useRadarRenderLoop({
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
  onHitChange,
}: RadarRenderLoopParams): void {
  useEffect(() => {
    const canvas = canvasRef.current;
    const wrap = wrapRef.current;
    if (!canvas || !wrap) return;
    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const mql = window.matchMedia('(prefers-reduced-motion: reduce)');
    const android = isAndroidApp();
    const arcMotion = new ArcMotionTracker();
    let reduced = mql.matches;
    let inView = true;
    let visible = isAppVisible();
    let hasFocus = typeof document.hasFocus === 'function' ? document.hasFocus() : true;
    let rafId = 0;
    let lastDrawTs = 0;
    const startTs = performance.now();

    const hasPassiveAnimation = (): boolean => {
      if (reduced || !inView || !visible) return false;
      const cur = modelRef.current;
      if (cur.arcs.length === 0) return false;
      if (android && cur.isStandby) return false;
      return true;
    };

    const stopLoop = () => {
      if (rafId) {
        window.cancelAnimationFrame(rafId);
        rafId = 0;
      }
      lastDrawTs = 0;
    };

    const drawFrame = (now: number) => {
      const dtSec = lastDrawTs > 0 ? Math.min(0.05, Math.max(0, (now - lastDrawTs) / 1000)) : 1 / 60;
      lastDrawTs = now;
      const { w, h, dpr } = sizeRef.current;
      const palette = paletteRef.current ?? readGlobePalette();
      const cam = camRef.current;
      const curMode = modeRef.current;
      const curModel = modelRef.current;
      const timeSec = (now - startTs) / 1000;
      const allowAutoSpin = !android && w >= 640 && hasFocus && !curModel.isStandby && hasPassiveAnimation();

      if (curMode === '3d') {
        stepCamera3D(
          cam,
          dtSec,
          now,
          reduced,
          Boolean(pointerRef.current),
          Boolean(activeRouteRef.current),
          allowAutoSpin,
        );
      }

      const arcPhases = arcMotion.step(curModel.arcs, reduced ? 0 : dtSec, timeSec);

      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.fillStyle = rgba(palette.ocean, 1);
      ctx.fillRect(0, 0, w, h);

      const common = {
        ctx,
        width: w,
        height: h,
        dpr,
        timeSec,
        reducedMotion: reduced,
        palette,
        model: curModel,
        arcPhases,
        activeRouteId: activeRouteRef.current,
        pointer: cam.dragging ? null : pointerRef.current,
      };
      const hit =
        curMode === '3d'
          ? renderGlobe3D({ ...common, yaw: cam.yaw, pitch: cam.pitch })
          : renderMap2D(common);

      if (touchTapPendingRef.current) {
        touchTapPendingRef.current = false;
        if (!hit) pointerRef.current = null;
      }
      onHitChange(hit);
    };

    // Pure VSync rAF loop (zero setTimeout double-wait judder):
    // 2D desktop/web runs at full VSync; 3D desktop caps at 60 FPS; Android caps at 30 FPS.
    const tick = (now: number) => {
      rafId = 0;
      if (!inView || !visible) return;
      const camMoving = isCameraMoving(camRef.current);
      const minStepMs = camMoving ? 0 : android ? 31 : modeRef.current === '3d' ? 15 : 0;
      if (lastDrawTs === 0 || minStepMs === 0 || now - lastDrawTs >= minStepMs) {
        drawFrame(now);
      }
      if (camMoving || hasPassiveAnimation()) {
        rafId = window.requestAnimationFrame(tick);
      } else {
        lastDrawTs = 0;
      }
    };

    const scheduleImmediate = () => {
      if (!inView || !visible) {
        stopLoop();
        return;
      }
      if (!rafId) rafId = window.requestAnimationFrame(tick);
    };

    const syncState = () => {
      if (!inView || !visible) {
        stopLoop();
        return;
      }
      if (isCameraMoving(camRef.current) || hasPassiveAnimation()) {
        scheduleImmediate();
      } else {
        stopLoop();
      }
    };

    drawNowRef.current = scheduleImmediate;

    const io = new IntersectionObserver(
      (entries) => {
        inView = entries.some((e) => e.isIntersecting);
        if (inView) scheduleImmediate();
        else stopLoop();
      },
      { threshold: 0.01 },
    );
    io.observe(wrap);

    const onMotion = (e: MediaQueryListEvent) => {
      reduced = e.matches;
      scheduleImmediate();
    };
    const onFocus = () => {
      hasFocus = true;
      syncState();
    };
    const onBlur = () => {
      hasFocus = false;
      syncState();
    };
    const unsubVis = subscribeAppVisibility((nextVis) => {
      visible = nextVis;
      if (visible) scheduleImmediate();
      else stopLoop();
    });

    mql.addEventListener('change', onMotion);
    window.addEventListener('focus', onFocus);
    window.addEventListener('blur', onBlur);
    scheduleImmediate();

    return () => {
      stopLoop();
      arcMotion.reset();
      io.disconnect();
      unsubVis();
      mql.removeEventListener('change', onMotion);
      window.removeEventListener('focus', onFocus);
      window.removeEventListener('blur', onBlur);
      drawNowRef.current = () => {};
    };
  }, [
    activeRouteRef,
    camRef,
    canvasRef,
    drawNowRef,
    modeRef,
    modelRef,
    onHitChange,
    paletteRef,
    pointerRef,
    sizeRef,
    touchTapPendingRef,
    wrapRef,
  ]);
}
