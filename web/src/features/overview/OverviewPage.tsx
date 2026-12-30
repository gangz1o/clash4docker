import { RefreshCw } from 'lucide-react';
import { useCallback, useMemo, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { SegmentedControl, type SegmentedOption } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { MASK_IP_KEY, readMaskPref } from '@/features/overview/EgressFlag';
import { EgressInspectorPanel } from '@/features/overview/EgressInspectorPanel';
import {
  readRadarCollapsed,
  RouteRadarPanel,
  saveRadarCollapsed,
} from '@/features/overview/globe/RouteRadarPanel';
import { HeroTelemetryPanel } from '@/features/overview/HeroTelemetryPanel';
import {
  OverviewLowerSection,
  type LowerTab,
} from '@/features/overview/OverviewLowerSection';
import { useOverviewData } from '@/features/overview/useOverviewData';
import { useMihomoConnections } from '@/hooks/useMihomoConnections';
import { useMihomoTraffic } from '@/hooks/useMihomoTraffic';
import { useVisibleInterval } from '@/hooks/useVisibleInterval';
import { formatRelativeTime } from '@/lib/format';
import type { NavSection } from '@/types/glash';

interface OverviewPageProps {
  onNavigate: (section: NavSection) => void;
  onOpenTunSettings?: () => void;
}

export function OverviewPage({ onNavigate, onOpenTunSettings }: OverviewPageProps) {
  const { overview, activeBackendId, mihomoConfig, refreshAll } = useAppSession();
  const { push } = useToast();
  const [lowerTab, setLowerTab] = useState<LowerTab>('traffic');
  const [busySub, setBusySub] = useState(false);
  const [busyPower, setBusyPower] = useState(false);
  const [busyRefreshAll, setBusyRefreshAll] = useState(false);
  const [maskedIp, setMaskedIp] = useState<boolean>(readMaskPref);
  const [radarCollapsed, setRadarCollapsed] = useState<boolean>(readRadarCollapsed);
  const [, setClockTick] = useState(0);

  const handleToggleMaskIp = useCallback(() => {
    setMaskedIp((prev) => {
      const next = !prev;
      try { localStorage.setItem(MASK_IP_KEY, next ? '1' : '0'); } catch { /* ignore */ }
      return next;
    });
  }, []);

  const handleToggleRadarCollapse = useCallback(() => {
    setRadarCollapsed((prev) => {
      const next = !prev;
      saveRadarCollapsed(next);
      return next;
    });
  }, []);

  const isLocal = activeBackendId === 'local';
  const proxyRunning = Boolean(overview?.mihomo.running);
  const canStream = Boolean(overview && (proxyRunning || !isLocal));

  const conn = useMihomoConnections(activeBackendId, canStream, false, {
    trackClosed: false,
    trackSpeeds: !radarCollapsed,
  });
  const traffic = useMihomoTraffic(activeBackendId, canStream, {
    enableMemoryStream: false,
    externalMemory: conn.memory,
  });
  const data = useOverviewData(activeBackendId, canStream, proxyRunning, mihomoConfig?.mode);

  const bumpClock = useCallback(() => setClockTick((n) => n + 1), []);
  useVisibleInterval(bumpClock, 15000, proxyRunning, bumpClock);

  const activeProfile = overview?.activeProfile;
  const remoteBackend =
    !overview || isLocal
      ? null
      : overview.remoteBackends.find((b) => b.id === activeBackendId) ?? null;
  const hasHostAlert = Boolean(
    overview?.diagnostics.network?.hints?.some((h) => h.level === 'warn' || h.level === 'error') ||
      (overview?.mihomo.restartCount ?? 0) > 0,
  );
  const effectiveLowerTab: LowerTab = !isLocal && lowerTab === 'host' ? 'traffic' : lowerTab;

  const lowerTabOptions = useMemo<SegmentedOption<LowerTab>[]>(
    () => [
      { value: 'traffic', label: '流量与网关' },
      ...(isLocal
        ? [{
            value: 'host' as const,
            label: (
              <span className="inline-flex items-center gap-1.5">
                <span>宿主机与设备</span>
                {hasHostAlert ? <span className="status-dot is-warn" /> : null}
              </span>
            ),
          }]
        : []),
      { value: 'ops', label: 'DNS 与维护' },
    ],
    [isLocal, hasHostAlert],
  );

  const handleRefreshSub = useCallback(async () => {
    setBusySub(true);
    try {
      await glashApi.refreshActiveProfile();
      await Promise.all([refreshAll(), data.loadMihomoMeta()]);
      push('ok', '订阅已更新');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '订阅更新失败');
    } finally {
      setBusySub(false);
    }
  }, [refreshAll, data.loadMihomoMeta, push]);

  const handleStartProxy = useCallback(async () => {
    setBusyPower(true);
    try {
      await glashApi.startMihomo();
      await refreshAll();
      push('ok', '代理已开启');
    } catch (err) {
      push('err', err instanceof Error ? err.message : '开启代理失败');
    } finally {
      setBusyPower(false);
    }
  }, [refreshAll, push]);

  const handleRefreshAll = useCallback(async () => {
    if (busyRefreshAll) return;
    setBusyRefreshAll(true);
    try {
      const tasks: Promise<unknown>[] = [refreshAll(), data.loadMihomoMeta()];
      if (isLocal) tasks.push(data.refreshEgress(true), data.refreshConnectivity(true));
      await Promise.all(tasks);
      push('ok', '探测已刷新');
    } finally {
      setBusyRefreshAll(false);
    }
  }, [busyRefreshAll, refreshAll, data.loadMihomoMeta, data.refreshEgress, data.refreshConnectivity, isLocal, push]);

  const handleRefreshEgress = useCallback(() => { void data.refreshEgress(true); }, [data.refreshEgress]);
  const handleCheckPurity = useCallback((force: boolean) => { void data.checkPurity(force); }, [data.checkPurity]);
  const handleRefreshSubClick = useCallback(() => { void handleRefreshSub(); }, [handleRefreshSub]);
  const handleStartProxyClick = useCallback(() => { void handleStartProxy(); }, [handleStartProxy]);
  const handleRefreshAllClick = useCallback(() => { void handleRefreshAll(); }, [handleRefreshAll]);
  const handleSelectNode = useCallback((g: string, n: string) => { void data.selectGroupNode(g, n); }, [data.selectGroupNode]);
  const handleTestNode = useCallback((n: string) => { void data.testLeafDelay(n); }, [data.testLeafDelay]);
  const handleRefreshConnect = useCallback(() => { void data.refreshConnectivity(true); }, [data.refreshConnectivity]);

  if (!overview) return null;

  const refreshingAll = busyRefreshAll || data.loadingEgress || data.loadingConnect;
  const metaText = !isLocal
    ? remoteBackend?.name || '远端实例'
    : activeProfile
      ? `${activeProfile.name} · ${formatRelativeTime(activeProfile.updatedAt)}`
      : overview.readOnly
        ? '只读配置'
        : `v${overview.version}`;

  return (
    <div className="flex flex-col gap-4">
      <div className="hidden lg:flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs text-quiet tabular truncate">{metaText}</span>
        <div className="flex items-center gap-2 shrink-0">
          {isLocal && !overview.readOnly && activeProfile?.type === 'subscription' ? (
            <Button variant="primary" size="xs" disabled={busySub} onClick={handleRefreshSubClick}>
              <RefreshCw className={`w-3.5 h-3.5 ${busySub ? 'animate-spin' : ''}`} />
              更新订阅
            </Button>
          ) : null}
          <Button variant="secondary" size="xs" disabled={refreshingAll} onClick={handleRefreshAllClick}>
            <RefreshCw className={`w-3.5 h-3.5 ${refreshingAll ? 'animate-spin' : ''}`} />
            {refreshingAll ? '探测中' : '刷新探测'}
          </Button>
        </div>
      </div>

      <RouteRadarPanel
        isLocal={isLocal} proxyRunning={proxyRunning} readOnly={overview.readOnly}
        activeProfile={activeProfile} mihomo={overview.mihomo} traffic={traffic}
        ports={overview.ports} mihomoConfig={mihomoConfig} remoteBackend={remoteBackend}
        egress={data.egress} purity={data.purity} connectivity={data.connectivity}
        conn={conn} proxies={data.proxies} activeGroupName={data.activeGroupName}
        maskedIp={maskedIp} busyPower={busyPower} onStartProxy={handleStartProxyClick}
        onNavigate={onNavigate} onRefreshProbe={handleRefreshAllClick} refreshingProbe={refreshingAll}
        collapsed={radarCollapsed} onToggleCollapse={handleToggleRadarCollapse}
      />

      <div className="grid grid-cols-1 xl:grid-cols-12 gap-4 items-stretch">
        <div className="xl:col-span-8 flex flex-col">
          <HeroTelemetryPanel
            isLocal={isLocal} proxyRunning={proxyRunning} traffic={traffic} conn={conn}
            proxies={data.proxies} groups={data.groups} activeGroupName={data.activeGroupName}
            onPinGroup={data.setPinnedGroup} onSelectNode={handleSelectNode}
            delays={data.delays} testingNode={data.testingNode} onTestNode={handleTestNode}
            connectivity={data.connectivity} loadingConnect={data.loadingConnect}
            onRefreshConnect={handleRefreshConnect} onNavigate={onNavigate}
          />
        </div>
        <div className="xl:col-span-4 flex flex-col">
          <EgressInspectorPanel
            isLocal={isLocal} proxyRunning={proxyRunning} egress={data.egress}
            loadingEgress={data.loadingEgress} purity={data.purity} loadingPurity={data.loadingPurity}
            masked={maskedIp} onToggleMask={handleToggleMaskIp}
            onRefreshEgress={handleRefreshEgress} onCheckPurity={handleCheckPurity}
          />
        </div>
      </div>

      <div className="flex items-center pt-1 min-w-0 max-w-full">
        <SegmentedControl
          value={effectiveLowerTab}
          onChange={setLowerTab}
          options={lowerTabOptions}
          soft
          aria-label="概览扩展面板切换"
        />
      </div>

      <OverviewLowerSection
        tab={effectiveLowerTab}
        activeBackendId={activeBackendId}
        isLocal={isLocal}
        proxyRunning={proxyRunning}
        canStream={canStream}
        overview={overview}
        activeProfile={activeProfile}
        remoteBackend={remoteBackend}
        connections={conn.connections}
        proxyProviders={data.proxyProviders}
        leafNodeCount={data.leafNodeCount}
        groupCount={data.groups.length}
        rulesCount={data.rulesCount}
        ruleProvidersCount={data.ruleProvidersCount}
        busySub={busySub}
        mihomoConfig={mihomoConfig}
        onRefreshSub={handleRefreshSubClick}
        onRefreshAll={refreshAll}
        onNavigate={onNavigate}
        onOpenTunSettings={onOpenTunSettings}
      />
    </div>
  );
}
