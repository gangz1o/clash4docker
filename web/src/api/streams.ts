import { wsUrl } from '@/api/http';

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

  const scheduleReconnect = () => {
    if (closed || document.visibilityState === 'hidden') return;
    clearTimer();
    const exp = Math.min(BACKOFF_MAX_MS, BACKOFF_BASE_MS * 2 ** attempt);
    const jitter = Math.round(exp * (0.15 * Math.random()));
    attempt = Math.min(attempt + 1, 6);
    timer = window.setTimeout(connect, exp + jitter);
  };

  const connect = () => {
    if (closed || document.visibilityState === 'hidden') return;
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

  const handleVisibility = () => {
    if (closed) return;
    if (document.visibilityState === 'hidden') {
      clearTimer();
      clearHideTimer();
      // Gracefully disconnect idle background-tab WebSockets after 5s so hidden tabs
      // stop driving per-second JSON serialization on Mihomo and glashd.
      hideTimer = window.setTimeout(() => {
        hideTimer = null;
        if (!closed && document.visibilityState === 'hidden') {
          detachAndClose();
          onStatus?.(false);
        }
      }, HIDDEN_PAUSE_GRACE_MS);
      return;
    }
    clearHideTimer();
    if (!ws || ws.readyState === WebSocket.CLOSED) {
      attempt = 0;
      connect();
    }
  };

  const handleOnline = () => {
    if (closed || document.visibilityState === 'hidden') return;
    if (!ws || ws.readyState === WebSocket.CLOSED) {
      attempt = 0;
      connect();
    }
  };

  document.addEventListener('visibilitychange', handleVisibility);
  window.addEventListener('online', handleOnline);
  connect();

  return () => {
    closed = true;
    document.removeEventListener('visibilitychange', handleVisibility);
    window.removeEventListener('online', handleOnline);
    clearTimer();
    clearHideTimer();
    detachAndClose();
  };
}
