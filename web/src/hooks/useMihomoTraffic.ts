import { useEffect, useRef, useState } from 'react';
import { openMihomoStream } from '@/api/streams';
import type { MemoryTick, TrafficTick } from '@/types/mihomo';

const MAX_POINTS = 60;

export interface TelemetryPoint {
  ts: number;
  up: number;
  down: number;
  memory: number;
}

export interface TrafficState {
  current: TrafficTick;
  history: TelemetryPoint[];
  memory: MemoryTick;
  connected: boolean;
}

export function useMihomoTraffic(backendId: string, enabled: boolean): TrafficState {
  const [current, setCurrent] = useState<TrafficTick>({ up: 0, down: 0 });
  const [history, setHistory] = useState<TelemetryPoint[]>([]);
  const [memory, setMemory] = useState<MemoryTick>({ inuse: 0, oslimit: 0 });
  const [connected, setConnected] = useState(false);
  const memRef = useRef(0);

  useEffect(() => {
    if (!enabled) {
      setConnected(false);
      setCurrent({ up: 0, down: 0 });
      setMemory({ inuse: 0, oslimit: 0 });
      setHistory([]);
      memRef.current = 0;
      return;
    }

    const closeTraffic = openMihomoStream<TrafficTick>(
      backendId,
      '/traffic',
      (tick) => {
        setCurrent(tick);
        const point: TelemetryPoint = {
          ts: Date.now(),
          up: tick.up ?? 0,
          down: tick.down ?? 0,
          memory: memRef.current,
        };
        setHistory((prev) => {
          const next = [...prev, point];
          return next.length > MAX_POINTS ? next.slice(next.length - MAX_POINTS) : next;
        });
      },
      setConnected,
    );

    const closeMemory = openMihomoStream<MemoryTick>(backendId, '/memory', (tick) => {
      memRef.current = tick.inuse ?? 0;
      setMemory(tick);
    });

    return () => {
      closeTraffic();
      closeMemory();
    };
  }, [backendId, enabled]);

  return { current, history, memory, connected };
}
