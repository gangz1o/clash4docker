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

  const notifySettingsChanged = useCallback(() => {
    setSettingsVersion((v) => v + 1);
  }, []);

  const patchMihomoConfigLocal = useCallback((patch: Partial<MihomoConfig>) => {
    setMihomoConfig((prev) => (prev ? { ...prev, ...patch } : prev));
  }, []);

  const refreshMihomoConfig = useCallback(async (backendId?: string) => {
    const target = backendId ?? activeBackendRef.current;
    const seq = ++configSeqRef.current;
    try {
      const cfg = await mihomoApi.getConfigs(target);
      if (seq !== configSeqRef.current || target !== activeBackendRef.current) return;
      setMihomoConfig(cfg);
    } catch {
      if (seq !== configSeqRef.current || target !== activeBackendRef.current) return;
      setMihomoConfig(null);
    }
  }, []);

  const setActiveBackendId = useCallback((id: string) => {
    const next = id || 'local';
    if (next === activeBackendRef.current) return;
    activeBackendRef.current = next;
    configSeqRef.current += 1;
    setMihomoConfig(null);
    setActiveBackendIdState(next);
  }, []);

  const refreshAll = useCallback(async () => {
    const seq = ++allSeqRef.current;
    try {
      const status = await glashApi.authStatus();
      if (seq !== allSeqRef.current) return;
      setInitError(null);
      setAuth(status);
      if (!status.authenticated || !status.initialized) {
        setOverview(null);
        setMihomoConfig(null);
        return;
      }
      const ov = await glashApi.overview();
      if (seq !== allSeqRef.current) return;
      setOverview(ov);

      let target = activeBackendRef.current;
      if (target !== 'local' && !ov.remoteBackends.some((b) => b.id === target)) {
        target = 'local';
        activeBackendRef.current = 'local';
        setActiveBackendIdState('local');
      }

      if (ov.mihomo.running || target !== 'local') {
        await refreshMihomoConfig(target);
      } else {
        configSeqRef.current += 1;
        setMihomoConfig(null);
      }
    } catch (err) {
      if (seq !== allSeqRef.current) return;
      if (err instanceof ApiError && err.status === 401) {
        setAuth((prev) => (prev ? { ...prev, authenticated: false } : prev));
        setOverview(null);
        setMihomoConfig(null);
      } else {
        setInitError(err instanceof Error ? err.message : '无法连接到 glash 控制面');
      }
    } finally {
      if (seq === allSeqRef.current) {
        setLoading(false);
      }
    }
  }, [refreshMihomoConfig]);

  useEffect(() => {
    setUnauthorizedHandler(() => {
      configSeqRef.current += 1;
      setOverview(null);
      setMihomoConfig(null);
      setAuth((prev) =>
        prev
          ? { ...prev, authenticated: false }
          : {
              authEnabled: true,
              authenticated: false,
              initialized: true,
              mode: 'managed',
              readOnly: false,
              version: '',
            },
      );
    });
    return () => setUnauthorizedHandler(null);
  }, []);

  useEffect(() => {
    void refreshAll();
  }, [refreshAll]);

  useEffect(() => {
    if (!auth?.authenticated || !auth?.initialized) return;
    if (activeBackendId !== 'local' || overview?.mihomo.running) {
      void refreshMihomoConfig(activeBackendId);
    } else {
      setMihomoConfig(null);
    }
  }, [activeBackendId, auth?.authenticated, auth?.initialized, overview?.mihomo.running, refreshMihomoConfig]);

  useEffect(() => {
    if (!auth?.authenticated || !auth?.initialized) return;
    const poll = async () => {
      if (document.visibilityState === 'hidden') return;
      try {
        const ov = await glashApi.overview();
        setOverview(ov);
        let target = activeBackendRef.current;
        if (target !== 'local' && !ov.remoteBackends.some((b) => b.id === target)) {
          target = 'local';
          activeBackendRef.current = 'local';
          setActiveBackendIdState('local');
        }
        if (ov.mihomo.running || target !== 'local') {
          await refreshMihomoConfig(target);
        } else {
          configSeqRef.current += 1;
          setMihomoConfig(null);
        }
      } catch {
        // 401 is handled globally by http.ts; transient errors ignored during background poll
      }
    };
    const timer = window.setInterval(() => void poll(), 10000);
    const onVisible = () => {
      if (document.visibilityState === 'visible') void poll();
    };
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [auth?.authenticated, auth?.initialized, refreshMihomoConfig]);

  const logout = useCallback(async () => {
    try {
      await glashApi.logout();
    } finally {
      configSeqRef.current += 1;
      setOverview(null);
      setMihomoConfig(null);
      await refreshAll();
    }
  }, [refreshAll]);

  const value = useMemo(
    () => ({
      loading,
      initError,
      auth,
      overview,
      activeBackendId,
      setActiveBackendId,
      mihomoConfig,
      patchMihomoConfigLocal,
      settingsVersion,
      notifySettingsChanged,
      refreshAll,
      refreshMihomoConfig: () => refreshMihomoConfig(activeBackendRef.current),
      logout,
    }),
    [
      loading,
      initError,
      auth,
      overview,
      activeBackendId,
      setActiveBackendId,
      mihomoConfig,
      patchMihomoConfigLocal,
      settingsVersion,
      notifySettingsChanged,
      refreshAll,
      refreshMihomoConfig,
      logout,
    ],
  );

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useAppSession() {
  const ctx = useContext(SessionContext);
  if (!ctx) throw new Error('useAppSession must be used within AppSessionProvider');
  return ctx;
}
