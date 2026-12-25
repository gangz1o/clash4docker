import { CheckCircle2 } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import type { NodeEvaluation } from '@/types/autoswitch';

interface AutoSwitchScoreTableProps {
  scores: NodeEvaluation[];
  currentNode?: string;
  riskEnabled: boolean;
  selectingNode?: string;
  onSelectNode?: (nodeName: string) => void;
}

function riskTone(score: number): 'ok' | 'warn' | 'err' | 'mute' {
  if (score < 0) return 'mute';
  if (score >= 70) return 'err';
  if (score >= 30) return 'warn';
  return 'ok';
}

function ipTypeLabel(ipType?: string): string {
  switch ((ipType ?? '').toLowerCase()) {
    case 'residential':
      return '住宅';
    case 'datacenter':
    case 'hosting':
      return '机房';
    case 'business':
      return '商业';
    case 'education':
      return '教育';
    case 'government':
      return '政务';
    case 'isp':
      return '家宽/ISP';
    default:
      return '--';
  }
}

export function AutoSwitchScoreTable({
  scores,
  currentNode,
  riskEnabled,
  selectingNode,
  onSelectNode,
}: AutoSwitchScoreTableProps) {
  if (!scores.length) {
    return (
      <div className="rounded-sm bg-well px-3 py-3 text-xs text-quiet">
        暂无评分数据，点击上方「立即评估切换」或「仅评分」生成节点评分榜。
      </div>
    );
  }

  return (
    <div className="overflow-x-auto rounded-card border border-line">
      <table className="w-full text-left border-collapse text-xs">
        <thead>
          <tr className="bg-well text-quiet border-b border-line">
            <th className="py-2 px-3 font-medium">节点</th>
            <th className="py-2 px-2.5 font-medium">延迟</th>
            {riskEnabled ? (
              <>
                <th className="py-2 px-2.5 font-medium">出口 IP</th>
                <th className="py-2 px-2.5 font-medium">属性</th>
                <th className="py-2 px-2.5 font-medium">风控分</th>
              </>
            ) : null}
            <th className="py-2 px-2.5 font-medium text-right">综合评分（延迟 / 纯净）</th>
            {onSelectNode ? <th className="py-2 px-3 font-medium text-right">操作</th> : null}
          </tr>
        </thead>
        <tbody className="divide-y divide-line">
          {scores.map((row, idx) => {
            const isCurrent = row.node === currentNode;
            return (
              <tr key={row.node} className={isCurrent ? 'bg-well/60' : ''}>
                <td className="py-2 px-3">
                  <div className="flex items-center gap-1.5 flex-wrap">
                    <span className="mono text-2xs text-quiet w-4">#{idx + 1}</span>
                    <span className="font-medium text-ink">{row.node}</span>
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
                    <div className="text-2xs text-st-warn-tx mt-0.5 pl-5 truncate max-w-md" title={row.error}>
                      {row.error}
                    </div>
                  ) : null}
                </td>
                <td className="py-2 px-2.5 mono tabular text-ink">
                  {row.alive ? `${row.latencyMs} ms` : '--'}
                </td>
                {riskEnabled ? (
                  <>
                    <td className="py-2 px-2.5 mono text-ink-2">
                      {row.egressIp ? (
                        <span>
                          {row.egressIp}
                          {row.countryCode ? ` (${row.countryCode})` : ''}
                        </span>
                      ) : (
                        '--'
                      )}
                    </td>
                    <td className="py-2 px-2.5 text-ink-2">
                      {ipTypeLabel(row.ipType) !== '--' ? (
                        <Badge variant="tag" size="xs" tone="mute">
                          {ipTypeLabel(row.ipType)}
                        </Badge>
                      ) : (
                        <span className="text-quiet">--</span>
                      )}
                    </td>
                    <td className="py-2 px-2.5">
                      {row.riskScore >= 0 ? (
                        <Badge variant="pill" dot tone={riskTone(row.riskScore)} size="xs">
                          {row.riskScore}/100
                        </Badge>
                      ) : (
                        <span className="text-quiet">--</span>
                      )}
                    </td>
                  </>
                ) : null}
                <td
                  className="py-2 px-2.5 text-right mono tabular"
                  title={
                    row.alive
                      ? `综合分 ${row.totalScore.toFixed(1)} = 延迟分 ${row.latencyScore.toFixed(1)}${riskEnabled ? ` + 纯净分 ${row.purityScore.toFixed(1)}` : ''}`
                      : '节点不可达'
                  }
                >
                  <div className="inline-flex items-center justify-end gap-1.5">
                    <span className="font-semibold text-ink">
                      {row.alive ? row.totalScore.toFixed(1) : '0.0'}
                    </span>
                    {row.alive ? (
                      <Badge variant="tag" size="xs" tone="mute">
                        延 {row.latencyScore.toFixed(0)}
                        {riskEnabled ? ` · 净 ${row.purityScore.toFixed(0)}` : ''}
                      </Badge>
                    ) : null}
                  </div>
                </td>
                {onSelectNode ? (
                  <td className="py-2 px-3 text-right">
                    {isCurrent ? (
                      <span className="text-2xs text-st-ok-tx inline-flex items-center gap-1">
                        <CheckCircle2 className="w-3 h-3" />
                        使用中
                      </span>
                    ) : row.alive ? (
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={selectingNode === row.node}
                        onClick={() => onSelectNode(row.node)}
                      >
                        {selectingNode === row.node ? '切换中...' : '立即选用'}
                      </Button>
                    ) : (
                      <span className="text-2xs text-quiet">--</span>
                    )}
                  </td>
                ) : null}
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
