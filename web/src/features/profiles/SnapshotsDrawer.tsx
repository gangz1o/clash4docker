import { Diff, Eye, History, Loader2, RotateCcw } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { EmptyState } from '@/components/ui/EmptyState';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { useConfirm } from '@/context/ConfirmContext';
import { useToast } from '@/context/ToastContext';
import { computeLineDiff } from '@/features/profiles/snapshotDiff';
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
  const confirm = useConfirm();
  const { push } = useToast();
  const [items, setItems] = useState<SnapshotMeta[]>([]);
  const [loadingList, setLoadingList] = useState(false);
  const [previewId, setPreviewId] = useState('');
  const [previewMode, setPreviewMode] = useState<'yaml' | 'diff'>('yaml');
  const [previewYaml, setPreviewYaml] = useState('');
  const [runtimeYaml, setRuntimeYaml] = useState<string | null>(null);
  const [loadingPreview, setLoadingPreview] = useState(false);
  const [busyId, setBusyId] = useState('');

  useEffect(() => {
    if (!open) return;
    setPreviewId('');
    setPreviewYaml('');
    setRuntimeYaml(null);
    setLoadingList(true);
    void glashApi
      .listSnapshots()
      .then((res) => setItems(res.items ?? []))
      .catch(() => setItems([]))
      .finally(() => setLoadingList(false));
  }, [open]);

  const handleOpenPreview = async (id: string, mode: 'yaml' | 'diff') => {
    if (previewId === id && previewMode === mode) {
      setPreviewId('');
      setPreviewYaml('');
      return;
    }
    setPreviewId(id);
    setPreviewMode(mode);
    setLoadingPreview(true);
    try {
      const [snapRes, rtRes] = await Promise.all([
        glashApi.getSnapshotContent(id),
        mode === 'diff' && runtimeYaml === null
          ? glashApi.getRuntimeConfig().catch(() => ({ yaml: '' }))
          : Promise.resolve(null),
      ]);
      setPreviewYaml(snapRes.content);
      if (rtRes) setRuntimeYaml(rtRes.yaml);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '读取快照失败');
      setPreviewId('');
    } finally {
      setLoadingPreview(false);
    }
  };

  const diffResult = useMemo(() => {
    if (previewMode !== 'diff' || !previewYaml || runtimeYaml === null) return null;
    return computeLineDiff(runtimeYaml, previewYaml);
  }, [previewMode, previewYaml, runtimeYaml]);

  const handleRollback = async (snap: SnapshotMeta) => {
    const ok = await confirm({
      title: '回滚至历史快照？',
      description: `将使用快照「${snap.reason || snap.id}」覆盖当前运行配置并热重载 Mihomo。`,
      confirmText: '确认回滚',
      cancelText: '取消',
      tone: 'warn',
    });
    if (!ok) return;
    setBusyId(snap.id);
    try {
      await glashApi.rollbackSnapshot(snap.id);
      push('ok', `已回滚到快照 ${snap.id}`);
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
      title="历史快照"
      subtitle="自动保留最近 10 份，支持 Diff 与回滚"
      onClose={onClose}
    >
      {loadingList ? (
        <div className="p-8 rounded-card bg-well text-center text-sm text-quiet flex items-center justify-center gap-2">
          <Loader2 className="w-4 h-4 animate-spin" />
          加载中...
        </div>
      ) : items.length === 0 ? (
        <EmptyState title="暂无快照" description="更新或修改配置时自动生成" />
      ) : (
        <div className="space-y-2.5">
          {items.map((snap) => {
            const isPreviewYaml = previewId === snap.id && previewMode === 'yaml';
            const isPreviewDiff = previewId === snap.id && previewMode === 'diff';
            return (
              <div key={snap.id} className="rounded-card bg-well p-3.5 space-y-2.5">
                <div className="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-2">
                  <div className="min-w-0 flex-1">
                    <div className="text-sm font-medium text-ink flex items-center gap-1.5 min-w-0">
                      <History className="w-3.5 h-3.5 text-quiet shrink-0" />
                      <span className="truncate">{snap.reason || '配置变更备份'}</span>
                    </div>
                    <div className="text-xs text-quiet mono mt-0.5 tabular flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar whitespace-nowrap">
                      <span className="shrink-0">{snap.id}</span>
                      <span className="shrink-0">· {formatRelativeTime(snap.createdAt)}</span>
                      <span className="shrink-0">· {formatBytes(snap.sizeBytes)}</span>
                    </div>
                  </div>
                  <div className="flex items-center justify-end sm:justify-start gap-1 flex-nowrap overflow-x-auto no-scrollbar w-full sm:w-auto shrink-0">
                    <Button size="sm" variant={isPreviewYaml ? 'secondary' : 'ghost'} className="shrink-0" onClick={() => void handleOpenPreview(snap.id, 'yaml')}>
                      <Eye className="w-3.5 h-3.5" />
                      {isPreviewYaml ? '收起' : '预览'}
                    </Button>
                    <Button size="sm" variant={isPreviewDiff ? 'secondary' : 'ghost'} className="shrink-0" onClick={() => void handleOpenPreview(snap.id, 'diff')}>
                      <Diff className="w-3.5 h-3.5" />
                      {isPreviewDiff ? '收起' : 'Diff'}
                    </Button>
                    {!readOnly ? (
                      <Button
                        size="sm"
                        variant="secondary"
                        className="shrink-0"
                        disabled={Boolean(busyId)}
                        onClick={() => void handleRollback(snap)}
                      >
                        <RotateCcw className="w-3.5 h-3.5" />
                        {busyId === snap.id ? '回滚中...' : '回滚'}
                      </Button>
                    ) : null}
                  </div>
                </div>

                {previewId === snap.id ? (
                  loadingPreview ? (
                    <div className="p-4 rounded-sm bg-card text-xs text-quiet flex items-center justify-center gap-2">
                      <Loader2 className="w-3.5 h-3.5 animate-spin" />
                      读取中...
                    </div>
                  ) : isPreviewDiff && diffResult ? (
                    <div className="space-y-1.5">
                      <div className="flex items-center justify-between text-xs text-quiet">
                        <span>回滚变更预览</span>
                        <div className="flex items-center gap-1.5">
                          <Badge variant="tag" size="xs" tone="ok">+{diffResult.added}</Badge>
                          <Badge variant="tag" size="xs" tone="err">-{diffResult.removed}</Badge>
                        </div>
                      </div>
                      {diffResult.added === 0 && diffResult.removed === 0 ? (
                        <div className="p-3 rounded-sm bg-card text-xs text-quiet">与当前配置一致</div>
                      ) : (
                        <div className="rounded-sm bg-card overflow-auto overscroll-contain max-h-64 mono text-2xs">
                          {diffResult.lines
                            .filter((l) => l.kind !== 'same')
                            .map((line, idx) => (
                              <div
                                key={idx}
                                className={`px-2.5 py-0.5 whitespace-pre ${
                                  line.kind === 'add'
                                    ? 'bg-st-ok-bg text-st-ok-tx'
                                    : 'bg-st-err-bg text-st-err-tx'
                                }`}
                              >
                                {line.kind === 'add' ? '+ ' : '- '}
                                {line.text}
                              </div>
                            ))}
                        </div>
                      )}
                    </div>
                  ) : previewYaml ? (
                    <pre className="m-0 p-3 rounded-sm bg-card text-xs mono overflow-auto overscroll-contain max-h-56 text-ink">
                      {previewYaml}
                    </pre>
                  ) : null
                ) : null}
              </div>
            );
          })}
        </div>
      )}
    </InspectorDrawer>
  );
}
