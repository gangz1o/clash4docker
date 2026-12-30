import { AlertTriangle, RefreshCw, Save } from 'lucide-react';
import { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { Skeleton } from '@/components/ui/Skeleton';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { DnsSettingsForm } from '@/features/settings/DnsSettingsForm';
import { GeneralSettingsForm } from '@/features/settings/GeneralSettingsForm';
import { MaintenancePanel } from '@/features/settings/MaintenancePanel';

const LazyHomeGatewayPanel = lazy(() =>
  import('@/features/settings/HomeGatewayPanel').then((m) => ({ default: m.HomeGatewayPanel })),
);
const LazyWebDAVPanel = lazy(() =>
  import('@/features/settings/WebDAVPanel').then((m) => ({ default: m.WebDAVPanel })),
);
import { McpSettingsForm } from '@/features/settings/McpSettingsForm';
import { NotifySettingsForm } from '@/features/settings/NotifySettingsForm';
import { SecurityBackendsForm } from '@/features/settings/SecurityBackendsForm';
import { SettingsNav } from '@/features/settings/SettingsNav';
import { SnifferSmartForm } from '@/features/settings/SnifferSmartForm';
import { TunSettingsForm } from '@/features/settings/TunSettingsForm';
import { buildSaveFeedback, validateSettings, type SettingsTab } from '@/features/settings/settingsValidation';
import type { Settings } from '@/types/glash';
export type { SettingsTab };

interface SettingsPageProps {
  activeTab?: SettingsTab;
  onTabChange?: (tab: SettingsTab) => void;
  onDirtyChange?: (dirty: boolean) => void;
}

export function SettingsPage({ activeTab, onTabChange, onDirtyChange }: SettingsPageProps = {}) {
  const { overview, mihomoConfig, settingsVersion, refreshAll } = useAppSession();
  const { push } = useToast();
  const [innerTab, setInnerTab] = useState<SettingsTab>('general');
  const [settings, setSettings] = useState<Settings | null>(null);
  const [baseline, setBaseline] = useState<Settings | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [saving, setSaving] = useState(false);
  const [webdavDirty, setWebdavDirty] = useState(false);
  const [confirmClearSecret, setConfirmClearSecret] = useState(false);

  const tab = activeTab ?? innerTab;
  const setTab = onTabChange ?? setInnerTab;
  const readOnly = Boolean(overview?.readOnly);
  const proxyRunning = Boolean(overview?.mihomo.running);
  const onDirtyChangeRef = useRef(onDirtyChange);
  onDirtyChangeRef.current = onDirtyChange;

  const loadSettings = useCallback(async () => {
    setLoading(true);
    setLoadError('');
    try {
      const data = await glashApi.getSettings();
      setSettings(data);
      setBaseline(data);
    } catch (err) {
      const msg = err instanceof Error ? err.message : '加载设置失败';
      setLoadError(msg);
      push('err', msg);
    } finally {
      setLoading(false);
    }
  }, [push]);

  useEffect(() => { void loadSettings(); }, [loadSettings, settingsVersion]);

  const isDirty = useMemo(
    () => Boolean(settings && baseline && JSON.stringify(settings) !== JSON.stringify(baseline)),
    [settings, baseline],
  );

  const anyDirty = isDirty || (tab === 'webdav' && webdavDirty);
  useEffect(() => {
    onDirtyChangeRef.current?.(anyDirty);
    return () => onDirtyChangeRef.current?.(false);
  }, [anyDirty]);

  useEffect(() => {
    if (!anyDirty) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => { e.preventDefault(); e.returnValue = ''; };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [anyDirty]);

  const persistSettings = async (target: Settings, okMessage: string) => {
    setSaving(true);
    try {
      const saved = await glashApi.saveSettings(target);
      setSettings(saved);
      setBaseline(saved);
      await refreshAll();
      push('ok', okMessage);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存设置失败');
    } finally {
      setSaving(false);
    }
  };

  const applyTunOnly = async (tunPatch: Partial<Settings['tun']>, okMessage: string) => {
    setSaving(true);
    try {
      const latest = await glashApi.getSettings();
      const saved = await glashApi.saveSettings({ ...latest, tun: { ...latest.tun, ...tunPatch } });
      setBaseline(saved);
      setSettings((prev) => (prev ? { ...prev, tun: saved.tun } : saved));
      await refreshAll();
      push('ok', okMessage);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '切换 TUN 失败');
    } finally {
      setSaving(false);
    }
  };

  const handleSave = () => {
    if (!settings) return;
    const errors = validateSettings(settings);
    if (errors.length > 0) { push('err', errors[0]); return; }
    if (baseline?.secret && !settings.secret.trim()) { setConfirmClearSecret(true); return; }
    void persistSettings(settings, buildSaveFeedback(baseline, settings, proxyRunning));
  };

  if (loading && !settings) {
    return <Card className="p-6 space-y-3"><Skeleton className="h-5 w-36" /><Skeleton className="h-24 w-full" /></Card>;
  }

  if (!settings) {
    return (
      <Card className="p-6 space-y-3">
        <div className="flex items-center gap-2 text-sm font-medium text-st-err-tx">
          <AlertTriangle className="w-4 h-4 shrink-0" />加载设置失败
        </div>
        {loadError ? <div className="text-xs mono text-ink-2">{loadError}</div> : null}
        <Button size="sm" variant="primary" onClick={() => void loadSettings()}>
          <RefreshCw className="w-3.5 h-3.5" />重新加载
        </Button>
      </Card>
    );
  }

  return (
    <div className="space-y-4 min-w-0">
      <div className="flex items-center justify-between gap-2 flex-nowrap min-w-0">
        <h1 className="text-lg sm:text-xl font-semibold tracking-[-0.03em] text-ink m-0 whitespace-nowrap truncate">设置</h1>
        {!readOnly && tab !== 'home' && tab !== 'webdav' ? (
          <Button variant="primary" size="sm" disabled={saving} onClick={handleSave} className="shrink-0">
            <Save className="w-3.5 h-3.5" />
            {saving ? '保存中...' : '保存设置'}
          </Button>
        ) : null}
      </div>

      <div className="space-y-4 xl:space-y-0 xl:grid xl:grid-cols-[212px_minmax(0,1fr)] xl:gap-5 xl:items-start">
        <SettingsNav value={tab} onChange={setTab} />

        <div className="min-w-0 space-y-4">
          {tab === 'general' ? <GeneralSettingsForm settings={settings} readOnly={readOnly} onChange={setSettings} /> : null}
      {tab === 'dns' ? <DnsSettingsForm settings={settings} readOnly={readOnly} onChange={setSettings} /> : null}
      {tab === 'tun' ? (
        <TunSettingsForm
          settings={settings}
          diagnostics={overview?.diagnostics}
          runtimeTunEnabled={Boolean(mihomoConfig?.tun?.enable)}
          runtimeStack={mihomoConfig?.tun?.stack}
          readOnly={readOnly}
          saving={saving}
          onChange={setSettings}
          onApplyTunOnly={(patch, msg) => void applyTunOnly(patch, msg)}
        />
      ) : null}
      {tab === 'home' ? (
        <Suspense fallback={<Card className="p-6 space-y-3"><Skeleton className="h-5 w-40" /><Skeleton className="h-28 w-full" /></Card>}>
          <LazyHomeGatewayPanel readOnly={readOnly} />
        </Suspense>
      ) : null}
      {tab === 'sniffer' ? <SnifferSmartForm settings={settings} readOnly={readOnly} onChange={setSettings} /> : null}
      {tab === 'notify' ? <NotifySettingsForm settings={settings} readOnly={readOnly} onChange={setSettings} /> : null}
      {tab === 'mcp' ? (
        <McpSettingsForm
          settings={settings}
          savedMcp={baseline?.mcp}
          readOnly={readOnly}
          onChange={setSettings}
          onTokenRotated={(m) => {
            setSettings((p) => (p ? { ...p, mcp: { ...(p.mcp ?? m), token: m.token } } : p));
            setBaseline((p) => (p ? { ...p, mcp: m } : p));
          }}
        />
      ) : null}
      {tab === 'security' ? (
        <SecurityBackendsForm
          settings={settings}
          savedBackendIds={new Set((baseline?.remoteBackends ?? []).map((b) => b.id))}
          readOnly={readOnly}
          onChange={setSettings}
        />
      ) : null}
      {tab === 'webdav' ? (
        <Suspense fallback={<Card className="p-6 space-y-3"><Skeleton className="h-5 w-40" /><Skeleton className="h-28 w-full" /></Card>}>
          <LazyWebDAVPanel readOnly={readOnly} onReloadSettings={() => void loadSettings()} onDirtyChange={setWebdavDirty} />
        </Suspense>
      ) : null}
      {tab === 'maintenance' ? (
        <MaintenancePanel
          settings={settings}
          savedWatchtowerUrl={baseline?.autoUpdate?.watchtowerUrl ?? ''}
          readOnly={readOnly}
          onChange={setSettings}
          onGeodataUpdated={(lastUpdatedAt) => {
            setSettings((p) => (p ? { ...p, geodata: { ...p.geodata, lastUpdatedAt } } : p));
            setBaseline((p) => (p ? { ...p, geodata: { ...p.geodata, lastUpdatedAt } } : p));
          }}
          onReloadSettings={() => void loadSettings()}
          onOpenWebDAV={() => setTab('webdav')}
        />
      ) : null}

          {isDirty && !readOnly ? (
            <div className="sticky bottom-[calc(5.25rem+var(--safe-bottom,env(safe-area-inset-bottom,0px)))] lg:bottom-5 z-20 flex justify-center pointer-events-none pt-1">
              <div className="pointer-events-auto inline-flex flex-nowrap items-center gap-2 sm:gap-2.5 pl-3.5 sm:pl-4 pr-1.5 py-1.5 max-w-full rounded-pill bg-card/96 shadow-dialog">
                <span className="inline-flex items-center gap-1.5 sm:gap-2 text-xs font-medium text-ink whitespace-nowrap shrink-0">
                  <span className="w-2 h-2 rounded-full bg-st-warn-dot shrink-0" aria-hidden="true" />有未保存更改
                </span>
                <Button size="xs" variant="ghost" disabled={saving} onClick={() => baseline && setSettings(baseline)} className="shrink-0">放弃</Button>
                <Button variant="primary" size="xs" disabled={saving} onClick={handleSave} className="shrink-0">
                  <Save className="w-3.5 h-3.5" />{saving ? '保存中...' : '保存设置'}
                </Button>
              </div>
            </div>
          ) : null}
        </div>
      </div>

      <ConfirmDialog
        open={confirmClearSecret}
        title="清空访问密钥？"
        description="清空后任何能访问此端口的设备均可免密登录并修改配置。"
        confirmText="确认清空"
        tone="danger"
        busy={saving}
        onCancel={() => setConfirmClearSecret(false)}
        onConfirm={() => { setConfirmClearSecret(false); void persistSettings(settings, buildSaveFeedback(baseline, settings, proxyRunning)); }}
      />
    </div>
  );
}
