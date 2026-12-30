import { Pause, Play, Trash2 } from 'lucide-react';
import { useCallback, useMemo, useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { EmptyState } from '@/components/ui/EmptyState';
import { SearchInput } from '@/components/ui/Field';
import { PillChip } from '@/components/ui/PillChip';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { SortableTableHead, Table, TableBody, TableHead, TableHeader, TableRow } from '@/components/ui/Table';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { ConnectionDetailDrawer } from '@/features/activity/ConnectionDetailDrawer';
import { ConnectionsMobileList } from '@/features/activity/ConnectionsMobileList';
import { ConnectionsRow } from '@/features/activity/ConnectionsRow';
import {
  CONN_PERSIST,
  FILTER_CHIPS,
  matchesConnFilter,
  sortConnections,
  type ConnSortKey,
  type ConnViewMode,
  type SortDir,
} from '@/features/activity/connectionsHelpers';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { useMihomoConnections } from '@/hooks/useMihomoConnections';
import { usePersistedEnum, usePersistedSearch } from '@/hooks/usePersistedState';
import { formatBytes } from '@/lib/format';

const MAX_RENDER_DESKTOP = 150;
const MAX_RENDER_MOBILE = 60;
const MD_UP_QUERY = '(min-width: 768px)';

export function ConnectionsTable() {
  const { activeBackendId, overview } = useAppSession();
  const { push } = useToast();
  const isDesktop = useMediaQuery(MD_UP_QUERY, true);
  const maxRender = isDesktop ? MAX_RENDER_DESKTOP : MAX_RENDER_MOBILE;
  const [viewMode, setViewMode] = usePersistedEnum(CONN_PERSIST.viewKey, 'active', CONN_PERSIST.viewModes);
  const [paused, setPaused] = useState(false);
  const [query, setQuery] = usePersistedSearch(CONN_PERSIST.queryKey);
  const [chip, setChip] = usePersistedEnum(CONN_PERSIST.chipKey, 'all', CONN_PERSIST.chipIds);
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

  const closeOne = useCallback(async (id: string) => {
    try { await mihomoApi.closeConnection(activeBackendId, id); }
    catch (err) { push('err', err instanceof Error ? err.message : '断开连接失败'); }
  }, [activeBackendId, push]);

  const handleSelectConn = useCallback((id: string) => setSelectedRef({ id, mode: viewMode }), [viewMode]);
  const handleCloseConn = useCallback((id: string) => { void closeOne(id); }, [closeOne]);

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
        <div className="px-4 pt-4 pb-3 space-y-2.5">
          <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
            <div className="flex items-center gap-2 flex-nowrap overflow-x-auto no-scrollbar max-w-full text-sm tabular">
              <Badge tone={!canStream ? 'warn' : paused ? 'mute' : connected ? 'ok' : 'mute'} dot className="shrink-0">
                {!canStream ? '代理已停' : paused ? '已暂停' : connected ? 'WS 实时' : '连接中'}
              </Badge>
              <SegmentedControl options={viewOptions} value={viewMode} onChange={setViewMode} soft className="shrink-0" />
              <span className="hidden sm:inline text-quiet text-xs whitespace-nowrap shrink-0">
                ↓ {formatBytes(downloadTotal)} · ↑ {formatBytes(uploadTotal)}
              </span>
            </div>

            <div className="flex flex-col sm:flex-row sm:items-center gap-2 w-full sm:w-auto">
              <SearchInput
                compact
                aria-label="搜索连接"
                value={query}
                onValueChange={setQuery}
                placeholder="域名 / IP / 规则 / 进程..."
                wrapperClassName="w-full sm:w-56"
              />
              <div className="flex items-center justify-between sm:justify-start gap-2 flex-nowrap overflow-x-auto no-scrollbar">
                <span className="sm:hidden text-2xs text-quiet tabular whitespace-nowrap shrink-0">
                  ↓ {formatBytes(downloadTotal)} · ↑ {formatBytes(uploadTotal)}
                </span>
                <div className="flex items-center gap-1.5 flex-nowrap shrink-0">
                  <Button size="sm" className="px-2.5 sm:px-3.5 shrink-0" disabled={!canStream} onClick={() => setPaused((v) => !v)}>
                    {paused ? <Play className="w-3.5 h-3.5" /> : <Pause className="w-3.5 h-3.5" />}
                    {paused ? '继续' : '暂停'}
                  </Button>
                  <Button
                    size="sm"
                    variant="danger"
                    className="px-2.5 sm:px-3.5 shrink-0"
                    disabled={!canStream || connections.length === 0}
                    onClick={() => setConfirmCloseAll(true)}
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                    全部断开
                  </Button>
                </div>
              </div>
            </div>
          </div>

          <div className="flex items-center justify-between gap-2 min-w-0">
            <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar min-w-0 flex-1">
              {FILTER_CHIPS.map((c) => (
                <PillChip key={c.id} active={chip === c.id} onClick={() => setChip(c.id)} className="shrink-0">
                  {c.label}
                </PillChip>
              ))}
            </div>
            <span className="text-xs text-quiet tabular whitespace-nowrap shrink-0">
              {filtered.length} 条{filtered.length > maxRender ? `（前 ${maxRender} 条）` : ''}
            </span>
          </div>
        </div>

        {filtered.length === 0 ? (
          <EmptyState
            title={!canStream ? '代理已停' : viewMode === 'closed' ? '暂无历史连接' : '暂无活跃连接'}
            description={
              !canStream
                ? '开启代理后恢复连接流'
                : query || chip !== 'all'
                  ? '尝试调整筛选条件'
                  : undefined
            }
          />
        ) : !isDesktop ? (
          <ConnectionsMobileList
            items={filtered.slice(0, maxRender)}
            speeds={speeds}
            isActiveView={viewMode === 'active'}
            sortKey={sortKey}
            sortDir={sortDir}
            onToggleSort={toggleSort}
            onSelect={handleSelectConn}
            onClose={handleCloseConn}
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>目标主机</TableHead>
                <TableHead>链路</TableHead>
                <TableHead>规则</TableHead>
                <SortableTableHead align="right" active={sortKey === 'speed'} direction={sortDir} onSort={() => toggleSort('speed')}>
                  实时速率
                </SortableTableHead>
                <SortableTableHead align="right" active={sortKey === 'traffic'} direction={sortDir} onSort={() => toggleSort('traffic')}>
                  下载 / 上传
                </SortableTableHead>
                <SortableTableHead align="right" active={sortKey === 'duration'} direction={sortDir} onSort={() => toggleSort('duration')}>
                  时长
                </SortableTableHead>
                {viewMode === 'active' ? <TableHead className="text-right">操作</TableHead> : null}
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.slice(0, maxRender).map((c) => (
                <ConnectionsRow
                  key={c.id}
                  conn={c}
                  speed={speeds[c.id]}
                  isActiveView={viewMode === 'active'}
                  onSelect={handleSelectConn}
                  onClose={handleCloseConn}
                />
              ))}
            </TableBody>
          </Table>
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
        description="将立即中断当前所有传输。"
        confirmText="全部断开"
        tone="danger"
        busy={closingAll}
        onCancel={() => setConfirmCloseAll(false)}
        onConfirm={() => void handleCloseAll()}
      />
    </>
  );
}
