export function openMihomoStream<T>(
  backendId: string,
  endpoint: string,
  onMessage: (data: T) => void,
  onStatus?: (connected: boolean) => void,
): () => void {
  let closed = false;
  let ws: WebSocket | null = null;
  let timer: number | null = null;

  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const url = `${proto}//${window.location.host}/api/glash/mihomo/${encodeURIComponent(
    backendId || 'local',
  )}${endpoint}`;

  const connect = () => {
    if (closed) return;
    try {
      ws = new WebSocket(url);
    } catch {
      onStatus?.(false);
      scheduleReconnect();
      return;
    }

    ws.onopen = () => onStatus?.(true);
    ws.onmessage = (event) => {
      try {
        onMessage(JSON.parse(event.data) as T);
      } catch {
        // ignore malformed frame
      }
    };
    ws.onerror = () => {
      onStatus?.(false);
    };
    ws.onclose = () => {
      onStatus?.(false);
      scheduleReconnect();
    };
  };

  const scheduleReconnect = () => {
    if (closed) return;
    timer = window.setTimeout(connect, 2500);
  };

  connect();

  return () => {
    closed = true;
    if (timer !== null) window.clearTimeout(timer);
    if (ws) {
      ws.onclose = null;
      ws.close();
    }
  };
}
