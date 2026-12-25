import { Check, Loader2, Pencil } from 'lucide-react';
import { memo } from 'react';
import { Badge } from '@/components/ui/Badge';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import {
  protocolBadgeTone,
  protocolLabel,
  stripLeadingDecorEmoji,
} from '@/lib/proxyMatcher';
import type { ProxyNode } from '@/types/mihomo';

const NON_TESTABLE = new Set(['DIRECT', 'REJECT', 'REJECT-DROP', 'PASS', 'COMPATIBLE']);

interface ProxyNodeTileProps {
  name: string;
  node?: ProxyNode;
  selected: boolean;
  selectable: boolean;
  delay?: number;
  testing: boolean;
  groupTesting?: boolean;
  customized?: boolean;
  resolvedLeaf?: string;
  highlighted?: boolean;
  onSelect: () => void;
  onTestDelay: () => void;
  onEdit?: () => void;
}

function getDelayStyle(testing: boolean, effectiveDelay?: number) {
  if (testing) return { cls: 'is-testing', mode: 'testing' as const };
  if (effectiveDelay !== undefined && effectiveDelay > 0) {
    if (effectiveDelay < 150) return { cls: 'is-fast', mode: 'value' as const };
    if (effectiveDelay < 260) return { cls: 'is-good', mode: 'value' as const };
    if (effectiveDelay < 450) return { cls: 'is-warn', mode: 'value' as const };
    return { cls: 'is-err', mode: 'value' as const };
  }
  if (effectiveDelay === 0) return { cls: 'is-err', mode: 'timeout' as const };
  return { cls: 'is-idle', mode: 'idle' as const };
}

export const ProxyNodeTile = memo(function ProxyNodeTile({
  name,
  node,
  selected,
  selectable,
  delay,
  testing,
  groupTesting,
  customized,
  resolvedLeaf,
  highlighted,
  onSelect,
  onTestDelay,
  onEdit,
}: ProxyNodeTileProps) {
  const lastHistory = node?.history?.[node.history.length - 1]?.delay;
  const effectiveDelay = delay !== undefined ? delay : lastHistory;
  const isTesting = testing || Boolean(groupTesting && !NON_TESTABLE.has(name));
  const delayState = getDelayStyle(isTesting, effectiveDelay);
  const displayName = stripLeadingDecorEmoji(name);
  const leafLabel = resolvedLeaf && resolvedLeaf !== name ? stripLeadingDecorEmoji(resolvedLeaf) : '';

  return (
    <div
      data-node-name={name}
      onClick={selectable ? onSelect : undefined}
      role={selectable ? 'button' : undefined}
      tabIndex={selectable ? 0 : undefined}
      onKeyDown={
        selectable
          ? (e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault();
                onSelect();
              }
            }
          : undefined
      }
      className={`proxy-tile group px-3 py-2.5 flex flex-col justify-between gap-2 ${
        selectable ? 'cursor-pointer' : ''
      } ${selected ? 'is-selected' : ''} ${highlighted ? 'ring-2 ring-brand' : ''}`}
    >
      <div className="flex items-start gap-2 min-w-0">
        <div className="mt-0.5">
          <ProxyAvatar name={name} nodeType={node?.type} size="sm" interactive />
        </div>
        <div className="min-w-0 flex-1">
          <span
            title={name}
            className="text-sm font-medium text-ink break-words leading-snug line-clamp-2"
          >
            {displayName}
          </span>
          {leafLabel ? (
            <div className="text-2xs text-quiet truncate mt-0.5" title={`实际落地：${resolvedLeaf}`}>
              → {leafLabel}
            </div>
          ) : null}
        </div>
        <div className="flex items-center gap-1 shrink-0">
          {onEdit ? (
            <button
              type="button"
              title="编辑节点配置"
              aria-label={`编辑节点 ${name}`}
              onClick={(e) => {
                e.stopPropagation();
                onEdit();
              }}
              className="w-6 h-6 rounded-xs grid place-items-center text-quiet hover:text-ink hover:bg-well border-0 bg-transparent cursor-pointer opacity-70 sm:opacity-0 sm:group-hover:opacity-100 focus-visible:opacity-100 transition-opacity"
            >
              <Pencil className="w-3 h-3" />
            </button>
          ) : null}
          {selected ? (
            <span
              className="w-[18px] h-[18px] rounded-full bg-brand text-brand-fg grid place-items-center shadow-thumb"
              title="当前使用中"
            >
              <Check className="w-2.5 h-2.5" strokeWidth={3} />
            </span>
          ) : null}
        </div>
      </div>

      <div className="flex items-center justify-between gap-1.5 pt-0.5">
        <div className="flex items-center gap-1.5 min-w-0 flex-wrap">
          <Badge variant="tag" size="xs" tone={protocolBadgeTone(node?.type)}>
            {protocolLabel(node?.type)}
          </Badge>
          {node?.udp ? (
            <Badge variant="tag" size="xs" tone="mute">
              UDP
            </Badge>
          ) : null}
          {customized ? (
            <span
              className="w-1.5 h-1.5 rounded-full bg-st-ai-dot shrink-0"
              title="已自定义覆写"
            />
          ) : null}
        </div>
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onTestDelay();
          }}
          className={`delay-pill ${delayState.cls}`}
          title="点击测速"
        >
          {delayState.mode === 'testing' ? (
            <>
              <Loader2 className="w-3 h-3 animate-spin" />
              测速中
            </>
          ) : delayState.mode === 'value' ? (
            <>
              <span className="delay-dot" />
              {effectiveDelay} ms
            </>
          ) : delayState.mode === 'timeout' ? (
            <>
              <span className="delay-dot" />
              超时
            </>
          ) : (
            <span>测速</span>
          )}
        </button>
      </div>
    </div>
  );
});
