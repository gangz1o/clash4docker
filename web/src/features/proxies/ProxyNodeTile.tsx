import { Check, Pencil } from 'lucide-react';
import { memo } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { DelayPill } from '@/components/ui/DelayPill';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { latestNodeHistoryDelay } from '@/lib/proxyHistory';
import {
  protocolBadgeTone,
  protocolLabel,
  stripLeadingDecorEmoji,
} from '@/lib/proxyMatcher';
import type { ProxyItemSummary } from '@/types/glash';
import type { ProxyNode } from '@/types/mihomo';

const NON_TESTABLE = new Set(['DIRECT', 'REJECT', 'REJECT-DROP', 'PASS', 'COMPATIBLE']);

interface ProxyNodeTileProps {
  groupName: string;
  name: string;
  node?: ProxyNode;
  selected: boolean;
  selectable: boolean;
  delay?: number;
  testUrl?: string;
  testing: boolean;
  groupTesting?: boolean;
  editableItem?: ProxyItemSummary;
  resolvedLeaf?: string;
  highlighted?: boolean;
  onSelect: (groupName: string, nodeName: string) => void;
  onTestDelay: (nodeName: string) => void;
  onEdit?: (item: ProxyItemSummary) => void;
}

export const ProxyNodeTile = memo(function ProxyNodeTile({
  groupName,
  name,
  node,
  selected,
  selectable,
  delay,
  testUrl,
  testing,
  groupTesting,
  editableItem,
  resolvedLeaf,
  highlighted,
  onSelect,
  onTestDelay,
  onEdit,
}: ProxyNodeTileProps) {
  const isBuiltinTarget =
    NON_TESTABLE.has(name) || Boolean(resolvedLeaf && NON_TESTABLE.has(resolvedLeaf));
  const effectiveDelay = isBuiltinTarget
    ? undefined
    : delay !== undefined
      ? delay
      : latestNodeHistoryDelay(node, testUrl);
  const isTesting = testing || Boolean(groupTesting && !isBuiltinTarget);
  const displayName = stripLeadingDecorEmoji(name);
  const leafLabel = resolvedLeaf && resolvedLeaf !== name ? stripLeadingDecorEmoji(resolvedLeaf) : '';
  const customized = editableItem?.customized;

  return (
    <div
      data-node-name={name}
      onClick={selectable ? () => onSelect(groupName, name) : undefined}
      role={selectable ? 'button' : undefined}
      tabIndex={selectable ? 0 : undefined}
      onKeyDown={
        selectable
          ? (e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                onSelect(groupName, name);
              }
            }
          : undefined
      }
      className={`proxy-tile group border-0 rounded-card px-3 py-2.5 flex flex-col justify-between gap-2 transition-colors ${
        selectable ? 'cursor-pointer' : ''
      } ${selected ? 'is-selected' : 'bg-well hover:bg-well-hover'} ${
        highlighted ? 'ring-2 ring-brand' : ''
      }`}
    >
      <div className="flex items-start gap-2 min-w-0">
        <div className="mt-0.5 shrink-0">
          <ProxyAvatar name={name} nodeType={node?.type} size="sm" interactive showTooltip={false} />
        </div>
        <div className="min-w-0 flex-1">
          <span className="block text-sm font-medium text-ink break-words leading-snug line-clamp-2">
            {displayName}
          </span>
          {leafLabel ? (
            <div className="text-2xs text-quiet truncate mt-0.5">→ {leafLabel}</div>
          ) : null}
        </div>
        <div className="flex items-center gap-1 shrink-0">
          {editableItem && onEdit ? (
            <Button
              size="icon-xs"
              variant="ghost"
              aria-label={`编辑节点 ${name}`}
              onClick={(e) => {
                e.stopPropagation();
                onEdit(editableItem);
              }}
              className="h-6 w-6 opacity-75 sm:opacity-0 sm:group-hover:opacity-100 focus-visible:opacity-100"
            >
              <Pencil className="w-3 h-3" />
            </Button>
          ) : null}
          {selected ? (
            <span
              aria-label="当前使用中"
              className="w-[18px] h-[18px] rounded-full bg-brand text-brand-fg grid place-items-center shadow-thumb shrink-0"
            >
              <Check className="w-2.5 h-2.5" strokeWidth={3} />
            </span>
          ) : null}
        </div>
      </div>

      <div className="flex items-center justify-between gap-1.5 pt-0.5 flex-nowrap">
        <div className="flex items-center gap-1.5 min-w-0 flex-nowrap overflow-hidden">
          <Badge variant="tag" size="xs" tone={protocolBadgeTone(node?.type)} className="shrink-0 whitespace-nowrap">
            {protocolLabel(node?.type)}
          </Badge>
          {node?.udp ? <Badge variant="tag" size="xs" tone="mute" className="shrink-0 whitespace-nowrap">UDP</Badge> : null}
          {customized ? (
            <span
              aria-label="已自定义覆写"
              className="w-1.5 h-1.5 rounded-full bg-st-ai-dot shrink-0"
            />
          ) : null}
        </div>
        <DelayPill
          delay={effectiveDelay}
          testing={isTesting}
          tooltip={false}
          className="shrink-0"
          onClick={(e) => {
            e.stopPropagation();
            onTestDelay(name);
          }}
        />
      </div>
    </div>
  );
});
