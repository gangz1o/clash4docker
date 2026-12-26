import { Button as BaseButton } from '@base-ui/react/button';
import { Loader2 } from 'lucide-react';
import type { MouseEvent } from 'react';
import { Tooltip } from '@/components/ui/Tooltip';
import { cn } from '@/lib/cn';

export interface DelayPillProps {
  delay?: number;
  testing?: boolean;
  disabled?: boolean;
  tooltip?: string | false;
  onClick: (e: MouseEvent<HTMLButtonElement>) => void;
  className?: string;
}

function resolveDelayState(testing: boolean, delay?: number) {
  if (testing) return { cls: 'is-testing', mode: 'testing' as const };
  if (delay !== undefined && delay > 0) {
    if (delay < 150) return { cls: 'is-fast', mode: 'value' as const };
    if (delay < 260) return { cls: 'is-good', mode: 'value' as const };
    if (delay < 450) return { cls: 'is-warn', mode: 'value' as const };
    return { cls: 'is-err', mode: 'value' as const };
  }
  if (delay === 0) return { cls: 'is-err', mode: 'timeout' as const };
  return { cls: 'is-idle', mode: 'idle' as const };
}

export function DelayPill({
  delay,
  testing = false,
  disabled = false,
  tooltip = '点击测速',
  onClick,
  className,
}: DelayPillProps) {
  const state = resolveDelayState(testing, delay);
  const btn = (
    <BaseButton
      type="button"
      disabled={disabled}
      aria-label="节点延迟测速"
      onClick={onClick}
      className={cn('delay-pill', state.cls, className)}
    >
      {state.mode === 'testing' ? (
        <>
          <Loader2 className="w-3 h-3 animate-spin" aria-hidden="true" />
          测速中
        </>
      ) : state.mode === 'value' ? (
        <>
          <span className="delay-dot" aria-hidden="true" />
          {delay} ms
        </>
      ) : state.mode === 'timeout' ? (
        <>
          <span className="delay-dot" aria-hidden="true" />
          超时
        </>
      ) : (
        <span>测速</span>
      )}
    </BaseButton>
  );

  return tooltip ? <Tooltip content={tooltip}>{btn}</Tooltip> : btn;
}
