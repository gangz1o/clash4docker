import { ArrowDown, ArrowUp, Pause, Play, Search, Trash2 } from 'lucide-react';
import { useMemo, useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { EmptyState } from '@/components/ui/EmptyState';
import { Input } from '@/components/ui/Field';
import { PillChip } from '@/components/ui/PillChip';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { ConnectionDetailDrawer } from '@/features/activity/ConnectionDetailDrawer';
import { ConnectionsRow } from '@/features/activity/ConnectionsRow';
import {
  FILTER_CHIPS,
  matchesConnFilter,
  sortConnections,
  type ConnFilterChip,
  type ConnSortKey,
  type ConnViewMode,
  type SortDir,
} from '@/features/activity/connectionsHelpers';
import { useMihomoConnections } from '@/hooks/useMihomoConnections';
import { formatBytes } from '@/lib/format';

const MAX_RENDER = 150;

export function ConnectionsTable() {
  const { activeBackendId, overview } = useAppSession();
  const { push } = useToast();
  const [viewMode, setViewMode] = useState<ConnViewMode>('active');
  const [paused, setPaused] = useState(false);
  const [query, setQuery] = useState('');
  const [chip, setChip] = useState<ConnFilterChip>('all');
  const [sortKey, setSortKey] = useState<ConnSortKey>('speed');
  const [sortDir, setSortDir] = useState<SortDir>('desc');
  const [selectedRef, setSelectedRef] = useState<{ id: string; mode: ConnViewMode } | null>(null);
  const [confirmCloseAll, setConfirmCloseAll] = useState(false);
  const [closingAll, setClosingAll] = useState(false);

  const canStream = Boolean(overview && (overview.mihomo.running || activeBackendId !== 'local'));

  const { connections, closedConnections, speeds, downloadTotal, uploadTotal, connected } =
    useMihomoConnections(activeBackendId, canStream, paused);

  const sourceList = viewMode === 'active' ? connections : closedConnections;

  const filtered = useMemo(() => {
    const matched = sourceList.filter((c) => matchesConnFilter(c, chip, query.trim()));
    return sortConnections(matched, sortKey, sortDir, speeds);
  }, [sourceList, chip, query, sortKey, sortDir, speeds]);

  const selectedConn = useMemo(() => {
    if (!selectedRef) return null;
    if (selectedRef.mode === 'active') {
      return (
        connections.find((c) => c.id === selectedRef.id) ??
        closedConnections.find((c) => c.id === selectedRef.id) ??
        null
      );
    }
    return closedConnections.find((c) => c.id === selectedRef.id) ?? null;
  }, [selectedRef, connections, closedConnections]);

  const selectedIsClosed = Boolean(
    selectedConn && !connections.some((c) => c.id === selectedConn.id),
  );

  const toggleSort = (key: ConnSortKey) => {
    if (sortKey === key) setSortDir((d) => (d === 'desc' ? 'asc' : 'desc'));
    else {
      setSortKey(key);
      setSortDir('desc');
    }
  };

  const renderSortIcon = (key: ConnSortKey) =>
    sortKey !== key ? null : sortDir === 'desc' ? (
      <ArrowDown className="w-3 h-3 inline ml-0.5" />
    ) : (
      <ArrowUp className="w-3 h-3 inline ml-0.5" />
    );

  const closeOne = async (id: string) => {
    try {
      await mihomoApi.closeConnection(activeBackendId, id);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '断开连接失败');
    }
  };

  const handleCloseAll = async () => {
    setClosingAll(true);
    try {
      await mihomoApi.closeAllConnections(activeBackendId);
      push('ok', '已断开全部活跃连接');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '操作失败');
    } finally {
      setClosingAll(false);
      setConfirmCloseAll(false);
    }
  };

  const viewOptions: { value: ConnViewMode; label: string }[] = [
    { value: 'active', label: `活跃 (${connections.length})` },
    { value: 'closed', label: `已关闭 (${closedConnections.length})` },
  ];

  return (
    <>
      <Card className="p-0 overflow-hidden">
        <div className="px-4 py-3 border-b border-line space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2.5 flex-wrap text-sm tabular">
              <Badge tone={!canStream ? 'warn' : connected ? 'ok' : 'mute'} dot>
                {!canStream ? '代理已停' : connected ? 'WS 实时' : '连接中'}
              </Badge>
              <SegmentedControl options={viewOptions} value={viewMode} onChange={setViewMode} soft />
              <span className="text-quiet text-xs">
                累计 ↓ {formatBytes(downloadTotal)} · ↑ {formatBytes(uploadTotal)}
              </span>
            </div>

            <div className="flex items-center gap-2 flex-wrap">
              <div className="relative w-56">
                <Search className="w-3.5 h-3.5 text-quiet absolute left-3 top-1/2 -translate-y-1/2" />
                <Input
                  aria-label="搜索连接"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="域名 / 嗅探 / IP / 规则 / 进程..."
                  className="pl-8 h-8 text-xs"
                />
              </div>
              <Button size="sm" disabled={!canStream} onClick={() => setPaused((v) => !v)}>
                {paused ? <Play className="w-3.5 h-3.5" /> : <Pause className="w-3.5 h-3.5" />}
                {paused ? '继续' : '暂停'}
              </Button>
              <Button
                size="sm"
                variant="danger"
                disabled={!canStream || connections.length === 0}
                onClick={() => setConfirmCloseAll(true)}
              >
                <Trash2 className="w-3.5 h-3.5" />
                全部断开
              </Button>
            </div>
          </div>

          <div className="flex items-center justify-between gap-2 flex-wrap">
            <div className="flex items-center gap-1.5 flex-wrap">
              {FILTER_CHIPS.map((c) => (
                <PillChip key={c.id} active={chip === c.id} onClick={() => setChip(c.id)}>
                  {c.label}
                </PillChip>
              ))}
            </div>
            <span className="text-xs text-quiet tabular">
              匹配 {filtered.length} 条
              {filtered.length > MAX_RENDER ? `（仅展示前 ${MAX_RENDER} 条，请筛选缩小范围）` : ''}
            </span>
          </div>
        </div>

        {filtered.length === 0 ? (
          <EmptyState
            title={!canStream ? '本机代理服务已关闭' : viewMode === 'closed' ? '暂无已关闭连接记录' : '暂无匹配的活跃连接'}
            description={
              !canStream
                ? '开启代理服务后将自动恢复实时连接流'
                : query || chip !== 'all'
                  ? '请尝试调整关键词或过滤条件'
                  : '产生网络流量后连接将实时显示在此处'
            }
          />
        ) : (
          <div className="overflow-x-auto">
            <table className="data-table">
              <thead>
                <tr>
                  <th>目标主机</th>
                  <th>链路</th>
                  <th>规则</th>
                  <th className="text-right">
                    <button
                      type="button"
                      onClick={() => toggleSort('speed')}
                      className="bg-transparent border-0 p-0 text-xs font-medium text-quiet hover:text-ink cursor-pointer"
                    >
                      实时速率{renderSortIcon('speed')}
                    </button>
                  </th>
                  <th className="text-right">
                    <button
                      type="button"
                      onClick={() => toggleSort('traffic')}
                      className="bg-transparent border-0 p-0 text-xs font-medium text-quiet hover:text-ink cursor-pointer"
                    >
                      下载 / 上传{renderSortIcon('traffic')}
                    </button>
                  </th>
                  <th className="text-right">
                    <button
                      type="button"
                      onClick={() => toggleSort('duration')}
                      className="bg-transparent border-0 p-0 text-xs font-medium text-quiet hover:text-ink cursor-pointer"
                    >
                      时长{renderSortIcon('duration')}
                    </button>
                  </th>
                  {viewMode === 'active' ? <th className="text-right">操作</th> : null}
                </tr>
              </thead>
              <tbody>
                {filtered.slice(0, MAX_RENDER).map((c) => (
                  <ConnectionsRow
                    key={c.id}
                    conn={c}
                    speed={speeds[c.id]}
                    isActiveView={viewMode === 'active'}
                    onSelect={() => setSelectedRef({ id: c.id, mode: viewMode })}
                    onClose={() => void closeOne(c.id)}
                  />
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <ConnectionDetailDrawer
        connection={selectedConn}
        speed={selectedConn ? speeds[selectedConn.id] : undefined}
        closed={selectedIsClosed}
        onClose={() => setSelectedRef(null)}
        onCloseConnection={(id) => void closeOne(id)}
      />

      <ConfirmDialog
        open={confirmCloseAll}
        title="断开全部活跃连接？"
        description="确认断开当前所有活跃连接吗？正在进行的传输将会立即中断。"
        confirmText="全部断开"
        tone="danger"
        busy={closingAll}
        onCancel={() => setConfirmCloseAll(false)}
        onConfirm={() => void handleCloseAll()}
      />
    </>
  );
}
