import { Power, RefreshCw } from 'lucide-react';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Button } from '@/components/ui/Button';
import { PageHeader } from '@/components/ui/PageHeader';
import { SegmentedControl, type SegmentedOption } from '@/components/ui/SegmentedControl';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
import { EgressInspectorPanel } from '@/features/overview/EgressInspectorPanel';
import { GatewaySpecsPanel } from '@/features/overview/GatewaySpecsPanel';
import { HeroTelemetryPanel } from '@/features/overview/HeroTelemetryPanel';
import { HostNetworkPanel } from '@/features/overview/HostNetworkPanel';
import { TrafficBreakdownPanel } from '@/features/overview/TrafficBreakdownPanel';
import { useOverviewData } from '@/features/overview/useOverviewData';
import { UtilityBarPanel } from '@/features/overview/UtilityBarPanel';
import { useMihomoConnections } from '@/hooks/useMihomoConnections';
import { useMihomoTraffic } from '@/hooks/useMihomoTraffic';
import { formatRelativeTime, formatUptime } from '@/lib/format';
import type { NavSection } from '@/types/glash';

type LowerTab = 'traffic' | 'host' | 'ops';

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
  const [, setClockTick] = useState(0);

  const isLocal = activeBackendId === 'local';
  const proxyRunning = Boolean(overview?.mihomo.running);
  const canStream = Boolean(overview && (proxyRunning || !isLocal));

  const traffic = useMihomoTraffic(activeBackendId, canStream);
  const conn = useMihomoConnections(activeBackendId, canStream);
  const data = useOverviewData(activeBackendId, canStream, proxyRunning, mihomoConfig?.mode);

  useEffect(() => {
    if (!proxyRunning) return;
    const timer = window.setInterval(() => setClockTick((n) => n + 1), 15000);
    return () => window.clearInterval(timer);
  }, [proxyRunning]);

  const activeProfile = overview?.activeProfile;
  const remoteBackend =
    !overview || isLocal ? null : overview.remoteBackends.find((b) => b.id === activeBackendId) ?? null;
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
      push('ok', '订阅更新并热加载完成');
    } catch (err) { push('err', err instanceof Error ? err.message : '订阅更新失败'); }
    finally { setBusySub(false); }
  }, [refreshAll, data.loadMihomoMeta, push]);

  const handleRefreshEgress = useCallback(() => { void data.refreshEgress(true); }, [data.refreshEgress]);
  const handleCheckPurity = useCallback((force: boolean) => { void data.checkPurity(force); }, [data.checkPurity]);
  const handleRefreshSubClick = useCallback(() => { void handleRefreshSub(); }, [handleRefreshSub]);

  if (!overview) return null;

  const handleStartProxy = async () => {
    setBusyPower(true);
    try {
      await glashApi.startMihomo();
      await refreshAll();
      push('ok', '代理服务已开启');
    } catch (err) { push('err', err instanceof Error ? err.message : '开启代理失败'); }
    finally { setBusyPower(false); }
  };

  const handleRefreshAll = async () => {
    if (busyRefreshAll) return;
    setBusyRefreshAll(true);
    try {
      const tasks: Promise<unknown>[] = [refreshAll(), data.loadMihomoMeta()];
      if (isLocal) tasks.push(data.refreshEgress(true), data.refreshConnectivity(true));
      await Promise.all(tasks);
      push('ok', isLocal ? '运行状态与网络探测已刷新' : '远端实例状态已刷新');
    } finally { setBusyRefreshAll(false); }
  };

  const refreshingAll = busyRefreshAll || data.loadingEgress || data.loadingConnect;

  return (
    <div className="space-y-4">
      <PageHeader
        title="运行概览"
        subtitle={
          <>
            glash v{overview.version}
            {proxyRunning && overview.mihomo.startedAt
              ? ` · 已运行 ${formatUptime(overview.mihomo.startedAt)}`
              : isLocal
                ? ' · 代理已停止'
                : ' · 远端实例'}
            {activeProfile
              ? ` · ${activeProfile.name}（${formatRelativeTime(activeProfile.updatedAt)}）`
              : overview.readOnly
                ? ' · 只读模式'
                : ''}
          </>
        }
        actions={
          <>
            {isLocal && !overview.readOnly && activeProfile?.type === 'subscription' ? (
              <Button variant="primary" size="sm" disabled={busySub} onClick={() => void handleRefreshSub()}>
                <RefreshCw className={`w-3.5 h-3.5 ${busySub ? 'animate-spin' : ''}`} />
                更新订阅
              </Button>
            ) : null}
            <Button variant="secondary" size="sm" disabled={refreshingAll} onClick={() => void handleRefreshAll()}>
              <RefreshCw className={`w-3.5 h-3.5 ${refreshingAll ? 'animate-spin' : ''}`} />
              {refreshingAll ? '探测中...' : '刷新探测'}
            </Button>
          </>
        }
      />

      {isLocal && !proxyRunning ? (
        <div className="instrument-panel px-5 py-3 flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0 space-y-1">
            <div className="flex items-center gap-2.5 text-sm text-ink-2">
              <span className={`status-dot ${overview.mihomo.lastError ? 'is-err' : 'is-warn'}`} />
              <span>
                本机 Mihomo 代理服务已关闭（端口 {overview.ports.http}/{overview.ports.socks}/
                {overview.ports.mixed} 与 TUN 暂停），控制面板持续在线。
              </span>
            </div>
            {overview.mihomo.lastError ? (
              <div className="text-xs mono text-st-err-tx pl-4 break-all">
                最近错误：{overview.mihomo.lastError}
              </div>
            ) : null}
          </div>
          <Button size="sm" variant="primary" disabled={busyPower} onClick={() => void handleStartProxy()}>
            <Power className="w-3.5 h-3.5" />
            {busyPower ? '开启中...' : '开启代理'}
          </Button>
        </div>
      ) : null}

      <div className="grid grid-cols-1 xl:grid-cols-12 gap-4 items-stretch">
        <div className="xl:col-span-8 flex flex-col">
          <HeroTelemetryPanel
            isLocal={isLocal}
            mihomo={overview.mihomo}
            traffic={traffic}
            conn={conn}
            proxies={data.proxies}
            groups={data.groups}
            activeGroupName={data.activeGroupName}
            onPinGroup={data.setPinnedGroup}
            onSelectNode={(group, node) => void data.selectGroupNode(group, node)}
            delays={data.delays}
            testingNode={data.testingNode}
            onTestNode={(node) => void data.testLeafDelay(node)}
            connectivity={data.connectivity}
            loadingConnect={data.loadingConnect}
            onRefreshConnect={() => void data.refreshConnectivity(true)}
            onNavigate={onNavigate}
          />
        </div>
        <div className="xl:col-span-4 flex flex-col">
          <EgressInspectorPanel
            isLocal={isLocal}
            proxyRunning={proxyRunning}
            egress={data.egress}
            loadingEgress={data.loadingEgress}
            purity={data.purity}
            loadingPurity={data.loadingPurity}
            onRefreshEgress={handleRefreshEgress}
            onCheckPurity={handleCheckPurity}
          />
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
        <SegmentedControl value={effectiveLowerTab} onChange={setLowerTab} options={lowerTabOptions} soft aria-label="概览扩展面板切换" />
        <span className="text-2xs text-quiet hidden sm:inline">
          按 <span className="kbd-hint">⌘K</span> 快速跳转与切换模式
        </span>
      </div>

      {effectiveLowerTab === 'traffic' ? (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 items-stretch">
          <div className="lg:col-span-7 flex flex-col">
            <TrafficBreakdownPanel connections={conn.connections} onNavigate={onNavigate} />
          </div>
          <div className="lg:col-span-5 flex flex-col">
            <GatewaySpecsPanel
              activeProfile={activeProfile}
              readOnly={overview.readOnly}
              isLocal={isLocal}
              remoteBackend={remoteBackend}
              proxyProviders={data.proxyProviders}
              leafNodeCount={data.leafNodeCount}
              groupCount={data.groups.length}
              rulesCount={data.rulesCount}
              ruleProvidersCount={data.ruleProvidersCount}
              busyRefresh={busySub}
              onRefreshSub={handleRefreshSubClick}
              ports={overview.ports}
              runtime={overview.runtime}
              mihomoConfig={mihomoConfig}
              onNavigate={onNavigate}
              onOpenTunSettings={onOpenTunSettings}
            />
          </div>
        </div>
      ) : null}

      {effectiveLowerTab === 'host' && isLocal ? (
        <HostNetworkPanel diagnostics={overview.diagnostics} mihomo={overview.mihomo} ports={overview.ports} onNavigate={onNavigate} onOpenTunSettings={onOpenTunSettings} />
      ) : null}

      {effectiveLowerTab === 'ops' ? (
        <UtilityBarPanel backendId={activeBackendId} isLocal={isLocal} readOnly={overview.readOnly} proxyRunning={proxyRunning} canQuery={canStream} diagnostics={overview.diagnostics} defaultHealthOpen onRefreshAll={refreshAll} />
      ) : null}
    </div>
  );
}
