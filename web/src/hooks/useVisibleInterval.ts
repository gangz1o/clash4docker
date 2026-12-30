import { useEffect, useRef } from 'react';
import { isAppVisible, subscribeAppVisibility } from '@/lib/appVisibility';

export function useVisibleInterval(
  callback: () => void,
  intervalMs: number,
  enabled: boolean,
  onResume?: () => void,
): void {
  const cbRef = useRef(callback);
  cbRef.current = callback;
  const resumeRef = useRef(onResume);
  resumeRef.current = onResume;

  useEffect(() => {
    if (!enabled) return;
    let timer: number | null = null;
    const stop = () => {
      if (timer !== null) {
        window.clearInterval(timer);
        timer = null;
      }
    };
    const start = () => {
      if (timer === null) {
        timer = window.setInterval(() => cbRef.current(), intervalMs);
      }
    };
    if (isAppVisible()) start();
    const unsub = subscribeAppVisibility((vis) => {
      if (vis) {
        resumeRef.current?.();
        start();
      } else {
        stop();
      }
    });
    return () => {
      unsub();
      stop();
    };
  }, [enabled, intervalMs]);
}
