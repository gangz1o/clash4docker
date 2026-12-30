import { wsUrl } from '@/api/http';
import { isAppVisible, subscribeAndroidVisibility } from '@/lib/appVisibility';

const BACKOFF_BASE_MS = 1000;
const BACKOFF_MAX_MS = 30000;
const HIDDEN_PAUSE_GRACE_MS = 5000;

export function openMihomoStream<T>(
  backendId: string,
  endpoint: string,
  onMessage: (data: T) => void,
  onStatus?: (connected: boolean) => void,
): () => void {
  let closed = false;
  let ws: WebSocket | null = null;
  let timer: number | null = null;
  let hideTimer: number | null = null;
  let attempt = 0;

  const url = wsUrl(
    `api/glash/mihomo/${encodeURIComponent(backendId || 'local')}${endpoint}`,
  );

  const clearTimer = () => {
    if (timer !== null) {
      window.clearTimeout(timer);
      timer = null;
    }
  };

  const clearHideTimer = () => {
    if (hideTimer !== null) {
      window.clearTimeout(hideTimer);
      hideTimer = null;
    }
  };

  const detachAndClose = () => {
    if (!ws) return;
    ws.onopen = null;
    ws.onmessage = null;
    ws.onerror = null;
    ws.onclose = null;
    if (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING) {
      ws.close();
    }
    ws = null;
  };

  const closeImmediately = () => {
    clearTimer();
    clearHideTimer();
    if (ws) {
      detachAndClose();
      onStatus?.(false);
    }
  };

  const scheduleReconnect = () => {
    if (closed || !isAppVisible()) return;
    clearTimer();
    const exp = Math.min(BACKOFF_MAX_MS, BACKOFF_BASE_MS * 2 ** attempt);
    const jitter = Math.round(exp * (0.15 * Math.random()));
    attempt = Math.min(attempt + 1, 6);
    timer = window.setTimeout(connect, exp + jitter);
  };

  const connect = () => {
    if (closed || !isAppVisible()) return;
    clearTimer();
    detachAndClose();
    try {
      ws = new WebSocket(url);
    } catch {
      onStatus?.(false);
      scheduleReconnect();
      return;
    }

    const socket = ws;
    socket.onopen = () => {
      if (closed || ws !== socket) return;
      attempt = 0;
      onStatus?.(true);
    };
    socket.onmessage = (event) => {
      if (closed || ws !== socket) return;
      try {
        onMessage(JSON.parse(event.data) as T);
      } catch {
        // ignore malformed frame
      }
    };
    socket.onerror = () => {
      if (closed || ws !== socket) return;
      onStatus?.(false);
    };
    socket.onclose = () => {
      if (ws === socket) ws = null;
      if (closed) return;
      onStatus?.(false);
      scheduleReconnect();
    };
  };

  const reconnectIfVisible = () => {
    if (closed || !isAppVisible()) return;
    clearHideTimer();
    if (!ws || ws.readyState === WebSocket.CLOSED) {
      attempt = 0;
      connect();
    }
  };

  // Always use a 5s grace period on visibilitychange so Android onPause()
  // (e.g. VpnService.prepare dialogs or split-screen focus shifts) does not kill WS.
  // True backgrounding (MainActivity.onStop -> __glashOnAndroidVisibility(false)) and
  // pagehide/freeze close synchronously at 0ms before pauseTimers().
  const handleVisibility = () => {
    if (closed) return;
    if (!isAppVisible()) {
      clearTimer();
      clearHideTimer();
      hideTimer = window.setTimeout(() => {
        hideTimer = null;
        if (!closed && !isAppVisible()) {
          detachAndClose();
          onStatus?.(false);
        }
      }, HIDDEN_PAUSE_GRACE_MS);
      return;
    }
    reconnectIfVisible();
  };

  const handleImmediateHide = () => {
    if (closed) return;
    closeImmediately();
  };

  const handleOnline = () => {
    reconnectIfVisible();
  };

  document.addEventListener('visibilitychange', handleVisibility);
  document.addEventListener('freeze', handleImmediateHide);
  document.addEventListener('resume', reconnectIfVisible);
  window.addEventListener('pagehide', handleImmediateHide);
  window.addEventListener('pageshow', reconnectIfVisible);
  window.addEventListener('online', handleOnline);
  const unsubAndroidVis = subscribeAndroidVisibility((visible) => {
    if (closed) return;
    if (!visible) closeImmediately();
    else reconnectIfVisible();
  });

  connect();

  return () => {
    closed = true;
    document.removeEventListener('visibilitychange', handleVisibility);
    document.removeEventListener('freeze', handleImmediateHide);
    document.removeEventListener('resume', reconnectIfVisible);
    window.removeEventListener('pagehide', handleImmediateHide);
    window.removeEventListener('pageshow', reconnectIfVisible);
    window.removeEventListener('online', handleOnline);
    unsubAndroidVis();
    clearTimer();
    clearHideTimer();
    detachAndClose();
  };
}
