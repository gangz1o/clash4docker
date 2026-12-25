import { useEffect, useRef, useState } from 'react';
import { openMihomoStream } from '@/api/streams';
import type { ConnectionItem, ConnectionsSnapshot } from '@/types/mihomo';

const MAX_CLOSED = 200;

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

export function useMihomoConnections(
  backendId: string,
  enabled: boolean,
  paused = false,
): ConnectionsState {
  const [connections, setConnections] = useState<ConnectionItem[]>([]);
  const [closedConnections, setClosedConnections] = useState<ClosedConnectionItem[]>([]);
  const [speeds, setSpeeds] = useState<Record<string, ConnectionSpeed>>({});
  const [downloadTotal, setDownloadTotal] = useState(0);
  const [uploadTotal, setUploadTotal] = useState(0);
  const [memory, setMemory] = useState(0);
  const [connected, setConnected] = useState(false);

  const pausedRef = useRef(paused);
  pausedRef.current = paused;

  const prevMapRef = useRef<Map<string, ConnectionItem>>(new Map());
  const prevTsRef = useRef<number>(0);

  useEffect(() => {
    setConnections([]);
    setClosedConnections([]);
    setSpeeds({});
    setDownloadTotal(0);
    setUploadTotal(0);
    setMemory(0);
    setConnected(false);
    prevMapRef.current = new Map();
    prevTsRef.current = 0;

    if (!enabled) return;

    return openMihomoStream<ConnectionsSnapshot>(
      backendId,
      '/connections',
      (snap) => {
        const now = Date.now();
        const list = snap.connections ?? [];
        const dtSec = prevTsRef.current > 0 ? Math.max(0.2, (now - prevTsRef.current) / 1000) : 1;
        const nextMap = new Map<string, ConnectionItem>();
        const nextSpeeds: Record<string, ConnectionSpeed> = {};

        for (const item of list) {
          nextMap.set(item.id, item);
          const prev = prevMapRef.current.get(item.id);
          if (prev) {
            nextSpeeds[item.id] = {
              downSpeed: Math.max(0, (item.download - prev.download) / dtSec),
              upSpeed: Math.max(0, (item.upload - prev.upload) / dtSec),
            };
          } else {
            nextSpeeds[item.id] = { downSpeed: 0, upSpeed: 0 };
          }
        }

        const newlyClosed: ClosedConnectionItem[] = [];
        for (const [id, prevItem] of prevMapRef.current.entries()) {
          if (!nextMap.has(id)) {
            newlyClosed.push({ ...prevItem, closedAt: now });
          }
        }

        prevMapRef.current = nextMap;
        prevTsRef.current = now;

        setDownloadTotal(snap.downloadTotal ?? 0);
        setUploadTotal(snap.uploadTotal ?? 0);
        if (typeof snap.memory === 'number') {
          setMemory(snap.memory);
        }

        if (!pausedRef.current) {
          setConnections(list);
          setSpeeds(nextSpeeds);
          if (newlyClosed.length > 0) {
            setClosedConnections((prev) => {
              const merged = [...newlyClosed, ...prev];
              return merged.length > MAX_CLOSED ? merged.slice(0, MAX_CLOSED) : merged;
            });
          }
        }
      },
      setConnected,
    );
  }, [backendId, enabled]);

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
