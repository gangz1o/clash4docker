import { Loader2, Power } from 'lucide-react';
import { useState } from 'react';
import { glashApi } from '@/api/glash';
import { useAppSession } from '@/context/AppSessionContext';
import { useToast } from '@/context/ToastContext';

interface ProxyPowerButtonProps {
  compact?: boolean;
  variant?: 'topbar' | 'rail';
  railExpanded?: boolean;
}

export function ProxyPowerButton({
  compact = false,
  variant = 'topbar',
  railExpanded = false,
}: ProxyPowerButtonProps) {
  const { overview, activeBackendId, refreshAll } = useAppSession();
  const { push } = useToast();
  const [busy, setBusy] = useState(false);

  if (!overview || activeBackendId !== 'local') return null;

  const running = overview.mihomo.running;

  const handleToggle = async () => {
    setBusy(true);
    try {
      if (running) {
        await glashApi.stopMihomo();
        push('ok', '代理服务已关闭');
      } else {
        await glashApi.startMihomo();
        push('ok', '代理服务已开启');
      }
      await refreshAll();
    } catch (err) {
      push('err', err instanceof Error ? err.message : running ? '关闭代理失败' : '开启代理失败');
    } finally {
      setBusy(false);
    }
  };

  const tip = running ? '代理运行中 · 点击关闭本机代理' : '代理已关闭 · 点击开启本机代理';

  if (variant === 'rail') {
    return (
      <button
        type="button"
        disabled={busy}
        onClick={() => void handleToggle()}
        title={railExpanded ? undefined : tip}
        aria-label={tip}
        aria-pressed={running}
        className={`rail-btn rail-control-btn ${running ? 'is-on' : 'is-off'}`}
      >
        <span className="rail-icon-wrap">
          {busy ? (
            <Loader2 className="w-[18px] h-[18px] animate-spin" />
          ) : (
            <Power className="w-[18px] h-[18px]" />
          )}
        </span>
        <span className="rail-label flex-1 text-left" aria-hidden={!railExpanded}>
          {busy ? (running ? '关闭中' : '开启中') : '代理'}
        </span>
        <span
          className={`rail-trailing mini-switch ${running ? 'is-on' : ''}`}
          aria-hidden="true"
        >
          <span className="mini-switch-thumb" />
        </span>
      </button>
    );
  }

  return (
    <button
      type="button"
      disabled={busy}
      onClick={() => void handleToggle()}
      title={tip}
      aria-pressed={running}
      className={`action-pill is-power ${running ? 'is-on' : 'is-off'}`}
    >
      {busy ? (
        <Loader2 className="w-3.5 h-3.5 animate-spin shrink-0" />
      ) : (
        <Power className="w-3.5 h-3.5 shrink-0" />
      )}
      <span>
        {busy
          ? running
            ? '关闭中'
            : '开启中'
          : running
            ? compact
              ? '代理'
              : '代理已开启'
            : compact
              ? '已关闭'
              : '开启代理'}
      </span>
      <span className={`mini-switch ${running ? 'is-on' : ''}`} aria-hidden="true">
        <span className="mini-switch-thumb" />
      </span>
    </button>
  );
}
