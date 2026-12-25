import { Download, Globe, RotateCcw, Upload } from 'lucide-react';
import { useRef, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { Field, Input } from '@/components/ui/Field';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { CoreMaintenanceCard } from '@/features/settings/CoreMaintenanceCard';
import { formatRelativeTime } from '@/lib/format';
import type { Settings } from '@/types/glash';

interface MaintenancePanelProps {
  settings: Settings;
  readOnly: boolean;
  onChange: (next: Settings) => void;
  onReloadSettings?: () => void;
}

export function MaintenancePanel({
  settings,
  readOnly,
  onChange,
  onReloadSettings,
}: MaintenancePanelProps) {
  const { refreshAll, notifySettingsChanged } = useAppSession();
  const { push } = useToast();
  const [busy, setBusy] = useState('');
  const [confirmRestart, setConfirmRestart] = useState(false);
  const [pendingImportFile, setPendingImportFile] = useState<File | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const handleUpdateGeo = async () => {
    setBusy('geo');
    try {
      await glashApi.updateGeodata();
      await refreshAll();
      push('ok', 'GeoIP / GeoSite / Country.mmdb 已更新');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '更新 GeoData 失败');
    } finally {
      setBusy('');
    }
  };

  const handleRestart = async () => {
    setBusy('restart');
    try {
      await glashApi.restartMihomo();
      await refreshAll();
      push('ok', 'Mihomo 内核已重启');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '重启失败');
    } finally {
      setBusy('');
      setConfirmRestart(false);
    }
  };

  const handleExport = async () => {
    try {
      const bundle = await glashApi.exportBackup();
      const blob = new Blob([JSON.stringify(bundle, null, 2)], { type: 'application/json' });
      const href = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = href;
      a.download = `glash-backup-${new Date().toISOString().slice(0, 10)}.json`;
      a.click();
      URL.revokeObjectURL(href);
      push('ok', '配置备份已导出');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '导出失败');
    }
  };

  const handleImportFile = async (file: File) => {
    setBusy('import');
    try {
      const text = await file.text();
      const bundle = JSON.parse(text) as Record<string, unknown>;
      await glashApi.importBackup(bundle);
      notifySettingsChanged();
      onReloadSettings?.();
      await refreshAll();
      push('ok', '配置备份已导入并同步刷新设置');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '导入备份失败');
    } finally {
      setBusy('');
      setPendingImportFile(null);
    }
  };

  return (
    <div className="space-y-4">
      <CoreMaintenanceCard readOnly={readOnly} />

      <Card>
        <CardHeader
          title="GeoData 规则数据库"
          description={`上次更新：${formatRelativeTime(settings.geodata.lastUpdatedAt)}`}
          actions={
            !readOnly ? (
              <Button size="sm" disabled={busy === 'geo'} onClick={() => void handleUpdateGeo()}>
                <Globe className="w-3.5 h-3.5" />
                {busy === 'geo' ? '下载中...' : '立即更新 GeoData'}
              </Button>
            ) : null
          }
        />
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <Field label="自动更新 Cron（可选，例如 0 3 * * 0 表示每周日 03:00）">
            <Input
              disabled={readOnly}
              className="mono"
              value={settings.geodata.autoUpdateCron}
              placeholder="留空不自动更新"
              onChange={(e) =>
                onChange({
                  ...settings,
                  geodata: { ...settings.geodata, autoUpdateCron: e.target.value },
                })
              }
            />
          </Field>
          <Field label="GitHub 加速镜像前缀（可选，代理不可用时自动回退）">
            <Input
              disabled={readOnly}
              className="mono"
              value={settings.geodata.githubMirror ?? ''}
              placeholder="例如 https://ghfast.top"
              onChange={(e) =>
                onChange({
                  ...settings,
                  geodata: { ...settings.geodata, githubMirror: e.target.value },
                })
              }
            />
          </Field>
        </div>
      </Card>

      <Card>
        <CardHeader
          title="备份迁移与内核维护"
          description="导出控制面设置、订阅元信息与自定义覆写，用于跨 NAS/主机迁移"
        />
        <div className="flex flex-wrap items-center gap-2.5">
          <Button size="sm" onClick={() => void handleExport()}>
            <Download className="w-3.5 h-3.5" />
            导出控制面备份
          </Button>
          {!readOnly ? (
            <>
              <Button
                size="sm"
                disabled={busy === 'import'}
                onClick={() => fileInputRef.current?.click()}
              >
                <Upload className="w-3.5 h-3.5" />
                {busy === 'import' ? '导入中...' : '导入备份'}
              </Button>
              <input
                ref={fileInputRef}
                type="file"
                accept="application/json"
                className="hidden"
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  if (file) setPendingImportFile(file);
                  e.target.value = '';
                }}
              />
            </>
          ) : null}
          <Button
            size="sm"
            variant="danger"
            disabled={busy === 'restart'}
            onClick={() => setConfirmRestart(true)}
          >
            <RotateCcw className="w-3.5 h-3.5" />
            重启 Mihomo 内核
          </Button>
        </div>
      </Card>

      <ConfirmDialog
        open={pendingImportFile !== null}
        title="确认导入并覆盖当前配置？"
        description={`将导入备份文件「${pendingImportFile?.name ?? ''}」，此操作会覆盖当前的控制面设置与自定义覆写并重新加载。`}
        confirmText="确认导入"
        tone="warn"
        busy={busy === 'import'}
        onCancel={() => setPendingImportFile(null)}
        onConfirm={() => {
          if (pendingImportFile) void handleImportFile(pendingImportFile);
        }}
      />

      <ConfirmDialog
        open={confirmRestart}
        title="重启 Mihomo 内核？"
        description="内核进程将在数秒内重启，期间所有代理连接会短暂中断。"
        confirmText="确认重启"
        tone="danger"
        busy={busy === 'restart'}
        onCancel={() => setConfirmRestart(false)}
        onConfirm={() => void handleRestart()}
      />
    </div>
  );
}
