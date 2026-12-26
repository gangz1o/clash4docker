import { AlertTriangle, RefreshCw, Save } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { PageHeader } from '@/components/ui/PageHeader';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { Skeleton } from '@/components/ui/Skeleton';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { DnsSettingsForm } from '@/features/settings/DnsSettingsForm';
import { GeneralSettingsForm } from '@/features/settings/GeneralSettingsForm';
import { MaintenancePanel } from '@/features/settings/MaintenancePanel';
import { NotifySettingsForm } from '@/features/settings/NotifySettingsForm';
import { SecurityBackendsForm } from '@/features/settings/SecurityBackendsForm';
import { SnifferSmartForm } from '@/features/settings/SnifferSmartForm';
import { TunSettingsForm } from '@/features/settings/TunSettingsForm';
import { buildSaveFeedback, validateSettings } from '@/features/settings/settingsValidation';
import type { Settings } from '@/types/glash';

export type SettingsTab = 'general' | 'dns' | 'tun' | 'sniffer' | 'notify' | 'security' | 'maintenance';

const TABS: { value: SettingsTab; label: string }[] = [
  { value: 'general', label: '基础与端口' },
  { value: 'dns', label: 'DNS' },
  { value: 'tun', label: 'TUN 旁路由' },
  { value: 'sniffer', label: '嗅探与 Smart' },
  { value: 'notify', label: '通知告警' },
  { value: 'security', label: '安全与远端' },
  { value: 'maintenance', label: '系统维护' },
];

interface SettingsPageProps {
  activeTab?: SettingsTab;
  onTabChange?: (tab: SettingsTab) => void;
  onDirtyChange?: (dirty: boolean) => void;
}

export function SettingsPage({
  activeTab,
  onTabChange,
  onDirtyChange,
}: SettingsPageProps = {}) {
  const { overview, mihomoConfig, settingsVersion, refreshAll } = useAppSession();
  const { push } = useToast();
  const [innerTab, setInnerTab] = useState<SettingsTab>('general');
  const [settings, setSettings] = useState<Settings | null>(null);
  const [baseline, setBaseline] = useState<Settings | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [saving, setSaving] = useState(false);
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

  useEffect(() => {
    void loadSettings();
  }, [loadSettings, settingsVersion]);

  const isDirty = useMemo(() => {
    if (!settings || !baseline) return false;
    return JSON.stringify(settings) !== JSON.stringify(baseline);
  }, [settings, baseline]);

  useEffect(() => {
    onDirtyChangeRef.current?.(isDirty);
    return () => onDirtyChangeRef.current?.(false);
  }, [isDirty]);

  useEffect(() => {
    if (!isDirty) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [isDirty]);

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
      const target: Settings = {
        ...latest,
        tun: { ...latest.tun, ...tunPatch },
      };
      const saved = await glashApi.saveSettings(target);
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
    if (errors.length > 0) {
      push('err', errors[0]);
      return;
    }
    if (baseline?.secret && !settings.secret.trim()) {
      setConfirmClearSecret(true);
      return;
    }
    const msg = buildSaveFeedback(baseline, settings, proxyRunning);
    void persistSettings(settings, msg);
  };

  if (loading && !settings) {
    return <Card className="p-6 space-y-3"><Skeleton className="h-5 w-36" /><Skeleton className="h-24 w-full" /></Card>;
  }

  if (!settings) {
    return (
      <Card className="p-6 space-y-3">
        <div className="flex items-center gap-2 text-sm font-medium text-st-err-tx">
          <AlertTriangle className="w-4 h-4 shrink-0" />
          加载持久化设置失败
        </div>
        {loadError ? <div className="text-xs mono text-ink-2">{loadError}</div> : null}
        <div>
          <Button size="sm" variant="primary" onClick={() => void loadSettings()}>
            <RefreshCw className="w-3.5 h-3.5" />
            重新加载
          </Button>
        </div>
      </Card>
    );
  }

  return (
    <div className={`space-y-4 ${isDirty && !readOnly ? 'pb-14 lg:pb-0' : ''}`}>
      <PageHeader
        title="持久化设置"
        subtitle="所有设置均落盘保存并在订阅更新时持续生效，告别繁琐的 Docker 环境变量"
        actions={
          !readOnly ? (
            <div className="flex items-center gap-2">
              {isDirty ? <Badge tone="warn">有未保存更改</Badge> : null}
              <Button variant="primary" size="sm" disabled={saving} onClick={handleSave}>
                <Save className="w-3.5 h-3.5" />
                {saving ? '校验并热重载中...' : '保存全部设置'}
              </Button>
            </div>
          ) : null
        }
      />

      <div className="overflow-x-auto no-scrollbar pb-1">
        <SegmentedControl options={TABS} value={tab} onChange={setTab} />
      </div>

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
      {tab === 'sniffer' ? <SnifferSmartForm settings={settings} readOnly={readOnly} onChange={setSettings} /> : null}
      {tab === 'notify' ? <NotifySettingsForm settings={settings} readOnly={readOnly} onChange={setSettings} /> : null}
      {tab === 'security' ? (
        <SecurityBackendsForm
          settings={settings}
          savedBackendIds={new Set((baseline?.remoteBackends ?? []).map((b) => b.id))}
          readOnly={readOnly}
          onChange={setSettings}
        />
      ) : null}
      {tab === 'maintenance' ? (
        <MaintenancePanel
          settings={settings}
          savedWatchtowerUrl={baseline?.autoUpdate?.watchtowerUrl ?? ''}
          readOnly={readOnly}
          onChange={setSettings}
          onReloadSettings={() => void loadSettings()}
        />
      ) : null}

      {isDirty && !readOnly ? (
        <div className="lg:hidden fixed left-3 right-3 bottom-[calc(4.75rem+env(safe-area-inset-bottom,0px))] z-20 surface-card px-3.5 py-2.5 border-st-warn-bd flex items-center justify-between gap-2 shadow-popover">
          <Badge tone="warn" size="xs" dot>有未保存更改</Badge>
          <Button variant="primary" size="sm" disabled={saving} onClick={handleSave}>
            <Save className="w-3.5 h-3.5" />
            {saving ? '热重载中...' : '保存设置'}
          </Button>
        </div>
      ) : null}

      <ConfirmDialog
        open={confirmClearSecret}
        title="确认清空控制台访问密钥？"
        description="清空访问密钥后，任何能够访问当前端口的设备均可免密登录控制台并修改配置。若暴露在公网或不信任局域网，存在严重安全风险。"
        confirmText="确认清空并保存"
        tone="danger"
        busy={saving}
        onCancel={() => setConfirmClearSecret(false)}
        onConfirm={() => {
          setConfirmClearSecret(false);
          const msg = buildSaveFeedback(baseline, settings, proxyRunning);
          void persistSettings(settings, msg);
        }}
      />
    </div>
  );
}
