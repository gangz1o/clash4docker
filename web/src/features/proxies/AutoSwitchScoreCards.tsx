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
    <div className="md:hidden divide-y divide-line rounded-card border border-line overflow-hidden">
      {scores.map((row, idx) => {
        const isCurrent = row.node === currentNode;
        const typeText = ipTypeLabel(row.ipType);
        return (
          <div key={row.node} className={`p-3 space-y-2 text-xs ${isCurrent ? 'bg-well/60' : 'bg-card'}`}>
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0 flex-1 space-y-1">
                <div className="flex items-center gap-1.5 flex-wrap">
                  <span className="mono text-2xs text-quiet">#{idx + 1}</span>
                  <span className="font-medium text-ink break-words">{row.node}</span>
                  {isCurrent ? (
                    <Badge variant="pill" dot tone="ok" size="xs">
                      当前
                    </Badge>
                  ) : null}
                  {!row.alive ? (
                    <Badge variant="pill" dot tone="err" size="xs">
                      不可达
                    </Badge>
                  ) : null}
                </div>
                {row.error ? (
                  <div className="text-2xs text-st-warn-tx break-words">{row.error}</div>
                ) : null}
              </div>

              <div className="text-right shrink-0 mono tabular">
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

            <div className="flex flex-wrap items-center justify-between gap-2 pt-1 border-t border-line">
              <div className="flex flex-wrap items-center gap-1.5 text-2xs">
                <Badge variant="tag" size="xs" tone="mute">
                  {row.alive ? `${row.latencyMs} ms` : '超时'}
                </Badge>
                {riskEnabled && row.egressIp ? (
                  <span className="mono text-ink-2">
                    {row.egressIp}
                    {row.countryCode ? ` (${row.countryCode})` : ''}
                  </span>
                ) : null}
                {riskEnabled && typeText !== '--' ? (
                  <Badge variant="tag" size="xs" tone="mute">
                    {typeText}
                  </Badge>
                ) : null}
                {riskEnabled && row.riskScore >= 0 ? (
                  <Badge variant="pill" dot tone={riskTone(row.riskScore)} size="xs">
                    风控 {row.riskScore}
                  </Badge>
                ) : null}
              </div>

              {onSelectNode ? (
                <div className="shrink-0">
                  {isCurrent ? (
                    <span className="text-2xs text-st-ok-tx inline-flex items-center gap-1">
                      <CheckCircle2 className="w-3 h-3" />
                      使用中
                    </span>
                  ) : row.alive ? (
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={selectingNode === row.node}
                      onClick={() => onSelectNode(row.node)}
                    >
                      {selectingNode === row.node ? '切换中...' : '立即选用'}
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
