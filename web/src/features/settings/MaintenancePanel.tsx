import { Download, Globe, RotateCcw, Upload } from 'lucide-react';
import { useState } from 'react';
import { glashApi } from '@/api/glash';
import { CommunityLinks } from '@/components/shell/CommunityLinks';
import { ReleasePlatformsButton } from '@/components/shell/ReleaseNoticeHost';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { Field, FilePickerInput, Input } from '@/components/ui/Field';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { AppMaintenanceCard } from '@/features/settings/AppMaintenanceCard';
import { CoreMaintenanceCard } from '@/features/settings/CoreMaintenanceCard';
import { formatRelativeTime } from '@/lib/format';
import type { Settings } from '@/types/glash';

interface MaintenancePanelProps {
  settings: Settings;
  savedWatchtowerUrl?: string;
  readOnly: boolean;
  onChange: (next: Settings) => void;
  onGeodataUpdated?: (lastUpdatedAt?: string) => void;
  onReloadSettings?: () => void;
  onOpenWebDAV?: () => void;
}

export function MaintenancePanel({
  settings,
  savedWatchtowerUrl = '',
  readOnly,
  onChange,
  onGeodataUpdated,
  onReloadSettings,
  onOpenWebDAV,
}: MaintenancePanelProps) {
  const { refreshAll, notifySettingsChanged } = useAppSession();
  const { push } = useToast();
  const [busy, setBusy] = useState('');
  const [confirmRestart, setConfirmRestart] = useState(false);
  const [pendingImportFile, setPendingImportFile] = useState<File | null>(null);

  const handleUpdateGeo = async () => {
    setBusy('geo');
    try {
      await glashApi.updateGeodata();
      const latest = await glashApi.getSettings().catch(() => null);
      if (onGeodataUpdated) {
        onGeodataUpdated(latest?.geodata?.lastUpdatedAt || new Date().toISOString());
      } else {
        onReloadSettings?.();
      }
      await refreshAll();
      push('ok', 'GeoData 已更新');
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
      push('ok', '备份已导出');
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
      push('ok', '备份已导入');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '导入备份失败');
    } finally {
      setBusy('');
      setPendingImportFile(null);
    }
  };

  return (
    <div className="space-y-4">
      <AppMaintenanceCard
        settings={settings}
        savedWatchtowerUrl={savedWatchtowerUrl}
        readOnly={readOnly}
        onChange={onChange}
      />
      <CoreMaintenanceCard readOnly={readOnly} />

      <Card>
        <CardHeader
          title="GeoData 数据库"
          description={`上次更新：${formatRelativeTime(settings.geodata.lastUpdatedAt)}`}
          actions={
            !readOnly ? (
              <Button size="sm" disabled={busy === 'geo'} onClick={() => void handleUpdateGeo()}>
                <Globe className="w-3.5 h-3.5" />
                {busy === 'geo' ? '下载中...' : '更新 GeoData'}
              </Button>
            ) : null
          }
        />
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <Field label="自动更新 Cron">
            <Input
              disabled={readOnly}
              className="mono"
              value={settings.geodata.autoUpdateCron}
              placeholder="例如 0 3 * * 0"
              onChange={(e) =>
                onChange({
                  ...settings,
                  geodata: { ...settings.geodata, autoUpdateCron: e.target.value },
                })
              }
            />
          </Field>
          <Field label="GitHub 镜像前缀">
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
        <CardHeader title="备份与重启" />
        <div className="flex items-center gap-2 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap">
          <Button size="sm" onClick={() => void handleExport()} className="shrink-0">
            <Download className="w-3.5 h-3.5" />
            导出备份
          </Button>
          {!readOnly ? (
            <FilePickerInput
              accept="application/json"
              disabled={busy === 'import'}
              onSelectFile={(file) => setPendingImportFile(file)}
            >
              <Upload className="w-3.5 h-3.5" />
              {busy === 'import' ? '导入中...' : '导入备份'}
            </FilePickerInput>
          ) : null}
          <Button
            size="sm"
            variant="danger"
            className="shrink-0"
            disabled={busy === 'restart'}
            onClick={() => setConfirmRestart(true)}
          >
            <RotateCcw className="w-3.5 h-3.5" />
            重启内核
          </Button>
        </div>
      </Card>

      <Card>
        <CardHeader
          title="项目与社区"
          description="查看源码、下载全平台客户端或加入交流群"
          actions={<ReleasePlatformsButton readOnly={readOnly} onOpenWebDAV={onOpenWebDAV} />}
        />
        <CommunityLinks variant="cards" />
      </Card>

      <ConfirmDialog
        open={pendingImportFile !== null}
        title="导入并覆盖当前配置？"
        description={`将导入「${pendingImportFile?.name ?? ''}」并重新加载设置。`}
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
        description="代理连接将短暂中断数秒。"
        confirmText="确认重启"
        tone="danger"
        busy={busy === 'restart'}
        onCancel={() => setConfirmRestart(false)}
        onConfirm={() => void handleRestart()}
      />
    </div>
  );
}
