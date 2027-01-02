import { Tabs } from '@base-ui/react/tabs';
import { Loader2 } from 'lucide-react';
import { Tooltip } from '@/components/ui/Tooltip';
import { useModeSwitch } from '@/hooks/useModeSwitch';
import { triggerAndroidHaptic } from '@/lib/androidBridge';

const MODE_OPTIONS = [
  { value: 'rule', label: '规则', tip: '规则分流', dotCls: 'bg-brand' },
  { value: 'global', label: '全局', tip: '全局代理', dotCls: 'bg-st-info-dot' },
  { value: 'direct', label: '直连', tip: '全部直连', dotCls: 'bg-st-warn-dot' },
] as const;

interface ModePillSwitchProps {
  variant?: 'segmented' | 'compact';
}

export function ModePillSwitch({ variant = 'segmented' }: ModePillSwitchProps) {
  const { available, currentMode, pendingMode, isLocalManaged, switchMode } = useModeSwitch();

  if (!available) return null;

  const handleChange = (mode: string) => {
    void switchMode(mode);
  };

  if (variant === 'compact') {
    const currentIdx = Math.max(0, MODE_OPTIONS.findIndex((m) => m.value === currentMode));
    const currentOpt = MODE_OPTIONS[currentIdx] ?? MODE_OPTIONS[0];
    const nextOpt = MODE_OPTIONS[(currentIdx + 1) % MODE_OPTIONS.length];

    return (
      <button
        type="button"
        disabled={pendingMode !== null}
        onClick={() => {
          triggerAndroidHaptic('tick');
          handleChange(nextOpt.value);
        }}
        aria-label={`代理模式：${currentOpt.label}，点击切换为${nextOpt.label}`}
        className="h-7 px-2.5 rounded-pill bg-card shadow-card text-xs font-medium text-ink inline-flex items-center gap-1.5 hover:bg-well active:scale-95 transition-[transform,background-color] cursor-pointer shrink-0 select-none disabled:opacity-60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand"
      >
        {pendingMode !== null ? (
          <Loader2 className="w-3 h-3 animate-spin text-quiet shrink-0" aria-hidden="true" />
        ) : (
          <span className={`w-1.5 h-1.5 rounded-pill shrink-0 ${currentOpt.dotCls}`} aria-hidden="true" />
        )}
        <span className="leading-none">{currentOpt.label}</span>
      </button>
    );
  }

  return (
    <Tabs.Root
      value={currentMode}
      onValueChange={(next) => {
        if (typeof next === 'string') handleChange(next);
      }}
    >
      <Tabs.List aria-label="代理运行模式" className="mode-seg">
        {MODE_OPTIONS.map((opt) => {
          const active = currentMode === opt.value;
          const isSwitching = pendingMode === opt.value;
          const tip = isLocalManaged ? `${opt.tip}（持久化生效）` : `${opt.tip}（仅当前会话）`;
          return (
            <Tooltip key={opt.value} content={tip} side="bottom">
              <Tabs.Tab
                value={opt.value}
                disabled={pendingMode !== null}
                className={`mode-seg-tab is-${opt.value}`}
              >
                {isSwitching ? (
                  <Loader2 className="w-3 h-3 animate-spin" aria-hidden="true" />
                ) : active ? (
                  <span className="mode-seg-dot" aria-hidden="true" />
                ) : null}
                <span>{opt.label}</span>
              </Tabs.Tab>
            </Tooltip>
          );
        })}
        <Tabs.Indicator className="mode-seg-indicator" />
      </Tabs.List>
    </Tabs.Root>
  );
}
