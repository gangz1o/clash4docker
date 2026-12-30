import { Dialog } from '@base-ui/react/dialog';
import {
  ArrowUpRight, Cloud, Container, Monitor, Router, Server, Shield, Smartphone, X,
} from 'lucide-react';
import type { ComponentType } from 'react';
import { Badge } from '@/components/ui/Badge';
import { AppleIcon, WindowsIcon } from '@/components/ui/BrandIcons';
import { BrandLogo } from '@/components/ui/BrandLogo';
import { Button } from '@/components/ui/Button';
import { cn } from '@/lib/cn';
import {
  CLIENT_PLATFORMS,
  SERVER_PLATFORMS,
  normalizeDisplayVersion,
  type GlashClientPlatform,
  type GlashPlatformId,
  type GlashServerPlatform,
} from '@/lib/platformRelease';
import { PROJECT_RELEASES_URL } from '@/lib/projectLinks';

type IconComponent = ComponentType<{ className?: string; 'aria-hidden'?: boolean }>;

const CLIENT_ICONS: Record<GlashClientPlatform['id'], IconComponent> = {
  macos: AppleIcon,
  windows: WindowsIcon,
  'linux-desktop': Monitor,
  android: Smartphone,
};

const SERVER_ICONS: Record<GlashServerPlatform['id'], IconComponent> = {
  docker: Container,
  openwrt: Router,
  merlin: Shield,
  'linux-server': Server,
};

export interface ReleasePlatformsDialogProps {
  open: boolean;
  version?: string;
  currentPlatform?: GlashPlatformId | null;
  readOnly?: boolean;
  freshInstall?: boolean;
  showOnceHint?: boolean;
  onClose: () => void;
  onAfterClose?: () => void;
  onOpenWebDAV?: () => void;
  onDownloadClick?: () => void;
}

export function ReleasePlatformsDialog({
  open,
  version,
  currentPlatform = null,
  readOnly = false,
  freshInstall = false,
  showOnceHint = false,
  onClose,
  onAfterClose,
  onOpenWebDAV,
  onDownloadClick,
}: ReleasePlatformsDialogProps) {
  const displayVersion = normalizeDisplayVersion(version);
  const canOpenWebDAV = Boolean(onOpenWebDAV && !readOnly);

  const badgeText = displayVersion
    ? freshInstall
      ? `欢迎使用 ${displayVersion}`
      : `已更新至 ${displayVersion}`
    : '全平台客户端';

  return (
    <Dialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      onOpenChangeComplete={(nextOpen) => {
        if (!nextOpen) onAfterClose?.();
      }}
    >
      <Dialog.Portal>
        <Dialog.Backdrop className="ui-backdrop z-[70]" />
        <Dialog.Viewport className="fixed inset-0 z-[70] flex items-center justify-center px-3 pt-[calc(0.75rem+var(--safe-top,env(safe-area-inset-top,0px)))] pb-[calc(0.75rem+var(--safe-bottom,env(safe-area-inset-bottom,0px)))] sm:p-5">
          <Dialog.Popup className="ui-dialog-popup relative w-full max-w-xl max-h-full flex flex-col overflow-hidden outline-none">
            <header className="flex items-start justify-between gap-3 px-5 pt-5 pb-3.5 sm:px-6 sm:pt-6 sm:pb-4 shrink-0">
              <div className="flex items-start gap-3.5 min-w-0">
                <BrandLogo size={42} className="shrink-0 mt-0.5" decorative />
                <div className="min-w-0">
                  <Badge tone="brand" size="xs" className="mono">{badgeText}</Badge>
                  <Dialog.Title className="text-lg font-semibold tracking-[-0.02em] text-ink m-0 mt-1.5 leading-snug">
                    Glash 现已覆盖全平台
                  </Dialog.Title>
                  <Dialog.Description className="text-sm text-ink-2 m-0 mt-1 leading-relaxed">
                    一套控制台，贯通路由器、NAS、电脑与手机。欢迎下载体验全新桌面端与 Android 客户端。
                  </Dialog.Description>
                </div>
              </div>
              <Button
                size="icon-sm"
                variant="ghost"
                onClick={onClose}
                aria-label="关闭弹窗"
                tooltip="关闭 (Esc)"
                tooltipSide="left"
              >
                <X className="w-4 h-4" />
              </Button>
            </header>

            <div className="flex-1 min-h-0 overflow-y-auto overscroll-contain px-5 pb-4 sm:px-6 sm:pb-5 space-y-4">
              <div className="space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-1.5">
                  <span className="text-xs font-semibold text-ink-2">桌面端与移动端</span>
                  <span className="text-xs text-quiet">内置 Mihomo 内核 · 开箱即用</span>
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                  {CLIENT_PLATFORMS.map((item) => {
                    const Icon = CLIENT_ICONS[item.id];
                    const isCurrent = currentPlatform === item.id;
                    return (
                      <a
                        key={item.id}
                        href={PROJECT_RELEASES_URL}
                        target="_blank"
                        rel="noopener noreferrer"
                        onClick={onDownloadClick}
                        className={cn(
                          'rounded-card p-3 flex items-start gap-2.5 transition-colors no-underline group',
                          isCurrent
                            ? 'bg-brand-wash/60 hover:bg-brand-wash ring-1 ring-inset ring-brand-bd'
                            : 'bg-well hover:bg-well-hover',
                        )}
                      >
                        <span className="w-8 h-8 rounded-md bg-card shadow-card text-ink grid place-items-center shrink-0 group-hover:text-brand-ink transition-colors">
                          <Icon className="w-4 h-4" aria-hidden />
                        </span>
                        <span className="min-w-0 flex-1">
                          <span className="flex items-center justify-between gap-1.5">
                            <span className="text-sm font-semibold text-ink truncate">{item.name}</span>
                            {isCurrent ? (
                              <Badge tone="info" size="xs" className="shrink-0">当前使用</Badge>
                            ) : item.isNew ? (
                              <Badge tone="brand" size="xs" className="shrink-0">NEW</Badge>
                            ) : null}
                          </span>
                          <span className="block text-xs text-ink-2 mt-1 leading-snug">
                            {item.description}
                          </span>
                        </span>
                      </a>
                    );
                  })}
                </div>
              </div>

              <div className="space-y-2">
                <div className="text-xs font-semibold text-ink-2">路由与服务端</div>
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
                  {SERVER_PLATFORMS.map((item) => {
                    const Icon = SERVER_ICONS[item.id];
                    const isCurrent = currentPlatform === item.id;
                    return (
                      <a
                        key={item.id}
                        href={PROJECT_RELEASES_URL}
                        target="_blank"
                        rel="noopener noreferrer"
                        onClick={onDownloadClick}
                        className={cn(
                          'rounded-card px-2.5 py-2 flex flex-col gap-1 transition-colors no-underline',
                          isCurrent
                            ? 'bg-brand-wash/60 hover:bg-brand-wash ring-1 ring-inset ring-brand-bd'
                            : 'bg-well hover:bg-well-hover',
                        )}
                      >
                        <span className="flex items-center justify-between gap-1">
                          <Icon
                            className={cn('w-4 h-4 shrink-0', isCurrent ? 'text-brand-ink' : 'text-ink-2')}
                            aria-hidden
                          />
                          {isCurrent ? <Badge tone="info" size="xs" className="shrink-0">当前</Badge> : null}
                        </span>
                        <span className="text-xs font-medium text-ink truncate">{item.shortName}</span>
                      </a>
                    );
                  })}
                </div>
              </div>

              <div className="rounded-card bg-brand-wash/50 ring-1 ring-inset ring-brand-bd px-3.5 py-2.5 flex items-center justify-between gap-3">
                <div className="flex items-start gap-2.5 min-w-0">
                  <Cloud className="w-4 h-4 text-brand-ink shrink-0 mt-0.5" aria-hidden="true" />
                  <p className="text-xs text-ink-2 m-0 leading-relaxed">
                    搭配 <strong className="font-semibold text-ink">WebDAV 跨端同步</strong>
                    ，订阅、规则、链式代理与插件可在多台设备间一键同步，自动隔离各端端口与 TUN。
                  </p>
                </div>
                {canOpenWebDAV ? (
                  <button
                    type="button"
                    onClick={() => {
                      onClose();
                      onOpenWebDAV?.();
                    }}
                    className="text-xs font-medium text-brand-ink hover:underline bg-transparent border-0 p-0 shrink-0 whitespace-nowrap cursor-pointer"
                  >
                    去配置 →
                  </button>
                ) : null}
              </div>
            </div>

            <footer className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5 sm:px-6 sm:py-4 border-t border-line shrink-0">
              <span className="text-xs text-quiet">
                {showOnceHint ? '本版本仅提示一次' : '前往 Release 获取各平台最新安装包'}
              </span>
              <div className="flex items-center gap-2 ml-auto">
                <Button size="sm" variant="secondary" onClick={onClose}>
                  我知道了
                </Button>
                <a
                  href={PROJECT_RELEASES_URL}
                  target="_blank"
                  rel="noopener noreferrer"
                  onClick={() => {
                    onDownloadClick?.();
                    onClose();
                  }}
                  className="btn-primary shadow-card h-8 px-3.5 text-xs gap-1.5 rounded-pill inline-flex items-center justify-center font-medium no-underline transition-[color,background-color,box-shadow,opacity,transform] active:scale-[0.98] whitespace-nowrap select-none"
                >
                  <span>前往下载体验</span>
                  <ArrowUpRight className="w-3.5 h-3.5" aria-hidden="true" />
                </a>
              </div>
            </footer>
          </Dialog.Popup>
        </Dialog.Viewport>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
