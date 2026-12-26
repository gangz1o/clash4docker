import { Activity, ArrowDownUp, ArrowUpRight, Cpu, HardDriveDownload } from 'lucide-react';
import { useState } from 'react';
import { Button } from '@/components/ui/Button';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { HeroExitStrip } from '@/features/overview/HeroExitStrip';
import {
  HeroTelemetryChart,
  type ChartMetric,
} from '@/features/overview/HeroTelemetryChart';
import type { ConnectionsState } from '@/hooks/useMihomoConnections';
import type { TrafficState } from '@/hooks/useMihomoTraffic';
import { formatBytes, formatSpeed, formatUptime } from '@/lib/format';
import type { MihomoStatus, NavSection } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';
import type { ConnectivityReport } from '@/types/network';

const METRIC_OPTIONS = [
  { value: 'traffic', label: '速率' },
  { value: 'memory', label: '内存' },
];

interface HeroTelemetryPanelProps {
  isLocal: boolean;
  mihomo: MihomoStatus;
  traffic: TrafficState;
  conn: ConnectionsState;
  proxies: Record<string, ProxyNode>;
  groups: ProxyNode[];
  activeGroupName: string;
  onPinGroup: (group: string) => void;
  onSelectNode: (group: string, node: string) => void;
  delays: Record<string, number>;
  testingNode: boolean;
  onTestNode: (nodeName: string) => void;
  connectivity: ConnectivityReport | null;
  loadingConnect: boolean;
  onRefreshConnect: () => void;
  onNavigate: (section: NavSection) => void;
}

export function HeroTelemetryPanel({
  isLocal,
  mihomo,
  traffic,
  conn,
  proxies,
  groups,
  activeGroupName,
  onPinGroup,
  onSelectNode,
  delays,
  testingNode,
  onTestNode,
  connectivity,
  loadingConnect,
  onRefreshConnect,
  onNavigate,
}: HeroTelemetryPanelProps) {
  const [metric, setMetric] = useState<ChartMetric>('traffic');
  const proxyRunning = mihomo.running;
  let directConns = 0;
  let rejectConns = 0;
  let proxyConns = 0;
  for (const c of conn.connections) {
    const exit = (c.chains?.[0] || '').toUpperCase();
    if (exit === 'DIRECT') directConns += 1;
    else if (exit === 'REJECT' || exit.startsWith('REJECT-')) rejectConns += 1;
    else proxyConns += 1;
  }
  const hasDownTraffic = traffic.current.down > 0;

  return (
    <section className="instrument-panel flex-1 flex flex-col justify-between divide-y divide-line">
      <div className="grid grid-cols-2 sm:grid-cols-4">
        <div className="px-3.5 py-3 sm:px-5 sm:py-4 border-r border-b sm:border-b-0 border-line min-w-0">
          <div className="flex items-center justify-between gap-2 text-xs font-medium text-ink-2">
            <span className="inline-flex items-center gap-1.5">
              <ArrowDownUp className="w-3.5 h-3.5 text-brand-ink" />
              实时速率
            </span>
            <span className={`status-dot ${traffic.connected ? 'is-ok' : 'is-mute'}`} />
          </div>
          <div
            className={`text-lg sm:text-xl font-semibold tracking-[-0.03em] tabular mt-1.5 sm:mt-2 truncate ${
              hasDownTraffic ? 'text-brand-ink' : 'text-ink'
            }`}
          >
            {formatSpeed(traffic.current.down)}
          </div>
          <div className="text-xs mono mt-1 sm:mt-1.5 flex items-center gap-1.5 truncate">
            <span className="text-st-info-tx font-medium">↑ {formatSpeed(traffic.current.up)}</span>
          </div>
        </div>

        <div className="px-3.5 py-3 sm:px-5 sm:py-4 border-b sm:border-b-0 sm:border-r border-line min-w-0">
          <div className="flex items-center gap-1.5 text-xs font-medium text-ink-2">
            <HardDriveDownload className="w-3.5 h-3.5 text-st-info-tx" />
            会话累计
          </div>
          <div className="text-lg sm:text-xl font-semibold tracking-[-0.03em] text-ink tabular mt-1.5 sm:mt-2 truncate">
            {formatBytes(conn.downloadTotal)}
          </div>
          <div className="text-xs text-ink-2 mono mt-1 sm:mt-1.5 truncate">
            上传 <span className="text-ink font-medium">{formatBytes(conn.uploadTotal)}</span>
          </div>
        </div>

        <button
          type="button"
          onClick={() => onNavigate('activity')}
          className="px-3.5 py-3 sm:px-5 sm:py-4 border-t-0 border-b-0 border-l-0 border-r border-line min-w-0 text-left bg-transparent hover:bg-shell cursor-pointer transition-colors"
        >
          <div className="flex items-center justify-between text-xs font-medium text-ink-2">
            <span className="inline-flex items-center gap-1.5">
              <Activity className="w-3.5 h-3.5 text-ink-2" />
              活跃连接
            </span>
            <ArrowUpRight className="w-3.5 h-3.5 text-quiet" />
          </div>
          <div className="text-lg sm:text-xl font-semibold tracking-[-0.03em] text-ink tabular mt-1.5 sm:mt-2">
            {conn.connections.length}
          </div>
          <div className="text-xs tabular mt-1 sm:mt-1.5 flex items-center gap-1.5 flex-wrap">
            <span className="text-brand-ink font-medium">代理 {proxyConns}</span>
            <span className="text-faint">·</span>
            <span className="text-st-info-tx font-medium">直连 {directConns}</span>
            {rejectConns > 0 ? (
              <>
                <span className="text-faint">·</span>
                <span className="text-st-err-tx font-medium">拒绝 {rejectConns}</span>
              </>
            ) : null}
          </div>
        </button>

        <div className="px-3.5 py-3 sm:px-5 sm:py-4 min-w-0">
          <div className="flex items-center gap-1.5 text-xs font-medium text-ink-2">
            <Cpu className="w-3.5 h-3.5 text-ink-2" />
            内核内存
          </div>
          <div className="text-lg sm:text-xl font-semibold tracking-[-0.03em] text-ink tabular mt-1.5 sm:mt-2 truncate">
            {formatBytes(traffic.memory.inuse || conn.memory)}
          </div>
          <div className="text-xs text-ink-2 tabular mt-1 sm:mt-1.5 truncate">
            {proxyRunning ? (
              <>
                <span className="font-medium text-ink">
                  {formatUptime(mihomo.startedAt)}
                </span>
                <span className="text-quiet"> · PID {mihomo.pid}</span>
              </>
            ) : isLocal ? (
              <span className="text-st-warn-tx font-medium">已停止</span>
            ) : (
              '远端实例'
            )}
          </div>
        </div>
      </div>

      <div className="px-3.5 py-3.5 sm:px-5 sm:py-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <h2 className="text-md font-semibold tracking-[-0.015em] text-ink m-0">实时吞吐波形</h2>
            <Button
              size="xs"
              variant="ghost"
              onClick={() => onNavigate('activity')}
              className="text-brand-ink hover:text-brand-ink"
            >
              连接日志
              <ArrowUpRight className="w-3.5 h-3.5" />
            </Button>
          </div>
          <SegmentedControl
            options={METRIC_OPTIONS}
            value={metric}
            onChange={(v) => setMetric(v as ChartMetric)}
            soft
          />
        </div>
        <HeroTelemetryChart history={traffic.history} metric={metric} connected={traffic.connected} />
      </div>

      <HeroExitStrip
        isLocal={isLocal}
        proxyRunning={proxyRunning}
        proxies={proxies}
        groups={groups}
        activeGroupName={activeGroupName}
        onPinGroup={onPinGroup}
        onSelectNode={onSelectNode}
        delays={delays}
        testingNode={testingNode}
        onTestNode={onTestNode}
        connectivity={connectivity}
        loadingConnect={loadingConnect}
        onRefreshConnect={onRefreshConnect}
        onNavigate={onNavigate}
      />
    </section>
  );
}
