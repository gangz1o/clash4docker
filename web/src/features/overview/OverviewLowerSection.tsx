import { GatewaySpecsPanel } from '@/features/overview/GatewaySpecsPanel';
import { HostNetworkPanel } from '@/features/overview/HostNetworkPanel';
import { TrafficBreakdownPanel } from '@/features/overview/TrafficBreakdownPanel';
import { UtilityBarPanel } from '@/features/overview/UtilityBarPanel';
import type { BackendSummary, NavSection, Overview, Profile } from '@/types/glash';
import type { ConnectionItem, MihomoConfig, ProxyProvider } from '@/types/mihomo';

export type LowerTab = 'traffic' | 'host' | 'ops';

interface OverviewLowerSectionProps {
  tab: LowerTab;
  activeBackendId: string;
  isLocal: boolean;
  proxyRunning: boolean;
  canStream: boolean;
  overview: Overview;
  activeProfile?: Profile | null;
  remoteBackend: BackendSummary | null;
  connections: ConnectionItem[];
  proxyProviders: ProxyProvider[];
  leafNodeCount: number;
  groupCount: number;
  rulesCount: number;
  ruleProvidersCount: number;
  busySub: boolean;
  mihomoConfig: MihomoConfig | null;
  onRefreshSub: () => void;
  onRefreshAll: () => Promise<void>;
  onNavigate: (section: NavSection) => void;
  onOpenTunSettings?: () => void;
}

export function OverviewLowerSection({
  tab,
  activeBackendId,
  isLocal,
  proxyRunning,
  canStream,
  overview,
  activeProfile,
  remoteBackend,
  connections,
  proxyProviders,
  leafNodeCount,
  groupCount,
  rulesCount,
  ruleProvidersCount,
  busySub,
  mihomoConfig,
  onRefreshSub,
  onRefreshAll,
  onNavigate,
  onOpenTunSettings,
}: OverviewLowerSectionProps) {
  if (tab === 'traffic') {
    return (
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-stretch">
        <div className="lg:col-span-7 flex flex-col">
          <TrafficBreakdownPanel connections={connections} onNavigate={onNavigate} />
        </div>
        <div className="lg:col-span-5 flex flex-col">
          <GatewaySpecsPanel
            activeProfile={activeProfile}
            readOnly={overview.readOnly}
            isLocal={isLocal}
            remoteBackend={remoteBackend}
            proxyProviders={proxyProviders}
            leafNodeCount={leafNodeCount}
            groupCount={groupCount}
            rulesCount={rulesCount}
            ruleProvidersCount={ruleProvidersCount}
            busyRefresh={busySub}
            onRefreshSub={onRefreshSub}
            ports={overview.ports}
            runtime={overview.runtime}
            mihomoConfig={mihomoConfig}
            onNavigate={onNavigate}
            onOpenTunSettings={onOpenTunSettings}
          />
        </div>
      </div>
    );
  }

  if (tab === 'host' && isLocal) {
    return (
      <HostNetworkPanel
        diagnostics={overview.diagnostics}
        mihomo={overview.mihomo}
        ports={overview.ports}
        onNavigate={onNavigate}
        onOpenTunSettings={onOpenTunSettings}
      />
    );
  }

  return (
    <UtilityBarPanel
      backendId={activeBackendId}
      isLocal={isLocal}
      readOnly={overview.readOnly}
      proxyRunning={proxyRunning}
      canQuery={canStream}
      diagnostics={overview.diagnostics}
      defaultHealthOpen
      onRefreshAll={onRefreshAll}
    />
  );
}
