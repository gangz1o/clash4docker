import { RefreshCw, Trash2 } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { pluginsApi } from '@/api/plugins';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { InspectorDrawer } from '@/components/ui/InspectorDrawer';
import { Skeleton } from '@/components/ui/Skeleton';
import { useToast } from '@/context/ToastContext';
import { formatDateTime } from '@/features/plugins/pluginMeta';
import type { InstalledPlugin, PluginLogEntry } from '@/types/plugins';

interface PluginLogsDrawerProps {
  plugin: InstalledPlugin | null;
  readOnly: boolean;
  onClose: () => void;
}

const LEVEL_TONE: Record<string, BadgeTone> = {
  error: 'err',
  warn: 'warn',
  info: 'info',
  debug: 'mute',
};

export function PluginLogsDrawer({ plugin, readOnly, onClose }: PluginLogsDrawerProps) {
  const { push } = useToast();
  const [logs, setLogs] = useState<PluginLogEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const ctrlRef = useRef<AbortController | null>(null);

  const loadLogs = useCallback(async () => {
    if (!plugin) return;
    ctrlRef.current?.abort();
    const ctrl = new AbortController();
    ctrlRef.current = ctrl;
    setLoading(true);
    try {
      const res = await pluginsApi.getLogs(plugin.id, 150, ctrl.signal);
      if (!ctrl.signal.aborted) setLogs((res.items ?? []).slice().reverse());
    } catch (err) {
      if (!ctrl.signal.aborted) push('err', err instanceof Error ? err.message : '读取插件日志失败');
    } finally {
      if (!ctrl.signal.aborted) setLoading(false);
    }
  }, [plugin, push]);

  useEffect(() => {
    if (!plugin) {
      ctrlRef.current?.abort();
      ctrlRef.current = null;
      setLogs([]);
      setLoading(false);
      return;
    }
    void loadLogs();
    return () => { ctrlRef.current?.abort(); };
  }, [plugin, loadLogs]);

  const clear = async () => {
    if (!plugin) return;
    try {
      await pluginsApi.clearLogs(plugin.id);
      setLogs([]);
      push('ok', '已清空插件日志');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '清空日志失败');
    }
  };

  return (
    <InspectorDrawer
      open={plugin !== null}
      title={plugin ? `运行日志：${plugin.manifest.name}` : '插件日志'}
      subtitle="最近 200 条记录"
      onClose={onClose}
      footer={
        <>
          <Button
            size="sm"
            variant="danger"
            disabled={readOnly || logs.length === 0}
            onClick={() => void clear()}
            className="mr-auto"
          >
            <Trash2 className="w-3.5 h-3.5" />
            清空日志
          </Button>
          <Button size="sm" variant="secondary" disabled={loading} onClick={() => void loadLogs()}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </Button>
          <Button size="sm" variant="primary" onClick={onClose}>
            关闭
          </Button>
        </>
      }
    >
      {loading && logs.length === 0 ? (
        <div className="space-y-2">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : logs.length === 0 ? (
        <p className="text-xs text-quiet text-center py-8">暂无日志</p>
      ) : (
        <div className="space-y-2">
          {logs.map((entry, idx) => (
            <div
              key={`${entry.time}-${idx}`}
              className="rounded-card bg-well px-3.5 py-2.5 space-y-1"
            >
              <div className="flex items-center justify-between gap-2 text-2xs text-quiet min-w-0">
                <div className="flex items-center gap-1.5 min-w-0">
                  <Badge tone={LEVEL_TONE[entry.level] ?? 'mute'} size="xs" className="shrink-0">
                    {entry.level}
                  </Badge>
                  <span className="mono truncate">{entry.hook}</span>
                </div>
                <span className="mono tabular whitespace-nowrap shrink-0">{formatDateTime(entry.time)}</span>
              </div>
              <div className="text-xs mono text-ink break-words whitespace-pre-wrap">
                {entry.message}
              </div>
            </div>
          ))}
        </div>
      )}
    </InspectorDrawer>
  );
}
