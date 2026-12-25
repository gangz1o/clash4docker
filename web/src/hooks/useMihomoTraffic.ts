import { useEffect, useRef, useState } from 'react';
import { openMihomoStream } from '@/api/streams';
import { useOverviewCache, type TelemetryPoint } from '@/context/OverviewCacheContext';
import type { MemoryTick, TrafficTick } from '@/types/mihomo';

export type { TelemetryPoint };

const MAX_POINTS = 60;

export interface TrafficState {
  current: TrafficTick;
  history: TelemetryPoint[];
  memory: MemoryTick;
  connected: boolean;
}

export function useMihomoTraffic(backendId: string, enabled: boolean): TrafficState {
  const { getTraffic, setTraffic } = useOverviewCache();
  const initial = getTraffic(backendId);

  const [current, setCurrent] = useState<TrafficTick>(initial.current);
  const [history, setHistory] = useState<TelemetryPoint[]>(initial.history);
  const [memory, setMemory] = useState<MemoryTick>(initial.memory);
  const [connected, setConnected] = useState(false);

  const memRef = useRef<MemoryTick>(initial.memory);
  const currentRef = useRef<TrafficTick>(initial.current);
  const historyRef = useRef<TelemetryPoint[]>(initial.history);

  useEffect(() => {
    const cached = getTraffic(backendId);
    setCurrent(cached.current);
    setHistory(cached.history);
    setMemory(cached.memory);
    currentRef.current = cached.current;
    historyRef.current = cached.history;
    memRef.current = cached.memory;

    if (!enabled) {
      setConnected(false);
      setCurrent({ up: 0, down: 0 });
      setMemory({ inuse: 0, oslimit: 0 });
      currentRef.current = { up: 0, down: 0 };
      memRef.current = { inuse: 0, oslimit: 0 };
      return;
    }

    const closeTraffic = openMihomoStream<TrafficTick>(
      backendId,
      '/traffic',
      (tick) => {
        const nextCurrent: TrafficTick = { up: tick.up ?? 0, down: tick.down ?? 0 };
        currentRef.current = nextCurrent;
        setCurrent(nextCurrent);
        const point: TelemetryPoint = {
          ts: Date.now(),
          up: nextCurrent.up,
          down: nextCurrent.down,
          memory: memRef.current.inuse ?? 0,
        };
        const nextHistory = [...historyRef.current, point];
        const trimmed =
          nextHistory.length > MAX_POINTS
            ? nextHistory.slice(nextHistory.length - MAX_POINTS)
            : nextHistory;
        historyRef.current = trimmed;
        setHistory(trimmed);
        setTraffic(backendId, {
          current: nextCurrent,
          history: trimmed,
          memory: memRef.current,
        });
      },
      setConnected,
    );

    const closeMemory = openMihomoStream<MemoryTick>(backendId, '/memory', (tick) => {
      memRef.current = { inuse: tick.inuse ?? 0, oslimit: tick.oslimit ?? 0 };
      setMemory(memRef.current);
      setTraffic(backendId, {
        current: currentRef.current,
        history: historyRef.current,
        memory: memRef.current,
      });
    });

    return () => {
      closeTraffic();
      closeMemory();
    };
  }, [backendId, enabled, getTraffic, setTraffic]);

  return { current, history, memory, connected };
}
