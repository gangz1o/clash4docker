import { Pencil } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { DelayPill } from '@/components/ui/DelayPill';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { latestNodeHistoryDelay } from '@/lib/proxyHistory';
import { protocolBadgeTone, protocolLabel, stripLeadingDecorEmoji } from '@/lib/proxyMatcher';
import type { ProxyItemSummary } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';

export interface UnifiedNodeRow {
  name: string;
  type: string;
  server: string;
  port: number;
  udp?: boolean;
  source: 'custom' | 'chain' | 'config' | 'runtime';
  chainId?: string;
  editable?: ProxyItemSummary;
  runtime?: ProxyNode;
}

interface AllNodesMobileListProps {
  rows: UnifiedNodeRow[];
  totalCount: number;
  delays: Record<string, number>;
  testUrl?: string;
  testingNodes: Record<string, boolean>;
  canEdit: boolean;
  onTestNode: (name: string) => void;
  onEdit: (item: ProxyItemSummary) => void;
  onEditChain?: (chainId: string) => void;
}

export function AllNodesMobileList({
  rows,
  totalCount,
  delays,
  testUrl,
  testingNodes,
  canEdit,
  onTestNode,
  onEdit,
  onEditChain,
}: AllNodesMobileListProps) {
  return (
    <div className="space-y-2">
      <div className="px-1 text-xs font-medium text-quiet tabular">
        {totalCount} 个节点
      </div>
      {rows.map((item) => {
        const lastHist = latestNodeHistoryDelay(item.runtime, testUrl);
        const d = delays[item.name] !== undefined ? delays[item.name] : lastHist;
        const isTesting = Boolean(testingNodes[item.name]);

        return (
          <div key={item.name} className="mobile-list-card p-3 rounded-card bg-well space-y-2">
            <div className="flex items-start justify-between gap-2 flex-nowrap">
              <div className="flex items-start gap-2.5 min-w-0 flex-1">
                <div className="mt-0.5 shrink-0">
                  <ProxyAvatar name={item.name} nodeType={item.type} size="sm" interactive showTooltip={false} />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="text-sm font-medium text-ink break-words leading-snug">
                    {stripLeadingDecorEmoji(item.name)}
                  </div>
                  {item.server ? (
                    <div className="mono text-2xs text-quiet truncate mt-0.5">
                      {item.server}:{item.port}
                    </div>
                  ) : null}
                </div>
              </div>
              <DelayPill
                delay={d}
                testing={isTesting}
                tooltip={false}
                onClick={() => onTestNode(item.name)}
                className="shrink-0"
              />
            </div>

            <div className="flex items-center justify-between gap-2 flex-nowrap">
              <div className="flex items-center gap-1.5 flex-nowrap overflow-x-auto no-scrollbar min-w-0">
                <Badge variant="tag" size="xs" tone={protocolBadgeTone(item.type)} className="shrink-0 whitespace-nowrap">
                  {protocolLabel(item.type)}
                </Badge>
                {item.udp ? (
                  <Badge variant="tag" size="xs" tone="mute" className="shrink-0 whitespace-nowrap">
                    UDP
                  </Badge>
                ) : null}
                {item.source === 'chain' ? (
                  <Badge variant="tag" size="xs" tone="brand" className="shrink-0 whitespace-nowrap">
                    链式
                  </Badge>
                ) : item.source === 'custom' ? (
                  <Badge variant="tag" size="xs" tone="ai" className="shrink-0 whitespace-nowrap">
                    自定义
                  </Badge>
                ) : item.source === 'runtime' ? (
                  <Badge variant="tag" size="xs" tone="info" className="shrink-0 whitespace-nowrap">
                    外部
                  </Badge>
                ) : (
                  <Badge variant="tag" size="xs" tone="ok" className="shrink-0 whitespace-nowrap">
                    订阅
                  </Badge>
                )}
              </div>

              {canEdit && item.chainId && onEditChain ? (
                <Button size="sm" variant="ghost" className="h-7 px-2.5 shrink-0 whitespace-nowrap" onClick={() => onEditChain(item.chainId!)}>
                  <Pencil className="w-3.5 h-3.5 shrink-0" />
                  编辑链路
                </Button>
              ) : canEdit && item.editable ? (
                <Button size="sm" variant="ghost" className="h-7 px-2.5 shrink-0 whitespace-nowrap" onClick={() => onEdit(item.editable!)}>
                  <Pencil className="w-3.5 h-3.5 shrink-0" />
                  编辑
                </Button>
              ) : null}
            </div>
          </div>
        );
      })}
    </div>
  );
}
