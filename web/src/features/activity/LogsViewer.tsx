import { Copy, Pause, Play, RefreshCw, Search, Trash2 } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Input, Select } from '@/components/ui/Field';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { useMihomoLogs } from '@/hooks/useMihomoLogs';
import { formatRelativeTime } from '@/lib/format';
import { copyToClipboard } from '@/lib/theme';
import type { AuditEvent } from '@/types/glash';

type LogSource = 'kernel' | 'audit';

const SOURCE_OPTIONS: { value: LogSource; label: string }[] = [
  { value: 'kernel', label: 'Mihomo 内核日志' },
  { value: 'audit', label: '控制面与订阅日志' },
];

export function LogsViewer() {
  const { activeBackendId, overview } = useAppSession();
  const { push } = useToast();
  const [source, setSource] = useState<LogSource>('kernel');
  const [level, setLevel] = useState('info');
  const [paused, setPaused] = useState(false);
  const [query, setQuery] = useState('');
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

  const copyLine = async (text: string) => {
    if (await copyToClipboard(text)) {
      push('ok', '已复制日志');
    } else {
      push('err', '复制失败');
    }
  };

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
      <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2.5 flex-wrap">
          <SegmentedControl options={SOURCE_OPTIONS} value={source} onChange={setSource} soft />
          {source === 'kernel' ? (
            <Badge tone={!canStream ? 'warn' : kernel.connected ? 'ok' : 'mute'} dot>
              {!canStream ? '代理已停' : kernel.connected ? 'WS 实时' : '连接中'}
            </Badge>
          ) : null}
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          <div className="relative w-48">
            <Search className="w-3.5 h-3.5 text-quiet absolute left-3 top-1/2 -translate-y-1/2" />
            <Input
              aria-label="搜索日志关键词"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="搜索日志关键词..."
              className="pl-8 h-8 text-xs"
            />
          </div>

          {source === 'kernel' ? (
            <>
              <Select
                variant="compact"
                aria-label="日志级别"
                value={level}
                onChange={(e) => setLevel(e.target.value)}
                className="w-28 h-8"
              >
                <option value="debug">debug</option>
                <option value="info">info</option>
                <option value="warning">warning</option>
                <option value="error">error</option>
              </Select>
              <Button size="sm" disabled={!canStream} onClick={() => setPaused((v) => !v)}>
                {paused ? <Play className="w-3.5 h-3.5" /> : <Pause className="w-3.5 h-3.5" />}
                {paused ? '继续' : '暂停'}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                aria-label="清空内核日志"
                title="清空内核日志"
                onClick={kernel.clear}
              >
                <Trash2 className="w-3.5 h-3.5" />
              </Button>
            </>
          ) : (
            <Button size="sm" disabled={loadingAudit} onClick={() => void loadAudit()}>
              <RefreshCw className={`w-3.5 h-3.5 ${loadingAudit ? 'animate-spin' : ''}`} />
              {loadingAudit ? '刷新中...' : '刷新审计日志'}
            </Button>
          )}

          <Button
            size="sm"
            variant="secondary"
            aria-label="复制全部日志"
            disabled={source === 'kernel' ? filteredKernel.length === 0 : filteredAudit.length === 0}
            onClick={() => void copyAll()}
          >
            <Copy className="w-3.5 h-3.5" />
            复制全部
          </Button>
        </div>
      </div>

      <div className="max-h-[540px] overflow-y-auto divide-y divide-line mono text-xs">
        {source === 'kernel' ? (
          filteredKernel.length === 0 ? (
            <div className="p-8 text-center text-quiet">
              {!canStream
                ? '本机代理服务已关闭，暂无实时日志'
                : query
                  ? '没有匹配当前关键词的内核日志'
                  : '等待内核日志流入...'}
            </div>
          ) : (
            filteredKernel.map((line) => (
              <div
                key={line.id}
                className="group px-4 py-2 flex items-start gap-2.5 hover:bg-shell transition-colors"
              >
                <span className="text-quiet shrink-0">{line.receivedAt}</span>
                <Badge variant="tag" size="xs" tone={toneFor(line.type)}>
                  {line.type}
                </Badge>
                <span className="text-ink break-all flex-1">{line.payload}</span>
                <button
                  type="button"
                  aria-label="复制此条日志"
                  title="复制此条日志"
                  onClick={() => void copyLine(`[${line.receivedAt}] [${line.type}] ${line.payload}`)}
                  className="opacity-60 group-hover:opacity-100 text-quiet hover:text-ink bg-transparent border-0 p-0.5 cursor-pointer shrink-0"
                >
                  <Copy className="w-3.5 h-3.5" />
                </button>
              </div>
            ))
          )
        ) : filteredAudit.length === 0 ? (
          <div className="p-8 text-center text-quiet">
            {query ? '没有匹配当前关键词的控制面事件' : '暂无控制面事件记录'}
          </div>
        ) : (
          filteredAudit.map((evt, i) => (
            <div
              key={`${evt.time}-${evt.category}-${i}`}
              className="group px-4 py-2 flex items-start gap-2.5 hover:bg-shell transition-colors"
            >
              <span className="text-quiet shrink-0">{formatRelativeTime(evt.time)}</span>
              <Badge variant="tag" size="xs" tone={toneFor(evt.level)}>
                {evt.category}
              </Badge>
              <span className="text-ink break-all font-sans text-sm flex-1">{evt.message}</span>
              <button
                type="button"
                aria-label="复制此条事件"
                title="复制此条事件"
                onClick={() => void copyLine(`[${evt.time}] [${evt.category}] ${evt.message}`)}
                className="opacity-60 group-hover:opacity-100 text-quiet hover:text-ink bg-transparent border-0 p-0.5 cursor-pointer shrink-0"
              >
                <Copy className="w-3.5 h-3.5" />
              </button>
            </div>
          ))
        )}
      </div>
    </Card>
  );
}
