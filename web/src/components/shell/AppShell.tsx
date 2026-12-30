import {
  Activity, Blocks, FileCode2, FolderSync, LayoutDashboard,
  LogOut, Network, PanelLeftClose, PanelLeftOpen, Search, Settings,
} from 'lucide-react';
import { Suspense, lazy, type ReactNode, useCallback, useEffect, useState } from 'react';
import { AppUpdatePill } from '@/components/shell/AppUpdatePill';
import { BackendSwitcher } from '@/components/shell/BackendSwitcher';
import { CommunityLinks } from '@/components/shell/CommunityLinks';
import { MihomoCoreControl } from '@/components/shell/MihomoCoreControl';
import { ModePillSwitch } from '@/components/shell/ModePillSwitch';
import { ProxyPowerButton } from '@/components/shell/ProxyPowerButton';
import { ThemeToggle } from '@/components/shell/ThemeToggle';
import { TunPillToggle } from '@/components/shell/TunPillToggle';
import { Badge } from '@/components/ui/Badge';
import { BrandLogo } from '@/components/ui/BrandLogo';
import { Button } from '@/components/ui/Button';
import { Tooltip } from '@/components/ui/Tooltip';
import { useAppSession } from '@/context/AppSessionContext';
import type { NavSection } from '@/types/glash';

const LazyCommandPalette = lazy(() =>
  import('@/components/shell/CommandPalette').then((m) => ({ default: m.CommandPalette })),
);

const RAIL_STORAGE_KEY = 'glash-rail-expanded';

const readRailExpanded = (): boolean => {
  try { return localStorage.getItem(RAIL_STORAGE_KEY) === '1'; } catch { return false; }
};

const NAV_ITEMS: { id: NavSection; label: string; shortLabel: string; icon: typeof LayoutDashboard }[] = [
  { id: 'overview', label: '概览', shortLabel: '概览', icon: LayoutDashboard },
  { id: 'proxies', label: '代理', shortLabel: '代理', icon: Network },
  { id: 'profiles', label: '订阅', shortLabel: '订阅', icon: FolderSync },
  { id: 'rules', label: '规则', shortLabel: '规则', icon: FileCode2 },
  { id: 'plugins', label: '插件', shortLabel: '插件', icon: Blocks },
  { id: 'activity', label: '连接与日志', shortLabel: '连接', icon: Activity },
  { id: 'settings', label: '设置', shortLabel: '设置', icon: Settings },
];

interface AppShellProps {
  active: NavSection;
  onSelect: (section: NavSection) => void;
  onOpenTunSettings?: () => void;
  onOpenMaintenance?: () => void;
  children: ReactNode;
}

export function AppShell({
  active,
  onSelect,
  onOpenTunSettings,
  onOpenMaintenance,
  children,
}: AppShellProps) {
  const { overview, activeBackendId, mihomoConfig, auth, logout } = useAppSession();
  const [railExpanded, setRailExpanded] = useState<boolean>(readRailExpanded);
  const [cmdOpen, setCmdOpen] = useState(false);
  const [cmdMounted, setCmdMounted] = useState(false);
  const currentMeta = NAV_ITEMS.find((n) => n.id === active) ?? NAV_ITEMS[0];
  const openCmd = useCallback(() => { setCmdMounted(true); setCmdOpen(true); }, []);

  const showProxyControl = Boolean(overview && activeBackendId === 'local');
  const showTunControl = Boolean(mihomoConfig) || Boolean(activeBackendId === 'local' && !overview?.readOnly);

  const toggleRail = useCallback(() => {
    setRailExpanded((prev) => {
      const next = !prev;
      try { localStorage.setItem(RAIL_STORAGE_KEY, next ? '1' : '0'); } catch { /* ignore */ }
      return next;
    });
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return;
      const key = e.key.toLowerCase();
      if (key === 'k') { e.preventDefault(); setCmdMounted(true); setCmdOpen((v) => !v); return; }
      if (key !== 'b') return;
      const target = e.target as HTMLElement | null;
      if (target && (['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName) || target.isContentEditable)) return;
      e.preventDefault();
      toggleRail();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [toggleRail]);

  return (
    <>
      <div className={`admin-shell ${railExpanded ? 'is-rail-expanded' : ''}`}>
        <aside className="icon-rail" aria-label="主导航">
          <div className="flex flex-col gap-3 w-full">
            <Tooltip content="glash 控制中心" side="right" disabled={railExpanded}>
              <button type="button" onClick={() => onSelect('overview')} aria-label="返回概览" className="rail-brand">
                <BrandLogo size={30} className="rail-brand-badge shrink-0" decorative />
                <span className="rail-brand-meta min-w-0 flex flex-col" aria-hidden={!railExpanded}>
                  <span className="text-sm font-semibold tracking-tight text-ink leading-tight truncate">glash</span>
                  <span className="text-2xs text-quiet mono leading-tight mt-0.5 truncate">
                    {overview?.version ? `v${overview.version}` : 'Console'}
                  </span>
                </span>
              </button>
            </Tooltip>

            <nav className="rail-group">
              {NAV_ITEMS.map((item) => {
                const Icon = item.icon;
                return (
                  <Tooltip key={item.id} content={item.label} side="right" disabled={railExpanded}>
                    <button
                      type="button"
                      aria-label={item.label}
                      aria-current={active === item.id ? 'page' : undefined}
                      onClick={() => onSelect(item.id)}
                      className={`rail-btn ${active === item.id ? 'is-active' : ''}`}
                    >
                      <Icon className="w-[17px] h-[17px] shrink-0" />
                      <span className="rail-label" aria-hidden={!railExpanded}>
                        {item.label}
                      </span>
                    </button>
                  </Tooltip>
                );
              })}
            </nav>
          </div>

          <div className="rail-bottom-stack">
            <div className="rail-group" aria-label="内核与控制">
              {overview ? (
                <MihomoCoreControl
                  variant="rail"
                  railExpanded={railExpanded}
                  onOpenMaintenance={onOpenMaintenance}
                />
              ) : null}
              <Tooltip content={railExpanded ? '收起侧边栏 (⌘B)' : '展开侧边栏 (⌘B)'} side="right" disabled={railExpanded}>
                <button
                  type="button"
                  onClick={toggleRail}
                  aria-label={railExpanded ? '收起侧边栏' : '展开侧边栏'}
                  aria-expanded={railExpanded}
                  className="rail-btn"
                >
                  {railExpanded ? <PanelLeftClose className="w-[17px] h-[17px] shrink-0" /> : <PanelLeftOpen className="w-[17px] h-[17px] shrink-0" />}
                  <span className="rail-label" aria-hidden={!railExpanded}>收起侧边栏</span>
                </button>
              </Tooltip>
              {auth?.authEnabled ? (
                <Tooltip content="退出登录" side="right" disabled={railExpanded}>
                  <button type="button" onClick={() => void logout()} aria-label="退出登录" className="rail-btn">
                    <LogOut className="w-[17px] h-[17px] shrink-0" />
                    <span className="rail-label" aria-hidden={!railExpanded}>退出登录</span>
                  </button>
                </Tooltip>
              ) : null}
            </div>
            <CommunityLinks variant="rail" railExpanded={railExpanded} />
          </div>
        </aside>

        <div className="workspace-frame">
          <header className="workspace-topbar">
            <div className="workspace-topbar-inner flex items-center justify-between gap-2 sm:gap-3">
            <div className="flex items-center gap-2 sm:gap-2.5 min-w-0">
              <BrandLogo size={22} className="lg:hidden shrink-0" decorative />
              <span className="text-md font-semibold tracking-[-0.015em] text-ink truncate">
                {currentMeta.label}
              </span>
              {overview?.readOnly ? <Badge tone="warn" size="xs">只读</Badge> : null}
              <div className="hidden lg:flex items-center gap-2 ml-1">
                <ModePillSwitch />
                <BackendSwitcher />
                <AppUpdatePill onOpenMaintenance={onOpenMaintenance} />
              </div>
              <div className="lg:hidden flex items-center gap-1.5 min-w-0">
                <AppUpdatePill onOpenMaintenance={onOpenMaintenance} />
                <MihomoCoreControl variant="topbar" onOpenMaintenance={onOpenMaintenance} />
              </div>
            </div>

            <div className="hidden lg:flex items-center gap-2 shrink-0">
              <Tooltip content="命令面板 (⌘K)" side="bottom">
                <button
                  type="button"
                  onClick={openCmd}
                  aria-label="打开命令面板"
                  className="inline-flex items-center gap-1.5 h-8 px-2.5 rounded-pill bg-card shadow-card text-quiet hover:text-ink hover:bg-well transition-colors cursor-pointer"
                >
                  <Search className="w-3.5 h-3.5 shrink-0" />
                  <span className="text-2xs mono font-medium leading-none">⌘K</span>
                </button>
              </Tooltip>
              <ProxyPowerButton compact />
              <TunPillToggle onOpenSettings={onOpenTunSettings} />
              <ThemeToggle variant="topbar" />
            </div>

            <div className="lg:hidden flex items-center gap-1 shrink-0">
              <CommunityLinks variant="topbar" className="hidden sm:inline-flex" />
              <Button size="icon-sm" variant="ghost" aria-label="打开命令面板" onClick={openCmd}>
                <Search className="w-4 h-4" />
              </Button>
              <ThemeToggle variant="topbar" />
              {auth?.authEnabled ? (
                <Button size="icon-sm" variant="ghost" aria-label="退出登录" onClick={() => void logout()}>
                  <LogOut className="w-4 h-4" />
                </Button>
              ) : null}
            </div>
            </div>
          </header>

          {overview && (showProxyControl || showTunControl || mihomoConfig || overview.remoteBackends.length > 1) ? (
            <div aria-label="快捷运行控制" className="mobile-quickbar lg:hidden px-3 py-2 flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-1.5 flex-wrap">
                <ProxyPowerButton compact />
                <TunPillToggle onOpenSettings={onOpenTunSettings} />
                <BackendSwitcher />
              </div>
              <ModePillSwitch />
            </div>
          ) : null}

          <main className="workspace-content min-w-0 space-y-4">{children}</main>
        </div>

        <nav className="mobile-tabbar" aria-label="移动端导航">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => onSelect(item.id)}
                aria-label={item.label}
                aria-current={active === item.id ? 'page' : undefined}
                className={`mobile-tab-btn ${active === item.id ? 'is-active' : ''}`}
              >
                <Icon className="w-[18px] h-[18px] shrink-0" />
                <span className="text-2xs font-medium leading-none">{item.shortLabel}</span>
              </button>
            );
          })}
        </nav>
      </div>

      {cmdMounted ? (
        <Suspense fallback={null}>
          <LazyCommandPalette open={cmdOpen} onOpenChange={setCmdOpen} activeSection={active} onNavigate={onSelect} onOpenTunSettings={onOpenTunSettings} onOpenMaintenance={onOpenMaintenance} onToggleRail={toggleRail} />
        </Suspense>
      ) : null}
    </>
  );
}
