import { useCallback, useRef, useState } from 'react';
import { normalizeYaw, shortestAngleDelta } from '@/features/overview/globe/globeProjection';
import type { RadarViewMode, RouteRadarModel } from '@/features/overview/globe/routeTypes';

const DEG = Math.PI / 180;
const TAP_SLOP_PX = 8;
const clampPitch = (p: number) => Math.max(-1.02, Math.min(1.02, p));

export function defaultCameraFor(model: RouteRadarModel): { yaw: number; pitch: number } {
  const o = model.origin;
  const p = model.primaryProxy;
  const lon = p ? (o.lon + p.lon) * 0.5 : o.lon;
  const lat = p ? (o.lat + p.lat) * 0.5 : o.lat;
  return { yaw: normalizeYaw(lon * DEG), pitch: clampPitch((lat + 6) * DEG) };
}

export interface CameraState {
  yaw: number;
  pitch: number;
  vy: number;
  vp: number;
  targetYaw: number | null;
  targetPitch: number | null;
  dragging: boolean;
  touchPending: boolean;
  touchMoved: boolean;
  touchStartX: number;
  touchStartY: number;
  lastX: number;
  lastY: number;
  idleUntil: number;
}

export function isCameraMoving(cam: CameraState): boolean {
  return (
    cam.dragging ||
    cam.targetYaw !== null ||
    Math.abs(cam.vy) > 0.0001 ||
    Math.abs(cam.vp) > 0.0001
  );
}

export function stepCamera3D(
  cam: CameraState,
  dtSec: number,
  now: number,
  reduced: boolean,
  hasPointer: boolean,
  hasActiveRoute: boolean,
  allowAutoSpin = true,
) {
  const scale = Math.min(Math.max(dtSec, 0.001), 0.05) * 60;

  if (cam.targetYaw !== null && cam.targetPitch !== null) {
    const dy = shortestAngleDelta(cam.yaw, cam.targetYaw);
    const dp = cam.targetPitch - cam.pitch;
    const factor = reduced ? 1 : 1 - Math.pow(1 - 0.11, scale);
    cam.yaw = normalizeYaw(cam.yaw + dy * factor);
    cam.pitch = clampPitch(cam.pitch + dp * factor);
    if (Math.abs(dy) < 0.002 && Math.abs(dp) < 0.002) {
      cam.targetYaw = null;
      cam.targetPitch = null;
    }
    return;
  }
  if (cam.dragging) return;
  cam.yaw = normalizeYaw(cam.yaw + cam.vy * scale);
  cam.pitch = clampPitch(cam.pitch + cam.vp * scale);
  cam.vy *= Math.pow(0.92, scale);
  cam.vp *= Math.pow(0.9, scale);
  if (Math.abs(cam.vy) < 0.0001) cam.vy = 0;
  if (Math.abs(cam.vp) < 0.0001) cam.vp = 0;
  if (allowAutoSpin && !reduced && now > cam.idleUntil && !hasPointer && !hasActiveRoute) {
    cam.yaw = normalizeYaw(cam.yaw + 0.0017 * scale);
  }
}

export function useRadarCamera(
  mode: RadarViewMode,
  model: RouteRadarModel,
  pointerRef: React.MutableRefObject<{ x: number; y: number } | null>,
  touchTapPendingRef: React.MutableRefObject<boolean>,
  triggerDraw: () => void,
) {
  const initCam = defaultCameraFor(model);
  const camRef = useRef<CameraState>({
    yaw: initCam.yaw, pitch: initCam.pitch, vy: 0, vp: 0,
    targetYaw: null, targetPitch: null,
    dragging: false, touchPending: false, touchMoved: false,
    touchStartX: 0, touchStartY: 0,
    lastX: 0, lastY: 0, idleUntil: 0,
  });
  const [draggingUI, setDraggingUI] = useState(false);

  const flyTo = useCallback(
    (lat: number, lon: number) => {
      const cam = camRef.current;
      cam.targetYaw = normalizeYaw(lon * DEG);
      cam.targetPitch = clampPitch(lat * DEG);
      cam.vy = 0;
      cam.vp = 0;
      cam.idleUntil = performance.now() + 5000;
      triggerDraw();
    },
    [triggerDraw],
  );

  const onPointerDown = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const cam = camRef.current;
    if (e.pointerType === 'touch') {
      cam.touchStartX = e.clientX;
      cam.touchStartY = e.clientY;
      cam.touchMoved = false;
      if (mode === '3d') {
        cam.targetYaw = null;
        cam.targetPitch = null;
        cam.vy = 0;
        cam.vp = 0;
        cam.lastX = e.clientX;
        cam.lastY = e.clientY;
        cam.touchPending = true;
      }
      return;
    }
    if (mode !== '3d') return;
    cam.targetYaw = null;
    cam.targetPitch = null;
    cam.vy = 0;
    cam.vp = 0;
    cam.lastX = e.clientX;
    cam.lastY = e.clientY;
    try {
      e.currentTarget.setPointerCapture(e.pointerId);
    } catch {
      // ignore synthetic or detached pointer capture errors
    }
    cam.dragging = true;
    setDraggingUI(true);
  };

  const onPointerMove = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const cam = camRef.current;
    if (e.pointerType === 'touch') {
      const adx = Math.abs(e.clientX - cam.touchStartX);
      const ady = Math.abs(e.clientY - cam.touchStartY);
      if (Math.hypot(adx, ady) >= TAP_SLOP_PX) cam.touchMoved = true;
      if (mode !== '3d') return;
      if (cam.touchPending) {
        if (ady > TAP_SLOP_PX && ady >= adx) { cam.touchPending = false; return; }
        if (adx > TAP_SLOP_PX && adx > ady * 1.2) {
          cam.touchPending = false;
          cam.dragging = true;
          pointerRef.current = null;
          setDraggingUI(true);
        } else {
          return;
        }
      }
      if (!cam.dragging) return;
      const dx = e.clientX - cam.lastX;
      cam.lastX = e.clientX;
      cam.lastY = e.clientY;
      const stepYaw = -dx * 0.0068;
      cam.yaw = normalizeYaw(cam.yaw + stepYaw);
      cam.vy = stepYaw * 0.45;
      cam.vp = 0;
      cam.idleUntil = performance.now() + 4500;
      triggerDraw();
      return;
    }

    const rect = e.currentTarget.getBoundingClientRect();
    pointerRef.current = { x: e.clientX - rect.left, y: e.clientY - rect.top };
    if (mode !== '3d' || !cam.dragging) { triggerDraw(); return; }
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
    triggerDraw();
  };

  const endDrag = (e?: React.PointerEvent<HTMLCanvasElement>) => {
    const cam = camRef.current;
    const wasDragging = cam.dragging;
    cam.touchPending = false;
    if (wasDragging) {
      cam.dragging = false;
      setDraggingUI(false);
    }

    if (e?.pointerType === 'touch') {
      const dist = Math.hypot(e.clientX - cam.touchStartX, e.clientY - cam.touchStartY);
      const isTap = e.type === 'pointerup' && !wasDragging && !cam.touchMoved && dist < TAP_SLOP_PX;
      if (isTap) {
        const rect = e.currentTarget.getBoundingClientRect();
        pointerRef.current = { x: e.clientX - rect.left, y: e.clientY - rect.top };
        touchTapPendingRef.current = true;
      } else {
        pointerRef.current = null;
        touchTapPendingRef.current = false;
      }
      triggerDraw();
      return;
    }

    if (wasDragging) triggerDraw();
  };

  const onDoubleClick = () => {
    if (mode !== '3d') return;
    const def = defaultCameraFor(model);
    camRef.current.targetYaw = def.yaw;
    camRef.current.targetPitch = def.pitch;
    camRef.current.idleUntil = performance.now() + 3500;
    triggerDraw();
  };

  return { camRef, draggingUI, flyTo, onPointerDown, onPointerMove, endDrag, onDoubleClick };
}
