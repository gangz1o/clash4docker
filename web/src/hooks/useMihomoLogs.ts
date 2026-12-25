import { useCallback, useEffect, useRef, useState } from 'react';
import { openMihomoStream } from '@/api/streams';
import type { KernelLogLine } from '@/types/mihomo';

const MAX_LOGS = 300;
const FLUSH_INTERVAL_MS = 100;

export interface KernelLogItem extends KernelLogLine {
  id: number;
}

export function useMihomoLogs(
  backendId: string,
  level: string,
  enabled: boolean,
  paused: boolean,
) {
  const [lines, setLines] = useState<KernelLogItem[]>([]);
  const [connected, setConnected] = useState(false);

  const pausedRef = useRef(paused);
  pausedRef.current = paused;
  const seqRef = useRef(0);
  const bufferRef = useRef<KernelLogItem[]>([]);

  useEffect(() => {
    setLines([]);
    setConnected(false);
    bufferRef.current = [];

    if (!enabled) return;

    const flushTimer = window.setInterval(() => {
      if (bufferRef.current.length === 0) return;
      const batch = bufferRef.current;
      bufferRef.current = [];
      setLines((prev) => {
        const next = [...batch.reverse(), ...prev];
        return next.length > MAX_LOGS ? next.slice(0, MAX_LOGS) : next;
      });
    }, FLUSH_INTERVAL_MS);

    const closeStream = openMihomoStream<{ type: string; payload: string }>(
      backendId,
      `/logs?level=${encodeURIComponent(level)}`,
      (msg) => {
        if (pausedRef.current) return;
        seqRef.current += 1;
        bufferRef.current.push({
          id: seqRef.current,
          type: msg.type,
          payload: msg.payload,
          receivedAt: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
        });
        if (bufferRef.current.length > MAX_LOGS) {
          bufferRef.current = bufferRef.current.slice(-MAX_LOGS);
        }
      },
      setConnected,
    );

    return () => {
      window.clearInterval(flushTimer);
      bufferRef.current = [];
      closeStream();
    };
  }, [backendId, level, enabled]);

  const clear = useCallback(() => {
    bufferRef.current = [];
    setLines([]);
  }, []);

  return { lines, connected, clear };
}
