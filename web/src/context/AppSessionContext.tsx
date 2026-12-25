import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { glashApi } from '@/api/glash';
import { ApiError } from '@/api/http';
import { mihomoApi } from '@/api/mihomo';
import type { AuthStatus, Overview } from '@/types/glash';
import type { MihomoConfig } from '@/types/mihomo';

interface SessionContextValue {
  loading: boolean;
  auth: AuthStatus | null;
  overview: Overview | null;
  activeBackendId: string;
  setActiveBackendId: (id: string) => void;
  mihomoConfig: MihomoConfig | null;
  refreshAll: () => Promise<void>;
  refreshMihomoConfig: () => Promise<void>;
  logout: () => Promise<void>;
}

const SessionContext = createContext<SessionContextValue | null>(null);

export function AppSessionProvider({ children }: { children: ReactNode }) {
  const [loading, setLoading] = useState(true);
  const [auth, setAuth] = useState<AuthStatus | null>(null);
  const [overview, setOverview] = useState<Overview | null>(null);
  const [activeBackendId, setActiveBackendId] = useState('local');
  const [mihomoConfig, setMihomoConfig] = useState<MihomoConfig | null>(null);

  const refreshMihomoConfig = useCallback(async (backendId?: string) => {
    const target = backendId ?? activeBackendId;
    try {
      const cfg = await mihomoApi.getConfigs(target);
      setMihomoConfig(cfg);
    } catch {
      setMihomoConfig(null);
    }
  }, [activeBackendId]);

  const refreshAll = useCallback(async () => {
    try {
      const status = await glashApi.authStatus();
      setAuth(status);
      if (!status.authenticated || !status.initialized) {
        setOverview(null);
        setMihomoConfig(null);
        return;
      }
      const ov = await glashApi.overview();
      setOverview(ov);
      if (ov.mihomo.running || activeBackendId !== 'local') {
        await refreshMihomoConfig(activeBackendId);
      } else {
        setMihomoConfig(null);
      }
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setAuth((prev) => (prev ? { ...prev, authenticated: false } : prev));
      }
    } finally {
      setLoading(false);
    }
  }, [activeBackendId, refreshMihomoConfig]);

  useEffect(() => {
    void refreshAll();
  }, [refreshAll]);

  useEffect(() => {
    if (!auth?.authenticated || !auth?.initialized) return;
    const timer = window.setInterval(() => {
      void glashApi.overview().then(setOverview).catch(() => {});
    }, 10000);
    return () => window.clearInterval(timer);
  }, [auth?.authenticated, auth?.initialized]);

  const logout = useCallback(async () => {
    await glashApi.logout();
    setOverview(null);
    setMihomoConfig(null);
    await refreshAll();
  }, [refreshAll]);

  const value = useMemo(
    () => ({
      loading,
      auth,
      overview,
      activeBackendId,
      setActiveBackendId,
      mihomoConfig,
      refreshAll,
      refreshMihomoConfig: () => refreshMihomoConfig(activeBackendId),
      logout,
    }),
    [loading, auth, overview, activeBackendId, mihomoConfig, refreshAll, refreshMihomoConfig, logout],
  );

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useAppSession() {
  const ctx = useContext(SessionContext);
  if (!ctx) throw new Error('useAppSession must be used within AppSessionProvider');
  return ctx;
}
