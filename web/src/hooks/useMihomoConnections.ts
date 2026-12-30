import { useEffect, useRef, useState } from 'react';
import { openMihomoStream } from '@/api/streams';
import type { ConnectionItem, ConnectionsSnapshot } from '@/types/mihomo';

const MAX_CLOSED = 200;
const MAX_CACHED_BACKENDS = 8;
const closedCacheByBackend = new Map<string, ClosedConnectionItem[]>();

function setClosedCache(backendId: string, items: ClosedConnectionItem[]): void {
  closedCacheByBackend.delete(backendId);
  closedCacheByBackend.set(backendId, items);
  if (closedCacheByBackend.size > MAX_CACHED_BACKENDS) {
    const oldest = closedCacheByBackend.keys().next().value;
    if (oldest !== undefined) closedCacheByBackend.delete(oldest);
  }
}

export interface ConnectionSpeed {
  downSpeed: number;
  upSpeed: number;
}

export interface ClosedConnectionItem extends ConnectionItem {
  closedAt: number;
}

export interface ConnectionsState {
  connections: ConnectionItem[];
  closedConnections: ClosedConnectionItem[];
  speeds: Record<string, ConnectionSpeed>;
  downloadTotal: number;
  uploadTotal: number;
  memory: number;
  connected: boolean;
}

export interface UseMihomoConnectionsOptions {
  trackClosed?: boolean;
  trackSpeeds?: boolean;
}

export function useMihomoConnections(
  backendId: string,
  enabled: boolean,
  paused = false,
  options?: UseMihomoConnectionsOptions,
): ConnectionsState {
  const trackClosed = options?.trackClosed ?? true;
  const trackSpeeds = options?.trackSpeeds ?? true;

  const [connections, setConnections] = useState<ConnectionItem[]>([]);
  const [closedConnections, setClosedConnections] = useState<ClosedConnectionItem[]>(() =>
    trackClosed && enabled ? (closedCacheByBackend.get(backendId) ?? []) : [],
  );
  const [speeds, setSpeeds] = useState<Record<string, ConnectionSpeed>>({});
  const [downloadTotal, setDownloadTotal] = useState(0);
  const [uploadTotal, setUploadTotal] = useState(0);
  const [memory, setMemory] = useState(0);
  const [connected, setConnected] = useState(false);

  const trackClosedRef = useRef(trackClosed);
  trackClosedRef.current = trackClosed;
  const trackSpeedsRef = useRef(trackSpeeds);
  trackSpeedsRef.current = trackSpeeds;

  const prevMapRef = useRef<Map<string, ConnectionItem>>(new Map());
  const prevTsRef = useRef<number>(0);

  // Reset visible state only when backend changes or stream is disabled (NOT on pause).
  // Preserve captured closed connections per backend across page/tab remounts while enabled.
  useEffect(() => {
    setConnections([]);
    if (!enabled) {
      if (trackClosedRef.current) {
        closedCacheByBackend.delete(backendId);
      }
      setClosedConnections([]);
    } else {
      setClosedConnections(
        trackClosedRef.current ? (closedCacheByBackend.get(backendId) ?? []) : [],
      );
    }
    setSpeeds({});
    setDownloadTotal(0);
    setUploadTotal(0);
    setMemory(0);
    setConnected(false);
    prevMapRef.current.clear();
    prevTsRef.current = 0;
  }, [backendId, enabled]);

  // Open WebSocket only when enabled AND not paused; clear delta baseline on pause/resume
  // so resuming never computes N*x fake speed spikes or stale closedAt bursts.
  useEffect(() => {
    prevMapRef.current.clear();
    prevTsRef.current = 0;

    if (!enabled || paused) {
      setConnected(false);
      return;
    }

    return openMihomoStream<ConnectionsSnapshot>(
      backendId,
      '/connections',
      (snap) => {
        const list = snap.connections ?? [];
        const needClosed = trackClosedRef.current;
        const needSpeeds = trackSpeedsRef.current;

        setDownloadTotal(snap.downloadTotal ?? 0);
        setUploadTotal(snap.uploadTotal ?? 0);
        if (typeof snap.memory === 'number') {
          setMemory(snap.memory);
        }
        setConnections(list);

        if (!needClosed && !needSpeeds) {
          if (prevMapRef.current.size > 0) {
            prevMapRef.current.clear();
          }
          prevTsRef.current = 0;
          return;
        }

        const now = Date.now();
        const isBaseline = prevTsRef.current <= 0;
        const dtSec = isBaseline ? 1 : Math.max(0.2, (now - prevTsRef.current) / 1000);
        const nextMap = new Map<string, ConnectionItem>();
        const nextSpeeds: Record<string, ConnectionSpeed> = {};

        for (const item of list) {
          nextMap.set(item.id, item);
          if (needSpeeds) {
            const prev = isBaseline ? undefined : prevMapRef.current.get(item.id);
            nextSpeeds[item.id] = prev
              ? {
                  downSpeed: Math.max(0, (item.download - prev.download) / dtSec),
                  upSpeed: Math.max(0, (item.upload - prev.upload) / dtSec),
                }
              : { downSpeed: 0, upSpeed: 0 };
          }
        }

        if (needClosed && !isBaseline && prevMapRef.current.size > 0) {
          const newlyClosed: ClosedConnectionItem[] = [];
          for (const [id, prevItem] of prevMapRef.current.entries()) {
            if (!nextMap.has(id)) {
              newlyClosed.push({ ...prevItem, closedAt: now });
            }
          }
          if (newlyClosed.length > 0) {
            const prevClosed = closedCacheByBackend.get(backendId) ?? [];
            const seen = new Set(newlyClosed.map((item) => item.id));
            const merged = [...newlyClosed, ...prevClosed.filter((item) => !seen.has(item.id))];
            const capped = merged.length > MAX_CLOSED ? merged.slice(0, MAX_CLOSED) : merged;
            setClosedCache(backendId, capped);
            setClosedConnections(capped);
          }
        }

        prevMapRef.current = nextMap;
        prevTsRef.current = now;
        if (needSpeeds) setSpeeds(nextSpeeds);
      },
      setConnected,
    );
  }, [backendId, enabled, paused]);

  return {
    connections,
    closedConnections,
    speeds,
    downloadTotal,
    uploadTotal,
    memory,
    connected,
  };
}
