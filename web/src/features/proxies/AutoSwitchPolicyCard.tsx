import { ChevronDown, ChevronRight, FlaskConical, Pencil, Play, ShieldCheck } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { Collapsible, CollapsiblePanel } from '@/components/ui/Collapsible';
import { Switch } from '@/components/ui/Switch';
import { AutoSwitchScoreTable } from '@/features/proxies/AutoSwitchScoreTable';
import { formatRelativeTime, hasValidTimestamp } from '@/lib/format';
import type { AutoSwitchMode, AutoSwitchPolicy, PolicyRuntimeState } from '@/types/autoswitch';

const MODE_LABELS: Record<AutoSwitchMode, string> = {
  balanced: '均衡',
  risk_first: '风控优先',
  latency_first: '延迟优先',
  custom: '自定义',
};

interface AutoSwitchPolicyCardProps {
  policy: AutoSwitchPolicy;
  state?: PolicyRuntimeState;
  isRunning: boolean;
  isOpen: boolean;
  readOnly: boolean;
  toggling: boolean;
  selectingNode: string;
  onToggleOpen: (next: boolean) => void;
  onQuickToggle: () => void;
  onRun: (dryRun: boolean) => void;
  onEdit: () => void;
  onManualSelect: (nodeName: string) => void;
}

export function AutoSwitchPolicyCard({
  policy: p,
  state: st,
  isRunning,
  isOpen,
  readOnly,
  toggling,
  selectingNode,
  onToggleOpen,
  onQuickToggle,
  onRun,
  onEdit,
  onManualSelect,
}: AutoSwitchPolicyCardProps) {
  const modeLabel = p.mode === 'custom' ? `自定义 (${p.latencyWeight}/${p.riskWeight})` : MODE_LABELS[p.mode] || p.mode;
  const riskLabel = p.enableRiskCheck ? (p.riskProvider === 'ping0' ? 'ping0.cc' : 'IP 纯净度') : '仅延迟';

  return (
    <Card className="p-3.5 sm:p-5 space-y-3">
      <Collapsible open={isOpen} onOpenChange={onToggleOpen}>
        <div className="space-y-2.5 sm:space-y-3">
          <div className="flex flex-col lg:flex-row lg:items-start lg:justify-between gap-2.5 lg:gap-3">
            <div className="space-y-1.5 min-w-0 flex-1">
              <div className="flex items-center justify-between gap-2 flex-nowrap">
                <div className="flex items-center gap-1.5 sm:gap-2 min-w-0 flex-1 flex-nowrap">
                  <Button
                    size="icon-xs"
                    variant="ghost"
                    aria-label={isOpen ? '收起评分榜' : '展开评分榜'}
                    onClick={() => onToggleOpen(!isOpen)}
                    className="h-6 w-5 sm:w-6 shrink-0"
                  >
                    {isOpen ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
                  </Button>
                  <ShieldCheck className="w-4 h-4 text-brand-ink shrink-0" />
                  <span className="text-sm sm:text-md font-semibold text-ink truncate">{p.name}</span>
                  <Badge variant="tag" size="xs" tone="info" className="hidden sm:inline-flex shrink-0 whitespace-nowrap">
                    {modeLabel}
                  </Badge>
                  <Badge variant="tag" size="xs" tone={p.enableRiskCheck ? 'ai' : 'mute'} className="hidden sm:inline-flex shrink-0 whitespace-nowrap">
                    {riskLabel}
                  </Badge>
                </div>
                <div className="flex items-center gap-1.5 shrink-0 flex-nowrap">
                  {!readOnly ? (
                    <Switch
                      checked={p.enabled}
                      disabled={toggling}
                      aria-label={p.enabled ? `停用策略 ${p.name}` : `启用策略 ${p.name}`}
                      onChange={onQuickToggle}
                    />
                  ) : null}
                  <Badge variant="pill" size="xs" dot tone={p.enabled ? 'ok' : 'mute'} className="shrink-0 whitespace-nowrap">
                    {p.enabled ? '启用' : '暂停'}
                  </Badge>
                </div>
              </div>

              <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar sm:hidden">
                <Badge variant="tag" size="xs" tone="info" className="shrink-0 whitespace-nowrap">{modeLabel}</Badge>
                <Badge variant="tag" size="xs" tone={p.enableRiskCheck ? 'ai' : 'mute'} className="shrink-0 whitespace-nowrap">
                  {riskLabel}
                </Badge>
                <span className="text-xs text-quiet whitespace-nowrap shrink-0">
                  组 <strong className="text-ink">{p.group}</strong>
                </span>
              </div>

              <div className="text-xs text-quiet flex items-center gap-x-2.5 gap-y-1 flex-nowrap overflow-x-auto no-scrollbar sm:flex-wrap sm:pl-7">
                <span className="hidden sm:inline whitespace-nowrap">组 <strong className="text-ink">{p.group}</strong></span>
                {p.nodeFilter ? <span className="mono whitespace-nowrap shrink-0">{p.nodeFilter}</span> : null}
                <span className="whitespace-nowrap shrink-0">{p.intervalMinutes}m 周期</span>
                <span className="whitespace-nowrap shrink-0">+{p.minScoreDelta} 阈值</span>
                <span className="whitespace-nowrap shrink-0">{p.cooldownMinutes}m 冷却</span>
                {p.enableRiskCheck && p.maxRiskScore > 0 ? (
                  <span className="whitespace-nowrap shrink-0">熔断 ≥ {p.maxRiskScore}</span>
                ) : null}
              </div>
            </div>

            <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar shrink-0">
              <Button size="sm" variant="primary" className="h-7 px-2.5 sm:h-8 sm:px-3.5 shrink-0 whitespace-nowrap" disabled={isRunning} onClick={() => onRun(false)}>
                <Play className={`w-3.5 h-3.5 shrink-0 ${isRunning ? 'animate-pulse' : ''}`} />
                {isRunning ? '评估中...' : '立即评估'}
              </Button>
              <Button size="sm" variant="secondary" className="h-7 px-2.5 sm:h-8 sm:px-3.5 shrink-0 whitespace-nowrap" disabled={isRunning} onClick={() => onRun(true)}>
                <FlaskConical className="w-3.5 h-3.5 shrink-0" />
                仅评分
              </Button>
              {!readOnly ? (
                <Button size="sm" variant="ghost" className="h-7 px-2.5 sm:h-8 sm:px-3 shrink-0 whitespace-nowrap" onClick={onEdit}>
                  <Pencil className="w-3.5 h-3.5 shrink-0" />
                  编辑
                </Button>
              ) : null}
            </div>
          </div>

          {st ? (
            <div className="rounded-card bg-well px-3 sm:px-3.5 py-2.5 text-xs flex flex-col sm:flex-row sm:items-center sm:justify-between gap-1.5 sm:gap-2">
              <div className="space-y-0.5 min-w-0 flex-1 break-words">
                {st.currentNode ? <div className="text-ink">当前：<strong className="mono break-all">{st.currentNode}</strong></div> : null}
                {st.lastReason ? <div className="text-ink-2">{st.lastReason}</div> : null}
                {st.lastError ? <div className="text-st-err-tx">{st.lastError}</div> : null}
              </div>
              <div className="text-2xs text-quiet mono whitespace-nowrap shrink-0">
                {hasValidTimestamp(st.lastRunAt) ? formatRelativeTime(st.lastRunAt) : '未执行'}
              </div>
            </div>
          ) : null}

          <CollapsiblePanel>
            <div className="pt-0.5">
              <AutoSwitchScoreTable
                scores={st?.scores ?? []}
                currentNode={st?.currentNode}
                riskEnabled={p.enableRiskCheck}
                selectingNode={selectingNode}
                onSelectNode={onManualSelect}
              />
            </div>
          </CollapsiblePanel>
        </div>
      </Collapsible>
    </Card>
  );
}
