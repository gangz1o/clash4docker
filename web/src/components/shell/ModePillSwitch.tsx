import { useState } from 'react';
import { mihomoApi } from '@/api/mihomo';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';

const MODE_OPTIONS = [
  { value: 'rule', label: '规则', title: '规则模式：按分流规则智能转发' },
  { value: 'global', label: '全局', title: '全局模式：所有流量统一走代理' },
  { value: 'direct', label: '直连', title: '直连模式：所有流量直接连接' },
] as const;

export function ModePillSwitch() {
  const { activeBackendId, mihomoConfig, refreshMihomoConfig } = useAppSession();
  const { push } = useToast();
  const [busy, setBusy] = useState(false);

  if (!mihomoConfig) return null;

  const currentMode = (mihomoConfig.mode || 'rule').toLowerCase();

  const handleChange = async (mode: string, label: string) => {
    if (mode === currentMode || busy) return;
    setBusy(true);
    try {
      await mihomoApi.patchConfigs(activeBackendId, { mode });
      await refreshMihomoConfig();
      push('ok', `已切换为${label}模式`);
    } catch (err) {
      push('err', err instanceof Error ? err.message : '模式切换失败');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div role="radiogroup" aria-label="代理运行模式" className="seg mode-seg">
      {MODE_OPTIONS.map((opt) => {
        const active = currentMode === opt.value;
        return (
          <button
            key={opt.value}
            type="button"
            role="radio"
            aria-checked={active}
            disabled={busy}
            title={opt.title}
            onClick={() => void handleChange(opt.value, opt.label)}
            className={`seg-btn is-${opt.value}`}
          >
            {active ? <span className="mode-seg-dot" aria-hidden="true" /> : null}
            <span>{opt.label}</span>
          </button>
        );
      })}
    </div>
  );
}
