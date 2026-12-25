import { useEffect, useState } from 'react';
import { openMihomoStream } from '@/api/streams';
import type { ConnectionItem, ConnectionsSnapshot } from '@/types/mihomo';

export interface ConnectionsState {
  connections: ConnectionItem[];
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
  const [downloadTotal, setDownloadTotal] = useState(0);
  const [uploadTotal, setUploadTotal] = useState(0);
  const [memory, setMemory] = useState(0);
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    if (!enabled) {
      setConnected(false);
      setConnections([]);
      setDownloadTotal(0);
      setUploadTotal(0);
      setMemory(0);
      return;
    }
    return openMihomoStream<ConnectionsSnapshot>(
      backendId,
      '/connections',
      (snap) => {
        setDownloadTotal(snap.downloadTotal ?? 0);
        setUploadTotal(snap.uploadTotal ?? 0);
        if (typeof snap.memory === 'number') {
          setMemory(snap.memory);
        }
        if (!paused) {
          setConnections(snap.connections ?? []);
        }
      },
      setConnected,
    );
  }, [backendId, enabled, paused]);

  return { connections, downloadTotal, uploadTotal, memory, connected };
}
