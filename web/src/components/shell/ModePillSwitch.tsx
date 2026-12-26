import { Tabs } from '@base-ui/react/tabs';
import { Loader2 } from 'lucide-react';
import { useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { Tooltip } from '@/components/ui/Tooltip';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';

const MODE_OPTIONS = [
  { value: 'rule', label: '规则', tip: '规则模式：按分流规则智能转发' },
  { value: 'global', label: '全局', tip: '全局模式：所有流量统一走代理' },
  { value: 'direct', label: '直连', tip: '直连模式：所有流量直接连接' },
] as const;

export function ModePillSwitch() {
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

  return (
    <Tabs.Root
      value={currentMode}
      onValueChange={(next) => {
        if (typeof next === 'string') void handleChange(next);
      }}
    >
      <Tabs.List aria-label="代理运行模式" className="ui-tabs-list mode-seg">
        {MODE_OPTIONS.map((opt) => {
          const active = currentMode === opt.value;
          const isSwitching = pendingMode === opt.value;
          return (
            <Tooltip key={opt.value} content={opt.tip} side="bottom">
              <Tabs.Tab
                value={opt.value}
                disabled={pendingMode !== null}
                className={`ui-tabs-tab is-${opt.value}`}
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
        <Tabs.Indicator className="ui-tabs-indicator" />
      </Tabs.List>
    </Tabs.Root>
  );
}
