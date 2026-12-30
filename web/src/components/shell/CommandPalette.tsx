import { Dialog } from '@base-ui/react/dialog';
import { Command } from 'cmdk';
import {
  Activity, ArrowUpRight, Blocks, Cloud, FileCode2, FolderSync, Globe, Home, LayoutDashboard, Moon,
  Network, PanelLeft, RefreshCw, Search, Server, Settings, Shield, Sun, Wrench,
} from 'lucide-react';
import { mihomoApi } from '@/api/mihomo';
import { Badge } from '@/components/ui/Badge';
import { GitHubIcon, TelegramIcon } from '@/components/ui/BrandIcons';
import { useAppSession } from '@/context/AppSessionContext';
import { useTheme } from '@/context/ThemeContext';
import { useToast } from '@/context/ToastContext';
import { PROJECT_LINKS } from '@/lib/projectLinks';
import type { NavSection } from '@/types/glash';

export interface CommandPaletteProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  activeSection: NavSection;
  onNavigate: (section: NavSection) => void;
  onOpenTunSettings?: () => void;
  onOpenHomeGateway?: () => void;
  onOpenWebDAV?: () => void;
  onOpenMaintenance?: () => void;
  onToggleRail?: () => void;
}

const NAV_COMMANDS: { id: NavSection; label: string; keywords: string; icon: typeof LayoutDashboard }[] = [
  { id: 'overview', label: '概览', keywords: 'overview dashboard home 仪表盘 首页 运行概览', icon: LayoutDashboard },
  { id: 'proxies', label: '代理', keywords: 'proxies nodes groups 节点 策略组 测速 代理', icon: Network },
  { id: 'profiles', label: '订阅', keywords: 'profiles subscriptions 订阅 机场 快照 配置', icon: FolderSync },
  { id: 'rules', label: '规则', keywords: 'rules dns yaml 规则 分流 排障 覆写', icon: FileCode2 },
  { id: 'plugins', label: '插件', keywords: 'plugins market store 插件 商店 扩展', icon: Blocks },
  { id: 'activity', label: '连接与日志', keywords: 'activity connections logs devices 连接 日志 设备', icon: Activity },
  { id: 'settings', label: '设置', keywords: 'settings config tun dns 设置 系统', icon: Settings },
];

const MODE_ITEMS = [
  { value: 'rule', label: '规则模式 (Rule)', keywords: 'rule 规则 分流' },
  { value: 'global', label: '全局模式 (Global)', keywords: 'global 全局 代理' },
  { value: 'direct', label: '直连模式 (Direct)', keywords: 'direct 直连' },
] as const;

export function CommandPalette({
  open,
  onOpenChange,
  activeSection,
  onNavigate,
  onOpenTunSettings,
  onOpenHomeGateway,
  onOpenWebDAV,
  onOpenMaintenance,
  onToggleRail,
}: CommandPaletteProps) {
  const { overview, activeBackendId, setActiveBackendId, mihomoConfig, patchMihomoConfigLocal, refreshMihomoConfig, refreshAll } = useAppSession();
  const { theme, toggleTheme } = useTheme();
  const { push } = useToast();

  const run = (fn: () => void | Promise<void>) => {
    onOpenChange(false);
    void fn();
  };

  const switchMode = async (mode: string, label: string) => {
    if (!mihomoConfig) return;
    const prev = mihomoConfig.mode;
    patchMihomoConfigLocal({ mode });
    try {
      await mihomoApi.patchConfigs(activeBackendId, { mode });
      await refreshMihomoConfig();
      push('ok', `已切换为${label}`);
    } catch (err) {
      patchMihomoConfigLocal({ mode: prev });
      push('err', err instanceof Error ? err.message : '模式切换失败');
    }
  };

  const currentMode = (mihomoConfig?.mode || '').toLowerCase();
  const backends = overview?.remoteBackends ?? [];

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Backdrop className="ui-backdrop z-[80]" />
        <Dialog.Viewport className="fixed inset-0 z-[80] flex items-start justify-center pt-[12dvh] px-4">
          <Dialog.Popup className="ui-dialog-popup w-full max-w-[540px] overflow-hidden outline-none">
            <Dialog.Title className="sr-only">命令面板</Dialog.Title>
            <Command label="全局命令面板">
              <div className="px-3 pt-3 pb-1.5">
                <div className="flex items-center gap-2.5 px-3 h-10 rounded-card bg-well">
                  <Search className="w-4 h-4 text-quiet shrink-0" aria-hidden="true" />
                  <Command.Input
                    autoFocus
                    placeholder="搜索页面或命令..."
                    className="flex-1 bg-transparent border-0 text-sm text-ink placeholder:text-quiet outline-none"
                  />
                  <span className="text-2xs mono font-medium text-quiet px-1.5 py-0.5 rounded-xs bg-card shadow-card">
                    ESC
                  </span>
                </div>
              </div>

              <Command.List className="cmdk-list">
                <Command.Empty className="py-10 text-center text-xs text-quiet">
                  无匹配命令
                </Command.Empty>

                <Command.Group heading="导航" className="cmdk-group">
                  {NAV_COMMANDS.map((item) => {
                    const Icon = item.icon;
                    return (
                      <Command.Item
                        key={item.id}
                        value={`${item.label} ${item.keywords}`}
                        onSelect={() => run(() => onNavigate(item.id))}
                        className="cmdk-item"
                      >
                        <span className="inline-flex items-center gap-2.5 min-w-0">
                          <Icon className="w-4 h-4 text-ink-2 shrink-0" />
                          <span className="truncate">{item.label}</span>
                        </span>
                        {activeSection === item.id ? <Badge tone="brand" size="xs">当前</Badge> : null}
                      </Command.Item>
                    );
                  })}
                  {onOpenTunSettings ? (
                    <Command.Item value="TUN 透明代理 旁路由 tun" onSelect={() => run(onOpenTunSettings)} className="cmdk-item">
                      <span className="inline-flex items-center gap-2.5">
                        <Shield className="w-4 h-4 text-ink-2 shrink-0" />
                        <span>TUN 设置</span>
                      </span>
                      <span className="text-2xs text-quiet">设置</span>
                    </Command.Item>
                  ) : null}
                  {onOpenHomeGateway ? (
                    <Command.Item value="回家网关 ponte tailscale relay 中继 内网穿透 snell" onSelect={() => run(onOpenHomeGateway)} className="cmdk-item">
                      <span className="inline-flex items-center gap-2.5">
                        <Home className="w-4 h-4 text-ink-2 shrink-0" />
                        <span>回家网关 (Ponte / 中继 / Tailscale)</span>
                      </span>
                      <span className="text-2xs text-quiet">设置</span>
                    </Command.Item>
                  ) : null}
                  {onOpenWebDAV ? (
                    <Command.Item value="云端同步 webdav 备份 坚果云 nextcloud backup sync" onSelect={() => run(onOpenWebDAV)} className="cmdk-item">
                      <span className="inline-flex items-center gap-2.5"><Cloud className="w-4 h-4 text-ink-2 shrink-0" /><span>WebDAV 云端同步与备份</span></span>
                      <span className="text-2xs text-quiet">设置</span>
                    </Command.Item>
                  ) : null}
                  {onOpenMaintenance ? (
                    <Command.Item value="系统维护 内核更新 maintenance core" onSelect={() => run(onOpenMaintenance)} className="cmdk-item">
                      <span className="inline-flex items-center gap-2.5">
                        <Wrench className="w-4 h-4 text-ink-2 shrink-0" />
                        <span>系统维护</span>
                      </span>
                      <span className="text-2xs text-quiet">设置</span>
                    </Command.Item>
                  ) : null}
                </Command.Group>

                {mihomoConfig ? (
                  <Command.Group heading="模式" className="cmdk-group mt-1">
                    {MODE_ITEMS.map((m) => (
                      <Command.Item
                        key={m.value}
                        value={`${m.label} ${m.keywords}`}
                        onSelect={() => run(() => switchMode(m.value, m.label))}
                        className="cmdk-item"
                      >
                        <span className="inline-flex items-center gap-2.5">
                          <Globe className="w-4 h-4 text-ink-2 shrink-0" />
                          <span>{m.label}</span>
                        </span>
                        {currentMode === m.value ? <Badge tone="ok" size="xs" dot>生效中</Badge> : null}
                      </Command.Item>
                    ))}
                  </Command.Group>
                ) : null}

                {backends.length > 1 ? (
                  <Command.Group heading="后端" className="cmdk-group mt-1">
                    {backends.map((b) => (
                      <Command.Item
                        key={b.id}
                        value={`后端 backend ${b.name} ${b.id}`}
                        onSelect={() => run(() => { setActiveBackendId(b.id); push('info', `已切换到后端：${b.name}`); })}
                        className="cmdk-item"
                      >
                        <span className="inline-flex items-center gap-2.5">
                          <Server className="w-4 h-4 text-ink-2 shrink-0" />
                          <span>{b.name}</span>
                        </span>
                        {activeBackendId === b.id ? <Badge tone="brand" size="xs">当前</Badge> : null}
                      </Command.Item>
                    ))}
                  </Command.Group>
                ) : null}

                <Command.Group heading="操作" className="cmdk-group mt-1">
                  <Command.Item value="切换主题 浅色 深色 theme dark light" onSelect={() => run(toggleTheme)} className="cmdk-item">
                    <span className="inline-flex items-center gap-2.5">
                      {theme === 'dark' ? <Sun className="w-4 h-4 text-ink-2 shrink-0" /> : <Moon className="w-4 h-4 text-ink-2 shrink-0" />}
                      <span>切换至{theme === 'dark' ? '浅色模式' : '深色模式'}</span>
                    </span>
                  </Command.Item>
                  {onToggleRail ? (
                    <Command.Item value="展开 收起 侧边栏 sidebar rail" onSelect={() => run(onToggleRail)} className="cmdk-item">
                      <span className="inline-flex items-center gap-2.5">
                        <PanelLeft className="w-4 h-4 text-ink-2 shrink-0" />
                        <span>切换侧边栏</span>
                      </span>
                      <span className="text-2xs mono font-medium text-quiet px-1.5 py-0.5 rounded-xs bg-well">
                        ⌘B
                      </span>
                    </Command.Item>
                  ) : null}
                  <Command.Item
                    value="刷新全局运行状态 refresh reload sync"
                    onSelect={() => run(async () => { await refreshAll(); push('ok', '已刷新状态'); })}
                    className="cmdk-item"
                  >
                    <span className="inline-flex items-center gap-2.5">
                      <RefreshCw className="w-4 h-4 text-ink-2 shrink-0" />
                      <span>刷新状态</span>
                    </span>
                  </Command.Item>
                </Command.Group>

                <Command.Group heading="项目与社区" className="cmdk-group mt-1">
                  {PROJECT_LINKS.map((item) => {
                    const Icon = item.id === 'github' ? GitHubIcon : TelegramIcon;
                    return (
                      <Command.Item
                        key={item.id}
                        value={`${item.label} ${item.subtitle} ${item.keywords}`}
                        onSelect={() => run(() => { window.open(item.href, '_blank', 'noopener,noreferrer'); })}
                        className="cmdk-item"
                      >
                        <span className="inline-flex items-center gap-2.5 min-w-0">
                          <Icon className="w-4 h-4 text-ink-2 shrink-0" />
                          <span className="truncate">{item.label}</span>
                        </span>
                        <span className="inline-flex items-center gap-1 text-2xs mono text-quiet shrink-0">
                          <span>{item.id === 'telegram' ? item.authLabel : item.subtitle}</span>
                          <ArrowUpRight className="w-3 h-3" aria-hidden="true" />
                        </span>
                      </Command.Item>
                    );
                  })}
                </Command.Group>
              </Command.List>
            </Command>
          </Dialog.Popup>
        </Dialog.Viewport>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
