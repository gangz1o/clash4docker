import { CheckCircle2 } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import type { NodeEvaluation } from '@/types/autoswitch';

interface AutoSwitchScoreCardsProps {
  scores: NodeEvaluation[];
  currentNode?: string;
  riskEnabled: boolean;
  selectingNode?: string;
  riskTone: (score: number) => 'ok' | 'warn' | 'err' | 'mute';
  ipTypeLabel: (ipType?: string) => string;
  onSelectNode?: (nodeName: string) => void;
}

export function AutoSwitchScoreCards({
  scores,
  currentNode,
  riskEnabled,
  selectingNode,
  riskTone,
  ipTypeLabel,
  onSelectNode,
}: AutoSwitchScoreCardsProps) {
  return (
    <div className="space-y-2">
      {scores.map((row, idx) => {
        const isCurrent = row.node === currentNode;
        const typeText = ipTypeLabel(row.ipType);
        return (
          <div
            key={row.node}
            className={`p-3 rounded-card space-y-2 text-xs ${
              isCurrent ? 'bg-brand-wash ring-2 ring-brand/25' : 'bg-well'
            }`}
          >
            <div className="flex items-start justify-between gap-2 flex-nowrap">
              <div className="min-w-0 flex-1 space-y-1">
                <div className="flex items-center gap-1.5 flex-wrap">
                  <span className="mono text-2xs text-quiet shrink-0">#{idx + 1}</span>
                  <span className="font-medium text-ink break-words">{row.node}</span>
                  {isCurrent ? (
                    <Badge variant="pill" dot tone="ok" size="xs" className="shrink-0 whitespace-nowrap">
                      当前
                    </Badge>
                  ) : null}
                  {!row.alive ? (
                    <Badge variant="pill" dot tone="err" size="xs" className="shrink-0 whitespace-nowrap">
                      不可达
                    </Badge>
                  ) : null}
                </div>
                {row.error ? (
                  <div className="text-2xs text-st-warn-tx break-words">{row.error}</div>
                ) : null}
              </div>

              <div className="text-right shrink-0 mono tabular whitespace-nowrap">
                <div className="text-sm font-semibold text-ink">
                  {row.alive ? row.totalScore.toFixed(1) : '0.0'}
                </div>
                {row.alive ? (
                  <div className="text-2xs text-quiet">
                    延 {row.latencyScore.toFixed(0)}
                    {riskEnabled ? ` · 净 ${row.purityScore.toFixed(0)}` : ''}
                  </div>
                ) : null}
              </div>
            </div>

            <div className="flex items-center justify-between gap-2 flex-nowrap pt-0.5">
              <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar min-w-0 text-2xs">
                <Badge variant="tag" size="xs" tone="mute" className="shrink-0 whitespace-nowrap">
                  {row.alive ? `${row.latencyMs} ms` : '超时'}
                </Badge>
                {riskEnabled && row.egressIp ? (
                  <span className="mono text-ink-2 whitespace-nowrap shrink-0">
                    {row.egressIp}
                    {row.countryCode ? ` (${row.countryCode})` : ''}
                  </span>
                ) : null}
                {riskEnabled && typeText !== '--' ? (
                  <Badge variant="tag" size="xs" tone="mute" className="shrink-0 whitespace-nowrap">
                    {typeText}
                  </Badge>
                ) : null}
                {riskEnabled && row.riskScore >= 0 ? (
                  <Badge variant="pill" dot tone={riskTone(row.riskScore)} size="xs" className="shrink-0 whitespace-nowrap">
                    风控 {row.riskScore}
                  </Badge>
                ) : null}
              </div>

              {onSelectNode ? (
                <div className="shrink-0">
                  {isCurrent ? (
                    <span className="text-2xs text-st-ok-tx inline-flex items-center gap-1 whitespace-nowrap">
                      <CheckCircle2 className="w-3 h-3 shrink-0" />
                      使用中
                    </span>
                  ) : row.alive ? (
                    <Button
                      size="sm"
                      variant="secondary"
                      className="h-7 px-2.5 shrink-0 whitespace-nowrap"
                      disabled={selectingNode === row.node}
                      onClick={() => onSelectNode(row.node)}
                    >
                      {selectingNode === row.node ? '切换中...' : '选用'}
                    </Button>
                  ) : null}
                </div>
              ) : null}
            </div>
          </div>
        );
      })}
    </div>
  );
}
