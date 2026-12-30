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
import { opsApi } from '@/api/ops';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { installAndroidApk } from '@/lib/androidBridge';
import type { AppUpdateInfo } from '@/types/ops';

interface AppUpdateContextValue {
  info: AppUpdateInfo | null;
  checking: boolean;
  upgrading: boolean;
  restarting: boolean;
  error: string | null;
  checkUpdate: (opts?: { force?: boolean; silent?: boolean }) => Promise<AppUpdateInfo | null>;
  upgradeApp: () => Promise<boolean>;
  triggerWatchtower: () => Promise<boolean>;
}

const AppUpdateContext = createContext<AppUpdateContextValue | null>(null);

function normalizeVer(v: string | undefined): string {
  const s = (v ?? '').trim();
  if (!s) return '';
  return s.startsWith('v') ? s : `v${s}`;
}

export function AppUpdateProvider({ children }: { children: ReactNode }) {
  const { auth, activeBackendId } = useAppSession();
  const { push } = useToast();
  const [info, setInfo] = useState<AppUpdateInfo | null>(null);
  const [checking, setChecking] = useState(false);
  const [upgrading, setUpgrading] = useState(false);
  const [restarting, setRestarting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const autoCheckedRef = useRef(false);
  const disposedRef = useRef(false);
  const pollTimerRef = useRef<number | null>(null);
  const infoRef = useRef<AppUpdateInfo | null>(null);
  const busyRef = useRef({ checking: false, upgrading: false, restarting: false });
  infoRef.current = info;

  const stopPolling = useCallback(() => {
    if (pollTimerRef.current !== null) {
      window.clearTimeout(pollTimerRef.current);
      pollTimerRef.current = null;
    }
  }, []);

  useEffect(() => {
    disposedRef.current = false;
    return () => {
      disposedRef.current = true;
      stopPolling();
    };
  }, [stopPolling]);

  const waitForRestartAndReload = useCallback(
    (previousVersion: string, expectedVersion: string, opts?: { maxWaitMs?: number; onlineOnlyMessage?: string }) => {
      stopPolling();
      busyRef.current.restarting = true;
      setRestarting(true);
      const prevNorm = normalizeVer(previousVersion);
      const targetNorm = normalizeVer(expectedVersion);
      const maxWaitMs = opts?.maxWaitMs ?? 45_000;
      const startedAt = Date.now();
      let sawOffline = false;

      const poll = async () => {
        if (disposedRef.current) return;
        if (Date.now() - startedAt > maxWaitMs) {
          busyRef.current.restarting = false;
          setRestarting(false);
          if (!sawOffline && opts?.onlineOnlyMessage) {
            push('ok', opts.onlineOnlyMessage);
          } else {
            push('warn', '等待新版本就绪超时，请手动刷新页面确认版本状态');
          }
          return;
        }
        try {
          const st = await glashApi.authStatus();
          if (disposedRef.current) return;
          const runningNorm = normalizeVer(st.version);
          const versionSwitched =
            (targetNorm && targetNorm !== 'vlatest' && runningNorm === targetNorm) ||
            (prevNorm && runningNorm && runningNorm !== prevNorm);
          if (versionSwitched || (sawOffline && Date.now() - startedAt > 2000)) {
            window.location.reload();
            return;
          }
        } catch {
          sawOffline = true;
        }
        if (!disposedRef.current) {
          pollTimerRef.current = window.setTimeout(() => void poll(), 1200);
        }
      };

      pollTimerRef.current = window.setTimeout(() => void poll(), 1200);
    },
    [push, stopPolling],
  );

  const checkUpdate = useCallback(
    async ({ force = false, silent = false } = {}): Promise<AppUpdateInfo | null> => {
      if (busyRef.current.checking || busyRef.current.upgrading || busyRef.current.restarting) {
        return infoRef.current;
      }
      busyRef.current.checking = true;
      setChecking(true);
      if (!silent) setError(null);
      try {
        const res = await opsApi.checkAppUpdate(force);
        if (disposedRef.current) return res;
        setInfo(res);
        setError(null);
        if (!silent) {
          if (res.updateAvailable) {
            push('info', `发现 glash 新版本 ${res.latestVersion}`);
          } else {
            push('ok', `glash 已是最新版本 (${res.currentVersion || res.latestVersion})`);
          }
        }
        return res;
      } catch (err) {
        if (disposedRef.current) return null;
        const msg = err instanceof Error ? err.message : '检测 glash 更新失败';
        setError(msg);
        if (!silent) push('err', msg);
        return null;
      } finally {
        busyRef.current.checking = false;
        if (!disposedRef.current) setChecking(false);
      }
    },
    [push],
  );

  const upgradeApp = useCallback(async (): Promise<boolean> => {
    if (busyRef.current.upgrading || busyRef.current.restarting) return false;
    busyRef.current.upgrading = true;
    setUpgrading(true);
    setError(null);
    try {
      const res = await opsApi.upgradeApp();
      if (disposedRef.current) return true;
      if (res.appUpdate) setInfo(res.appUpdate);
      if (!res.upgraded) {
        push('ok', res.message || `glash 已是最新版本 (${res.targetVersion})`);
        return true;
      }
      if (res.method === 'android-apk') {
        const launched = Boolean(res.downloadedPath && installAndroidApk(res.downloadedPath));
        if (launched) {
          push('ok', res.message || 'APK 校验完成，正在拉起系统安装器...');
        } else {
          push('warn', 'APK 已下载完成，请前往 GitHub Release 或系统文件管理器手动安装');
        }
        return true;
      }
      if (res.method === 'desktop-installer') {
        push('ok', res.message || '安装包已下载并打开，请按提示完成更新');
        return true;
      }
      push('info', res.message || `正在平滑切换至 ${res.targetVersion}，页面将自动刷新...`);
      if (res.restarting) {
        waitForRestartAndReload(res.previousVersion, res.targetVersion);
      }
      return true;
    } catch (err) {
      if (disposedRef.current) return false;
      const msg = err instanceof Error ? err.message : '在线更新 glash 失败';
      setError(msg);
      push('err', msg);
      return false;
    } finally {
      busyRef.current.upgrading = false;
      if (!disposedRef.current) setUpgrading(false);
    }
  }, [push, waitForRestartAndReload]);

  const triggerWatchtower = useCallback(async (): Promise<boolean> => {
    if (busyRef.current.upgrading || busyRef.current.restarting) return false;
    busyRef.current.upgrading = true;
    setUpgrading(true);
    setError(null);
    const prevVer = infoRef.current?.currentVersion || auth?.version || '';
    try {
      const res = await opsApi.triggerWatchtower();
      if (disposedRef.current) return true;
      push('info', res.message || '已触发 Watchtower 镜像更新，正在确认容器状态...');
      // Synchronous Watchtower /v1/update returns 200 OK immediately when no newer image exists;
      // use a short grace poll (8s) so the UI does not appear stuck if no container recreate occurs.
      waitForRestartAndReload(prevVer, 'latest', {
        maxWaitMs: 8_000,
        onlineOnlyMessage: 'Watchtower 已完成镜像检查（当前已是最新镜像或正在后台更新）',
      });
      return true;
    } catch (err) {
      if (disposedRef.current) return false;
      const msg = err instanceof Error ? err.message : '触发 Watchtower 更新失败';
      if (err instanceof TypeError || /failed to fetch|network|load failed/i.test(msg)) {
        push('info', '容器可能正在被 Watchtower 重建，正在等待控制面恢复...');
        waitForRestartAndReload(prevVer, 'latest', { maxWaitMs: 60_000 });
        return true;
      }
      setError(msg);
      push('err', msg);
      return false;
    } finally {
      busyRef.current.upgrading = false;
      if (!disposedRef.current) setUpgrading(false);
    }
  }, [auth?.version, push, waitForRestartAndReload]);

  useEffect(() => {
    if (!auth?.authenticated || !auth?.initialized || activeBackendId !== 'local') return;
    if (autoCheckedRef.current) return;
    autoCheckedRef.current = true;
    void checkUpdate({ force: false, silent: true });
  }, [auth?.authenticated, auth?.initialized, activeBackendId, checkUpdate]);

  const value = useMemo(
    () => ({
      info,
      checking,
      upgrading,
      restarting,
      error,
      checkUpdate,
      upgradeApp,
      triggerWatchtower,
    }),
    [info, checking, upgrading, restarting, error, checkUpdate, upgradeApp, triggerWatchtower],
  );

  return <AppUpdateContext.Provider value={value}>{children}</AppUpdateContext.Provider>;
}

export function useAppUpdate() {
  const ctx = useContext(AppUpdateContext);
  if (!ctx) throw new Error('useAppUpdate must be used within AppUpdateProvider');
  return ctx;
}
