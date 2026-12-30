import { ArrowUpRight } from 'lucide-react';
import { memo, useState } from 'react';
import { Button } from '@/components/ui/Button';
import { SegmentedControl } from '@/components/ui/SegmentedControl';
import { HeroExitStrip } from '@/features/overview/HeroExitStrip';
import {
  HeroTelemetryChart,
  type ChartMetric,
} from '@/features/overview/HeroTelemetryChart';
import type { ConnectionsState } from '@/hooks/useMihomoConnections';
import type { TrafficState } from '@/hooks/useMihomoTraffic';
import { formatBytes } from '@/lib/format';
import type { NavSection } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';
import type { ConnectivityReport } from '@/types/network';

const METRIC_OPTIONS = [
  { value: 'traffic', label: '速率' },
  { value: 'memory', label: '内存' },
];

interface HeroTelemetryPanelProps {
  isLocal: boolean;
  proxyRunning: boolean;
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

export const HeroTelemetryPanel = memo(function HeroTelemetryPanel({
  isLocal,
  proxyRunning,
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

  return (
    <section className="bg-card rounded-panel shadow-card p-4 sm:p-5 flex-1 flex flex-col justify-between gap-4">
      <div className="space-y-2.5 sm:space-y-3">
        <div className="space-y-1">
          <div className="flex items-center justify-between gap-2 flex-nowrap">
            <div className="flex items-center gap-2.5 min-w-0">
              <h2 className="text-md font-semibold tracking-[-0.015em] text-ink m-0 whitespace-nowrap shrink-0">实时吞吐</h2>
              <span className="hidden sm:inline text-xs mono text-quiet tabular whitespace-nowrap">
                ↓ {formatBytes(conn.downloadTotal)} · ↑ {formatBytes(conn.uploadTotal)}
              </span>
            </div>
            <div className="flex items-center gap-1.5 sm:gap-2 shrink-0">
              <SegmentedControl
                options={METRIC_OPTIONS}
                value={metric}
                onChange={(v) => setMetric(v as ChartMetric)}
                soft
              />
              <Button
                size="xs"
                variant="ghost"
                onClick={() => onNavigate('activity')}
                className="text-brand-ink hover:text-brand-ink shrink-0"
              >
                连接
                <ArrowUpRight className="w-3.5 h-3.5" />
              </Button>
            </div>
          </div>
          <div className="sm:hidden text-2xs mono text-quiet tabular whitespace-nowrap">
            ↓ {formatBytes(conn.downloadTotal)} · ↑ {formatBytes(conn.uploadTotal)}
          </div>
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
});
