import { Copy, Pause, Play, RefreshCw, Trash2 } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { SearchInput, Select } from '@/components/ui/Field';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { LogEntryRow } from '@/features/activity/LogEntryRow';
import { useMihomoLogs } from '@/hooks/useMihomoLogs';
import { usePersistedSearch } from '@/hooks/usePersistedState';
import { formatRelativeTime } from '@/lib/format';
import { copyToClipboard } from '@/lib/theme';
import type { AuditEvent } from '@/types/glash';

type LogSource = 'kernel' | 'audit';

const SOURCE_OPTIONS: { value: LogSource; label: string }[] = [
  { value: 'kernel', label: 'Mihomo 内核' },
  { value: 'audit', label: '控制面审计' },
];

export function LogsViewer() {
  const { activeBackendId, overview } = useAppSession();
  const { push } = useToast();
  const [source, setSource] = useState<LogSource>('kernel');
  const [level, setLevel] = useState('info');
  const [paused, setPaused] = useState(false);
  const [query, setQuery] = usePersistedSearch('glash-search-logs');
  const [events, setEvents] = useState<AuditEvent[]>([]);
  const [loadingAudit, setLoadingAudit] = useState(false);

  const isLocal = activeBackendId === 'local';
  const canStream = Boolean(overview && (overview.mihomo.running || !isLocal));
  const kernel = useMihomoLogs(activeBackendId, level, source === 'kernel' && canStream, paused);

  const loadAudit = useCallback(async () => {
    setLoadingAudit(true);
    try {
      const res = await glashApi.events(120);
      setEvents(res.items ?? []);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '加载审计日志失败');
    } finally {
      setLoadingAudit(false);
    }
  }, [push]);

  useEffect(() => {
    if (source === 'audit') {
      void loadAudit();
    }
  }, [source, loadAudit]);

  const filteredKernel = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return kernel.lines;
    return kernel.lines.filter(
      (l) => l.payload.toLowerCase().includes(q) || l.type.toLowerCase().includes(q),
    );
  }, [kernel.lines, query]);

  const filteredAudit = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return events;
    return events.filter(
      (e) =>
        e.message.toLowerCase().includes(q) ||
        e.category.toLowerCase().includes(q) ||
        e.level.toLowerCase().includes(q),
    );
  }, [events, query]);

  const copyLine = useCallback(
    async (text: string): Promise<boolean> => {
      const ok = await copyToClipboard(text);
      if (ok) push('ok', '已复制日志');
      else push('err', '复制失败');
      return ok;
    },
    [push],
  );

  const copyAll = async () => {
    const text =
      source === 'kernel'
        ? filteredKernel.map((l) => `[${l.receivedAt}] [${l.type}] ${l.payload}`).join('\n')
        : filteredAudit.map((e) => `[${e.time}] [${e.category}] ${e.message}`).join('\n');
    if (!text) return;
    if (await copyToClipboard(text)) {
      push(
        'ok',
        `已复制 ${source === 'kernel' ? filteredKernel.length : filteredAudit.length} 条日志`,
      );
    } else {
      push('err', '复制失败');
    }
  };

  const toneFor = (lvl: string) => {
    if (lvl === 'error') return 'err' as const;
    if (lvl === 'warn' || lvl === 'warning') return 'warn' as const;
    if (lvl === 'debug') return 'ai' as const;
    return 'info' as const;
  };

  return (
    <Card className="p-0 overflow-hidden">
      <div className="px-4 pt-4 pb-3 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
        <div className="flex items-center gap-2 flex-nowrap overflow-x-auto no-scrollbar max-w-full">
          <SegmentedControl options={SOURCE_OPTIONS} value={source} onChange={setSource} soft className="shrink-0" />
          {source === 'kernel' ? (
            <Badge tone={!canStream ? 'warn' : paused ? 'mute' : kernel.connected ? 'ok' : 'mute'} dot className="shrink-0">
              {!canStream ? '代理已停' : paused ? '已暂停' : kernel.connected ? 'WS 实时' : '连接中'}
            </Badge>
          ) : null}
        </div>

        <div className="flex flex-col sm:flex-row sm:items-center gap-2 w-full sm:w-auto">
          <SearchInput
            compact
            aria-label="搜索日志"
            value={query}
            onValueChange={setQuery}
            placeholder="搜索日志..."
            wrapperClassName="w-full sm:w-48"
          />

          <div className="flex items-center gap-1.5 sm:gap-2 flex-nowrap overflow-x-auto no-scrollbar w-full sm:w-auto">
            {source === 'kernel' ? (
              <>
                <Select
                  variant="compact"
                  aria-label="日志级别"
                  value={level}
                  onChange={(e) => setLevel(e.target.value)}
                  className="w-[84px] sm:w-24 h-8 shrink-0"
                >
                  <option value="debug">debug</option>
                  <option value="info">info</option>
                  <option value="warning">warning</option>
                  <option value="error">error</option>
                </Select>
                <Button size="sm" className="px-2.5 sm:px-3.5 shrink-0" disabled={!canStream} onClick={() => setPaused((v) => !v)}>
                  {paused ? <Play className="w-3.5 h-3.5" /> : <Pause className="w-3.5 h-3.5" />}
                  {paused ? '继续' : '暂停'}
                </Button>
                <Button
                  size="icon-sm"
                  variant="ghost"
                  className="shrink-0"
                  aria-label="清空日志"
                  tooltip="清空日志"
                  onClick={kernel.clear}
                >
                  <Trash2 className="w-3.5 h-3.5" />
                </Button>
              </>
            ) : (
              <Button size="sm" className="px-2.5 sm:px-3.5 shrink-0" disabled={loadingAudit} onClick={() => void loadAudit()}>
                <RefreshCw className={`w-3.5 h-3.5 ${loadingAudit ? 'animate-spin' : ''}`} />
                {loadingAudit ? '刷新中...' : '刷新'}
              </Button>
            )}

            <Button
              size="sm"
              variant="secondary"
              className="px-2.5 sm:px-3.5 shrink-0 ml-auto sm:ml-0"
              aria-label="复制全部日志"
              disabled={source === 'kernel' ? filteredKernel.length === 0 : filteredAudit.length === 0}
              onClick={() => void copyAll()}
            >
              <Copy className="w-3.5 h-3.5" />
              复制全部
            </Button>
          </div>
        </div>
      </div>

      <div className="mx-3.5 mb-3.5 p-1.5 rounded-card bg-well max-h-[540px] overflow-y-auto overscroll-contain space-y-0.5 mono text-xs">
        {source === 'kernel' ? (
          filteredKernel.length === 0 ? (
            <div className="p-8 text-center text-quiet">
              {!canStream
                ? '代理已停，暂无实时日志'
                : query
                  ? '无匹配日志'
                  : '等待日志流入...'}
            </div>
          ) : (
            filteredKernel.map((line) => (
              <LogEntryRow
                key={line.id}
                time={line.receivedAt}
                tag={line.type}
                tone={toneFor(line.type)}
                body={line.payload}
                copyLabel="复制日志"
                copyText={`[${line.receivedAt}] [${line.type}] ${line.payload}`}
                onCopy={copyLine}
              />
            ))
          )
        ) : filteredAudit.length === 0 ? (
          <div className="p-8 text-center text-quiet">
            {query ? '无匹配事件' : '暂无事件'}
          </div>
        ) : (
          filteredAudit.map((evt, i) => (
            <LogEntryRow
              key={`${evt.time}-${evt.category}-${i}`}
              time={formatRelativeTime(evt.time)}
              tag={evt.category}
              tone={toneFor(evt.level)}
              body={evt.message}
              copyLabel="复制事件"
              copyText={`[${evt.time}] [${evt.category}] ${evt.message}`}
              sansBody
              onCopy={copyLine}
            />
          ))
        )}
      </div>
    </Card>
  );
}
