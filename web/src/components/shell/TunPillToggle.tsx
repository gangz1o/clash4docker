import { AlertTriangle, Check, Copy, Loader2, Settings2, Shield, ShieldCheck } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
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

  useEffect(() => {
    if (!guideOpen) return;
    const onPointerDown = (e: MouseEvent) => {
      if (wrapRef.current && !wrapRef.current.contains(e.target as Node)) {
        setGuideOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setGuideOpen(false);
    };
    document.addEventListener('mousedown', onPointerDown);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      window.removeEventListener('keydown', onKeyDown);
    };
  }, [guideOpen]);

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
    ? `TUN 透明代理运行中 (${stack}) · 点击关闭`
    : needsAuth
      ? '容器缺少 TUN 权限 · 点击查看开启指引'
      : '点击一键开启 TUN 透明代理模式';

  const popoverPosClass =
    variant === 'rail'
      ? 'rail-popover w-[320px] max-w-[calc(100vw-88px)]'
      : 'absolute right-0 mt-2 w-[320px] max-w-[calc(100vw-24px)] z-40';

  return (
    <div ref={wrapRef} className={variant === 'rail' ? 'relative w-full' : 'relative'}>
      {variant === 'rail' ? (
        <button
          type="button"
          disabled={busy}
          onClick={handleClick}
          aria-label={tip}
          aria-pressed={enabled}
          aria-expanded={guideOpen || undefined}
          title={railExpanded ? undefined : tip}
          className={`rail-btn rail-control-btn ${stateClass}`}
        >
          <span className="rail-icon-wrap">
            {busy ? (
              <Loader2 className="w-[18px] h-[18px] animate-spin" />
            ) : enabled ? (
              <ShieldCheck className="w-[18px] h-[18px]" />
            ) : (
              <Shield className="w-[18px] h-[18px]" />
            )}
            {needsAuth ? <span className="rail-icon-dot is-warn" aria-hidden="true" /> : null}
          </span>
          <span className="rail-label flex-1 text-left inline-flex items-center gap-1.5" aria-hidden={!railExpanded}>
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
      ) : (
        <button
          type="button"
          disabled={busy}
          onClick={handleClick}
          aria-pressed={enabled}
          aria-expanded={guideOpen || undefined}
          title={tip}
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
          <span className={`mini-switch ${enabled ? 'is-on' : needsAuth ? 'is-warn' : ''}`} aria-hidden="true">
            <span className="mini-switch-thumb" />
          </span>
        </button>
      )}

      {guideOpen ? (
        <div
          role="dialog"
          aria-label="TUN 环境检查与指引"
          className={`surface-card shadow-popover p-3.5 space-y-3 ${popoverPosClass}`}
        >
          <div className="flex items-start justify-between gap-2">
            <div className="flex items-center gap-1.5 text-sm font-semibold text-ink">
              <AlertTriangle className="w-4 h-4 text-st-warn-tx shrink-0" />
              容器 TUN 权限未就绪
            </div>
            <Badge tone="warn">需容器授权</Badge>
          </div>

          <div className="space-y-1.5 text-xs">
            <div className="flex items-center justify-between">
              <span className="text-ink-2">/dev/net/tun 设备</span>
              <Badge tone={diagnostics?.tunDevicePresent ? 'ok' : 'err'}>
                {diagnostics?.tunDevicePresent ? '已挂载' : '未挂载'}
              </Badge>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-ink-2">NET_ADMIN 能力</span>
              <Badge tone={diagnostics?.hasNetAdmin ? 'ok' : 'err'}>
                {diagnostics?.hasNetAdmin ? '已授权' : '未授权'}
              </Badge>
            </div>
          </div>

          <div className="relative">
            <pre className="m-0 p-2.5 pr-9 rounded-sm bg-well text-2xs mono text-ink overflow-x-auto leading-relaxed">
              {COMPOSE_SNIPPET}
            </pre>
            <button
              type="button"
              onClick={() => void handleCopy()}
              title="复制配置片段"
              className="absolute top-1.5 right-1.5 w-6 h-6 rounded-xs grid place-items-center bg-card border border-line text-ink-2 hover:text-ink cursor-pointer"
            >
              {copied ? <Check className="w-3 h-3 text-st-ok-tx" /> : <Copy className="w-3 h-3" />}
            </button>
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
                TUN 详细设置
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
      ) : null}
    </div>
  );
}
