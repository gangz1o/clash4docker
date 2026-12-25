import { useState } from 'react';
import { AppShell } from '@/components/shell/AppShell';
import { BrandLogo } from '@/components/ui/BrandLogo';
import { ToastViewport } from '@/components/ui/ToastViewport';
import { AppSessionProvider, useAppSession } from '@/context/AppSessionContext';
import { CoreUpdateProvider } from '@/context/CoreUpdateContext';
import { ProxyIconsProvider } from '@/context/ProxyIconsContext';
import { ToastProvider } from '@/context/ToastContext';
import { ActivityPage } from '@/features/activity/ActivityPage';
import { LoginScreen } from '@/features/auth/LoginScreen';
import { SetupWizard } from '@/features/auth/SetupWizard';
import { OverviewPage } from '@/features/overview/OverviewPage';
import { ProfilesPage } from '@/features/profiles/ProfilesPage';
import { ProxiesPage } from '@/features/proxies/ProxiesPage';
import { RulesPage } from '@/features/rules/RulesPage';
import { SettingsPage, type SettingsTab } from '@/features/settings/SettingsPage';
import type { NavSection } from '@/types/glash';

function ConsoleRouter() {
  const { loading, auth } = useAppSession();
  const [section, setSection] = useState<NavSection>('overview');
  const [settingsTab, setSettingsTab] = useState<SettingsTab>('general');

  const openTunSettings = () => {
    setSettingsTab('tun');
    setSection('settings');
  };

  const openMaintenanceSettings = () => {
    setSettingsTab('maintenance');
    setSection('settings');
  };

  if (loading) {
    return (
      <div className="min-h-dvh flex flex-col items-center justify-center gap-3 bg-shell text-sm text-quiet">
        <BrandLogo size={48} decorative />
        <span>正在连接 glash 控制面...</span>
      </div>
    );
  }

  if (auth && !auth.authenticated) {
    return <LoginScreen />;
  }

  if (auth && !auth.initialized && auth.mode === 'setup') {
    return <SetupWizard />;
  }

  return (
    <AppShell
      active={section}
      onSelect={setSection}
      onOpenTunSettings={openTunSettings}
      onOpenMaintenance={openMaintenanceSettings}
    >
      {section === 'overview' ? (
        <OverviewPage onNavigate={setSection} onOpenTunSettings={openTunSettings} />
      ) : null}
      {section === 'proxies' ? <ProxiesPage /> : null}
      {section === 'profiles' ? <ProfilesPage /> : null}
      {section === 'rules' ? <RulesPage /> : null}
      {section === 'activity' ? <ActivityPage /> : null}
      {section === 'settings' ? (
        <SettingsPage activeTab={settingsTab} onTabChange={setSettingsTab} />
      ) : null}
    </AppShell>
  );
}

export function App() {
  return (
    <ToastProvider>
      <AppSessionProvider>
        <CoreUpdateProvider>
          <ProxyIconsProvider>
            <ConsoleRouter />
          </ProxyIconsProvider>
          <ToastViewport />
        </CoreUpdateProvider>
      </AppSessionProvider>
    </ToastProvider>
  );
}
