import { CheckCircle2 } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/Table';
import { Tooltip } from '@/components/ui/Tooltip';
import { AutoSwitchScoreCards } from '@/features/proxies/AutoSwitchScoreCards';
import { useMediaQuery } from '@/hooks/useMediaQuery';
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
  const isDesktop = useMediaQuery('(min-width: 768px)', true);

  if (!scores.length) {
    return (
      <div className="rounded-card bg-well px-3.5 py-3 text-xs text-quiet">
        暂无评分数据，点击上方「立即评估」或「仅评分」生成
      </div>
    );
  }

  if (!isDesktop) {
    return (
      <AutoSwitchScoreCards
        scores={scores}
        currentNode={currentNode}
        riskEnabled={riskEnabled}
        selectingNode={selectingNode}
        riskTone={riskTone}
        ipTypeLabel={ipTypeLabel}
        onSelectNode={onSelectNode}
      />
    );
  }

  return (
      <Table className="text-xs">
        <TableHeader>
          <TableRow>
            <TableHead>节点</TableHead>
            <TableHead>延迟</TableHead>
            {riskEnabled ? (
              <>
                <TableHead>出口 IP</TableHead>
                <TableHead>属性</TableHead>
                <TableHead>风控</TableHead>
              </>
            ) : null}
            <TableHead className="text-right">综合评分</TableHead>
            {onSelectNode ? <TableHead className="text-right">操作</TableHead> : null}
          </TableRow>
        </TableHeader>
        <TableBody>
          {scores.map((row, idx) => {
            const isCurrent = row.node === currentNode;
            const scoreTip = row.alive
              ? `综合分 ${row.totalScore.toFixed(1)} = 延迟分 ${row.latencyScore.toFixed(1)}${riskEnabled ? ` + 纯净分 ${row.purityScore.toFixed(1)}` : ''}`
              : '节点不可达';
            return (
              <TableRow key={row.node} className={isCurrent ? 'bg-brand-wash/70' : ''}>
                <TableCell>
                  <div className="flex items-center gap-1.5 flex-wrap">
                    <span className="mono text-2xs text-quiet w-4">#{idx + 1}</span>
                    <span className="font-medium text-ink">{row.node}</span>
                    {isCurrent ? <Badge variant="pill" dot tone="ok" size="xs">当前</Badge> : null}
                    {!row.alive ? <Badge variant="pill" dot tone="err" size="xs">不可达</Badge> : null}
                  </div>
                  {row.error ? (
                    <Tooltip content={row.error}>
                      <div className="text-2xs text-st-warn-tx mt-0.5 pl-5 truncate max-w-md">{row.error}</div>
                    </Tooltip>
                  ) : null}
                </TableCell>
                <TableCell className="mono tabular text-ink">
                  {row.alive ? `${row.latencyMs} ms` : '--'}
                </TableCell>
                {riskEnabled ? (
                  <>
                    <TableCell className="mono text-ink-2">
                      {row.egressIp ? `${row.egressIp}${row.countryCode ? ` (${row.countryCode})` : ''}` : '--'}
                    </TableCell>
                    <TableCell className="text-ink-2">
                      {ipTypeLabel(row.ipType) !== '--' ? (
                        <Badge variant="tag" size="xs" tone="mute">{ipTypeLabel(row.ipType)}</Badge>
                      ) : (
                        <span className="text-quiet">--</span>
                      )}
                    </TableCell>
                    <TableCell>
                      {row.riskScore >= 0 ? (
                        <Badge
                          variant="pill"
                          dot
                          tone={riskTone(row.riskScore)}
                          size="xs"
                          tooltip={row.riskSource ? `数据源：${row.riskSource}` : undefined}
                        >
                          {row.riskScore}/100
                        </Badge>
                      ) : (
                        <span className="text-quiet">--</span>
                      )}
                    </TableCell>
                  </>
                ) : null}
                <TableCell className="text-right mono tabular">
                  <Tooltip content={scoreTip}>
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
                  </Tooltip>
                </TableCell>
                {onSelectNode ? (
                  <TableCell className="text-right">
                    {isCurrent ? (
                      <span className="text-2xs text-st-ok-tx inline-flex items-center gap-1">
                        <CheckCircle2 className="w-3 h-3" />
                        使用中
                      </span>
                    ) : row.alive ? (
                      <Button
                        size="xs"
                        variant="ghost"
                        disabled={selectingNode === row.node}
                        onClick={() => onSelectNode(row.node)}
                      >
                        {selectingNode === row.node ? '切换中...' : '选用'}
                      </Button>
                    ) : (
                      <span className="text-2xs text-quiet">--</span>
                    )}
                  </TableCell>
                ) : null}
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
  );
}
