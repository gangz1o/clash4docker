import { Pause, Play, RefreshCw, Trash2 } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Select } from '@/components/ui/Field';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useMihomoLogs } from '@/hooks/useMihomoLogs';
import { formatRelativeTime } from '@/lib/format';
import type { AuditEvent } from '@/types/glash';

type LogSource = 'kernel' | 'audit';

const SOURCE_OPTIONS: { value: LogSource; label: string }[] = [
  { value: 'kernel', label: 'Mihomo 内核日志' },
  { value: 'audit', label: '控制面与订阅日志' },
];

export function LogsViewer() {
  const { activeBackendId } = useAppSession();
  const [source, setSource] = useState<LogSource>('kernel');
  const [level, setLevel] = useState('info');
  const [paused, setPaused] = useState(false);
  const [events, setEvents] = useState<AuditEvent[]>([]);

  const kernel = useMihomoLogs(activeBackendId, level, source === 'kernel', paused);

  const loadAudit = useCallback(async () => {
    try {
      const res = await glashApi.events(120);
      setEvents(res.items ?? []);
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    if (source === 'audit') {
      void loadAudit();
    }
  }, [source, loadAudit]);

  const toneFor = (lvl: string) => {
    if (lvl === 'error') return 'err' as const;
    if (lvl === 'warn' || lvl === 'warning') return 'warn' as const;
    if (lvl === 'debug') return 'ai' as const;
    return 'info' as const;
  };

  return (
    <Card className="p-0 overflow-hidden">
      <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-2">
        <SegmentedControl options={SOURCE_OPTIONS} value={source} onChange={setSource} soft />

        {source === 'kernel' ? (
          <div className="flex items-center gap-2">
            <Select
              value={level}
              onChange={(e) => setLevel(e.target.value)}
              className="h-8 w-28 text-xs"
            >
              <option value="debug">debug</option>
              <option value="info">info</option>
              <option value="warning">warning</option>
              <option value="error">error</option>
            </Select>
            <Button size="sm" onClick={() => setPaused((v) => !v)}>
              {paused ? <Play className="w-3.5 h-3.5" /> : <Pause className="w-3.5 h-3.5" />}
              {paused ? '继续' : '暂停'}
            </Button>
            <Button size="sm" variant="ghost" onClick={kernel.clear}>
              <Trash2 className="w-3.5 h-3.5" />
            </Button>
          </div>
        ) : (
          <Button size="sm" onClick={() => void loadAudit()}>
            <RefreshCw className="w-3.5 h-3.5" />
            刷新审计日志
          </Button>
        )}
      </div>

      <div className="max-h-[540px] overflow-y-auto divide-y divide-line mono text-xs">
        {source === 'kernel' ? (
          kernel.lines.length === 0 ? (
            <div className="p-8 text-center text-quiet">等待内核日志流入...</div>
          ) : (
            kernel.lines.map((line, i) => (
              <div key={`${line.receivedAt}-${i}`} className="px-4 py-2 flex items-start gap-2.5">
                <span className="text-quiet shrink-0">{line.receivedAt}</span>
                <Badge variant="tag" size="xs" tone={toneFor(line.type)}>
                  {line.type}
                </Badge>
                <span className="text-ink break-all">{line.payload}</span>
              </div>
            ))
          )
        ) : events.length === 0 ? (
          <div className="p-8 text-center text-quiet">暂无控制面事件记录</div>
        ) : (
          events.map((evt, i) => (
            <div key={`${evt.time}-${i}`} className="px-4 py-2 flex items-start gap-2.5">
              <span className="text-quiet shrink-0">{formatRelativeTime(evt.time)}</span>
              <Badge variant="tag" size="xs" tone={toneFor(evt.level)}>
                {evt.category}
              </Badge>
              <span className="text-ink break-all font-sans text-sm">{evt.message}</span>
            </div>
          ))
        )}
      </div>
    </Card>
  );
}
