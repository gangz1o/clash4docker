import { useEffect } from 'react';
import { glashApi } from '@/api/glash';
import { isAppVisible, subscribeAppVisibility } from '@/lib/appVisibility';
import type { Overview } from '@/types/glash';

const POLL_INTERVAL_MS = 10000;
const VISIBILITY_RESUME_COOLDOWN_MS = 2000;

export function useSessionPolling(
  enabled: boolean,
  onOverview: (ov: Overview) => void,
  syncBackendAndConfig: (ov: Overview, signal?: AbortSignal) => Promise<void>,
): void {
  useEffect(() => {
    if (!enabled) return;
    let timer: number | null = null;
    let inflight = false;
    let lastPollAt = 0;
    let ctrl: AbortController | null = null;
    let disposed = false;

    const poll = async () => {
      if (disposed || inflight || !isAppVisible()) return;
      inflight = true;
      lastPollAt = Date.now();
      ctrl?.abort();
      const currentCtrl = new AbortController();
      ctrl = currentCtrl;
      try {
        const ov = await glashApi.overview(currentCtrl.signal);
        if (disposed || currentCtrl.signal.aborted) return;
        onOverview(ov);
        await syncBackendAndConfig(ov, currentCtrl.signal);
      } catch {
        // 401 is handled globally by http.ts; transient/aborted errors ignored during background poll
      } finally {
        if (ctrl === currentCtrl) ctrl = null;
        inflight = false;
      }
    };

    const stopTimer = () => {
      if (timer !== null) {
        window.clearInterval(timer);
        timer = null;
      }
      ctrl?.abort();
      ctrl = null;
    };

    const startTimer = () => {
      if (timer === null) {
        timer = window.setInterval(() => void poll(), POLL_INTERVAL_MS);
      }
    };

    if (isAppVisible()) startTimer();
    const unsubVis = subscribeAppVisibility((vis) => {
      if (!vis) {
        stopTimer();
        return;
      }
      startTimer();
      if (Date.now() - lastPollAt >= VISIBILITY_RESUME_COOLDOWN_MS) {
        void poll();
      }
    });

    return () => {
      disposed = true;
      unsubVis();
      stopTimer();
    };
  }, [enabled, onOverview, syncBackendAndConfig]);
}
