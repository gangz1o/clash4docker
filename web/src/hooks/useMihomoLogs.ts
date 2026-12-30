import { useCallback, useEffect, useRef, useState } from 'react';
import { openMihomoStream } from '@/api/streams';
import type { KernelLogLine } from '@/types/mihomo';

const MAX_LOGS = 300;
const FLUSH_DELAY_MS = 100;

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

  const seqRef = useRef(0);
  const bufferRef = useRef<KernelLogItem[]>([]);

  // Reset log buffer when backend/level changes or stream is disabled (NOT on pause).
  useEffect(() => {
    setLines([]);
    setConnected(false);
    bufferRef.current = [];
  }, [backendId, level, enabled]);

  // Open WebSocket only when enabled AND not paused; demand-schedule flush timer on arrival.
  useEffect(() => {
    if (!enabled || paused) {
      bufferRef.current = [];
      setConnected(false);
      return;
    }

    let flushTimer: number | null = null;

    const flush = () => {
      flushTimer = null;
      if (bufferRef.current.length === 0) return;
      const batch = bufferRef.current;
      bufferRef.current = [];
      setLines((prev) => {
        const next = [...batch.reverse(), ...prev];
        return next.length > MAX_LOGS ? next.slice(0, MAX_LOGS) : next;
      });
    };

    const closeStream = openMihomoStream<{ type: string; payload: string }>(
      backendId,
      `/logs?level=${encodeURIComponent(level)}`,
      (msg) => {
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
        if (flushTimer === null) {
          flushTimer = window.setTimeout(flush, FLUSH_DELAY_MS);
        }
      },
      setConnected,
    );

    return () => {
      if (flushTimer !== null) {
        window.clearTimeout(flushTimer);
        flushTimer = null;
      }
      bufferRef.current = [];
      closeStream();
    };
  }, [backendId, level, enabled, paused]);

  const clear = useCallback(() => {
    bufferRef.current = [];
    setLines([]);
  }, []);

  return { lines, connected, clear };
}
