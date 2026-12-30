import { Tabs } from '@base-ui/react/tabs';
import { Loader2 } from 'lucide-react';
import { useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Tooltip } from '@/components/ui/Tooltip';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';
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
  const { activeBackendId, mihomoConfig, patchMihomoConfigLocal, refreshMihomoConfig } =
    useAppSession();
  const { push } = useToast();
  const [pendingMode, setPendingMode] = useState<string | null>(null);

  if (!mihomoConfig) return null;

  const currentMode = (mihomoConfig.mode || 'rule').toLowerCase();

  const handleChange = async (mode: string) => {
    const opt = MODE_OPTIONS.find((m) => m.value === mode);
    if (!opt || mode === currentMode || pendingMode) return;
    const prevMode = mihomoConfig.mode;
    setPendingMode(mode);
    patchMihomoConfigLocal({ mode });
    try {
      await mihomoApi.patchConfigs(activeBackendId, { mode });
      await refreshMihomoConfig();
      push('ok', `已切换为${opt.label}模式`);
    } catch (err) {
      patchMihomoConfigLocal({ mode: prevMode });
      push('err', err instanceof Error ? err.message : '模式切换失败');
    } finally {
      setPendingMode(null);
    }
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
          void handleChange(nextOpt.value);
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
        if (typeof next === 'string') void handleChange(next);
      }}
    >
      <Tabs.List aria-label="代理运行模式" className="mode-seg">
        {MODE_OPTIONS.map((opt) => {
          const active = currentMode === opt.value;
          const isSwitching = pendingMode === opt.value;
          return (
            <Tooltip key={opt.value} content={opt.tip} side="bottom">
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
