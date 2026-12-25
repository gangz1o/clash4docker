import { ChevronDown, ChevronRight, FlaskConical, Pencil, Play, Plus, RefreshCw, ShieldCheck } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { glashApi } from '@/api/glash';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card, CardHeader } from '@/components/ui/Card';
import { EmptyState } from '@/components/ui/EmptyState';
import { useToast } from '@/context/ToastContext';
import { AutoSwitchEditorDrawer } from '@/features/proxies/AutoSwitchEditorDrawer';
import { AutoSwitchScoreTable } from '@/features/proxies/AutoSwitchScoreTable';
import { formatRelativeTime } from '@/lib/format';
import type { AutoSwitchMode, AutoSwitchPolicy, AutoSwitchStatus } from '@/types/autoswitch';

interface AutoSwitchPanelProps {
  selectorGroups: string[];
  readOnly: boolean;
  onSwitched: () => Promise<void>;
}

const MODE_LABELS: Record<AutoSwitchMode, string> = {
  balanced: '均衡 (50/50)',
  risk_first: '风控优先 (75/25)',
  latency_first: '延迟优先 (80/20)',
  custom: '自定义权重',
};

export function AutoSwitchPanel({ selectorGroups, readOnly, onSwitched }: AutoSwitchPanelProps) {
  const { push } = useToast();
  const [status, setStatus] = useState<AutoSwitchStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [runningMap, setRunningMap] = useState<Record<string, boolean>>({});
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const [drawer, setDrawer] = useState<{ open: boolean; item: AutoSwitchPolicy | null }>({
    open: false,
    item: null,
  });

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await glashApi.getAutoSwitch();
      setStatus(res);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '加载智能选路配置失败');
    } finally {
      setLoading(false);
    }
  }, [push]);

  useEffect(() => {
    void load();
  }, [load]);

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
        <div className="flex flex-wrap items-center gap-2 text-xs text-ink-2">
          <Badge tone={status?.probeEnabled ? 'ok' : 'mute'}>
            {status?.probeEnabled
              ? `隔离探测通道已启用 (127.0.0.1:${status.probePort})`
              : '未启用风控探测（零额外开销）'}
          </Badge>
          <span>支持为不同业务组（如 AI 出口 / Docker 拉镜像）配置独立评分模式与同地区正则。</span>
        </div>
      </Card>

      {!loading && policies.length === 0 ? (
        <EmptyState
          title="尚未配置智能选路策略"
          description="点击「新建策略」选择目标 select 策略组，即可按延迟 + IP 风控分自动择优切换。"
        />
      ) : null}

      <div className="space-y-3">
        {policies.map((p) => {
          const st = states[p.id];
          const isRunning = Boolean(runningMap[p.id] || status?.runningPolicyIds.includes(p.id));
          const isOpen = expanded[p.id] ?? Boolean(st?.scores?.length);
          const modeLabel =
            p.mode === 'custom'
              ? `自定义 (${p.latencyWeight}/${p.riskWeight})`
              : MODE_LABELS[p.mode] || p.mode;

          return (
            <Card key={p.id} className="space-y-3">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div className="space-y-1.5 min-w-0">
                  <div className="flex items-center gap-2 flex-wrap">
                    <button
                      type="button"
                      onClick={() => setExpanded((prev) => ({ ...prev, [p.id]: !isOpen }))}
                      className="text-quiet hover:text-ink inline-flex items-center bg-transparent border-0 p-0 cursor-pointer"
                    >
                      {isOpen ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
                    </button>
                    <ShieldCheck className="w-4 h-4 text-brand-ink shrink-0" />
                    <span className="text-md font-semibold text-ink">{p.name}</span>
                    <Badge tone={p.enabled ? 'ok' : 'mute'}>{p.enabled ? '运行中' : '已暂停'}</Badge>
                    <Badge tone="info">{modeLabel}</Badge>
                    {p.enableRiskCheck ? (
                      <Badge tone="ai">{p.riskProvider === 'ping0' ? 'ping0.cc' : 'IP 纯净度'}</Badge>
                    ) : (
                      <Badge tone="mute">仅测延迟</Badge>
                    )}
                  </div>

                  <div className="text-xs text-quiet flex flex-wrap items-center gap-x-3 gap-y-1 pl-6">
                    <span>
                      目标组：<strong className="text-ink">{p.group}</strong>
                    </span>
                    {p.nodeFilter ? (
                      <span className="mono">过滤：{p.nodeFilter}</span>
                    ) : null}
                    <span>周期 {p.intervalMinutes} 分钟</span>
                    <span>阈值 +{p.minScoreDelta} 分</span>
                    <span>冷却 {p.cooldownMinutes} 分钟</span>
                    {p.enableRiskCheck && p.maxRiskScore > 0 ? (
                      <span>熔断风控 ≥ {p.maxRiskScore}</span>
                    ) : null}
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
                    {st.currentNode ? (
                      <div className="text-ink">
                        当前节点：<strong className="mono">{st.currentNode}</strong>
                      </div>
                    ) : null}
                    {st.lastReason ? <div className="text-ink-2">{st.lastReason}</div> : null}
                    {st.lastError ? <div className="text-st-err-tx">{st.lastError}</div> : null}
                  </div>
                  <div className="text-2xs text-quiet mono">
                    {st.lastRunAt ? `上次评估 ${formatRelativeTime(st.lastRunAt)}` : '尚未执行'}
                  </div>
                </div>
              ) : null}

              {isOpen ? (
                <AutoSwitchScoreTable
                  scores={st?.scores ?? []}
                  currentNode={st?.currentNode}
                  riskEnabled={p.enableRiskCheck}
                />
              ) : null}
            </Card>
          );
        })}
      </div>

      <AutoSwitchEditorDrawer
        open={drawer.open}
        editing={drawer.item}
        selectorGroups={selectorGroups}
        onClose={() => setDrawer({ open: false, item: null })}
        onSaved={setStatus}
      />
    </div>
  );
}
