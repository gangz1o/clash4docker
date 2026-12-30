import { AlertTriangle, RefreshCw } from 'lucide-react';
import { Suspense, lazy, useCallback, useEffect, useRef, useState } from 'react';
import { AppShell } from '@/components/shell/AppShell';
import { ReleaseNoticeHost } from '@/components/shell/ReleaseNoticeHost';
import { BrandLogo } from '@/components/ui/BrandLogo';
import { Button } from '@/components/ui/Button';
import { Card } from '@/components/ui/Card';
import { ConfirmDialog } from '@/components/ui/ConfirmDialog';
import { Skeleton } from '@/components/ui/Skeleton';
import { ToastViewport } from '@/components/ui/ToastViewport';
import { TooltipProvider } from '@/components/ui/Tooltip';
import { AppSessionProvider, useAppSession } from '@/context/AppSessionContext';
import { AppUpdateProvider } from '@/context/AppUpdateContext';
import { ConfirmProvider } from '@/context/ConfirmContext';
import { CoreUpdateProvider } from '@/context/CoreUpdateContext';
import { OverviewCacheProvider } from '@/context/OverviewCacheContext';
import { ProxyIconsProvider } from '@/context/ProxyIconsContext';
import { ThemeProvider } from '@/context/ThemeContext';
import { ToastProvider } from '@/context/ToastContext';
import type { SettingsTab } from '@/features/settings/SettingsPage';
import { parseHashRoute, writeHashRoute } from '@/lib/hashRoute';
import type { NavSection } from '@/types/glash';

const LoginScreen = lazy(() => import('@/features/auth/LoginScreen').then((m) => ({ default: m.LoginScreen })));
const SetupWizard = lazy(() => import('@/features/auth/SetupWizard').then((m) => ({ default: m.SetupWizard })));
const OverviewPage = lazy(() => import('@/features/overview/OverviewPage').then((m) => ({ default: m.OverviewPage })));
const ProxiesPage = lazy(() => import('@/features/proxies/ProxiesPage').then((m) => ({ default: m.ProxiesPage })));
const ProfilesPage = lazy(() => import('@/features/profiles/ProfilesPage').then((m) => ({ default: m.ProfilesPage })));
const RulesPage = lazy(() => import('@/features/rules/RulesPage').then((m) => ({ default: m.RulesPage })));
const PluginsPage = lazy(() => import('@/features/plugins/PluginsPage').then((m) => ({ default: m.PluginsPage })));
const ActivityPage = lazy(() => import('@/features/activity/ActivityPage').then((m) => ({ default: m.ActivityPage })));
const SettingsPage = lazy(() => import('@/features/settings/SettingsPage').then((m) => ({ default: m.SettingsPage })));

function ConsoleRouter() {
  const { loading, initError, auth, refreshAll } = useAppSession();
  const initial = parseHashRoute();
  const [section, setSection] = useState<NavSection>(initial.section);
  const [settingsTab, setSettingsTab] = useState<SettingsTab>(initial.settingsTab);
  const [reconnecting, setReconnecting] = useState(false);
  const [pendingNav, setPendingNav] = useState<{
    section: NavSection;
    settingsTab?: SettingsTab;
  } | null>(null);
  const settingsDirtyRef = useRef(false);

  const commitNavigation = useCallback(
    (nextSection: NavSection, nextTab?: SettingsTab) => {
      settingsDirtyRef.current = false;
      const tabToUse = nextTab ?? settingsTab;
      if (nextTab) setSettingsTab(nextTab);
      setSection(nextSection);
      writeHashRoute(nextSection, tabToUse);
    },
    [settingsTab],
  );

  const navigateSection = useCallback(
    (next: NavSection) => {
      if (next === section) return;
      if (section === 'settings' && settingsDirtyRef.current) {
        setPendingNav({ section: next });
        return;
      }
      commitNavigation(next);
    },
    [section, commitNavigation],
  );

  const navigateSettingsTab = useCallback(
    (tab: SettingsTab) => {
      commitNavigation('settings', tab);
    },
    [commitNavigation],
  );

  const openTunSettings = useCallback(() => navigateSettingsTab('tun'), [navigateSettingsTab]);
  const openHomeGateway = useCallback(() => navigateSettingsTab('home'), [navigateSettingsTab]);
  const openWebDAV = useCallback(() => navigateSettingsTab('webdav'), [navigateSettingsTab]);
  const openMaintenance = useCallback(() => navigateSettingsTab('maintenance'), [navigateSettingsTab]);
  const handleSettingsDirtyChange = useCallback((dirty: boolean) => {
    settingsDirtyRef.current = dirty;
  }, []);

  useEffect(() => {
    const onHashChange = () => {
      const parsed = parseHashRoute();
      if (section === 'settings' && parsed.section !== 'settings' && settingsDirtyRef.current) {
        writeHashRoute('settings', settingsTab);
        setPendingNav({ section: parsed.section, settingsTab: parsed.settingsTab });
        return;
      }
      setSection(parsed.section);
      if (parsed.section === 'settings') setSettingsTab(parsed.settingsTab);
    };
    window.addEventListener('hashchange', onHashChange);
    window.addEventListener('popstate', onHashChange);
    return () => {
      window.removeEventListener('hashchange', onHashChange);
      window.removeEventListener('popstate', onHashChange);
    };
  }, [section, settingsTab]);

  if (loading) {
    return (
      <div className="min-h-dvh flex flex-col items-center justify-center gap-3 bg-shell text-sm text-quiet">
        <BrandLogo size={44} decorative />
        <span>正在连接 glash 控制面...</span>
      </div>
    );
  }

  if (!auth) {
    const handleReconnect = async () => {
      setReconnecting(true);
      try {
        await refreshAll();
      } finally {
        setReconnecting(false);
      }
    };
    return (
      <div className="min-h-dvh flex items-center justify-center p-4 bg-shell">
        <Card className="w-full max-w-md p-6 space-y-4">
          <div className="flex items-center gap-3">
            <span className="w-10 h-10 rounded-card bg-st-err-bg text-st-err-tx grid place-items-center shrink-0">
              <AlertTriangle className="w-5 h-5" />
            </span>
            <div className="min-w-0">
              <h1 className="text-md font-semibold text-ink m-0">无法连接到 glash 控制面</h1>
              <p className="text-xs text-quiet mt-0.5 mb-0">
                服务可能正在重启或网络暂不可达
              </p>
            </div>
          </div>
          {initError ? (
            <div className="text-xs mono px-3.5 py-2.5 rounded-card bg-well text-st-err-tx break-words">
              {initError}
            </div>
          ) : null}
          <Button
            variant="primary"
            disabled={reconnecting}
            onClick={() => void handleReconnect()}
            className="w-full"
          >
            <RefreshCw className={`w-3.5 h-3.5 ${reconnecting ? 'animate-spin' : ''}`} />
            {reconnecting ? '正在重新连接...' : '重新连接'}
          </Button>
        </Card>
      </div>
    );
  }

  const authFallback = (
    <div className="min-h-dvh flex items-center justify-center bg-shell">
      <BrandLogo size={44} decorative />
    </div>
  );
  if (!auth.authenticated) return <Suspense fallback={authFallback}><LoginScreen /></Suspense>;
  if (!auth.initialized && auth.mode === 'setup') return <Suspense fallback={authFallback}><SetupWizard /></Suspense>;

  const fallback = (
    <Card className="space-y-3">
      <Skeleton className="h-5 w-40" />
      <Skeleton className="h-28 w-full" />
    </Card>
  );

  return (
    <>
      <AppShell
        active={section}
        onSelect={navigateSection}
        onOpenTunSettings={openTunSettings}
        onOpenHomeGateway={openHomeGateway}
        onOpenWebDAV={openWebDAV}
        onOpenMaintenance={openMaintenance}
      >
        <Suspense fallback={fallback}>
          {section === 'overview' ? (
            <OverviewPage
              onNavigate={navigateSection}
              onOpenTunSettings={openTunSettings}
            />
          ) : null}
          {section === 'proxies' ? <ProxiesPage /> : null}
          {section === 'profiles' ? <ProfilesPage /> : null}
          {section === 'rules' ? <RulesPage /> : null}
          {section === 'plugins' ? <PluginsPage /> : null}
          {section === 'activity' ? <ActivityPage /> : null}
          {section === 'settings' ? (
            <SettingsPage
              activeTab={settingsTab}
              onTabChange={navigateSettingsTab}
              onDirtyChange={handleSettingsDirtyChange}
            />
          ) : null}
        </Suspense>
      </AppShell>

      <ReleaseNoticeHost onOpenWebDAV={openWebDAV} />

      <ConfirmDialog
        open={pendingNav !== null}
        title="离开当前设置页？"
        description="未保存的设置更改将会丢失，确定离开吗？"
        confirmText="放弃并离开"
        cancelText="留在当前页"
        tone="warn"
        onCancel={() => setPendingNav(null)}
        onConfirm={() => {
          const target = pendingNav;
          setPendingNav(null);
          if (target) commitNavigation(target.section, target.settingsTab);
        }}
      />
    </>
  );
}

export function App() {
  return (
    <ThemeProvider>
      <TooltipProvider>
        <ToastProvider>
          <ConfirmProvider>
            <AppSessionProvider>
              <OverviewCacheProvider>
                <AppUpdateProvider>
                  <CoreUpdateProvider>
                    <ProxyIconsProvider>
                      <ConsoleRouter />
                    </ProxyIconsProvider>
                    <ToastViewport />
                  </CoreUpdateProvider>
                </AppUpdateProvider>
              </OverviewCacheProvider>
            </AppSessionProvider>
          </ConfirmProvider>
        </ToastProvider>
      </TooltipProvider>
    </ThemeProvider>
  );
}
