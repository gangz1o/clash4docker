import { useEffect, useState } from 'react';
import { openMihomoStream } from '@/api/streams';
import type { KernelLogLine } from '@/types/mihomo';

const MAX_LOGS = 200;

export function useMihomoLogs(
  backendId: string,
  level: string,
  enabled: boolean,
  paused: boolean,
) {
  const [lines, setLines] = useState<KernelLogLine[]>([]);
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    if (!enabled) {
      setConnected(false);
      return;
    }
    return openMihomoStream<{ type: string; payload: string }>(
      backendId,
      `/logs?level=${encodeURIComponent(level)}`,
      (msg) => {
        if (paused) return;
        const entry: KernelLogLine = {
          type: msg.type,
          payload: msg.payload,
          receivedAt: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
        };
        setLines((prev) => {
          const next = [entry, ...prev];
          return next.length > MAX_LOGS ? next.slice(0, MAX_LOGS) : next;
        });
      },
      setConnected,
    );
  }, [backendId, level, enabled, paused]);

  const clear = () => setLines([]);
  return { lines, connected, clear };
}
