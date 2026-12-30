import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { glashApi } from '@/api/glash';
import { ApiError, setUnauthorizedHandler } from '@/api/http';
import { mihomoApi } from '@/api/mihomo';
import {
  configFetchKey,
  resolveValidBackendId,
  UNAUTHORIZED_FALLBACK_AUTH,
} from '@/context/sessionHelpers';
import { useSessionPolling } from '@/context/useSessionPolling';
import type { AuthStatus, Overview } from '@/types/glash';
import type { MihomoConfig } from '@/types/mihomo';

interface SessionContextValue {
  loading: boolean;
  initError: string | null;
  auth: AuthStatus | null;
  overview: Overview | null;
  activeBackendId: string;
  setActiveBackendId: (id: string) => void;
  mihomoConfig: MihomoConfig | null;
  patchMihomoConfigLocal: (patch: Partial<MihomoConfig>) => void;
  settingsVersion: number;
  notifySettingsChanged: () => void;
  refreshAll: () => Promise<void>;
  refreshMihomoConfig: () => Promise<void>;
  logout: () => Promise<void>;
}

const SessionContext = createContext<SessionContextValue | null>(null);

export function AppSessionProvider({ children }: { children: ReactNode }) {
  const [loading, setLoading] = useState(true);
  const [initError, setInitError] = useState<string | null>(null);
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const [overview, setOverview] = useState<Overview | null>(null);
  const [activeBackendId, setActiveBackendIdState] = useState('local');
  const [mihomoConfig, setMihomoConfig] = useState<MihomoConfig | null>(null);
  const [settingsVersion, setSettingsVersion] = useState(0);

  const activeBackendRef = useRef(activeBackendId);
  activeBackendRef.current = activeBackendId;
  const configSeqRef = useRef(0);
  const allSeqRef = useRef(0);
  const overviewSigRef = useRef('');
  const configSigRef = useRef('');
  const fetchedConfigKeyRef = useRef('');

  const setOverviewIfChanged = useCallback((next: Overview | null) => {
    const sig = next ? JSON.stringify(next) : '';
    if (sig === overviewSigRef.current) return;
    overviewSigRef.current = sig;
    setOverview(next);
  }, []);

  const setConfigIfChanged = useCallback((next: MihomoConfig | null) => {
    const sig = next ? JSON.stringify(next) : '';
    if (sig === configSigRef.current) return;
    configSigRef.current = sig;
    setMihomoConfig(next);
  }, []);

  const notifySettingsChanged = useCallback(() => {
    setSettingsVersion((v) => v + 1);
  }, []);

  const patchMihomoConfigLocal = useCallback((patch: Partial<MihomoConfig>) => {
    setMihomoConfig((prev) => {
      if (!prev) return prev;
      const next = { ...prev, ...patch };
      configSigRef.current = JSON.stringify(next);
      return next;
    });
  }, []);

  const refreshMihomoConfigFor = useCallback(
    async (backendId?: string, signal?: AbortSignal) => {
      const target = backendId ?? activeBackendRef.current;
      const seq = ++configSeqRef.current;
      try {
        const cfg = await mihomoApi.getConfigs(target, signal);
        if (signal?.aborted || seq !== configSeqRef.current || target !== activeBackendRef.current) {
          return;
        }
        setConfigIfChanged(cfg);
      } catch {
        if (signal?.aborted || seq !== configSeqRef.current || target !== activeBackendRef.current) {
          return;
        }
        setConfigIfChanged(null);
      }
    },
    [setConfigIfChanged],
  );

  const refreshMihomoConfig = useCallback(
    () => refreshMihomoConfigFor(activeBackendRef.current),
    [refreshMihomoConfigFor],
  );

  const setActiveBackendId = useCallback(
    (id: string) => {
      const next = id || 'local';
      if (next === activeBackendRef.current) return;
      activeBackendRef.current = next;
      fetchedConfigKeyRef.current = '';
      configSeqRef.current += 1;
      setConfigIfChanged(null);
      setActiveBackendIdState(next);
    },
    [setConfigIfChanged],
  );

  const syncBackendAndConfig = useCallback(
    async (ov: Overview, signal?: AbortSignal) => {
      const target = resolveValidBackendId(activeBackendRef.current, ov);
      if (target !== activeBackendRef.current) {
        activeBackendRef.current = target;
        setActiveBackendIdState(target);
      }
      fetchedConfigKeyRef.current = configFetchKey(target, Boolean(ov.mihomo.running));
      if (ov.mihomo.running || target !== 'local') {
        await refreshMihomoConfigFor(target, signal);
      } else {
        configSeqRef.current += 1;
        setConfigIfChanged(null);
      }
    },
    [refreshMihomoConfigFor, setConfigIfChanged],
  );

  const refreshAll = useCallback(async () => {
    const seq = ++allSeqRef.current;
    try {
      const status = await glashApi.authStatus();
      if (seq !== allSeqRef.current) return;
      setInitError(null);
      setAuth(status);
      if (!status.authenticated || !status.initialized) {
        fetchedConfigKeyRef.current = '';
        setOverviewIfChanged(null);
        setConfigIfChanged(null);
        return;
      }
      const ov = await glashApi.overview();
      if (seq !== allSeqRef.current) return;
      setOverviewIfChanged(ov);
      await syncBackendAndConfig(ov);
    } catch (err) {
      if (seq !== allSeqRef.current) return;
      if (err instanceof ApiError && err.status === 401) {
        fetchedConfigKeyRef.current = '';
        setAuth((prev) => (prev ? { ...prev, authenticated: false } : prev));
        setOverviewIfChanged(null);
        setConfigIfChanged(null);
      } else {
        setInitError(err instanceof Error ? err.message : '无法连接到 glash 控制面');
      }
    } finally {
      if (seq === allSeqRef.current) setLoading(false);
    }
  }, [setConfigIfChanged, setOverviewIfChanged, syncBackendAndConfig]);

  useEffect(() => {
    setUnauthorizedHandler(() => {
      configSeqRef.current += 1;
      fetchedConfigKeyRef.current = '';
      setOverviewIfChanged(null);
      setConfigIfChanged(null);
      setAuth((prev) => (prev ? { ...prev, authenticated: false } : UNAUTHORIZED_FALLBACK_AUTH));
    });
    return () => setUnauthorizedHandler(null);
  }, [setConfigIfChanged, setOverviewIfChanged]);

  useEffect(() => {
    void refreshAll();
  }, [refreshAll]);

  useEffect(() => {
    if (!auth?.authenticated || !auth?.initialized) return;
    const running = Boolean(overview?.mihomo.running);
    const key = configFetchKey(activeBackendId, running);
    if (fetchedConfigKeyRef.current === key) return;
    fetchedConfigKeyRef.current = key;
    if (activeBackendId !== 'local' || running) {
      void refreshMihomoConfigFor(activeBackendId);
    } else {
      setConfigIfChanged(null);
    }
  }, [
    activeBackendId,
    auth?.authenticated,
    auth?.initialized,
    overview?.mihomo.running,
    refreshMihomoConfigFor,
    setConfigIfChanged,
  ]);

  useSessionPolling(
    Boolean(auth?.authenticated && auth?.initialized),
    setOverviewIfChanged,
    syncBackendAndConfig,
  );

  const logout = useCallback(async () => {
    try {
      await glashApi.logout();
    } finally {
      configSeqRef.current += 1;
      fetchedConfigKeyRef.current = '';
      setOverviewIfChanged(null);
      setConfigIfChanged(null);
      await refreshAll();
    }
  }, [refreshAll, setConfigIfChanged, setOverviewIfChanged]);

  const value = useMemo(
    () => ({
      loading, initError, auth, overview, activeBackendId, setActiveBackendId, mihomoConfig,
      patchMihomoConfigLocal, settingsVersion, notifySettingsChanged, refreshAll,
      refreshMihomoConfig, logout,
    }),
    [
      loading, initError, auth, overview, activeBackendId, setActiveBackendId, mihomoConfig,
      patchMihomoConfigLocal, settingsVersion, notifySettingsChanged, refreshAll,
      refreshMihomoConfig, logout,
    ],
  );

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useAppSession() {
  const ctx = useContext(SessionContext);
  if (!ctx) throw new Error('useAppSession must be used within AppSessionProvider');
  return ctx;
}
