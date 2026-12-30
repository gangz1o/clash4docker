import { ArrowUpRight, ChevronRight, RefreshCw } from 'lucide-react';
import { memo, useCallback, useMemo, type ChangeEvent } from 'react';
import { Button } from '@/components/ui/Button';
import { DelayPill } from '@/components/ui/DelayPill';
import { ProtocolTag, ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { Select, type SelectOptionItem } from '@/components/ui/Select';
import { Skeleton } from '@/components/ui/Skeleton';
import { Tooltip } from '@/components/ui/Tooltip';
import { latestNodeDelay, resolveExitChain } from '@/features/overview/overviewHelpers';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import type { NavSection } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';
import type { ConnectivityReport, ConnectivityTarget } from '@/types/network';

const SM_UP_QUERY = '(min-width: 640px)';

function probeLatencyTone(item: ConnectivityTarget, running: boolean): { dot: string; text: string } {
  if (!running) return { dot: 'is-mute', text: 'text-quiet' };
  if (!item.reachable) return { dot: 'is-err', text: 'text-st-err-tx font-medium' };
  const ms = item.latencyMs ?? 0;
  if (ms < 350) return { dot: 'is-ok', text: 'text-st-ok-tx font-medium' };
  if (ms < 680) return { dot: 'is-warn', text: 'text-st-warn-tx font-medium' };
  return { dot: 'is-err', text: 'text-st-err-tx font-medium' };
}

interface HeroExitStripProps {
  isLocal: boolean;
  proxyRunning: boolean;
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

export const HeroExitStrip = memo(function HeroExitStrip({
  isLocal,
  proxyRunning,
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
}: HeroExitStripProps) {
  const isSmUp = useMediaQuery(SM_UP_QUERY, true);
  const activeGroup = activeGroupName ? proxies[activeGroupName] : undefined;
  const chain = useMemo(
    () => (activeGroupName ? resolveExitChain(proxies, activeGroupName) : []),
    [proxies, activeGroupName],
  );
  const leafNode = chain.length > 0 ? chain[chain.length - 1] : undefined;
  const leafDelay = leafNode ? latestNodeDelay(leafNode, delays[leafNode.name]) : undefined;
  const canSwitch = activeGroup?.type === 'Selector' && Array.isArray(activeGroup.all);

  const groupOptions = useMemo<SelectOptionItem[]>(
    () => groups.map((g) => ({ value: g.name, label: g.name })),
    [groups],
  );
  const nodeOptions = useMemo<SelectOptionItem[]>(
    () => (activeGroup?.all ?? []).map((member) => ({ value: member, label: member })),
    [activeGroup?.all],
  );

  const handleGroupChange = useCallback(
    (e: ChangeEvent<HTMLSelectElement>) => onPinGroup(e.target.value),
    [onPinGroup],
  );
  const handleNodeChange = useCallback(
    (e: ChangeEvent<HTMLSelectElement>) => {
      if (activeGroup) onSelectNode(activeGroup.name, e.target.value);
    },
    [activeGroup, onSelectNode],
  );
  const handleTestLeaf = useCallback(() => {
    if (leafNode) onTestNode(leafNode.name);
  }, [leafNode, onTestNode]);
  const handleGoProxies = useCallback(() => onNavigate('proxies'), [onNavigate]);

  const probeItems = connectivity?.items ?? [];
  const directProbes = probeItems.filter((i) => i.group === 'direct');
  const proxyProbes = probeItems.filter((i) => i.group === 'proxy');

  const renderProbe = (item: ConnectivityTarget) => {
    const tone = probeLatencyTone(item, proxyRunning);
    const tip = item.reachable
      ? `${item.group === 'direct' ? '直连' : '代理'} · HTTP ${item.statusCode ?? 200}`
      : item.error || '不可达';
    return (
      <Tooltip key={item.id} content={tip}>
        <span className="inline-flex items-center gap-1.5 text-xs whitespace-nowrap shrink-0">
          <span className={`status-dot ${tone.dot}`} />
          <span className="font-medium text-ink">{item.name}</span>
          <span className={`mono text-xs tabular ${tone.text}`}>
            {!proxyRunning ? '--' : item.reachable ? `${item.latencyMs ?? 0}ms` : '失败'}
          </span>
        </span>
      </Tooltip>
    );
  };

  return (
    <div className="bg-well rounded-card px-3.5 py-3 space-y-2.5">
      <div className="space-y-2">
        <div className="flex items-center justify-between gap-2 flex-nowrap">
          <div className="flex items-center gap-2 min-w-0 flex-1">
            <span className="text-xs font-medium text-quiet whitespace-nowrap shrink-0">出站</span>
            {activeGroup && leafNode ? (
              <>
                <Select
                  variant="compact"
                  value={activeGroupName}
                  onChange={handleGroupChange}
                  aria-label="选择关注策略组"
                  className="w-auto max-w-[140px] min-w-0"
                  options={groupOptions}
                />
                {isSmUp ? (
                  <>
                    <ChevronRight className="w-3.5 h-3.5 text-faint shrink-0" />
                    <div className="flex items-center gap-1.5 min-w-0">
                      <ProxyAvatar name={leafNode.name} nodeType={leafNode.type} size="sm" />
                      <span className="text-sm font-medium text-ink truncate max-w-[190px]">
                        {leafNode.name}
                      </span>
                      <ProtocolTag type={leafNode.type} />
                    </div>
                  </>
                ) : null}
              </>
            ) : (
              <span className="text-xs text-quiet">--</span>
            )}
          </div>

          <div className="flex items-center gap-1.5 shrink-0">
            {activeGroup && leafNode ? (
              <DelayPill
                delay={leafDelay}
                testing={testingNode}
                disabled={testingNode}
                tooltip="重测延迟"
                onClick={handleTestLeaf}
              />
            ) : null}
            {isSmUp && canSwitch && activeGroup ? (
              <Select
                variant="compact"
                align="right"
                value={activeGroup.now || ''}
                onChange={handleNodeChange}
                aria-label="切换当前节点"
                className="w-auto max-w-[176px] min-w-0"
                options={nodeOptions}
              />
            ) : null}
            <Button size="xs" variant="ghost" onClick={handleGoProxies} className="text-brand-ink hover:text-brand-ink shrink-0">
              节点
              <ArrowUpRight className="w-3.5 h-3.5" />
            </Button>
          </div>
        </div>

        {!isSmUp && activeGroup && leafNode ? (
          <div className="flex items-center justify-between gap-2 min-w-0">
            <div className="flex items-center gap-1.5 min-w-0 flex-1">
              <ProxyAvatar name={leafNode.name} nodeType={leafNode.type} size="sm" />
              <span className="text-sm font-medium text-ink truncate">{leafNode.name}</span>
            </div>
            <ProtocolTag type={leafNode.type} />
          </div>
        ) : null}

        {!isSmUp && canSwitch && activeGroup ? (
          <Select
            variant="compact"
            value={activeGroup.now || ''}
            onChange={handleNodeChange}
            aria-label="切换当前节点"
            className="w-full"
            options={nodeOptions}
          />
        ) : null}
      </div>

      {isLocal ? (
        <div className="flex items-center justify-between gap-2 pt-0.5 flex-nowrap">
          <div className="flex items-center gap-3 flex-nowrap overflow-x-auto no-scrollbar min-w-0 flex-1">
            {loadingConnect && probeItems.length === 0 ? (
              <Skeleton className="h-3.5 w-44 max-w-full" />
            ) : probeItems.length === 0 ? (
              <span className="text-xs text-quiet whitespace-nowrap">{proxyRunning ? '点击重测连通性' : '--'}</span>
            ) : (
              <>
                {directProbes.map(renderProbe)}
                {directProbes.length > 0 && proxyProbes.length > 0 ? (
                  <span className="text-faint shrink-0">·</span>
                ) : null}
                {proxyProbes.map(renderProbe)}
              </>
            )}
          </div>

          <Button size="xs" variant="ghost" disabled={loadingConnect || !proxyRunning} onClick={onRefreshConnect} className="shrink-0">
            <RefreshCw className={`w-3 h-3 ${loadingConnect ? 'animate-spin' : ''}`} />
            重测
          </Button>
        </div>
      ) : null}
    </div>
  );
});
