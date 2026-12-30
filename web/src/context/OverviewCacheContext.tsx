import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  type ReactNode,
} from 'react';
import { useAppSession } from '@/context/AppSessionContext';
import type { MemoryTick, TrafficTick } from '@/types/mihomo';
import type { ConnectivityReport, EgressReport, PurityReport } from '@/types/network';

export interface TelemetryPoint {
  ts: number;
  up: number;
  down: number;
  memory: number;
}

export interface TrafficCacheEntry {
  current: TrafficTick;
  history: TelemetryPoint[];
  memory: MemoryTick;
}

export interface ProbesCacheEntry {
  egress: EgressReport | null;
  connectivity: ConnectivityReport | null;
  purity: PurityReport | null;
}

interface OverviewCacheContextValue {
  getTraffic: (backendId: string) => TrafficCacheEntry;
  setTraffic: (backendId: string, entry: TrafficCacheEntry) => void;
  getProbes: (backendId: string) => ProbesCacheEntry;
  patchProbes: (backendId: string, patch: Partial<ProbesCacheEntry>) => void;
}

const EMPTY_TRAFFIC: TrafficCacheEntry = {
  current: { up: 0, down: 0 },
  history: [],
  memory: { inuse: 0, oslimit: 0 },
};

const EMPTY_PROBES: ProbesCacheEntry = {
  egress: null,
  connectivity: null,
  purity: null,
};

const OverviewCacheContext = createContext<OverviewCacheContextValue | null>(null);

export function OverviewCacheProvider({ children }: { children: ReactNode }) {
  const { overview } = useAppSession();
  const trafficMapRef = useRef<Map<string, TrafficCacheEntry>>(new Map());
  const probesMapRef = useRef<Map<string, ProbesCacheEntry>>(new Map());

  useEffect(() => {
    if (!overview) {
      trafficMapRef.current.clear();
      probesMapRef.current.clear();
      return;
    }
    const validIds = new Set<string>(['local', ...overview.remoteBackends.map((b) => b.id)]);
    for (const id of trafficMapRef.current.keys()) {
      if (!validIds.has(id)) trafficMapRef.current.delete(id);
    }
    for (const id of probesMapRef.current.keys()) {
      if (!validIds.has(id)) probesMapRef.current.delete(id);
    }
  }, [overview]);

  const getTraffic = useCallback((backendId: string): TrafficCacheEntry => {
    return trafficMapRef.current.get(backendId) ?? EMPTY_TRAFFIC;
  }, []);

  const setTraffic = useCallback((backendId: string, entry: TrafficCacheEntry) => {
    trafficMapRef.current.set(backendId, entry);
  }, []);

  const getProbes = useCallback((backendId: string): ProbesCacheEntry => {
    return probesMapRef.current.get(backendId) ?? EMPTY_PROBES;
  }, []);

  const patchProbes = useCallback((backendId: string, patch: Partial<ProbesCacheEntry>) => {
    const prev = probesMapRef.current.get(backendId) ?? EMPTY_PROBES;
    probesMapRef.current.set(backendId, { ...prev, ...patch });
  }, []);

  const value = useMemo(
    () => ({ getTraffic, setTraffic, getProbes, patchProbes }),
    [getTraffic, setTraffic, getProbes, patchProbes],
  );

  return <OverviewCacheContext.Provider value={value}>{children}</OverviewCacheContext.Provider>;
}

export function useOverviewCache() {
  const ctx = useContext(OverviewCacheContext);
  if (!ctx) throw new Error('useOverviewCache must be used within OverviewCacheProvider');
  return ctx;
}
