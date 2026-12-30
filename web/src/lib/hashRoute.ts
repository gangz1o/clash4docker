import type { SettingsTab } from '@/features/settings/SettingsPage';
import type { NavSection } from '@/types/glash';

const VALID_SECTIONS = new Set<NavSection>([
  'overview',
  'proxies',
  'profiles',
  'rules',
  'plugins',
  'activity',
  'settings',
]);

const VALID_SETTINGS_TABS = new Set<SettingsTab>([
  'general',
  'dns',
  'tun',
  'home',
  'sniffer',
  'notify',
  'mcp',
  'security',
  'webdav',
  'maintenance',
]);

export function parseHashRoute(): { section: NavSection; settingsTab: SettingsTab } {
  const clean = window.location.hash.replace(/^#\/?/, '').trim();
  const [seg1, seg2] = clean.split('/');
  const section: NavSection = VALID_SECTIONS.has(seg1 as NavSection)
    ? (seg1 as NavSection)
    : 'overview';
  const settingsTab: SettingsTab = VALID_SETTINGS_TABS.has(seg2 as SettingsTab)
    ? (seg2 as SettingsTab)
    : 'general';
  return { section, settingsTab };
}

export function writeHashRoute(section: NavSection, settingsTab: SettingsTab): void {
  const target = section === 'settings' ? `#/settings/${settingsTab}` : `#/${section}`;
  if (window.location.hash !== target) {
    window.history.pushState(null, '', target);
  }
}
