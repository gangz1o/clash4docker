import { useCallback, useRef, useState } from 'react';
import { normalizeYaw, shortestAngleDelta } from '@/features/overview/globe/globeProjection';
import type { RadarViewMode, RouteRadarModel } from '@/features/overview/globe/routeTypes';

const DEG = Math.PI / 180;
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
  touchStartX: number;
  touchStartY: number;
  lastX: number;
  lastY: number;
  idleUntil: number;
}

export function stepCamera3D(
  cam: CameraState,
  now: number,
  reduced: boolean,
  hasPointer: boolean,
  hasActiveRoute: boolean,
) {
  if (cam.targetYaw !== null && cam.targetPitch !== null) {
    const dy = shortestAngleDelta(cam.yaw, cam.targetYaw);
    const dp = cam.targetPitch - cam.pitch;
    cam.yaw = normalizeYaw(cam.yaw + dy * (reduced ? 1 : 0.11));
    cam.pitch = clampPitch(cam.pitch + dp * (reduced ? 1 : 0.11));
    if (Math.abs(dy) < 0.002 && Math.abs(dp) < 0.002) {
      cam.targetYaw = null;
      cam.targetPitch = null;
    }
    return;
  }
  if (cam.dragging) return;
  cam.yaw = normalizeYaw(cam.yaw + cam.vy);
  cam.pitch = clampPitch(cam.pitch + cam.vp);
  cam.vy *= 0.92;
  cam.vp *= 0.9;
  if (!reduced && now > cam.idleUntil && !hasPointer && !hasActiveRoute) {
    cam.yaw = normalizeYaw(cam.yaw + 0.0017);
  }
}

export function useRadarCamera(
  mode: RadarViewMode,
  model: RouteRadarModel,
  pointerRef: React.MutableRefObject<{ x: number; y: number } | null>,
  triggerDraw: () => void,
) {
  const initCam = defaultCameraFor(model);
  const camRef = useRef<CameraState>({
    yaw: initCam.yaw, pitch: initCam.pitch, vy: 0, vp: 0,
    targetYaw: null, targetPitch: null,
    dragging: false, touchPending: false, touchStartX: 0, touchStartY: 0,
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
    if (mode !== '3d') return;
    const cam = camRef.current;
    cam.targetYaw = null;
    cam.targetPitch = null;
    cam.vy = 0;
    cam.vp = 0;
    cam.lastX = e.clientX;
    cam.lastY = e.clientY;
    if (e.pointerType === 'touch') {
      cam.touchPending = true;
      cam.touchStartX = e.clientX;
      cam.touchStartY = e.clientY;
      return;
    }
    try {
      e.currentTarget.setPointerCapture(e.pointerId);
    } catch {
      // ignore synthetic or detached pointer capture errors
    }
    cam.dragging = true;
    setDraggingUI(true);
  };

  const onPointerMove = (e: React.PointerEvent<HTMLCanvasElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    pointerRef.current = { x: e.clientX - rect.left, y: e.clientY - rect.top };
    const cam = camRef.current;
    if (mode !== '3d') { triggerDraw(); return; }
    if (cam.touchPending) {
      const adx = Math.abs(e.clientX - cam.touchStartX);
      const ady = Math.abs(e.clientY - cam.touchStartY);
      if (ady > 8 && ady >= adx) { cam.touchPending = false; return; }
      if (adx > 8 && adx > ady * 1.2) {
        cam.touchPending = false;
        cam.dragging = true;
        setDraggingUI(true);
      } else {
        return;
      }
    }
    if (!cam.dragging) { triggerDraw(); return; }
    const dx = e.clientX - cam.lastX;
    const dy = e.clientY - cam.lastY;
    cam.lastX = e.clientX;
    cam.lastY = e.clientY;
    const stepYaw = -dx * 0.0068;
    const stepPitch = e.pointerType === 'touch' ? 0 : dy * 0.0056;
    cam.yaw = normalizeYaw(cam.yaw + stepYaw);
    cam.pitch = clampPitch(cam.pitch + stepPitch);
    cam.vy = stepYaw * 0.45;
    cam.vp = stepPitch * 0.35;
    cam.idleUntil = performance.now() + 4500;
    triggerDraw();
  };

  const endDrag = () => {
    const cam = camRef.current;
    cam.touchPending = false;
    if (!cam.dragging) return;
    cam.dragging = false;
    setDraggingUI(false);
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
