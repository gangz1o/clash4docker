import { AlertTriangle, Check, Copy, Loader2, Settings2, Shield, ShieldCheck } from 'lucide-react';
import { useRef, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Popover } from '@/components/ui/Popover';
import { Tooltip } from '@/components/ui/Tooltip';
import { useToast } from '@/context/ToastContext';
import { useTunToggle } from '@/hooks/useTunToggle';
import { copyToClipboard } from '@/lib/theme';

const COMPOSE_SNIPPET = `cap_add:
  - NET_ADMIN
devices:
  - /dev/net/tun:/dev/net/tun`;

interface TunPillToggleProps {
  onOpenSettings?: () => void;
  variant?: 'topbar' | 'rail';
  railExpanded?: boolean;
}

export function TunPillToggle({
  onOpenSettings,
  variant = 'topbar',
  railExpanded = false,
}: TunPillToggleProps) {
  const { available, busy, enabled, stack, isLocal, tunReady, diagnostics, setTunEnabled } =
    useTunToggle();
  const { push } = useToast();
  const [guideOpen, setGuideOpen] = useState(false);
  const [copied, setCopied] = useState(false);
  const wrapRef = useRef<HTMLDivElement>(null);

  if (!available) return null;

  const handleClick = () => {
    if (busy) return;
    if (!enabled && isLocal && !tunReady) {
      setGuideOpen((v) => !v);
      return;
    }
    setGuideOpen(false);
    void setTunEnabled(!enabled);
  };

  const handleCopy = async () => {
    const ok = await copyToClipboard(COMPOSE_SNIPPET);
    if (ok) {
      setCopied(true);
      push('ok', '已复制 Docker Compose TUN 配置片段');
      window.setTimeout(() => setCopied(false), 1500);
    }
  };

  const needsAuth = !enabled && isLocal && !tunReady;
  const stateClass = enabled ? 'is-on' : needsAuth ? 'is-warn' : 'is-off';
  const tip = enabled
    ? `TUN 运行中 (${stack}) · 点击关闭`
    : needsAuth
      ? '缺少 TUN 权限 · 点击查看指引'
      : '开启 TUN 透明代理';

  return (
    <div ref={wrapRef} className={variant === 'rail' ? 'relative w-full' : 'relative'}>
      {variant === 'rail' ? (
        <Tooltip content={tip} side="right" disabled={railExpanded || guideOpen}>
          <button
            type="button"
            disabled={busy}
            onClick={handleClick}
            aria-label={tip}
            aria-pressed={enabled}
            aria-expanded={guideOpen || undefined}
            className={`rail-btn rail-control-btn ${stateClass}`}
          >
            <span className="rail-icon-wrap">
              {busy ? (
                <Loader2 className="w-[17px] h-[17px] animate-spin" />
              ) : enabled ? (
                <ShieldCheck className="w-[17px] h-[17px]" />
              ) : (
                <Shield className="w-[17px] h-[17px]" />
              )}
              {needsAuth ? <span className="rail-icon-dot is-warn" aria-hidden="true" /> : null}
            </span>
            <span
              className="rail-label flex-1 text-left inline-flex items-center gap-1.5"
              aria-hidden={!railExpanded}
            >
              <span>TUN</span>
              {enabled ? (
                <span className="text-2xs text-quiet mono">{stack}</span>
              ) : needsAuth ? (
                <span className="text-2xs text-st-warn-tx">需授权</span>
              ) : null}
            </span>
            <span
              className={`rail-trailing mini-switch ${enabled ? 'is-on' : needsAuth ? 'is-warn' : ''}`}
              aria-hidden="true"
            >
              <span className="mini-switch-thumb" />
            </span>
          </button>
        </Tooltip>
      ) : (
        <Tooltip content={tip} side="bottom" disabled={guideOpen}>
          <button
            type="button"
            disabled={busy}
            onClick={handleClick}
            aria-pressed={enabled}
            aria-expanded={guideOpen || undefined}
            className={`action-pill ${stateClass}`}
          >
            {busy ? (
              <Loader2 className="w-3.5 h-3.5 animate-spin shrink-0" />
            ) : enabled ? (
              <ShieldCheck className="w-3.5 h-3.5 shrink-0" />
            ) : (
              <Shield className="w-3.5 h-3.5 shrink-0" />
            )}
            <span>TUN</span>
            {enabled ? (
              <span className="text-2xs opacity-80 hidden sm:inline mono">{stack}</span>
            ) : null}
            <span
              className={`mini-switch ${enabled ? 'is-on' : needsAuth ? 'is-warn' : ''}`}
              aria-hidden="true"
            >
              <span className="mini-switch-thumb" />
            </span>
          </button>
        </Tooltip>
      )}

      <Popover
        open={guideOpen}
        anchorRef={wrapRef}
        placement={variant === 'rail' ? 'rail' : 'bottom-right'}
        mobileTitle="TUN 权限检查"
        ariaLabel="TUN 权限检查"
        width={310}
        onClose={() => setGuideOpen(false)}
      >
        <div className="space-y-3">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5 text-sm font-semibold text-ink">
              <AlertTriangle className="w-4 h-4 text-st-warn-tx shrink-0" />
              TUN 权限未就绪
            </div>
            <Badge tone="warn" size="xs">需授权</Badge>
          </div>

          <div className="rounded-card bg-well p-3 space-y-2 text-xs">
            <div className="flex items-center justify-between">
              <span className="text-ink-2">/dev/net/tun 设备</span>
              <Badge tone={diagnostics?.tunDevicePresent ? 'ok' : 'err'} size="xs">
                {diagnostics?.tunDevicePresent ? '已挂载' : '未挂载'}
              </Badge>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-ink-2">NET_ADMIN 能力</span>
              <Badge tone={diagnostics?.hasNetAdmin ? 'ok' : 'err'} size="xs">
                {diagnostics?.hasNetAdmin ? '已授权' : '未授权'}
              </Badge>
            </div>
          </div>

          <div className="relative">
            <pre className="m-0 p-3 pr-9 rounded-card bg-well text-2xs mono text-ink overflow-x-auto leading-relaxed">
              {COMPOSE_SNIPPET}
            </pre>
            <Button
              size="icon-xs"
              variant="secondary"
              onClick={() => void handleCopy()}
              tooltip="复制配置"
              aria-label="复制配置"
              className="absolute top-2 right-2 h-6 w-6"
            >
              {copied ? <Check className="w-3 h-3 text-st-ok-tx" /> : <Copy className="w-3 h-3" />}
            </Button>
          </div>

          <div className="flex items-center justify-between gap-2 pt-0.5">
            {onOpenSettings ? (
              <Button
                size="sm"
                variant="primary"
                onClick={() => {
                  setGuideOpen(false);
                  onOpenSettings();
                }}
              >
                <Settings2 className="w-3.5 h-3.5" />
                TUN 设置
              </Button>
            ) : (
              <span />
            )}
            <Button
              size="sm"
              variant="secondary"
              disabled={busy}
              onClick={() => {
                setGuideOpen(false);
                void setTunEnabled(true);
              }}
            >
              仍尝试开启
            </Button>
          </div>
        </div>
      </Popover>
    </div>
  );
}
