import { Loader2, Power } from 'lucide-react';
import { useState } from 'react';
import { glashApi } from '@/api/glash';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { Tooltip } from '@/components/ui/Tooltip';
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
  const [confirmStop, setConfirmStop] = useState(false);

  if (!overview || activeBackendId !== 'local') return null;

  const running = overview.mihomo.running;

  const executeToggle = async (stop: boolean) => {
    setBusy(true);
    try {
      if (stop) {
        await glashApi.stopMihomo();
        push('ok', '代理服务已关闭');
      } else {
        await glashApi.startMihomo();
        push('ok', '代理服务已开启');
      }
      await refreshAll();
    } catch (err) {
      push('err', err instanceof Error ? err.message : stop ? '关闭代理失败' : '开启代理失败');
    } finally {
      setBusy(false);
      setConfirmStop(false);
    }
  };

  const handleClick = () => {
    if (busy) return;
    if (running) {
      setConfirmStop(true);
      return;
    }
    void executeToggle(false);
  };

  const tip = running ? '代理运行中 · 点击关闭本机代理' : '代理已关闭 · 点击开启本机代理';

  return (
    <>
      {variant === 'rail' ? (
        <Tooltip content={tip} side="right" disabled={railExpanded}>
          <button
            type="button"
            disabled={busy}
            onClick={handleClick}
            aria-label={tip}
            aria-pressed={running}
            className={`rail-btn rail-control-btn ${running ? 'is-on' : 'is-off'}`}
          >
            <span className="rail-icon-wrap">
              {busy ? (
                <Loader2 className="w-[17px] h-[17px] animate-spin" />
              ) : (
                <Power className="w-[17px] h-[17px]" />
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
        </Tooltip>
      ) : (
        <Tooltip content={tip} side="bottom">
          <button
            type="button"
            disabled={busy}
            onClick={handleClick}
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
        </Tooltip>
      )}

      <ConfirmDialog
        open={confirmStop}
        title="关闭本机代理服务？"
        description="关闭后本机所有代理端口与 TUN 将暂停，依赖该容器代理的设备会中断连接；Web 控制面板仍会保持在线。"
        confirmText="确认关闭"
        cancelText="取消"
        tone="danger"
        busy={busy}
        onCancel={() => setConfirmStop(false)}
        onConfirm={() => void executeToggle(true)}
      />
    </>
  );
}
