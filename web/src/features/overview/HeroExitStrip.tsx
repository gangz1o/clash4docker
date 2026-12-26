import { ArrowUpRight, ChevronRight, RefreshCw } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { DelayPill } from '@/components/ui/DelayPill';
import { ProtocolTag, ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { Select } from '@/components/ui/Select';
import { Skeleton } from '@/components/ui/Skeleton';
import { Tooltip } from '@/components/ui/Tooltip';
import { latestNodeDelay, resolveExitChain } from '@/features/overview/overviewHelpers';
import type { NavSection } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';
import type { ConnectivityReport, ConnectivityTarget } from '@/types/network';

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

export function HeroExitStrip({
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
  const activeGroup = activeGroupName ? proxies[activeGroupName] : undefined;
  const chain = activeGroupName ? resolveExitChain(proxies, activeGroupName) : [];
  const leafNode = chain.length > 0 ? chain[chain.length - 1] : undefined;
  const leafDelay = leafNode ? latestNodeDelay(leafNode, delays[leafNode.name]) : undefined;
  const canSwitch = activeGroup?.type === 'Selector' && Array.isArray(activeGroup.all);

  const probeItems = connectivity?.items ?? [];
  const directProbes = probeItems.filter((i) => i.group === 'direct');
  const proxyProbes = probeItems.filter((i) => i.group === 'proxy');

  const renderProbe = (item: ConnectivityTarget) => {
    const tone = probeLatencyTone(item, proxyRunning);
    const tip = item.reachable
      ? `${item.group === 'direct' ? '国内直连' : '海外代理'} · HTTP ${item.statusCode ?? 200}`
      : item.error || '不可达';
    return (
      <Tooltip key={item.id} content={tip}>
        <span className="inline-flex items-center gap-1.5 text-xs">
          <span className={`status-dot ${tone.dot}`} />
          <span className="font-medium text-ink">{item.name}</span>
          <span className={`mono text-xs ${tone.text}`}>
            {!proxyRunning ? '--' : item.reachable ? `${item.latencyMs ?? 0}ms` : item.error || '失败'}
          </span>
        </span>
      </Tooltip>
    );
  };

  return (
    <div className="px-3.5 py-3 sm:px-5 sm:py-3.5 space-y-3 bg-card">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex items-center gap-2 min-w-0 flex-wrap flex-1">
          <span className="text-xs font-medium text-ink-2 shrink-0">主力出站</span>
          {activeGroup && leafNode ? (
            <>
              <Select
                variant="compact"
                value={activeGroupName}
                onChange={(e) => onPinGroup(e.target.value)}
                aria-label="选择关注策略组"
                className="w-auto max-w-[144px] sm:max-w-[152px]"
              >
                {groups.map((g) => (
                  <option key={g.name} value={g.name}>
                    {g.name}
                  </option>
                ))}
              </Select>
              <ChevronRight className="w-3.5 h-3.5 text-faint shrink-0 hidden sm:inline" />
              <div className="flex items-center gap-1.5 sm:gap-2 min-w-0 max-w-full">
                <ProxyAvatar name={leafNode.name} nodeType={leafNode.type} size="sm" />
                <span className="text-sm sm:text-base font-medium text-ink truncate max-w-[165px] sm:max-w-[195px]">
                  {leafNode.name}
                </span>
                <ProtocolTag type={leafNode.type} />
              </div>
              <DelayPill
                delay={leafDelay}
                testing={testingNode}
                disabled={testingNode}
                tooltip="点击重测当前节点延迟"
                onClick={() => onTestNode(leafNode.name)}
              />
            </>
          ) : (
            <span className="text-sm text-quiet">
              {proxyRunning || !isLocal ? '加载策略组...' : '代理已关闭'}
            </span>
          )}
        </div>

        <div className="flex items-center justify-between sm:justify-end gap-2.5 w-full sm:w-auto shrink-0">
          {canSwitch && activeGroup ? (
            <Select
              variant="compact"
              align="right"
              value={activeGroup.now || ''}
              onChange={(e) => onSelectNode(activeGroup.name, e.target.value)}
              aria-label="切换当前节点"
              className="flex-1 sm:flex-none sm:w-auto sm:max-w-[184px] min-w-0"
            >
              {activeGroup.all?.map((member) => (
                <option key={member} value={member}>
                  {member}
                </option>
              ))}
            </Select>
          ) : null}
          <Button size="xs" variant="ghost" onClick={() => onNavigate('proxies')} className="text-brand-ink hover:text-brand-ink">
            全部节点
            <ArrowUpRight className="w-3.5 h-3.5" />
          </Button>
        </div>
      </div>

      {isLocal ? (
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 pt-2.5 border-t border-line">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 min-w-0">
            {loadingConnect && probeItems.length === 0 ? (
              <Skeleton className="h-3.5 w-44 sm:w-64 max-w-full" />
            ) : probeItems.length === 0 ? (
              <span className="text-xs text-quiet">
                {proxyRunning ? '暂无连通性探测数据，点击右侧「重测」获取' : '代理已关闭，暂停连通性探测'}
              </span>
            ) : (
              <>
                {directProbes.length > 0 ? (
                  <>
                    <Badge variant="tag" size="xs" tone="info">直连</Badge>
                    {directProbes.map(renderProbe)}
                  </>
                ) : null}
                {directProbes.length > 0 && proxyProbes.length > 0 ? (
                  <span className="text-faint hidden sm:inline">|</span>
                ) : null}
                {proxyProbes.length > 0 ? (
                  <>
                    <Badge variant="tag" size="xs" tone="ok">代理</Badge>
                    {proxyProbes.map(renderProbe)}
                  </>
                ) : null}
              </>
            )}
          </div>

          <Button size="xs" variant="ghost" disabled={loadingConnect || !proxyRunning} onClick={onRefreshConnect}>
            <RefreshCw className={`w-3 h-3 ${loadingConnect ? 'animate-spin' : ''}`} />
            重测
          </Button>
        </div>
      ) : null}
    </div>
  );
}
