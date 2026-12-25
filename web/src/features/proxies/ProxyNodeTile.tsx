import { Check, Loader2, Pencil } from 'lucide-react';
import { ProxyAvatar } from '@/components/ui/ProxyAvatar';
import { protocolLabel, stripLeadingDecorEmoji } from '@/lib/proxyMatcher';
import type { ProxyNode } from '@/types/mihomo';

interface ProxyNodeTileProps {
  name: string;
  node?: ProxyNode;
  selected: boolean;
  selectable: boolean;
  delay?: number;
  testing: boolean;
  customized?: boolean;
  onSelect: () => void;
  onTestDelay: () => void;
  onEdit?: () => void;
}

function getDelayStyle(testing: boolean, delay?: number, explicitDelay?: number) {
  if (testing) return { cls: 'is-testing', mode: 'testing' as const };
  if (delay && delay > 0) {
    if (delay < 150) return { cls: 'is-fast', mode: 'value' as const };
    if (delay < 260) return { cls: 'is-good', mode: 'value' as const };
    if (delay < 450) return { cls: 'is-warn', mode: 'value' as const };
    return { cls: 'is-err', mode: 'value' as const };
  }
  if (explicitDelay === 0) return { cls: 'is-err', mode: 'timeout' as const };
  return { cls: 'is-idle', mode: 'idle' as const };
}

export function ProxyNodeTile({
  name,
  node,
  selected,
  selectable,
  delay,
  testing,
  customized,
  onSelect,
  onTestDelay,
  onEdit,
}: ProxyNodeTileProps) {
  const lastHistory = node?.history?.[node.history.length - 1]?.delay;
  const effectiveDelay = delay ?? lastHistory;
  const delayState = getDelayStyle(testing, effectiveDelay, delay);
  const displayName = stripLeadingDecorEmoji(name);

  return (
    <div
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
      className={`proxy-tile group px-3 py-2.5 flex flex-col justify-between gap-2.5 ${
        selectable ? 'cursor-pointer' : ''
      } ${selected ? 'is-selected' : ''}`}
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
              className="w-6 h-6 rounded-xs grid place-items-center text-quiet hover:text-ink hover:bg-well border-0 bg-transparent cursor-pointer opacity-0 group-hover:opacity-100 focus-visible:opacity-100 transition-opacity"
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

      <div className="flex items-center justify-between gap-2 pt-0.5">
        <div className="flex items-center gap-1.5 min-w-0">
          <span className="text-2xs mono text-quiet truncate">{protocolLabel(node?.type)}</span>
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
}
