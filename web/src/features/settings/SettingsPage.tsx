import { Save } from 'lucide-react';
import { useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { PageHeader } from '@/components/ui/PageHeader';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { DnsSettingsForm } from '@/features/settings/DnsSettingsForm';
import { GeneralSettingsForm } from '@/features/settings/GeneralSettingsForm';
import { MaintenancePanel } from '@/features/settings/MaintenancePanel';
import { SecurityBackendsForm } from '@/features/settings/SecurityBackendsForm';
import { TunSettingsForm } from '@/features/settings/TunSettingsForm';
import type { Settings } from '@/types/glash';

export type SettingsTab = 'general' | 'dns' | 'tun' | 'security' | 'maintenance';

const TABS: { value: SettingsTab; label: string }[] = [
  { value: 'general', label: '基础与端口' },
  { value: 'dns', label: 'DNS' },
  { value: 'tun', label: 'TUN 模式' },
  { value: 'security', label: '安全与远端' },
  { value: 'maintenance', label: '系统维护' },
];

interface SettingsPageProps {
  activeTab?: SettingsTab;
  onTabChange?: (tab: SettingsTab) => void;
}

export function SettingsPage({ activeTab, onTabChange }: SettingsPageProps = {}) {
  const { overview, mihomoConfig, refreshAll } = useAppSession();
  const { push } = useToast();
  const [innerTab, setInnerTab] = useState<SettingsTab>('general');
  const [settings, setSettings] = useState<Settings | null>(null);
  const [saving, setSaving] = useState(false);

  const tab = activeTab ?? innerTab;
  const setTab = onTabChange ?? setInnerTab;
  const readOnly = Boolean(overview?.readOnly);

  useEffect(() => {
    void glashApi
      .getSettings()
      .then(setSettings)
      .catch((err) => push('err', err instanceof Error ? err.message : '加载设置失败'));
  }, [push]);

  const persistSettings = async (target: Settings, okMessage: string) => {
    setSaving(true);
    try {
      const saved = await glashApi.saveSettings(target);
      setSettings(saved);
      await refreshAll();
      push('ok', okMessage);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '保存设置失败');
    } finally {
      setSaving(false);
    }
  };

  const handleSave = () => {
    if (!settings) return;
    void persistSettings(settings, '设置已持久化保存并热重载生效');
  };

  if (!settings) {
    return <div className="surface-card p-6 text-sm text-quiet">正在加载持久化配置...</div>;
  }

  return (
    <div className="space-y-4">
      <PageHeader
        title="持久化设置"
        subtitle="所有设置均落盘保存并在订阅更新时持续生效，告别繁琐的 Docker 环境变量"
        actions={
          !readOnly ? (
            <Button variant="primary" size="sm" disabled={saving} onClick={() => void handleSave()}>
              <Save className="w-3.5 h-3.5" />
              {saving ? '校验并热重载中...' : '保存全部设置'}
            </Button>
          ) : null
        }
      />

      <div className="overflow-x-auto pb-1">
        <SegmentedControl options={TABS} value={tab} onChange={setTab} />
      </div>

      {tab === 'general' ? (
        <GeneralSettingsForm settings={settings} readOnly={readOnly} onChange={setSettings} />
      ) : null}
      {tab === 'dns' ? (
        <DnsSettingsForm settings={settings} readOnly={readOnly} onChange={setSettings} />
      ) : null}
      {tab === 'tun' ? (
        <TunSettingsForm
          settings={settings}
          diagnostics={overview?.diagnostics}
          runtimeTunEnabled={Boolean(mihomoConfig?.tun?.enable)}
          runtimeStack={mihomoConfig?.tun?.stack}
          readOnly={readOnly}
          saving={saving}
          onChange={setSettings}
          onApplyNow={(next, msg) => void persistSettings(next, msg)}
        />
      ) : null}
      {tab === 'security' ? (
        <SecurityBackendsForm settings={settings} readOnly={readOnly} onChange={setSettings} />
      ) : null}
      {tab === 'maintenance' ? (
        <MaintenancePanel settings={settings} readOnly={readOnly} onChange={setSettings} />
      ) : null}
    </div>
  );
}
