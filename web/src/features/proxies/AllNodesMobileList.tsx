import { Pencil } from 'lucide-react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { DelayPill } from '@/components/ui/DelayPill';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { protocolBadgeTone, protocolLabel, stripLeadingDecorEmoji } from '@/lib/proxyMatcher';
import type { ProxyItemSummary } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';

export interface UnifiedNodeRow {
  name: string;
  type: string;
  server: string;
  port: number;
  udp?: boolean;
  source: 'custom' | 'config' | 'runtime';
  editable?: ProxyItemSummary;
  runtime?: ProxyNode;
}

interface AllNodesMobileListProps {
  rows: UnifiedNodeRow[];
  totalCount: number;
  delays: Record<string, number>;
  testingNodes: Record<string, boolean>;
  canEdit: boolean;
  onTestNode: (name: string) => void;
  onEdit: (item: ProxyItemSummary) => void;
}

export function AllNodesMobileList({
  rows,
  totalCount,
  delays,
  testingNodes,
  canEdit,
  onTestNode,
  onEdit,
}: AllNodesMobileListProps) {
  return (
    <div className="md:hidden divide-y divide-line">
      <div className="px-3.5 py-2.5 bg-shell text-xs font-medium text-quiet tabular">
        共 {totalCount} 个节点
      </div>
      {rows.map((item) => {
        const lastHist = item.runtime?.history?.slice(-1)[0]?.delay;
        const d = delays[item.name] !== undefined ? delays[item.name] : lastHist;
        const isTesting = Boolean(testingNodes[item.name]);

        return (
          <div key={item.name} className="px-3.5 py-3 space-y-2">
            <div className="flex items-start justify-between gap-2">
              <div className="flex items-start gap-2.5 min-w-0 flex-1">
                <div className="mt-0.5">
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

            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-1.5 flex-wrap min-w-0">
                <Badge variant="tag" size="xs" tone={protocolBadgeTone(item.type)}>
                  {protocolLabel(item.type)}
                </Badge>
                {item.udp ? (
                  <Badge variant="tag" size="xs" tone="mute">
                    UDP
                  </Badge>
                ) : null}
                {item.source === 'custom' ? (
                  <Badge variant="tag" size="xs" tone="ai">
                    已自定义
                  </Badge>
                ) : item.source === 'runtime' ? (
                  <Badge variant="tag" size="xs" tone="info">
                    外部托管
                  </Badge>
                ) : (
                  <Badge variant="tag" size="xs" tone="ok">
                    订阅默认
                  </Badge>
                )}
              </div>

              {canEdit && item.editable ? (
                <Button size="sm" variant="ghost" onClick={() => onEdit(item.editable!)}>
                  <Pencil className="w-3.5 h-3.5" />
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
