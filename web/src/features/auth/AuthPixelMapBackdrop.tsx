import { useEffect, useRef } from 'react';
import { useTheme } from '@/context/ThemeContext';
import { readMapPalette } from '@/features/auth/pixelMapData';
import {
  renderDynamicPixelFrame,
  renderStaticPixelMap,
  type PixelMapScene,
} from '@/features/auth/pixelMapRender';

const TARGET_FRAME_MS = 33; // ~30fps: sharp pixel motion with minimal CPU/GPU wakeups
const MAX_DPR = 1.5;

export function AuthPixelMapBackdrop() {
  const { theme } = useTheme();
  const canvasRef = useRef<HTMLCanvasElement | null>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const ctx = canvas.getContext('2d', { alpha: true });
    if (!ctx) return;

    const staticCanvas = document.createElement('canvas');
    const sctx = staticCanvas.getContext('2d', { alpha: true });
    if (!sctx) return;

    const motionQuery = window.matchMedia?.('(prefers-reduced-motion: reduce)') ?? null;
    let reducedMotion = motionQuery?.matches ?? false;
    let palette = readMapPalette();
    let dpr = 1;
    let scene: PixelMapScene | null = null;
    let rafId = 0;
    let lastDraw = 0;
    let disposed = false;

    const rebuild = () => {
      palette = readMapPalette();
      const vw = window.innerWidth;
      const vh = window.innerHeight;
      dpr = Math.min(window.devicePixelRatio || 1, MAX_DPR);

      canvas.width = Math.max(1, Math.round(vw * dpr));
      canvas.height = Math.max(1, Math.round(vh * dpr));
      staticCanvas.width = canvas.width;
      staticCanvas.height = canvas.height;
      scene = renderStaticPixelMap(sctx, vw, vh, dpr, palette);
    };

    const stopLoop = () => {
      if (rafId !== 0) {
        window.cancelAnimationFrame(rafId);
        rafId = 0;
      }
    };

    const tick = (now: number) => {
      rafId = 0;
      if (disposed || reducedMotion || document.visibilityState === 'hidden' || !scene) return;
      const delta = now - lastDraw;
      if (lastDraw === 0 || delta >= TARGET_FRAME_MS) {
        const dtSec = lastDraw === 0 ? 0.033 : Math.min(0.1, delta * 0.001);
        lastDraw = now;
        renderDynamicPixelFrame(ctx, canvas, staticCanvas, dpr, palette, scene, now, dtSec);
      }
      rafId = window.requestAnimationFrame(tick);
    };

    const startLoop = () => {
      if (disposed || reducedMotion || document.visibilityState === 'hidden' || rafId !== 0) return;
      lastDraw = 0;
      rafId = window.requestAnimationFrame(tick);
    };

    const onVisibility = () => {
      if (document.visibilityState === 'hidden') stopLoop();
      else startLoop();
    };

    const onMotionChange = (e: MediaQueryListEvent) => {
      reducedMotion = e.matches;
      if (reducedMotion) stopLoop();
      else startLoop();
    };

    rebuild();
    if (scene) {
      renderDynamicPixelFrame(ctx, canvas, staticCanvas, dpr, palette, scene, performance.now(), 0);
    }
    startLoop();

    let resizeTimer = 0;
    const onResize = () => {
      window.clearTimeout(resizeTimer);
      resizeTimer = window.setTimeout(() => {
        if (disposed) return;
        rebuild();
        if (scene) {
          renderDynamicPixelFrame(ctx, canvas, staticCanvas, dpr, palette, scene, performance.now(), 0);
        }
      }, 120);
    };
    window.addEventListener('resize', onResize, { passive: true });
    document.addEventListener('visibilitychange', onVisibility);
    motionQuery?.addEventListener('change', onMotionChange);

    return () => {
      disposed = true;
      stopLoop();
      window.clearTimeout(resizeTimer);
      window.removeEventListener('resize', onResize);
      document.removeEventListener('visibilitychange', onVisibility);
      motionQuery?.removeEventListener('change', onMotionChange);
      staticCanvas.width = 0;
      staticCanvas.height = 0;
      canvas.width = 0;
      canvas.height = 0;
    };
  }, [theme]);

  return (
    <div className="fixed inset-0 pointer-events-none select-none overflow-hidden" aria-hidden="true">
      <canvas ref={canvasRef} className="block w-full h-full" />
      <div className="auth-map-veil" />
    </div>
  );
}
