import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { webdavApi } from '@/api/webdav';
import { useAppSession } from '@/context/AppSessionContext';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import type { WebDAVConfig, WebDAVRemoteBackupItem, WebDAVStatusReport } from '@/types/webdav';

function isConfigEqual(a: WebDAVConfig, b: WebDAVConfig): boolean {
  if (
    a.enabled !== b.enabled ||
    a.url !== b.url ||
    a.username !== b.username ||
    a.password !== b.password ||
    a.remoteDir !== b.remoteDir ||
    a.deviceName !== b.deviceName ||
    a.proxyMode !== b.proxyMode ||
    Boolean(a.insecureSkipVerify) !== Boolean(b.insecureSkipVerify) ||
    a.encryptionEnabled !== b.encryptionEnabled ||
    a.encryptionPass !== b.encryptionPass ||
    a.autoSyncCron !== b.autoSyncCron ||
    a.autoPushOnChange !== b.autoPushOnChange ||
    a.autoPushDebounce !== b.autoPushDebounce ||
    a.autoBackupCron !== b.autoBackupCron ||
    a.maxBackups !== b.maxBackups
  ) {
    return false;
  }
  const sa = a.scope;
  const sb = b.scope;
  return (
    sa.profiles === sb.profiles &&
    sa.overrides === sb.overrides &&
    sa.autoSwitch === sb.autoSwitch &&
    sa.proxyIcons === sb.proxyIcons &&
    sa.plugins === sb.plugins &&
    sa.dnsAndSniffer === sb.dnsAndSniffer &&
    sa.notify === sb.notify &&
    sa.generalAndPorts === sb.generalAndPorts &&
    sa.tunAndHome === sb.tunAndHome &&
    sa.securityAndMcp === sb.securityAndMcp
  );
}

export function useWebDAVController(
  onReloadSettings?: () => void,
  onDirtyChange?: (dirty: boolean) => void,
) {
  const { refreshAll, notifySettingsChanged } = useAppSession();
  const { push } = useToast();
  const confirm = useConfirm();

  const [report, setReport] = useState<WebDAVStatusReport | null>(null);
  const [draft, setDraft] = useState<WebDAVConfig | null>(null);
  const [backups, setBackups] = useState<WebDAVRemoteBackupItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [probing, setProbing] = useState(false);
  const [testing, setTesting] = useState(false);
  const [saving, setSaving] = useState(false);
  const [syncAction, setSyncAction] = useState('');
  const [loadingBackups, setLoadingBackups] = useState(false);
  const [creatingBackup, setCreatingBackup] = useState(false);
  const [restoringPath, setRestoringPath] = useState('');
  const [deletingPath, setDeletingPath] = useState('');

  const mountedRef = useRef(true);
  const loadAbortRef = useRef<AbortController | null>(null);
  const onDirtyRef = useRef(onDirtyChange);
  onDirtyRef.current = onDirtyChange;

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      loadAbortRef.current?.abort();
    };
  }, []);

  const applyReport = useCallback((rep: WebDAVStatusReport, resetDraft = true) => {
    setReport(rep);
    if (resetDraft) setDraft(rep.config);
    if (rep.backups) setBackups(rep.backups);
  }, []);

  const load = useCallback(async (probe = false) => {
    loadAbortRef.current?.abort();
    const ctrl = new AbortController();
    loadAbortRef.current = ctrl;
    if (probe) setProbing(true); else setLoading(true);
    try {
      const rep = await webdavApi.getStatus(probe, ctrl.signal);
      if (!mountedRef.current || ctrl.signal.aborted) return;
      applyReport(rep, !probe);
      if (probe) {
        if (rep.probeError) push('err', rep.probeError);
        else push('ok', rep.statusMessage || '云端状态已刷新');
      }
    } catch (err) {
      if (!mountedRef.current || ctrl.signal.aborted) return;
      push('err', err instanceof Error ? err.message : '加载 WebDAV 配置失败');
    } finally {
      if (mountedRef.current && loadAbortRef.current === ctrl) {
        setLoading(false);
        setProbing(false);
      }
    }
  }, [applyReport, push]);

  useEffect(() => { void load(false); }, [load]);

  const isDirty = useMemo(
    () => Boolean(draft && report && !isConfigEqual(draft, report.config)),
    [draft, report],
  );

  useEffect(() => {
    onDirtyRef.current?.(isDirty);
    return () => onDirtyRef.current?.(false);
  }, [isDirty]);

  const handleSave = async () => {
    if (!draft) return;
    setSaving(true);
    try {
      const rep = await webdavApi.saveConfig(draft);
      if (!mountedRef.current) return;
      applyReport(rep, true);
      push('ok', 'WebDAV 同步配置已保存');
      if (rep.config.enabled && rep.config.url.trim()) void load(true);
    } catch (err) {
      if (mountedRef.current) push('err', err instanceof Error ? err.message : '保存配置失败');
    } finally {
      if (mountedRef.current) setSaving(false);
    }
  };

  const handleTest = async () => {
    if (!draft) return;
    setTesting(true);
    try {
      await webdavApi.testConnection(draft);
      if (mountedRef.current) push('ok', 'WebDAV 连接与目录权限校验通过');
    } catch (err) {
      if (mountedRef.current) push('err', err instanceof Error ? err.message : '连接测试失败');
    } finally {
      if (mountedRef.current) setTesting(false);
    }
  };

  const handleSync = async (action: 'auto' | 'push' | 'pull' | 'force_push' | 'force_pull') => {
    if (action === 'force_pull' || action === 'force_push') {
      const ok = await confirm({
        title: action === 'force_pull' ? '以云端配置覆盖本机？' : '以本机配置覆盖云端？',
        description: action === 'force_pull'
          ? '将按已勾选的同步范围拉取云端配置，覆盖前会自动保存本地快照。'
          : '将强制推送本机配置到云端并递增版本号，其他设备下次同步将拉取此版本。',
        confirmText: action === 'force_pull' ? '确认覆盖本机' : '确认覆盖云端',
        tone: 'warn',
      });
      if (!ok) return;
    }
    setSyncAction(action);
    try {
      const res = await webdavApi.sync(action);
      if (!mountedRef.current) return;
      applyReport(res.status, true);
      if (res.action === 'conflict') push('err', res.message);
      else {
        push('ok', res.message);
        if (res.action === 'pull') {
          notifySettingsChanged();
          onReloadSettings?.();
          await refreshAll();
        }
      }
    } catch (err) {
      if (mountedRef.current) push('err', err instanceof Error ? err.message : '同步失败');
    } finally {
      if (mountedRef.current) setSyncAction('');
    }
  };

  const handleRefreshBackups = async () => {
    setLoadingBackups(true);
    try {
      const cat = await webdavApi.listBackups();
      if (!mountedRef.current) return;
      setBackups(cat.backups ?? []);
      if (cat.syncManifest) setReport((p) => (p ? { ...p, remote: cat.syncManifest } : p));
    } catch (err) {
      if (mountedRef.current) push('err', err instanceof Error ? err.message : '获取备份列表失败');
    } finally {
      if (mountedRef.current) setLoadingBackups(false);
    }
  };

  const handleCreateBackup = async () => {
    setCreatingBackup(true);
    try {
      const item = await webdavApi.createBackup();
      if (!mountedRef.current) return;
      push('ok', `已创建云端备份：${item.name}`);
      await handleRefreshBackups();
      const rep = await webdavApi.getStatus(false);
      if (mountedRef.current) applyReport(rep, false);
    } catch (err) {
      if (mountedRef.current) push('err', err instanceof Error ? err.message : '创建备份失败');
    } finally {
      if (mountedRef.current) setCreatingBackup(false);
    }
  };

  const handleRestoreBackup = async (item: WebDAVRemoteBackupItem, mode: 'scoped' | 'full', pass: string): Promise<boolean> => {
    setRestoringPath(item.path);
    try {
      await webdavApi.restoreBackup(item.path, mode, pass);
      if (!mountedRef.current) return true;
      notifySettingsChanged();
      onReloadSettings?.();
      await refreshAll();
      push('ok', `已从「${item.name}」恢复配置`);
      await load(false);
      return true;
    } catch (err) {
      if (mountedRef.current) push('err', err instanceof Error ? err.message : '恢复备份失败');
      return false;
    } finally {
      if (mountedRef.current) setRestoringPath('');
    }
  };

  const handleDeleteBackup = async (item: WebDAVRemoteBackupItem) => {
    const ok = await confirm({
      title: '删除云端备份文件？',
      description: `将从 WebDAV 永久删除「${item.name}」，此操作不可撤销。`,
      confirmText: '确认删除',
      tone: 'danger',
    });
    if (!ok) return;
    setDeletingPath(item.path);
    try {
      await webdavApi.deleteBackup(item.path);
      if (!mountedRef.current) return;
      setBackups((prev) => prev.filter((b) => b.path !== item.path));
      push('ok', '已删除云端备份');
    } catch (err) {
      if (mountedRef.current) push('err', err instanceof Error ? err.message : '删除失败');
    } finally {
      if (mountedRef.current) setDeletingPath('');
    }
  };

  return {
    report, draft, setDraft, backups, loading, probing, testing, saving, syncAction,
    loadingBackups, creatingBackup, restoringPath, deletingPath, isDirty,
    load, handleSave, handleTest, handleSync, handleRefreshBackups,
    handleCreateBackup, handleRestoreBackup, handleDeleteBackup,
  };
}
