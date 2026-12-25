import {
  Activity,
  FileCode2,
  FolderSync,
  LayoutDashboard,
  LogOut,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  Settings,
} from 'lucide-react';
import { type ReactNode, useCallback, useEffect, useState } from 'react';
import { BackendSwitcher } from '@/components/shell/BackendSwitcher';
import { MihomoCoreControl } from '@/components/shell/MihomoCoreControl';
import { ModePillSwitch } from '@/components/shell/ModePillSwitch';
import { ProxyPowerButton } from '@/components/shell/ProxyPowerButton';
import { ThemeToggle } from '@/components/shell/ThemeToggle';
import { TunPillToggle } from '@/components/shell/TunPillToggle';
import { Badge } from '@/components/ui/Badge';
import { BrandLogo } from '@/components/ui/BrandLogo';
import { useAppSession } from '@/context/AppSessionContext';
import type { NavSection } from '@/types/glash';

const RAIL_STORAGE_KEY = 'glash-rail-expanded';

function readRailExpanded(): boolean {
  try {
    return localStorage.getItem(RAIL_STORAGE_KEY) === '1';
  } catch {
    return false;
  }
}

const NAV_ITEMS: { id: NavSection; label: string; shortLabel: string; icon: typeof LayoutDashboard }[] = [
  { id: 'overview', label: '概览', shortLabel: '概览', icon: LayoutDashboard },
  { id: 'proxies', label: '代理', shortLabel: '代理', icon: Network },
  { id: 'profiles', label: '订阅', shortLabel: '订阅', icon: FolderSync },
  { id: 'rules', label: '规则', shortLabel: '规则', icon: FileCode2 },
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
  const currentMeta = NAV_ITEMS.find((n) => n.id === active) ?? NAV_ITEMS[0];

  const showProxyControl = Boolean(overview && activeBackendId === 'local');
  const showTunControl = Boolean(mihomoConfig) || Boolean(activeBackendId === 'local' && !overview?.readOnly);

  const toggleRail = useCallback(() => {
    setRailExpanded((prev) => {
      const next = !prev;
      try {
        localStorage.setItem(RAIL_STORAGE_KEY, next ? '1' : '0');
      } catch {
        // ignore storage errors
      }
      return next;
    });
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return;
      if (e.key.toLowerCase() !== 'b') return;
      const target = e.target as HTMLElement | null;
      if (target && (['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName) || target.isContentEditable)) {
        return;
      }
      e.preventDefault();
      toggleRail();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [toggleRail]);

  return (
    <div className={`admin-shell ${railExpanded ? 'is-rail-expanded' : ''}`}>
      <aside className="icon-rail" aria-label="主导航">
        <div className="flex flex-col gap-2.5 w-full">
          <button
            type="button"
            onClick={() => onSelect('overview')}
            title={railExpanded ? undefined : 'glash'}
            aria-label="返回概览"
            className="rail-brand"
          >
            <BrandLogo size={40} className="rail-brand-badge shrink-0" decorative />
            <span className="rail-brand-meta min-w-0 flex flex-col" aria-hidden={!railExpanded}>
              <span className="text-base font-semibold tracking-tight text-ink leading-tight truncate">
                glash
              </span>
              <span className="text-2xs text-quiet mono leading-tight mt-0.5 truncate">
                {overview?.version ? `v${overview.version}` : '控制中心'}
              </span>
            </span>
          </button>

          <nav className="rail-pill">
            {NAV_ITEMS.map((item) => {
              const Icon = item.icon;
              return (
                <button
                  key={item.id}
                  type="button"
                  title={railExpanded ? undefined : item.label}
                  aria-label={item.label}
                  aria-current={active === item.id ? 'page' : undefined}
                  onClick={() => onSelect(item.id)}
                  className={`rail-btn ${active === item.id ? 'is-active' : ''}`}
                >
                  <Icon className="w-[18px] h-[18px] shrink-0" />
                  <span className="rail-label" aria-hidden={!railExpanded}>
                    {item.label}
                  </span>
                </button>
              );
            })}
          </nav>
        </div>

        <div className="rail-bottom-stack">
          {overview ? (
            <div className="rail-pill" aria-label="运行控制与内核">
              <ProxyPowerButton variant="rail" railExpanded={railExpanded} />
              <TunPillToggle
                variant="rail"
                railExpanded={railExpanded}
                onOpenSettings={onOpenTunSettings}
              />
              {showProxyControl || showTunControl ? <div className="rail-divider" aria-hidden="true" /> : null}
              <MihomoCoreControl variant="rail" railExpanded={railExpanded} onOpenMaintenance={onOpenMaintenance} />
            </div>
          ) : null}

          <div className="rail-pill">
            <button
              type="button"
              onClick={toggleRail}
              title={railExpanded ? '收起侧边栏' : '展开侧边栏'}
              aria-label={railExpanded ? '收起侧边栏' : '展开侧边栏'}
              aria-expanded={railExpanded}
              className="rail-btn"
            >
              {railExpanded ? <PanelLeftClose className="w-[18px] h-[18px] shrink-0" /> : <PanelLeftOpen className="w-[18px] h-[18px] shrink-0" />}
              <span className="rail-label" aria-hidden={!railExpanded}>收起侧边栏</span>
            </button>
            <ThemeToggle showLabel hideTitle={railExpanded} />
            {auth?.authEnabled ? (
              <button
                type="button"
                onClick={() => void logout()}
                title={railExpanded ? undefined : '退出登录'}
                aria-label="退出登录"
                className="rail-btn"
              >
                <LogOut className="w-[18px] h-[18px] shrink-0" />
                <span className="rail-label" aria-hidden={!railExpanded}>
                  退出登录
                </span>
              </button>
            ) : null}
          </div>
        </div>
      </aside>

      <div className="min-w-0 max-w-[1320px] w-full mx-auto space-y-4">
        <header className="workspace-topbar px-4 py-2.5 flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5 min-w-0">
            <BrandLogo size={22} className="lg:hidden shrink-0" decorative />
            <span className="font-semibold text-base tracking-tight text-ink">glash</span>
            <span className="text-faint">/</span>
            <span className="text-sm font-medium text-ink truncate">{currentMeta.label}</span>
            {overview?.readOnly ? <Badge tone="warn">只读挂载</Badge> : null}
            <div className="lg:hidden flex items-center">
              <MihomoCoreControl variant="topbar" onOpenMaintenance={onOpenMaintenance} />
            </div>
          </div>

          <div className="flex items-center gap-2.5 flex-wrap">
            <BackendSwitcher />
            <div className="lg:hidden flex items-center gap-2 flex-wrap">
              <ProxyPowerButton compact />
              <TunPillToggle onOpenSettings={onOpenTunSettings} />
            </div>
            <ModePillSwitch />
            <div className="lg:hidden flex items-center gap-0.5">
              <ThemeToggle />
              {auth?.authEnabled ? (
                <button
                  type="button"
                  onClick={() => void logout()}
                  title="退出登录"
                  aria-label="退出登录"
                  className="rail-btn"
                >
                  <LogOut className="w-[18px] h-[18px] shrink-0" />
                </button>
              ) : null}
            </div>
          </div>
        </header>

        <main className="min-w-0 space-y-4">{children}</main>
      </div>

      <nav className="mobile-tabbar" aria-label="移动端导航">
        {NAV_ITEMS.map((item) => {
          const Icon = item.icon;
          const isActive = active === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => onSelect(item.id)}
              aria-label={item.label}
              aria-current={isActive ? 'page' : undefined}
              className={`flex flex-col items-center justify-center gap-0.5 py-1.5 rounded-card border-0 bg-transparent cursor-pointer ${
                isActive ? 'text-brand-ink' : 'text-ink-2'
              }`}
            >
              <Icon className="w-[18px] h-[18px]" />
              <span className="text-2xs font-medium">{item.shortLabel}</span>
            </button>
          );
        })}
      </nav>
    </div>
  );
}
