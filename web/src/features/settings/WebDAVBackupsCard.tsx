import { Archive, ArchiveRestore, Lock, RefreshCw, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Field, PasswordInput, Select } from '@/components/ui/Field';
import { formatBytes, formatRelativeTime } from '@/lib/format';
import type { WebDAVRemoteBackupItem } from '@/types/webdav';

function formatBackupTime(raw?: string): string {
  if (!raw || raw.startsWith('0001-01-01')) return '';
  const d = new Date(raw);
  if (Number.isNaN(d.getTime()) || d.getUTCFullYear() < 1971) return '';
  return formatRelativeTime(raw);
}

interface WebDAVBackupsCardProps {
  backups: WebDAVRemoteBackupItem[];
  ready: boolean;
  dirty: boolean;
  readOnly: boolean;
  hasSavedPass: boolean;
  lastBackupAt?: string;
  loadingList: boolean;
  creating: boolean;
  restoringPath: string;
  deletingPath: string;
  onRefresh: () => void;
  onCreate: () => void;
  onRestore: (item: WebDAVRemoteBackupItem, mode: 'scoped' | 'full', pass: string) => Promise<boolean>;
  onDelete: (item: WebDAVRemoteBackupItem) => void;
}

export function WebDAVBackupsCard({
  backups,
  ready,
  dirty,
  readOnly,
  hasSavedPass,
  lastBackupAt,
  loadingList,
  creating,
  restoringPath,
  deletingPath,
  onRefresh,
  onCreate,
  onRestore,
  onDelete,
}: WebDAVBackupsCardProps) {
  const [activeRestore, setActiveRestore] = useState<WebDAVRemoteBackupItem | null>(null);
  const [restoreMode, setRestoreMode] = useState<'scoped' | 'full'>('scoped');
  const [overridePass, setOverridePass] = useState('');
  const safeBackups = backups ?? [];
  const lastBackupText = formatBackupTime(lastBackupAt);

  const handleConfirmRestore = async () => {
    if (!activeRestore) return;
    const ok = await onRestore(activeRestore, restoreMode, overridePass);
    if (ok) {
      setActiveRestore(null);
      setOverridePass('');
    }
  };

  return (
    <Card>
      <CardHeader
        title="云端历史备份"
        description={
          lastBackupText
            ? `上次完整备份：${lastBackupText}（独立于同步档，便于任意时间点灾备回滚）`
            : '保存整机完整配置快照，随时按时间点跨平台还原或整机恢复'
        }
        actions={
          <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap shrink-0">
            <Button
              size="sm"
              variant="secondary"
              className="shrink-0"
              disabled={!ready || dirty || loadingList}
              onClick={onRefresh}
            >
              <RefreshCw className={`w-3.5 h-3.5 ${loadingList ? 'animate-spin' : ''}`} />
              刷新列表
            </Button>
            {!readOnly ? (
              <Button
                size="sm"
                variant="primary"
                className="shrink-0"
                disabled={!ready || dirty || creating}
                onClick={onCreate}
              >
                <Archive className="w-3.5 h-3.5" />
                {creating ? '备份中...' : '立即备份'}
              </Button>
            ) : null}
          </div>
        }
      />

      {activeRestore ? (
        <div className="mb-3.5 rounded-card bg-well p-3.5 space-y-3">
          <div className="flex items-center justify-between gap-2">
            <div className="text-xs font-medium text-ink truncate">
              恢复备份：<span className="mono">{activeRestore.name}</span>
            </div>
            <Button size="xs" variant="ghost" onClick={() => setActiveRestore(null)}>
              取消
            </Button>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <Field label="恢复模式">
              <Select
                value={restoreMode}
                onChange={(e) => setRestoreMode(e.target.value as 'scoped' | 'full')}
              >
                <option value="scoped">跨平台还原（按已勾选同步范围，保留本机端口/TUN）</option>
                <option value="full">整机完整还原（覆盖全部设置、端口、TUN 与回家网关）</option>
              </Select>
            </Field>
            {activeRestore.encrypted ? (
              <Field
                label="解密口令"
                hint={hasSavedPass ? '留空将使用当前已保存的加密口令' : '该备份已加密，请输入口令'}
              >
                <PasswordInput
                  value={overridePass}
                  placeholder={hasSavedPass ? '留空使用当前加密口令' : '输入解密口令'}
                  onChange={(e) => setOverridePass(e.target.value)}
                />
              </Field>
            ) : null}
          </div>
          <div className="flex items-center justify-between gap-2">
            <span className="text-2xs text-quiet">
              恢复前会自动创建本地快照，且不会覆盖本机 WebDAV 连接设置。
            </span>
            <Button
              size="xs"
              variant="primary"
              disabled={restoringPath === activeRestore.path}
              onClick={() => void handleConfirmRestore()}
            >
              <ArchiveRestore className="w-3.5 h-3.5" />
              {restoringPath === activeRestore.path ? '恢复中...' : '确认恢复'}
            </Button>
          </div>
        </div>
      ) : null}

      {safeBackups.length === 0 ? (
        <div className="rounded-card bg-well px-3.5 py-4 text-xs text-quiet text-center">
          {ready ? '云端 backups/ 目录下暂无历史备份（点击「刷新列表」拉取或「立即备份」创建）' : '请先启用并保存 WebDAV 连接配置'}
        </div>
      ) : (
        <div className="space-y-2">
          {safeBackups.map((item) => (
            <div
              key={item.path}
              className="rounded-card bg-well px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2"
            >
              <div className="min-w-0 flex-1 space-y-0.5">
                <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar">
                  <span className="text-xs font-medium text-ink mono truncate">{item.name}</span>
                  {item.deviceName ? (
                    <Badge size="xs" tone="mute" className="whitespace-nowrap shrink-0">
                      {item.deviceName}
                    </Badge>
                  ) : null}
                  {item.encrypted ? (
                    <Badge size="xs" tone="ok" className="whitespace-nowrap shrink-0">
                      <Lock className="w-2.5 h-2.5" />
                      加密
                    </Badge>
                  ) : null}
                </div>
                <div className="text-2xs text-quiet flex items-center gap-3">
                  <span>{formatBytes(item.size)}</span>
                  <span>{formatBackupTime(item.lastModified) || '--'}</span>
                </div>
              </div>

              {!readOnly ? (
                <div className="flex items-center gap-1.5 shrink-0">
                  <Button
                    size="xs"
                    variant="secondary"
                    disabled={Boolean(restoringPath) || deletingPath === item.path}
                    onClick={() => {
                      setActiveRestore(item);
                      setRestoreMode('scoped');
                      setOverridePass('');
                    }}
                  >
                    <ArchiveRestore className="w-3.5 h-3.5" />
                    恢复
                  </Button>
                  <Button
                    size="xs"
                    variant="ghost"
                    disabled={deletingPath === item.path || Boolean(restoringPath)}
                    aria-label="删除备份"
                    tooltip="删除此云端备份"
                    onClick={() => onDelete(item)}
                  >
                    <Trash2 className="w-3.5 h-3.5 text-st-err-tx" />
                  </Button>
                </div>
              ) : null}
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}
