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
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import type { CoreUpdateInfo } from '@/types/mihomo';

interface CoreUpdateContextValue {
  info: CoreUpdateInfo | null;
  checking: boolean;
  upgrading: boolean;
  error: string | null;
  checkUpdate: (opts?: { force?: boolean; silent?: boolean }) => Promise<CoreUpdateInfo | null>;
  upgradeCore: () => Promise<boolean>;
}

const CoreUpdateContext = createContext<CoreUpdateContextValue | null>(null);

export function CoreUpdateProvider({ children }: { children: ReactNode }) {
  const { auth, activeBackendId, refreshAll } = useAppSession();
  const { push } = useToast();
  const [info, setInfo] = useState<CoreUpdateInfo | null>(null);
  const [checking, setChecking] = useState(false);
  const [upgrading, setUpgrading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const autoCheckedRef = useRef(false);
  const checkingRef = useRef(false);
  const upgradingRef = useRef(false);
  const infoRef = useRef<CoreUpdateInfo | null>(null);
  infoRef.current = info;
  const checkCtrlRef = useRef<AbortController | null>(null);

  useEffect(() => {
    return () => {
      checkCtrlRef.current?.abort();
      checkCtrlRef.current = null;
      checkingRef.current = false;
      autoCheckedRef.current = false;
    };
  }, []);

  const checkUpdate = useCallback(
    async ({ force = false, silent = false } = {}): Promise<CoreUpdateInfo | null> => {
      if (checkingRef.current || upgradingRef.current) return infoRef.current;
      checkCtrlRef.current?.abort();
      const ctrl = new AbortController();
      checkCtrlRef.current = ctrl;
      checkingRef.current = true;
      setChecking(true);
      if (!silent) setError(null);
      try {
        const res = await glashApi.checkCoreUpdate(force, ctrl.signal);
        if (ctrl.signal.aborted) return null;
        setInfo(res);
        setError(null);
        if (!silent) {
          if (res.updateAvailable) {
            push('info', `发现 Mihomo 新版本 ${res.latestVersion}`);
          } else {
            push('ok', `Mihomo 已是最新版本 (${res.currentVersion || res.latestVersion})`);
          }
        }
        return res;
      } catch (err) {
        if (ctrl.signal.aborted) return null;
        const msg = err instanceof Error ? err.message : '检测内核更新失败';
        setError(msg);
        if (!silent) push('err', msg);
        return null;
      } finally {
        if (checkCtrlRef.current === ctrl) {
          checkCtrlRef.current = null;
          checkingRef.current = false;
          setChecking(false);
        }
      }
    },
    [push],
  );

  const upgradeCore = useCallback(async (): Promise<boolean> => {
    if (upgradingRef.current) return false;
    upgradingRef.current = true;
    setUpgrading(true);
    setError(null);
    try {
      const res = await glashApi.upgradeCore();
      setInfo(res.coreUpdate);
      await refreshAll();
      if (res.upgraded) {
        push('ok', `Mihomo 内核已更新至 ${res.currentVersion}`);
      } else {
        push('ok', `Mihomo 已是最新版本 (${res.currentVersion})`);
      }
      return true;
    } catch (err) {
      const msg = err instanceof Error ? err.message : '在线更新内核失败';
      setError(msg);
      push('err', msg);
      return false;
    } finally {
      upgradingRef.current = false;
      setUpgrading(false);
    }
  }, [refreshAll, push]);

  useEffect(() => {
    if (!auth?.authenticated || !auth?.initialized || activeBackendId !== 'local') return;
    if (autoCheckedRef.current) return;
    autoCheckedRef.current = true;
    void checkUpdate({ force: false, silent: true });
  }, [auth?.authenticated, auth?.initialized, activeBackendId, checkUpdate]);

  const value = useMemo(
    () => ({ info, checking, upgrading, error, checkUpdate, upgradeCore }),
    [info, checking, upgrading, error, checkUpdate, upgradeCore],
  );

  return <CoreUpdateContext.Provider value={value}>{children}</CoreUpdateContext.Provider>;
}

export function useCoreUpdate() {
  const ctx = useContext(CoreUpdateContext);
  if (!ctx) throw new Error('useCoreUpdate must be used within CoreUpdateProvider');
  return ctx;
}
