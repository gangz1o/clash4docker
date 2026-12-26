import { ChevronDown, ChevronRight, FlaskConical, Pencil, Play, Plus, RefreshCw, ShieldCheck } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { Collapsible, CollapsiblePanel } from '@/components/ui/Collapsible';
import { EmptyState } from '@/components/ui/EmptyState';
import { Switch } from '@/components/ui/Switch';
import { useToast } from '@/context/ToastContext';
import { AutoSwitchEditorDrawer } from '@/features/proxies/AutoSwitchEditorDrawer';
import { AutoSwitchScoreTable } from '@/features/proxies/AutoSwitchScoreTable';
import { formatRelativeTime } from '@/lib/format';
import type { AutoSwitchMode, AutoSwitchPolicy, AutoSwitchStatus } from '@/types/autoswitch';

interface AutoSwitchPanelProps {
  backendId: string;
  selectorGroups: string[];
  groupMembersMap: Record<string, string[]>;
  readOnly: boolean;
  onSwitched: () => Promise<void>;
}

const MODE_LABELS: Record<AutoSwitchMode, string> = {
  balanced: '均衡 (50/50)',
  risk_first: '风控优先 (75/25)',
  latency_first: '延迟优先 (80/20)',
  custom: '自定义权重',
};

export function AutoSwitchPanel({ backendId, selectorGroups, groupMembersMap, readOnly, onSwitched }: AutoSwitchPanelProps) {
  const { push } = useToast();
  const [status, setStatus] = useState<AutoSwitchStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [runningMap, setRunningMap] = useState<Record<string, boolean>>({});
  const [togglingId, setTogglingId] = useState('');
  const [selectingNode, setSelectingNode] = useState('');
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const [drawer, setDrawer] = useState<{ open: boolean; item: AutoSwitchPolicy | null }>({ open: false, item: null });

  const load = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      setStatus(await glashApi.getAutoSwitch());
    } catch (err) {
      if (!silent) push('err', err instanceof Error ? err.message : '加载智能选路配置失败');
    } finally {
      if (!silent) setLoading(false);
    }
  }, [push]);

  useEffect(() => { void load(); }, [load]);

  const hasRunning = (status?.runningPolicyIds?.length ?? 0) > 0;
  useEffect(() => {
    if (!hasRunning) return;
    const timer = window.setInterval(() => { void load(true); }, 3000);
    return () => window.clearInterval(timer);
  }, [hasRunning, load]);

  const handleRun = async (policy: AutoSwitchPolicy, dryRun: boolean) => {
    setRunningMap((prev) => ({ ...prev, [policy.id]: true }));
    try {
      const res = await glashApi.runAutoSwitchPolicy(policy.id, dryRun);
      setExpanded((prev) => ({ ...prev, [policy.id]: true }));
      await load();
      if (res.switched) {
        await onSwitched();
        push('ok', `策略「${policy.name}」已切换至 ${res.state.currentNode}`);
      } else {
        push('info', res.state.lastReason || '评估完成');
      }
    } catch (err) {
      push('err', err instanceof Error ? err.message : '评估失败');
    } finally {
      setRunningMap((prev) => ({ ...prev, [policy.id]: false }));
    }
  };

  const handleQuickToggle = async (policy: AutoSwitchPolicy) => {
    if (readOnly || togglingId) return;
    setTogglingId(policy.id);
    try {
      const res = await glashApi.saveAutoSwitchPolicy({ ...policy, enabled: !policy.enabled });
      setStatus(res.status);
      push('ok', `策略「${policy.name}」已${res.policy.enabled ? '启用' : '停用'}`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '更新状态失败');
    } finally {
      setTogglingId('');
    }
  };

  const handleManualSelect = async (group: string, nodeName: string) => {
    setSelectingNode(nodeName);
    try {
      await mihomoApi.selectProxy(backendId, group, nodeName);
      await Promise.all([onSwitched(), load(true)]);
      push('ok', `${group} → ${nodeName}`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '切换节点失败');
    } finally {
      setSelectingNode('');
    }
  };

  const policies = status?.config.policies ?? [];
  const states = status?.config.states ?? {};

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="延迟 + IP 风控智能选路"
          description="并行测速并通过独立隔离通道探测节点出口 IP 风控值，按策略权重综合评分、带滞回阈值与冷却防抖自动切点，重启自动恢复。"
          actions={
            <div className="flex items-center gap-2">
              {!readOnly ? (
                <Button size="sm" variant="primary" onClick={() => setDrawer({ open: true, item: null })}>
                  <Plus className="w-3.5 h-3.5" />
                  新建策略
                </Button>
              ) : null}
              <Button size="sm" variant="secondary" disabled={loading} onClick={() => void load()}>
                <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
                刷新
              </Button>
            </div>
          }
        />
        <div className="flex flex-wrap items-center gap-1.5 text-xs text-ink-2">
          <Badge variant="pill" size="xs" dot tone={status?.probeEnabled ? 'ok' : 'mute'}>
            {status?.probeEnabled ? `隔离探测通道已启用 (127.0.0.1:${status.probePort})` : '未启用风控探测（零额外开销）'}
          </Badge>
          {hasRunning ? <Badge variant="pill" size="xs" tone="info" dot>后台评估运行中（每 3 秒自动刷新）</Badge> : null}
          <span>支持为不同业务组配置独立评分模式与同地区正则。</span>
        </div>
      </Card>

      {!loading && policies.length === 0 ? (
        <EmptyState title="尚未配置智能选路策略" description="点击「新建策略」选择目标 select 策略组，即可按延迟 + IP 风控分自动择优切换。" />
      ) : null}

      <div className="space-y-3">
        {policies.map((p) => {
          const st = states[p.id];
          const isRunning = Boolean(runningMap[p.id] || status?.runningPolicyIds.includes(p.id));
          const isOpen = expanded[p.id] ?? Boolean(st?.scores?.length);
          const modeLabel = p.mode === 'custom' ? `自定义 (${p.latencyWeight}/${p.riskWeight})` : MODE_LABELS[p.mode] || p.mode;

          return (
            <Card key={p.id} className="space-y-3">
              <Collapsible open={isOpen} onOpenChange={(next) => setExpanded((prev) => ({ ...prev, [p.id]: next }))}>
                <div className="space-y-3">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="space-y-1.5 min-w-0">
                      <div className="flex items-center gap-2 flex-wrap">
                        <Button
                          size="icon-xs"
                          variant="ghost"
                          aria-label={isOpen ? '收起评分榜' : '展开评分榜'}
                          onClick={() => setExpanded((prev) => ({ ...prev, [p.id]: !isOpen }))}
                          className="h-6 w-6"
                        >
                          {isOpen ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
                        </Button>
                        <ShieldCheck className="w-4 h-4 text-brand-ink shrink-0" />
                        <span className="text-md font-semibold text-ink">{p.name}</span>
                        {!readOnly ? (
                          <Switch
                            checked={p.enabled}
                            disabled={togglingId === p.id}
                            aria-label={p.enabled ? `停用策略 ${p.name}` : `启用策略 ${p.name}`}
                            onChange={() => void handleQuickToggle(p)}
                          />
                        ) : null}
                        <Badge variant="pill" size="xs" dot tone={p.enabled ? 'ok' : 'mute'}>{p.enabled ? '已启用' : '已暂停'}</Badge>
                        <Badge variant="tag" size="xs" tone="info">{modeLabel}</Badge>
                        <Badge variant="tag" size="xs" tone={p.enableRiskCheck ? 'ai' : 'mute'}>
                          {p.enableRiskCheck ? (p.riskProvider === 'ping0' ? 'ping0.cc' : 'IP 纯净度') : '仅测延迟'}
                        </Badge>
                      </div>
                      <div className="text-xs text-quiet flex flex-wrap items-center gap-x-3 gap-y-1 pl-0 sm:pl-7">
                        <span>目标组：<strong className="text-ink">{p.group}</strong></span>
                        {p.nodeFilter ? <span className="mono">过滤：{p.nodeFilter}</span> : null}
                        <span>周期 {p.intervalMinutes} 分钟</span>
                        <span>阈值 +{p.minScoreDelta} 分</span>
                        <span>冷却 {p.cooldownMinutes} 分钟</span>
                        {p.enableRiskCheck && p.maxRiskScore > 0 ? <span>熔断风控 ≥ {p.maxRiskScore}</span> : null}
                      </div>
                    </div>
                    <div className="flex items-center gap-1.5 flex-wrap">
                      <Button size="sm" variant="primary" disabled={isRunning} onClick={() => void handleRun(p, false)}>
                        <Play className={`w-3.5 h-3.5 ${isRunning ? 'animate-pulse' : ''}`} />
                        {isRunning ? '评估中...' : '立即评估切换'}
                      </Button>
                      <Button size="sm" variant="secondary" disabled={isRunning} onClick={() => void handleRun(p, true)}>
                        <FlaskConical className="w-3.5 h-3.5" />
                        仅评分
                      </Button>
                      {!readOnly ? (
                        <Button size="sm" variant="ghost" onClick={() => setDrawer({ open: true, item: p })}>
                          <Pencil className="w-3.5 h-3.5" />
                          编辑
                        </Button>
                      ) : null}
                    </div>
                  </div>

                  {st ? (
                    <div className="rounded-sm bg-well px-3 py-2 text-xs flex flex-wrap items-center justify-between gap-2">
                      <div className="space-y-0.5">
                        {st.currentNode ? <div className="text-ink">当前节点：<strong className="mono">{st.currentNode}</strong></div> : null}
                        {st.lastReason ? <div className="text-ink-2">{st.lastReason}</div> : null}
                        {st.lastError ? <div className="text-st-err-tx">{st.lastError}</div> : null}
                      </div>
                      <div className="text-2xs text-quiet mono">{st.lastRunAt ? `上次评估 ${formatRelativeTime(st.lastRunAt)}` : '尚未执行'}</div>
                    </div>
                  ) : null}

                  <CollapsiblePanel>
                    <div className="pt-0.5">
                      <AutoSwitchScoreTable
                        scores={st?.scores ?? []}
                        currentNode={st?.currentNode}
                        riskEnabled={p.enableRiskCheck}
                        selectingNode={selectingNode}
                        onSelectNode={(nodeName) => void handleManualSelect(p.group, nodeName)}
                      />
                    </div>
                  </CollapsiblePanel>
                </div>
              </Collapsible>
            </Card>
          );
        })}
      </div>

      <AutoSwitchEditorDrawer
        open={drawer.open}
        editing={drawer.item}
        selectorGroups={selectorGroups}
        groupMembersMap={groupMembersMap}
        onClose={() => setDrawer({ open: false, item: null })}
        onSaved={setStatus}
      />
    </div>
  );
}
