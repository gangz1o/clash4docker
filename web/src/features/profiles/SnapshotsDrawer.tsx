import { History, RotateCcw } from 'lucide-react';
import { useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { EmptyState } from '@/components/ui/EmptyState';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { useToast } from '@/context/ToastContext';
import { formatBytes, formatRelativeTime } from '@/lib/format';
import type { SnapshotMeta } from '@/types/glash';

interface SnapshotsDrawerProps {
  open: boolean;
  readOnly: boolean;
  onClose: () => void;
  onRolledBack: () => Promise<void>;
}

export function SnapshotsDrawer({
  open,
  readOnly,
  onClose,
  onRolledBack,
}: SnapshotsDrawerProps) {
  const { push } = useToast();
  const [items, setItems] = useState<SnapshotMeta[]>([]);
  const [previewId, setPreviewId] = useState('');
  const [previewYaml, setPreviewYaml] = useState('');
  const [busyId, setBusyId] = useState('');

  useEffect(() => {
    if (!open) return;
    setPreviewId('');
    setPreviewYaml('');
    void glashApi
      .listSnapshots()
      .then((res) => setItems(res.items ?? []))
      .catch(() => setItems([]));
  }, [open]);

  const handlePreview = async (id: string) => {
    setPreviewId(id);
    try {
      const res = await glashApi.getSnapshotContent(id);
      setPreviewYaml(res.content);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '读取快照失败');
    }
  };

  const handleRollback = async (id: string) => {
    setBusyId(id);
    try {
      await glashApi.rollbackSnapshot(id);
      push('ok', `已回滚到快照 ${id}`);
      await onRolledBack();
      onClose();
    } catch (err) {
      push('err', err instanceof Error ? err.message : '回滚失败');
    } finally {
      setBusyId('');
    }
  };

  return (
    <InspectorDrawer
      open={open}
      title="配置历史快照"
      subtitle="每次更新配置前自动保留最近 10 份可用快照，支持预览与一键回滚"
      onClose={onClose}
    >
      {items.length === 0 ? (
        <EmptyState title="暂无历史快照" description="后续订阅更新或修改配置时会自动生成快照。" />
      ) : (
        <div className="space-y-2.5">
          {items.map((snap) => (
            <div key={snap.id} className="rounded-card border border-line bg-card p-3 space-y-2">
              <div className="flex items-start justify-between gap-2">
                <div className="min-w-0">
                  <div className="text-sm font-medium text-ink flex items-center gap-1.5">
                    <History className="w-3.5 h-3.5 text-quiet shrink-0" />
                    <span className="truncate">{snap.reason || '配置变更备份'}</span>
                  </div>
                  <div className="text-xs text-quiet mono mt-0.5">
                    {snap.id} · {formatRelativeTime(snap.createdAt)} · {formatBytes(snap.sizeBytes)}
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <Button size="sm" variant="ghost" onClick={() => void handlePreview(snap.id)}>
                    预览
                  </Button>
                  {!readOnly ? (
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={busyId === snap.id}
                      onClick={() => void handleRollback(snap.id)}
                    >
                      <RotateCcw className="w-3.5 h-3.5" />
                      回滚
                    </Button>
                  ) : null}
                </div>
              </div>

              {previewId === snap.id && previewYaml ? (
                <pre className="m-0 p-2.5 rounded-sm bg-well text-xs mono overflow-x-auto max-h-56 text-ink">
                  {previewYaml}
                </pre>
              ) : null}
            </div>
          ))}
        </div>
      )}
    </InspectorDrawer>
  );
}
